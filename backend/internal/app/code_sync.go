package app

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/CHMU8/TeamSync/backend/internal/gitlab"
)

type codeHookEvent struct {
	Type    string   `json:"type"`
	Branch  string   `json:"branch"`
	Before  string   `json:"before,omitempty"`
	After   string   `json:"after,omitempty"`
	Commits []string `json:"commits,omitempty"`
	Total   int      `json:"total,omitempty"`
	IID     string   `json:"iid,omitempty"`
	Deleted bool     `json:"deleted,omitempty"`
}
type codeJobProgress struct {
	Commits []string `json:"commits"`
	Cursor  int      `json:"cursor"`
	Ready   bool     `json:"ready"`
}
type codeSyncStop struct{ message string }

func (e *codeSyncStop) Error() string { return e.message }

func (r *Request) authenticateCodeWebhook() {
	rid := r.Params["repositoryId"]
	if !ganttID(rid) {
		abort(401, "GITLAB_WEBHOOK_UNAUTHORIZED", "Webhook 验证失败")
	}
	repo := r.App.Store.One(r.HTTP.Context(), r.App.Store.DB, "SELECT * FROM ts_code_repository WHERE id=?", rid)
	secret := r.HTTP.Header.Get("X-Gitlab-Token")
	if repo == nil || !codeSyncConfigured(repo) || len(secret) > 256 || subtle.ConstantTimeCompare([]byte(secretHash(secret)), []byte(repo.String("webhook_secret_hash"))) != 1 {
		abort(401, "GITLAB_WEBHOOK_UNAUTHORIZED", "Webhook 验证失败")
	}
	if !r.App.AIRate.allow("gitlab:" + rid) {
		r.Writer.Header().Set("Retry-After", "2")
		abort(429, "GITLAB_WEBHOOK_RATE_LIMITED", "Webhook 请求过于频繁，请稍后重试")
	}
	r.CodeRepository = repo
}

func zeroSHA(value string) bool { return gitlab.IsSHA(value) && strings.Trim(value, "0") == "" }

func normalizeCodeHook(kind string, b Object, repo Object) codeHookEvent {
	if asObject(b["project"]).String("id") != repo.String("gitlab_project_id") {
		invalid("GITLAB_PROJECT_MISMATCH", "Webhook 项目与登记仓库不一致")
	}
	e := codeHookEvent{}
	switch kind {
	case "Push Hook":
		if b.Text("object_kind") != "push" {
			invalid("GITLAB_EVENT_INVALID", "Webhook 类型不一致")
		}
		ref := b.Text("ref")
		if !strings.HasPrefix(ref, "refs/heads/") {
			invalid("GITLAB_EVENT_INVALID", "仅接收分支推送")
		}
		e.Type = "PUSH"
		e.Branch = strings.TrimPrefix(ref, "refs/heads/")
		e.Before = b.Text("before")
		e.After = b.Text("after")
		if !gitlab.IsSHA(e.Before) || !gitlab.IsSHA(e.After) {
			invalid("GITLAB_EVENT_INVALID", "推送范围无效")
		}
		e.Deleted = zeroSHA(e.After)
		for _, c := range aiRows(b["commits"]) {
			sha := c.Text("id")
			if !gitlab.IsSHA(sha) {
				invalid("GITLAB_EVENT_INVALID", "推送包含无效提交号")
			}
			e.Commits = append(e.Commits, strings.ToLower(sha))
		}
		e.Commits = unique(e.Commits)
		e.Total = int(b.OptionalInteger("total_commits_count", 0, 1000000, int64(len(e.Commits))))
		if len(e.Commits) > gitlab.MaxCommits || e.Total < len(e.Commits) {
			invalid("GITLAB_EVENT_INVALID", "推送提交数量不正确")
		}
	case "Merge Request Hook":
		if b.Text("object_kind") != "merge_request" {
			invalid("GITLAB_EVENT_INVALID", "Webhook 类型不一致")
		}
		attrs := asObject(b["object_attributes"])
		e.Type = "MR"
		e.IID = attrs.String("iid")
		e.Branch = attrs.Text("target_branch")
		if !gitlab.IsProjectID(e.IID) {
			invalid("GITLAB_EVENT_INVALID", "合并请求编号无效")
		}
		if target := attrs.String("target_project_id"); target != "" && target != repo.String("gitlab_project_id") {
			invalid("GITLAB_PROJECT_MISMATCH", "合并请求目标仓库不一致")
		}
	default:
		invalid("GITLAB_EVENT_UNSUPPORTED", "仅支持 Push 与 Merge Request 事件")
	}
	if !gitlab.ValidBranch(e.Branch, false) {
		invalid("GITLAB_EVENT_INVALID", "事件分支无效")
	}
	return e
}

func (r *Request) enqueueCodeWebhook() Object {
	repo := r.one("SELECT * FROM ts_code_repository WHERE id=? FOR UPDATE", r.CodeRepository.String("id"))
	if repo.String("webhook_secret_hash") != r.CodeRepository.String("webhook_secret_hash") {
		abort(401, "GITLAB_WEBHOOK_UNAUTHORIZED", "Webhook 密钥已变化")
	}
	b := r.body()
	event := normalizeCodeHook(r.HTTP.Header.Get("X-Gitlab-Event"), b, repo)
	// Hash the complete payload for legacy GitLab deliveries without an event
	// UUID. Different MR updates can share the same normalized IID and branch.
	// Only the hash and the minimal processing payload are retained.
	hash := secretHash(r.HTTP.Header.Get("X-Gitlab-Event") + "\n" + codeJSON(b))
	key := r.HTTP.Header.Get("X-Gitlab-Event-UUID")
	if key == "" {
		key = hash
	} else if !regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`).MatchString(key) {
		invalid("GITLAB_EVENT_INVALID", "事件编号格式不正确")
	}
	old := r.one("SELECT id,event_hash,status FROM ts_code_sync_job WHERE repository_id=? AND event_key=?", repo.String("id"), key)
	r.Status = 202
	if old != nil {
		if old.String("event_hash") != hash {
			conflict("GITLAB_EVENT_CONFLICT", "同一事件编号不能用于不同推送")
		}
		return Object{"jobId": old["id"], "status": old["status"], "replayed": true}
	}
	jid := id()
	status := "QUEUED"
	if !repo.Bool("enabled") || event.Deleted {
		status = "IGNORED"
	}
	r.exec(`INSERT INTO ts_code_sync_job(id,repository_id,event_key,event_hash,event_type,payload_json,status,progress_json,attempts,available_at,last_error,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,0,?,?,?,?)`, jid, repo.String("id"), key, hash, event.Type, codeJSON(event), status, codeJSON(codeJobProgress{}), now(), "", now(), now())
	return Object{"jobId": jid, "status": status, "replayed": false}
}

// One worker processes bounded jobs. The durable lease and per-commit cursor also
// make multiple instances and a process exit safe; network calls run outside SQL.
func (a *App) RunCodeSync(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.processCodeJob(ctx)
		}
	}
}

func codeSyncFailure(cause any) error {
	switch v := cause.(type) {
	case Error:
		return errors.New(v.Message)
	default:
		return errors.New("同步未完成，数据库或服务暂时不可用")
	}
}

func (a *App) claimCodeJob(ctx context.Context) (job Object, err error) {
	defer func() {
		if cause := recover(); cause != nil {
			err = codeSyncFailure(cause)
		}
	}()
	tx, err := a.Store.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	job = a.Store.One(ctx, tx, `SELECT * FROM ts_code_sync_job WHERE ((status IN ('QUEUED','RETRY') AND available_at<=?) OR (status='RUNNING' AND lease_until<?)) ORDER BY available_at,id LIMIT 1 FOR UPDATE SKIP LOCKED`, now(), now())
	if job == nil {
		return nil, nil
	}
	if job.Int("attempts") >= 5 {
		a.Store.Exec(ctx, tx, "UPDATE ts_code_sync_job SET status='FAILED',last_error=?,lease_id=NULL,lease_until=NULL,updated_at=? WHERE id=?", "同步多次中断，请检查连接后手动重试", now(), job.String("id"))
		must(tx.Commit())
		return nil, nil
	}
	lease := id()
	job["lease_id"] = lease
	job["attempts"] = job.Int("attempts") + 1
	a.Store.Exec(ctx, tx, "UPDATE ts_code_sync_job SET status='RUNNING',attempts=attempts+1,lease_id=?,lease_until=?,updated_at=? WHERE id=?", lease, now().Add(10*time.Minute), now(), job.String("id"))
	must(tx.Commit())
	return job, nil
}

func (a *App) codeJobStep(ctx context.Context, job Object, fn func(*Request, Object)) (err error) {
	defer func() {
		if cause := recover(); cause != nil {
			err = codeSyncFailure(cause)
		}
	}()
	tx, err := a.Store.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	h, _ := http.NewRequestWithContext(ctx, "POST", "http://worker.invalid", nil)
	r := &Request{App: a, HTTP: h, Tx: tx}
	r.serializePermissions()
	active := r.one("SELECT id FROM ts_code_sync_job WHERE id=? AND lease_id=? AND status='RUNNING' AND lease_until>? FOR UPDATE", job.String("id"), job.String("lease_id"), now())
	if active == nil {
		return errors.New("同步租约已结束")
	}
	repo := r.codeRepository(job.String("repository_id"))
	fn(r, repo)
	must(tx.Commit())
	return nil
}

func (a *App) processCodeJob(parent context.Context) bool {
	ctx, cancel := context.WithTimeout(parent, 8*time.Minute)
	defer cancel()
	job, err := a.claimCodeJob(ctx)
	if err != nil || job == nil {
		return false
	}
	err = a.runCodeJob(ctx, job)
	if err != nil {
		status := "RETRY"
		if job.Int("attempts") >= 5 {
			status = "FAILED"
		}
		var permanent *codeSyncStop
		if errors.As(err, &permanent) {
			status = "FAILED"
		}
		delay := time.Duration(5*(1<<uint(job.Int("attempts")-1))) * time.Second
		var api *gitlab.APIError
		if errors.As(err, &api) && api.RetryAfter > 0 {
			if requested := time.Duration(api.RetryAfter) * time.Second; requested > delay {
				delay = requested
			}
		}
		message := auditLabel(err.Error(), 500)
		// A canceled request still leaves a durable retry, without changing a lease
		// now owned by another process.
		finishCtx, finishCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer finishCancel()
		_, _ = a.Store.DB.ExecContext(finishCtx, a.Store.SQL("UPDATE ts_code_sync_job SET status=?,available_at=?,last_error=?,lease_id=NULL,lease_until=NULL,updated_at=? WHERE id=? AND lease_id=? AND status='RUNNING'"), status, now().Add(delay), message, now(), job.String("id"), job.String("lease_id"))
	}
	return true
}

func (a *App) runCodeJob(ctx context.Context, job Object) (err error) {
	defer func() {
		if cause := recover(); cause != nil {
			err = codeSyncFailure(cause)
		}
	}()
	repo := a.Store.One(ctx, a.Store.DB, "SELECT * FROM ts_code_repository WHERE id=?", job.String("repository_id"))
	if repo == nil {
		return errors.New("仓库已不存在")
	}
	if !repo.Bool("enabled") {
		return a.codeJobStep(ctx, job, func(r *Request, _ Object) {
			r.exec("UPDATE ts_code_sync_job SET status='IGNORED',lease_id=NULL,lease_until=NULL,updated_at=? WHERE id=?", now(), job.String("id"))
		})
	}
	key, err := a.codeTokenKey(false)
	if err != nil {
		return err
	}
	token, err := gitlab.Decrypt(key, repo.String("token_encrypted"), repo.String("id"))
	if err != nil {
		return err
	}
	client, err := gitlab.New(repo.String("base_url"), repo.String("gitlab_project_id"), token, a.Config.GitLabBaseURLs)
	if err != nil {
		return err
	}
	var event codeHookEvent
	var progress codeJobProgress
	if json.Unmarshal([]byte(job.String("payload_json")), &event) != nil || json.Unmarshal([]byte(job.String("progress_json")), &progress) != nil {
		return errors.New("同步事件无法读取")
	}
	if !progress.Ready {
		if event.Type == "MR" {
			progress.Commits = []string{event.IID}
		} else {
			if event.Total > gitlab.MaxCommits {
				return &codeSyncStop{"推送超过 200 个提交，请在代码关联页按 SHA 分批补同步"}
			}
			progress.Commits = event.Commits
			if event.Total > len(event.Commits) {
				if zeroSHA(event.Before) {
					return &codeSyncStop{"新分支事件的提交列表不完整，请按 SHA 补同步"}
				}
				progress.Commits, err = client.Compare(ctx, event.Before, event.After, event.Total)
				if err != nil {
					return err
				}
			}
			if len(progress.Commits) == 0 && !zeroSHA(event.After) {
				progress.Commits = []string{event.After}
			}
		}
		progress.Ready = true
	}
	if progress.Cursor < 0 || progress.Cursor > len(progress.Commits) {
		return errors.New("同步进度不正确")
	}
	for progress.Cursor < len(progress.Commits) {
		var change gitlab.Change
		branch := event.Branch
		if event.Type == "MR" {
			change, err = client.MergeRequest(ctx, progress.Commits[progress.Cursor])
			branch = change.TargetBranch
		} else {
			change, err = client.Commit(ctx, progress.Commits[progress.Cursor])
		}
		if err != nil {
			return err
		}
		if event.Type == "PUSH" {
			present, err := client.Contains(ctx, change.SHA, branch)
			if err != nil {
				return err
			}
			if !present {
				return errors.New("推送中的提交已不在该分支，保留已有记录；当前事件需核对后重试")
			}
		}
		progress.Cursor++
		err = a.codeJobStep(ctx, job, func(r *Request, current Object) {
			if !current.Bool("enabled") || current.Int("revision") != repo.Int("revision") {
				conflict("CODE_MAPPING_CHANGED", "仓库配置已变化，请重试同步")
			}
			cid := ""
			bindings := r.query(`SELECT b.* FROM ts_code_binding b JOIN ts_code_repository_access access ON access.repository_id=b.repository_id AND access.project_id=b.project_id JOIN ts_project p ON p.id=b.project_id WHERE b.repository_id=? AND b.enabled=TRUE AND access.enabled=TRUE AND p.status<>'ARCHIVED'`, repo.String("id"))
			for _, binding := range bindings {
				if !gitlab.BranchMatches(binding.String("branch_pattern"), branch) || !codeFilesMatch(binding, change.Files) {
					continue
				}
				if cid == "" {
					cid = r.storeCodeChange(repo, change)
				}
				sid := r.storeCodeScope(binding, cid, branch, "GITLAB", change.Files)
				for _, number := range change.WorkNumbers {
					n, valid := parseWorkNumber(number)
					if !valid {
						continue
					}
					w := r.one("SELECT * FROM ts_work_item WHERE work_number=? AND project_id=?", n, binding.String("project_id"))
					if w == nil || w.String("subsystem_id") != binding.String("subsystem_id") {
						continue
					}
					r.linkCode(w, "", sid, "", "GITLAB")
					for _, comment := range change.CommentIDs {
						if r.one("SELECT id FROM ts_work_comment WHERE id=? AND item_id=?", comment, w.String("id")) != nil {
							r.linkCode(w, comment, sid, "", "GITLAB")
						}
					}
				}
			}
			r.exec("UPDATE ts_code_sync_job SET progress_json=?,lease_until=?,updated_at=? WHERE id=?", codeJSON(progress), now().Add(10*time.Minute), now(), job.String("id"))
		})
		if err != nil {
			return err
		}
	}
	return a.codeJobStep(ctx, job, func(r *Request, _ Object) {
		r.exec("UPDATE ts_code_sync_job SET status='SUCCEEDED',progress_json=?,last_error='',lease_id=NULL,lease_until=NULL,updated_at=? WHERE id=?", codeJSON(progress), now(), job.String("id"))
	})
}

func (r *Request) codeJobVisible(project string, job Object) bool {
	var e codeHookEvent
	if json.Unmarshal([]byte(job.String("payload_json")), &e) != nil {
		return false
	}
	for _, binding := range r.codeBindings(project, false) {
		if binding.String("repository_id") == job.String("repository_id") && gitlab.BranchMatches(binding.String("branch_pattern"), e.Branch) {
			return true
		}
	}
	return false
}

func (a *App) codeSyncRoutes() {
	a.route("GET", "/api/v1/projects/{projectId}/code-jobs", false, func(r *Request) any {
		pid := r.Params["projectId"]
		r.manager(pid, false)
		out := Rows{}
		for _, job := range r.query("SELECT j.* FROM ts_code_sync_job j JOIN ts_code_repository_access access ON access.repository_id=j.repository_id WHERE access.project_id=? AND access.enabled=TRUE ORDER BY j.created_at DESC,j.id LIMIT 100", pid) {
			if !r.codeJobVisible(pid, job) {
				continue
			}
			v := selected(job, "id", "repository_id", "event_type", "status", "attempts", "last_error", "created_at", "updated_at")
			var p codeJobProgress
			must(json.Unmarshal([]byte(job.String("progress_json")), &p))
			v["processed"], v["total"] = p.Cursor, len(p.Commits)
			out = append(out, v)
		}
		return Object{"items": out}
	})
	a.route("POST", "/api/v1/projects/{projectId}/code-jobs/{jobId}/retry", false, func(r *Request) any {
		pid := r.Params["projectId"]
		r.manager(pid, true)
		job := r.one("SELECT * FROM ts_code_sync_job WHERE id=? FOR UPDATE", r.Params["jobId"])
		if job == nil || !r.codeJobVisible(pid, job) {
			missing()
		}
		if !contains([]string{"FAILED", "RETRY", "IGNORED"}, job.String("status")) {
			conflict("CODE_JOB_BUSY", "此同步尚在排队、执行或已经完成")
		}
		if !r.codeRepository(job.String("repository_id")).Bool("enabled") {
			conflict("CODE_REPOSITORY_DISABLED", "请先启用仓库")
		}
		r.exec("UPDATE ts_code_sync_job SET status='QUEUED',attempts=0,available_at=?,lease_id=NULL,lease_until=NULL,last_error='',updated_at=? WHERE id=?", now(), now(), job.String("id"))
		r.audit(pid, "CODE_SYNC_RETRIED", job.String("id"))
		return Object{"jobId": job["id"], "status": "QUEUED", "message": "已重新排队"}
	})
}

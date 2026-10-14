package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/CHMU8/TeamSync/backend/internal/config"
)

func testCodeLinks(t *testing.T, c config.Config, store *Store, existingAdmin *apiClient, adminID string) {
	t.Run("git_code_links", func(t *testing.T) {
		shaA, shaPrivate := strings.Repeat("a", 40), strings.Repeat("b", 40)
		var mu sync.RWMutex
		message := "TS-9999999 fixture"
		unavailable := false
		var pauseRead, readEntered chan struct{}
		remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, h *http.Request) {
			if h.Method != "GET" || h.Header.Get("PRIVATE-TOKEN") != "code-test-read-token" {
				t.Error("GitLab adapter must be authenticated read only")
				w.WriteHeader(403)
				return
			}
			mu.RLock()
			text, down := message, unavailable
			pause, entered := pauseRead, readEntered
			mu.RUnlock()
			if pause != nil && strings.HasSuffix(h.URL.Path, "/repository/commits/"+shaA) {
				select {
				case entered <- struct{}{}:
				default:
				}
				select {
				case <-pause:
				case <-h.Context().Done():
					return
				}
			}
			if down {
				w.WriteHeader(503)
				return
			}
			prefix := "/api/v4/projects/17"
			path := strings.TrimPrefix(h.URL.Path, prefix)
			var out any
			if !strings.HasPrefix(h.URL.Path, prefix) {
				w.WriteHeader(404)
				return
			}
			switch {
			case path == "":
				out = Object{"id": 17, "path_with_namespace": "company/monorepo"}
			case path == "/merge_requests/1":
				out = Object{"iid": 1, "title": text, "description": text, "sha": shaA, "state": "merged", "updated_at": "2026-10-14T01:00:00Z", "source_branch": "feature/x", "target_branch": "main", "merge_commit_sha": strings.Repeat("c", 40), "author": Object{"name": "Git fixture author"}}
			case path == "/merge_requests/1/diffs":
				out = Rows{Object{"old_path": "apps/student/old.vue", "new_path": "apps/student/new.vue"}}
			case path == "/merge_requests/1/commits":
				out = Rows{Object{"id": shaA, "message": text}}
			case path == "/repository/compare":
				commits := Rows{}
				for i := 1; i <= 21; i++ {
					commits = append(commits, Object{"id": fmt.Sprintf("%040x", i)})
				}
				out = Object{"commits": commits, "compare_timeout": true}
			case strings.HasPrefix(path, "/repository/commits/"):
				parts := strings.Split(strings.TrimPrefix(path, "/repository/commits/"), "/")
				sha := parts[0]
				if strings.HasPrefix(shaA, sha) {
					sha = shaA
				}
				if strings.HasPrefix(shaPrivate, sha) {
					sha = shaPrivate
				}
				if len(parts) == 1 {
					out = Object{"id": sha, "title": "真实提交 " + text, "message": text, "author_name": "Git fixture author", "committed_date": "2026-10-14T01:00:00Z"}
				} else if parts[1] == "refs" {
					out = Rows{Object{"name": "main"}, Object{"name": "customer/a"}}
				} else if parts[1] == "diff" {
					file := "apps/student/view.vue"
					if sha == shaPrivate {
						file = "apps/private/view.vue"
					}
					out = Rows{Object{"old_path": file, "new_path": file}}
				} else {
					w.WriteHeader(404)
					return
				}
			default:
				w.WriteHeader(404)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-Page", "1")
			json.NewEncoder(w).Encode(out)
		}))
		defer remote.Close()
		configured := c
		configured.GitLabBaseURLs = remote.URL
		configured.GitLabTokenKey = base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32)))
		a := New(configured, store)
		server := httptest.NewServer(a)
		defer server.Close()
		admin := &apiClient{t: t, client: existingAdmin.client, url: server.URL}
		createProject := func(name string) Object {
			return object(admin.call("POST", "/api/v1/projects", Object{"name": name}).expect(t, 201).O()["project"])
		}
		p, p2 := createProject("Git 主分支项目"), createProject("Git 客户分支项目")
		pid, pid2 := p.String("id"), p2.String("id")
		base, base2 := "/api/v1/projects/"+pid, "/api/v1/projects/"+pid2
		userName := "code" + strings.ReplaceAll(id(), "-", "")[:10]
		user := admin.call("POST", "/api/v1/users", Object{"username": userName, "displayName": "代码验证成员", "password": "code-isolated-test-password"}).expect(t, 201).O()
		admin.call("POST", base+"/members", Object{"userId": user["id"], "roles": []string{"DEVELOPMENT"}}).expect(t, 201)
		dev := newAPIClient(t, server.URL)
		dev.login(userName, "code-isolated-test-password")
		private := object(admin.call("POST", base+"/subsystems", Object{"name": "受限系统", "restricted": true, "memberIds": []string{adminID}}).expect(t, 201).O()["subsystem"])
		makeWork := func(project, sub, title string) Object {
			return object(admin.call("POST", "/api/v1/projects/"+project+"/work-items", Object{"type": "TASK", "title": title, "description": "真实隔离验证", "priority": 2, "subsystemId": nullable(sub)}).expect(t, 201).O()["item"])
		}
		w, w2, privateWork := makeWork(pid, "", "代码普通任务"), makeWork(pid2, "", "客户分支任务"), makeWork(pid, private.String("id"), "受限任务")
		workPath := base + "/work-items/" + w.String("id")
		query := func(q string, args ...any) Object { return store.One(context.Background(), store.DB, q, args...) }
		t.Run("ordinary_comments_without_git_config_and_empty_reference_retries", func(t *testing.T) {
			plain := httptest.NewServer(New(c, store))
			defer plain.Close()
			client := &apiClient{t: t, client: admin.client, url: plain.URL}
			input := Object{"body": "这次只讨论验收，无代码修改", "requestKey": id()}
			first := client.call("POST", workPath+"/comments", input).expect(t, 201).O()
			for _, empty := range []any{nil, []string{}} {
				input["codeReferences"] = empty
				again := client.call("POST", workPath+"/comments", input).expect(t, 201).O()
				if again.String("id") != first.String("id") {
					t.Fatal("empty refs changed idempotency")
				}
			}
			if len(objects(first["codeReferences"])) != 0 || !strings.Contains(first.String("sourceUrl"), "commentId=") {
				t.Fatal(first)
			}
		})
		repoInput := Object{"projectId": pid, "name": "统一仓库", "baseUrl": remote.URL, "gitlabProjectId": "17", "accessToken": "code-test-read-token", "enabled": true}
		dev.call("POST", "/api/v1/code/repositories", repoInput).expect(t, 403)
		created := admin.call("POST", "/api/v1/code/repositories", repoInput).expect(t, 201).O()
		repo := object(created["repository"])
		rid := repo.String("id")
		hookSecret := created.String("webhookSecret")
		makeBinding := func(project, sub, branch, dir string) Object {
			result := admin.call("POST", "/api/v1/projects/"+project+"/code-bindings", Object{"name": "映射 " + dir + " " + branch, "repositoryId": rid, "subsystemId": nullable(sub), "branchPattern": branch, "directories": []string{dir}}).expect(t, 201).O()
			rows := objects(result["bindings"])
			return rows[len(rows)-1]
		}
		binding := makeBinding(pid, "", "main", "apps/student")
		binding2 := makeBinding(pid2, "", "customer/*", "apps/student")
		privateBinding := makeBinding(pid, private.String("id"), "main", "apps/private")
		resolve := func(project, bid, ref, branch string) Object {
			return Object{"projectId": project, "bindingId": bid, "kind": "COMMIT", "reference": ref, "branch": branch, "requestKey": id()}
		}
		input := resolve(pid, binding.String("id"), shaA[:8], "main")
		ref := object(dev.call("POST", base+"/code/resolve", input).expect(t, 201).O()["reference"])
		if dev.call("POST", base+"/code/resolve", input).expect(t, 201).Header.Get("Idempotency-Replayed") != "true" {
			t.Fatal("resolve retry not replayed")
		}
		t.Run("repository_encryption_and_branch_directory_isolation", func(t *testing.T) {
			stored := query("SELECT token_encrypted,webhook_secret_hash FROM ts_code_repository WHERE id=?", rid)
			if stored.String("token_encrypted") == "code-test-read-token" || stored.String("webhook_secret_hash") == hookSecret {
				t.Fatal("secrets not protected")
			}
			body := admin.call("GET", base+"/code-settings", nil).expect(t, 200)
			if bytes.Contains(body.Body, []byte("code-test-read-token")) || bytes.Contains(body.Body, []byte(hookSecret)) || bytes.Contains(body.Body, []byte("tokenEncrypted")) {
				t.Fatal("settings leaked secret")
			}
			view := dev.call("GET", base+"/code-settings", nil).expect(t, 200).O()
			if len(objects(view["bindings"])) != 1 {
				t.Fatal("restricted mapping leaked")
			}
			dev.call("GET", base2+"/code-settings", nil).expect(t, 404)
			dev.call("POST", base+"/code/resolve", resolve(pid, privateBinding.String("id"), shaPrivate, "main")).expect(t, 404)
			dev.call("POST", base+"/code/resolve", resolve(pid, binding.String("id"), shaPrivate, "main")).expect(t, 400)
			dev.call("POST", base+"/code/resolve", resolve(pid, binding.String("id"), shaA, "customer/a")).expect(t, 400)
			privateRef := object(admin.call("POST", base+"/code/resolve", resolve(pid, privateBinding.String("id"), shaPrivate, "main")).expect(t, 201).O()["reference"])
			admin.call("POST", base+"/work-items/"+privateWork.String("id")+"/code-references", Object{"codeReferences": []string{privateRef.String("id")}, "requestKey": id()}).expect(t, 200)
			if len(objects(dev.call("GET", "/api/v1/code/search?sha="+shaPrivate, nil).expect(t, 200).O()["items"])) != 0 {
				t.Fatal("private commit lookup leaked")
			}
		})
		ref2 := object(admin.call("POST", base2+"/code/resolve", resolve(pid2, binding2.String("id"), shaA, "customer/a")).expect(t, 201).O()["reference"])
		t.Run("upstream_reads_release_database_lock_and_recheck_changed_mapping", func(t *testing.T) {
			release, entered := make(chan struct{}), make(chan struct{}, 1)
			var releaseOnce sync.Once
			resume := func() { releaseOnce.Do(func() { close(release) }) }
			defer resume()
			mu.Lock()
			pauseRead, readEntered = release, entered
			mu.Unlock()
			defer func() { mu.Lock(); pauseRead, readEntered = nil, nil; mu.Unlock() }()
			result := make(chan apiResult, 1)
			go func() {
				result <- dev.call("POST", base+"/code/resolve", resolve(pid, binding.String("id"), shaA, "main"))
			}()
			select {
			case <-entered:
			case <-time.After(5 * time.Second):
				resume()
				t.Fatal("GitLab read not reached")
			}
			changed := make(chan apiResult, 1)
			go func() {
				changed <- admin.call("PUT", base+"/code-bindings/"+binding.String("id"), Object{"name": "更新后的映射", "repositoryId": rid, "subsystemId": nil, "branchPattern": "main", "directories": []string{"apps/student"}, "enabled": true, "revision": binding["revision"]})
			}()
			select {
			case update := <-changed:
				update.expect(t, 200)
			case <-time.After(5 * time.Second):
				resume()
				t.Fatal("upstream request retained database lock")
			}
			resume()
			(<-result).expect(t, 409)
		})
		var comment Object
		t.Run("comment_atomic_optional_links_permalinks_and_retries", func(t *testing.T) {
			before := query("SELECT COUNT(*) AS n FROM ts_work_comment WHERE item_id=?", w.String("id")).Int("n")
			dev.call("POST", workPath+"/comments", Object{"body": "错范围不能产生半条评论", "requestKey": id(), "codeReferences": []string{ref2.String("id")}}).expect(t, 404)
			if query("SELECT COUNT(*) AS n FROM ts_work_comment WHERE item_id=?", w.String("id")).Int("n") != before {
				t.Fatal("partial comment")
			}
			body := Object{"body": "已核验实际提交", "requestKey": id(), "codeReferences": []string{ref.String("id")}}
			comment = dev.call("POST", workPath+"/comments", body).expect(t, 201).O()
			if len(objects(comment["codeReferences"])) != 1 {
				t.Fatal(comment)
			}
			again := dev.call("POST", workPath+"/comments", body).expect(t, 201).O()
			if again.String("id") != comment.String("id") {
				t.Fatal("duplicate comment")
			}
			if query("SELECT COUNT(*) AS n FROM ts_code_reference WHERE comment_id=?", comment.String("id")).Int("n") != 1 {
				t.Fatal("duplicate references")
			}
			dev.call("GET", workPath+"/comments/"+comment.String("id"), nil).expect(t, 200)
			for i := 0; i < 52; i++ {
				store.Exec(context.Background(), store.DB, "INSERT INTO ts_work_comment(id,item_id,parent_id,author_id,body,request_key,request_hash,created_at) VALUES(?,?,NULL,?,?,?,?,?)", id(), w.String("id"), user.String("id"), "分页验证", id(), "test-only", now())
			}
			last := dev.call("POST", workPath+"/comments", Object{"body": "最后一页", "requestKey": id()}).expect(t, 201).O()
			focused := dev.call("GET", workPath+"/comments?commentId="+last.String("id")+"&size=50", nil).expect(t, 200).O()
			if focused.Int("page") != 2 {
				t.Fatal("comment link did not resolve page")
			}
			admin.call("POST", base2+"/work-items/"+w2.String("id")+"/code-references", Object{"codeReferences": []string{ref2.String("id")}, "requestKey": id()}).expect(t, 200)
		})
		hook := func(eventKey, secret string, payload Object, kind string) apiResult {
			data, _ := json.Marshal(payload)
			h, _ := http.NewRequest("POST", server.URL+"/api/v1/integrations/gitlab/"+rid+"/webhook", bytes.NewReader(data))
			h.Header.Set("Content-Type", "application/json")
			h.Header.Set("X-Gitlab-Token", secret)
			h.Header.Set("X-Gitlab-Event", kind)
			h.Header.Set("X-Gitlab-Event-UUID", eventKey)
			response, err := http.DefaultClient.Do(h)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			var envelope Object
			json.NewDecoder(response.Body).Decode(&envelope)
			return apiResult{Status: response.StatusCode, Data: envelope["data"], Error: envelope}
		}
		payload := Object{"object_kind": "push", "project": Object{"id": 17}, "ref": "refs/heads/main", "before": strings.Repeat("d", 40), "after": shaA, "commits": Rows{Object{"id": shaA}}, "total_commits_count": 1}
		t.Run("authenticated_durable_hooks_dedupe_and_explicit_comment_markers", func(t *testing.T) {
			hook(id(), "wrong", payload, "Push Hook").expect(t, 401)
			mu.Lock()
			message = "TS-" + w.String("workNumber") + "\nTeamSync-Comment: " + comment.String("id")
			mu.Unlock()
			key := id()
			first := hook(key, hookSecret, payload, "Push Hook").expect(t, 202).O()
			second := hook(key, hookSecret, payload, "Push Hook").expect(t, 202).O()
			if first.String("jobId") != second.String("jobId") || !second.Bool("replayed") {
				t.Fatal("hook not idempotent")
			}
			if !a.processCodeJob(context.Background()) {
				t.Fatal("job not claimed")
			}
			job := query("SELECT * FROM ts_code_sync_job WHERE id=?", first.String("jobId"))
			if job.String("status") != "SUCCEEDED" {
				t.Fatal(job.String("last_error"))
			}
			if query("SELECT COUNT(*) AS n FROM ts_code_reference WHERE item_id=? AND source='GITLAB' AND created_by IS NULL", w.String("id")).Int("n") != 1 {
				t.Fatal("GitLab impersonated platform member or lost link")
			}
			if query("SELECT COUNT(*) AS n FROM ts_code_scope WHERE change_id=?", ref.String("changeId")).Int("n") != 2 {
				t.Fatal("same commit overwrote another branch/project")
			}
			auto := query("SELECT id FROM ts_code_reference WHERE item_id=? AND source='GITLAB'", w.String("id"))
			dev.call("POST", workPath+"/code-references/"+auto.String("id")+"/unlink", Object{"reason": "此提交关联有误", "requestKey": id()}).expect(t, 200)
			hook(id(), hookSecret, payload, "Push Hook").expect(t, 202)
			a.processCodeJob(context.Background())
			if query("SELECT enabled FROM ts_code_reference WHERE id=?", auto.String("id")).Bool("enabled") {
				t.Fatal("webhook reactivated manually removed link")
			}
			if query("SELECT COUNT(*) AS n FROM ts_code_link_event WHERE reference_id=?", auto.String("id")).Int("n") != 2 {
				t.Fatal("audit duplicated or removed")
			}
		})
		t.Run("push_truncation_backfill_and_merge_request_sync", func(t *testing.T) {
			many := Object{}
			for k, v := range payload {
				many[k] = v
			}
			commits := Rows{}
			for i := 2; i <= 21; i++ {
				commits = append(commits, Object{"id": fmt.Sprintf("%040x", i)})
			}
			many["commits"], many["total_commits_count"], many["after"] = commits, 21, fmt.Sprintf("%040x", 21)
			job := hook(id(), hookSecret, many, "Push Hook").expect(t, 202).O()
			a.processCodeJob(context.Background())
			row := query("SELECT status,progress_json,last_error FROM ts_code_sync_job WHERE id=?", job.String("jobId"))
			if row.String("status") != "SUCCEEDED" {
				t.Fatal(row)
			}
			var progress codeJobProgress
			json.Unmarshal([]byte(row.String("progress_json")), &progress)
			if progress.Cursor != 21 {
				t.Fatal("truncated webhook treated as complete")
			}
			mr := Object{"object_kind": "merge_request", "project": Object{"id": 17}, "object_attributes": Object{"iid": 1, "target_project_id": 17, "target_branch": "main"}}
			job = hook(id(), hookSecret, mr, "Merge Request Hook").expect(t, 202).O()
			a.processCodeJob(context.Background())
			if query("SELECT status FROM ts_code_sync_job WHERE id=?", job.String("jobId")).String("status") != "SUCCEEDED" {
				t.Fatal("MR not synced")
			}
			if query("SELECT status FROM ts_work_item WHERE id=?", w.String("id")).String("status") == "DONE" {
				t.Fatal("MR merge closed task")
			}
			if len(objects(dev.call("GET", "/api/v1/code/search?sha="+strings.Repeat("c", 40), nil).expect(t, 200).O()["items"])) == 0 {
				t.Fatal("merge SHA reverse link missing")
			}
			// Older GitLab deliveries may omit the UUID header. Different MR
			// states must remain distinct jobs even when IID and branch agree.
			attrs := asObject(mr["object_attributes"])
			attrs["state"] = "opened"
			first := hook("", hookSecret, mr, "Merge Request Hook").expect(t, 202).O()
			attrs["state"] = "closed"
			second := hook("", hookSecret, mr, "Merge Request Hook").expect(t, 202).O()
			if first.String("jobId") == second.String("jobId") {
				t.Fatal("MR updates collapsed without event UUID")
			}
			a.processCodeJob(context.Background())
			a.processCodeJob(context.Background())
		})
		t.Run("upstream_failure_does_not_block_comments", func(t *testing.T) {
			mu.Lock()
			unavailable = true
			mu.Unlock()
			dev.call("POST", base+"/code/resolve", resolve(pid, binding.String("id"), shaA, "main")).expect(t, 422)
			dev.call("POST", workPath+"/comments", Object{"body": "GitLab 不可用仍能正常讨论", "requestKey": id()}).expect(t, 201)
			disabled := admin.call("PUT", "/api/v1/code/repositories/"+rid, Object{"projectId": pid, "name": repo["name"], "baseUrl": remote.URL, "gitlabProjectId": "17", "accessToken": "", "revision": repo["revision"], "enabled": false}).expect(t, 200).O()
			if object(disabled["repository"]).Bool("enabled") {
				t.Fatal("offline repository could not be disabled")
			}
			mu.Lock()
			unavailable = false
			mu.Unlock()
			repo = object(admin.call("PUT", "/api/v1/code/repositories/"+rid, Object{"projectId": pid, "name": repo["name"], "baseUrl": remote.URL, "gitlabProjectId": "17", "accessToken": "", "revision": object(disabled["repository"])["revision"], "enabled": true}).expect(t, 200).O()["repository"])
			mu.Lock()
			unavailable = true
			mu.Unlock()
			job := hook(id(), hookSecret, payload, "Push Hook").expect(t, 202).O()
			a.processCodeJob(context.Background())
			if query("SELECT status FROM ts_code_sync_job WHERE id=?", job.String("jobId")).String("status") != "RETRY" {
				t.Fatal("failure not visible/retryable")
			}
			mu.Lock()
			unavailable = false
			mu.Unlock()
			admin.call("POST", base+"/code-jobs/"+job.String("jobId")+"/retry", Object{}).expect(t, 200)
			a.processCodeJob(context.Background())
		})
		t.Run("mcp_optional_links_and_revocation_recheck_on_replay", func(t *testing.T) {
			secret := dev.call("POST", "/api/v1/ai/tokens", Object{"name": "代码 MCP 验证", "accessMode": "read-write", "expiresInDays": 1}).expect(t, 201).O().String("secret")
			client := aiTestClient(t, server.URL, secret)
			aiTestCall(t, client, "get_project_code", Object{"projectId": pid}, 200)
			aiTestCall(t, client, "get_work_code", Object{"projectId": pid, "itemId": w["id"]}, 200)
			body := Object{"projectId": pid, "itemId": w["id"], "body": "MCP 实际处理结果", "codeReferences": []string{ref.String("id")}, "requestKey": id()}
			aiTestCall(t, client, "add_work_comment", body, 200)
			if !aiTestCall(t, client, "add_work_comment", body, 200).Bool("replayed") {
				t.Fatal("MCP retry duplicated comment")
			}
			aiTestCall(t, client, "read_url", Object{"url": "/tasks/" + w.String("workNumber") + "?commentId=" + comment.String("id")}, 200)
			admin.call("PUT", base+"/code-repositories/"+rid+"/access", Object{"enabled": false}).expect(t, 200)
			if len(objects(dev.call("GET", workPath+"/code-references", nil).expect(t, 200).O()["codeReferences"])) != 0 {
				t.Fatal("revoked repository still visible")
			}
			dev.call("POST", base+"/code/resolve", input).expect(t, 404)
			aiTestCall(t, client, "add_work_comment", body, 404)
			dev.call("POST", workPath+"/comments", Object{"body": "撤销仓库授权后普通评论仍可发表", "requestKey": id()}).expect(t, 201)
			admin.call("PUT", base+"/code-repositories/"+rid+"/access", Object{"enabled": true}).expect(t, 200)
		})
	})
}

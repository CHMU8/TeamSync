package app

import (
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/CHMU8/TeamSync/backend/internal/gitlab"
)

const codeWebhookPath = "/api/v1/integrations/gitlab/{repositoryId}/webhook"

func codeRemoteRoute(route *Route) bool {
	if route == nil {
		return false
	}
	return (route.Method == "POST" && contains([]string{"/api/v1/code/repositories", "/api/v1/projects/{projectId}/code/resolve"}, route.Pattern)) || (route.Method == "PUT" && route.Pattern == "/api/v1/code/repositories/{repositoryId}")
}

// External reads never hold the application's write-serialization lock or a DB connection.
func (r *Request) releaseCodeRead() { must(r.Tx.Rollback()); r.Tx = nil }
func (r *Request) resumeCodeWrite() {
	tx, err := r.App.Store.DB.BeginTx(r.HTTP.Context(), &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	must(err)
	r.Tx = tx
	r.serializePermissions()
}
func codeJSON(value any) string { data, err := json.Marshal(value); must(err); return string(data) }
func codeStrings(raw string) []string {
	out := []string{}
	must(json.Unmarshal([]byte(raw), &out))
	return out
}
func codeSecret() string {
	data := make([]byte, 32)
	_, err := rand.Read(data)
	must(err)
	return base64.RawURLEncoding.EncodeToString(data)
}
func codeUpstream(err error) {
	if err != nil {
		abort(422, "GITLAB_READ_FAILED", err.Error())
	}
}
func (r *Request) codeAdmin() {
	if !r.administrator() {
		abort(403, "PLATFORM_ADMIN_REQUIRED", "代码仓库接入需要平台管理员权限")
	}
}
func (r *Request) codeRepository(rid string) Object {
	row := r.one("SELECT * FROM ts_code_repository WHERE id=?", rid)
	if row == nil {
		missing()
	}
	return row
}
func (r *Request) codeRepositoryView(row Object) Object {
	out := selected(row, "id", "name", "remote_url", "base_url", "gitlab_project_id", "project_path", "enabled", "revision", "created_at", "updated_at")
	out["webUrl"] = row.String("base_url") + "/" + row.String("project_path")
	out["syncConfigured"] = codeSyncConfigured(row)
	out["identityLocked"] = row.String("gitlab_project_id") != ""
	if r.administrator() && codeSyncConfigured(row) {
		out["webhookUrl"] = r.App.aiOrigin(r.HTTP.Context()) + "/api/v1/integrations/gitlab/" + row.String("id") + "/webhook"
	}
	return out
}
func (r *Request) canUseCodeRepository(project, rid string) bool {
	return r.count("SELECT COUNT(*) FROM ts_code_repository_access WHERE project_id=? AND repository_id=? AND enabled=TRUE", project, rid) > 0
}
func codeSyncConfigured(repo Object) bool {
	return repo.String("gitlab_project_id") != "" && repo.String("token_encrypted") != ""
}
func (a *App) codeTokenKey(create bool) (string, error) {
	if a.Config.GitLabTokenKey != "" {
		_, err := gitlab.TokenKey(a.Config.GitLabTokenKey)
		return a.Config.GitLabTokenKey, err
	}
	return gitlab.StoredTokenKey(a.Config.FileDir, create)
}
func (r *Request) codeClient(repo Object) *gitlab.Client {
	if !repo.Bool("enabled") {
		conflict("CODE_REPOSITORY_DISABLED", "此代码仓库已停用，不能新增关联")
	}
	if !codeSyncConfigured(repo) {
		conflict("CODE_SYNC_NOT_CONFIGURED", "仓库地址已保存；请在仓库设置中填写 GitLab 访问令牌后启用代码同步")
	}
	key, err := r.App.codeTokenKey(false)
	codeUpstream(err)
	token, err := gitlab.Decrypt(key, repo.String("token_encrypted"), repo.String("id"))
	codeUpstream(err)
	client, err := gitlab.New(repo.String("base_url"), repo.String("gitlab_project_id"), token, r.App.Config.GitLabBaseURLs)
	codeUpstream(err)
	return client
}
func (r *Request) saveCodeRepository(rid string) Object {
	r.codeAdmin()
	b := r.body()
	project := b.Text("projectId")
	r.manager(project, true)
	var previous Object
	enabled := true
	if rid != "" {
		previous = r.codeRepository(rid)
		revision(previous, b.Integer("revision", 0, 1<<62), "CODE_REPOSITORY_CONFLICT", "仓库配置已变化，请刷新")
		enabled = b.Boolean("enabled")
	}
	remoteURL := b.Text("remoteUrl")
	base := b.Text("baseUrl")
	if remoteURL == "" && previous != nil {
		remoteURL, base = previous.String("remote_url"), previous.String("base_url")
	}
	var remote gitlab.Remote
	var err error
	lookup := ""
	if remoteURL != "" {
		remote, err = gitlab.ParseRemote(remoteURL, base)
		codeUpstream(err)
		lookup = remote.Path
	} else {
		// Keep existing callers that already send a GitLab numeric project ID compatible.
		base, err = gitlab.BaseURL(base)
		codeUpstream(err)
		lookup = b.Text("gitlabProjectId")
		if !gitlab.IsProjectID(lookup) {
			invalid("CODE_REPOSITORY_INVALID", "请填写 Git 远程仓库地址")
		}
		remote.Base = base
	}
	if previous != nil && previous.String("gitlab_project_id") != "" && (previous.String("base_url") != remote.Base || previous.String("project_path") != remote.Path) {
		invalid("CODE_REPOSITORY_IMMUTABLE", "已有同步记录的仓库身份不能替换，请添加其他仓库")
	}
	token := strings.TrimSpace(b.Text("accessToken"))
	verify := token != ""
	if remote.Path == "" && !verify {
		invalid("CODE_REPOSITORY_INVALID", "请填写远程仓库地址；通过数字 ID 登记时需要访问令牌")
	}
	remoteID, encrypted, hookHash := previous.String("gitlab_project_id"), previous.String("token_encrypted"), previous.String("webhook_secret_hash")
	key := ""
	if verify {
		client, err := gitlab.New(remote.Base, lookup, token, r.App.Config.GitLabBaseURLs)
		codeUpstream(err)
		mayCreateKey := r.count("SELECT COUNT(*) FROM ts_code_repository WHERE token_encrypted<>''") == 0
		r.releaseCodeRead()
		verified, err := client.Project(r.HTTP.Context())
		codeUpstream(err)
		remoteID = strconv.FormatInt(verified.ID, 10)
		if previous.String("gitlab_project_id") != "" && previous.String("gitlab_project_id") != remoteID {
			conflict("CODE_REPOSITORY_IMMUTABLE", "此地址对应的 GitLab 仓库身份已变化，请添加其他仓库")
		}
		remote.Path = verified.Path
		if remote.URL == "" {
			remote.URL = remote.Base + "/" + remote.Path + ".git"
		}
		key, err = r.App.codeTokenKey(mayCreateKey)
		codeUpstream(err)
		r.resumeCodeWrite()
	} else {
		r.serializePermissions()
	}
	r.codeAdmin()
	r.manager(project, true)
	if response, replayed := r.replayAIMutation(); replayed {
		return asObject(response)
	}
	if previous != nil {
		current := r.codeRepository(rid)
		revision(current, b.Integer("revision", 0, 1<<62), "CODE_REPOSITORY_CONFLICT", "仓库配置已变化，请刷新")
	}
	duplicate := r.one("SELECT * FROM ts_code_repository WHERE base_url=? AND project_path=? AND id<>?", remote.Base, remote.Path, rid)
	if duplicate != nil {
		if rid != "" || verify {
			conflict("CODE_REPOSITORY_EXISTS", "此仓库已登记，请使用现有仓库或编辑其连接")
		}
		// An administrator explicitly entering an already registered URL may reuse
		// it for this project, without replacing another connection's credentials.
		rid = duplicate.String("id")
		r.grantCodeRepository(project, rid)
		r.audit(project, "CODE_REPOSITORY_REUSED", rid)
		return Object{"repository": r.codeRepositoryView(duplicate), "reused": true}
	}
	name := strings.TrimSpace(b.Text("name"))
	if name == "" {
		parts := strings.Split(remote.Path, "/")
		name = parts[len(parts)-1]
	}
	name = required(name, 120, "请填写仓库名称")
	secret := ""
	if rid == "" {
		rid = id()
	}
	if verify {
		encrypted, err = gitlab.Encrypt(key, token, rid)
		codeUpstream(err)
		if !codeSyncConfigured(previous) {
			secret = codeSecret()
			hookHash = secretHash(secret)
		}
	}
	if previous == nil {
		r.exec("INSERT INTO ts_code_repository(id,name,remote_url,base_url,gitlab_project_id,project_path,token_encrypted,webhook_secret_hash,enabled,revision,created_by,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,0,?,?,?)", rid, name, remote.URL, remote.Base, nullable(remoteID), remote.Path, encrypted, hookHash, enabled, r.actor(), now(), now())
		r.grantCodeRepository(project, rid)
		r.Status = 201
	} else {
		r.exec("UPDATE ts_code_repository SET name=?,remote_url=?,base_url=?,gitlab_project_id=?,project_path=?,token_encrypted=?,webhook_secret_hash=?,enabled=?,revision=revision+1,updated_at=? WHERE id=?", name, remote.URL, remote.Base, nullable(remoteID), remote.Path, encrypted, hookHash, enabled, now(), rid)
	}
	r.audit(project, "CODE_REPOSITORY_CONFIGURED", rid)
	out := Object{"repository": r.codeRepositoryView(r.codeRepository(rid))}
	if secret != "" {
		out["webhookSecret"] = secret
	}
	return out
}

func (r *Request) grantCodeRepository(project, rid string) {
	if r.one("SELECT repository_id FROM ts_code_repository_access WHERE project_id=? AND repository_id=?", project, rid) == nil {
		r.exec("INSERT INTO ts_code_repository_access(repository_id,project_id,enabled) VALUES(?,?,TRUE)", rid, project)
	} else {
		r.exec("UPDATE ts_code_repository_access SET enabled=TRUE WHERE project_id=? AND repository_id=?", project, rid)
	}
}

func (r *Request) codeBindings(project string, writable bool) Rows {
	r.project(project)
	out := Rows{}
	for _, b := range r.query("SELECT b.* FROM ts_code_binding b JOIN ts_code_repository_access a ON a.project_id=b.project_id AND a.repository_id=b.repository_id WHERE b.project_id=? AND a.enabled=TRUE ORDER BY b.created_at,b.id", project) {
		if b.String("subsystem_id") != "" && r.subsystemFor(project, b.String("subsystem_id"), r.actor()) == nil {
			continue
		}
		if writable && !b.Bool("enabled") {
			continue
		}
		out = append(out, b)
	}
	return out
}
func codeBindingView(b Object) Object {
	v := selected(b, "id", "project_id", "subsystem_id", "repository_id", "name", "branch_pattern", "enabled", "revision")
	v["directories"] = codeStrings(b.String("directories_json"))
	return v
}
func (r *Request) codeSettings(project string) Object {
	p := r.project(project)
	manager := contains(r.roles(project, r.actor()), "MANAGER") && p.String("status") != "ARCHIVED"
	bindings := Rows{}
	for _, b := range r.codeBindings(project, false) {
		bindings = append(bindings, codeBindingView(b))
	}
	repos := Rows{}
	for _, repo := range r.query("SELECT * FROM ts_code_repository ORDER BY name,id") {
		allowed := r.canUseCodeRepository(project, repo.String("id"))
		if !allowed && !r.administrator() {
			continue
		}
		v := r.codeRepositoryView(repo)
		v["projectAccess"] = allowed
		repos = append(repos, v)
	}
	ready := false
	for _, repo := range repos {
		ready = ready || (repo.Bool("projectAccess") && repo.Bool("enabled") && repo.Bool("syncConfigured"))
	}
	return Object{"bindings": bindings, "repositories": repos, "canManage": manager, "canManageRepositories": manager && r.administrator(), "canResolve": p.String("status") != "ARCHIVED", "connectionConfigured": ready}
}
func (r *Request) saveCodeBinding(project, bid string) Object {
	r.manager(project, true)
	b := r.body()
	sub := b.Text("subsystemId")
	r.scope(project, sub, true)
	rid := b.Text("repositoryId")
	r.codeRepository(rid)
	if !r.canUseCodeRepository(project, rid) {
		r.codeAdmin()
		old := r.one("SELECT * FROM ts_code_repository_access WHERE repository_id=? AND project_id=?", rid, project)
		if old == nil {
			r.exec("INSERT INTO ts_code_repository_access(repository_id,project_id,enabled) VALUES(?,?,TRUE)", rid, project)
		} else {
			r.exec("UPDATE ts_code_repository_access SET enabled=TRUE WHERE repository_id=? AND project_id=?", rid, project)
		}
	}
	name := required(b.Text("name"), 120, "请填写代码范围名称")
	branch := b.Text("branchPattern")
	if !gitlab.ValidBranch(branch, true) {
		invalid("CODE_BRANCH_INVALID", "请填写分支名，或以 /* 结尾的分支范围")
	}
	dirs, err := gitlab.Directories(b.Strings("directories"))
	if err != nil {
		invalid("CODE_PATH_INVALID", err.Error())
	}
	if bid == "" {
		bid = id()
		r.exec("INSERT INTO ts_code_binding(id,project_id,subsystem_id,repository_id,name,branch_pattern,directories_json,enabled,revision,created_at,updated_at) VALUES(?,?,?,?,?,?,?,TRUE,0,?,?)", bid, project, nullable(sub), rid, name, branch, codeJSON(dirs), now(), now())
		r.Status = 201
	} else {
		old := r.one("SELECT * FROM ts_code_binding WHERE id=? AND project_id=?", bid, project)
		if old == nil {
			missing()
		}
		if old.String("subsystem_id") != sub || old.String("repository_id") != rid {
			invalid("CODE_BINDING_SCOPE_IMMUTABLE", "已有映射的仓库和所属系统不可替换，请停用后新建映射")
		}
		revision(old, b.Integer("revision", 0, 1<<62), "CODE_BINDING_CONFLICT", "代码映射已变化，请刷新")
		r.exec("UPDATE ts_code_binding SET name=?,branch_pattern=?,directories_json=?,enabled=?,revision=revision+1,updated_at=? WHERE id=?", name, branch, codeJSON(dirs), b.Boolean("enabled"), now(), bid)
	}
	r.audit(project, "CODE_BINDING_CONFIGURED", bid)
	return r.codeSettings(project)
}

func (a *App) codeRoutes() {
	a.route("POST", "/api/v1/code/repositories", false, func(r *Request) any { return r.saveCodeRepository("") })
	a.route("PUT", "/api/v1/code/repositories/{repositoryId}", false, func(r *Request) any { return r.saveCodeRepository(r.Params["repositoryId"]) })
	a.route("POST", "/api/v1/code/repositories/{repositoryId}/rotate-webhook", false, func(r *Request) any {
		r.codeAdmin()
		repo := r.codeRepository(r.Params["repositoryId"])
		if !codeSyncConfigured(repo) {
			conflict("CODE_SYNC_NOT_CONFIGURED", "请先填写访问令牌并启用 GitLab 同步")
		}
		secret := codeSecret()
		r.exec("UPDATE ts_code_repository SET webhook_secret_hash=?,revision=revision+1,updated_at=? WHERE id=?", secretHash(secret), now(), repo.String("id"))
		return Object{"webhookSecret": secret, "repository": r.codeRepositoryView(r.codeRepository(repo.String("id")))}
	})
	a.route("GET", "/api/v1/projects/{projectId}/code-settings", false, func(r *Request) any { return r.codeSettings(r.Params["projectId"]) })
	a.route("POST", "/api/v1/projects/{projectId}/code-bindings", false, func(r *Request) any { return r.saveCodeBinding(r.Params["projectId"], "") })
	a.route("PUT", "/api/v1/projects/{projectId}/code-bindings/{bindingId}", false, func(r *Request) any { return r.saveCodeBinding(r.Params["projectId"], r.Params["bindingId"]) })
	a.route("PUT", "/api/v1/projects/{projectId}/code-repositories/{repositoryId}/access", false, func(r *Request) any {
		r.codeAdmin()
		pid, rid := r.Params["projectId"], r.Params["repositoryId"]
		r.manager(pid, true)
		r.codeRepository(rid)
		enabled := r.body().Boolean("enabled")
		if r.one("SELECT * FROM ts_code_repository_access WHERE project_id=? AND repository_id=?", pid, rid) == nil {
			r.exec("INSERT INTO ts_code_repository_access(repository_id,project_id,enabled) VALUES(?,?,?)", rid, pid, enabled)
		} else {
			r.exec("UPDATE ts_code_repository_access SET enabled=? WHERE project_id=? AND repository_id=?", enabled, pid, rid)
		}
		r.audit(pid, "CODE_ACCESS_CHANGED", rid)
		return r.codeSettings(pid)
	})
	a.codeReferenceRoutes()
	a.codeSyncRoutes()
	a.route("POST", codeWebhookPath, true, func(r *Request) any { return r.enqueueCodeWebhook() })
}

package app

import (
	"encoding/json"
	"sort"
	"strings"

	"github.com/CHMU8/TeamSync/backend/internal/gitlab"
)

const codeScopeSelect = `SELECT s.*,c.repository_id,c.kind,c.external_id,c.sha,c.merge_sha,c.squash_sha,c.title,c.author_name,c.source_time,c.source_branch,c.target_branch,c.state,c.fetched_at,p.name AS repository_name,p.base_url,p.project_path FROM ts_code_scope s JOIN ts_code_change c ON c.id=s.change_id JOIN ts_code_repository p ON p.id=c.repository_id`
const codeScopeVisibility = ` JOIN ts_code_repository_access access ON access.repository_id=c.repository_id AND access.project_id=s.project_id AND access.enabled=TRUE JOIN ts_project_member pm ON pm.project_id=s.project_id AND pm.user_id=? LEFT JOIN ts_subsystem sub ON sub.project_id=s.project_id AND sub.id=s.subsystem_id LEFT JOIN ts_subsystem_member sm ON sm.project_id=s.project_id AND sm.subsystem_id=s.subsystem_id AND sm.user_id=? WHERE (s.subsystem_id IS NULL OR sub.restricted=FALSE OR sm.user_id IS NOT NULL)`

func codeScopeView(row Object) Object {
	v := selected(row, "id", "change_id", "binding_id", "project_id", "subsystem_id", "repository_id", "repository_name", "branch_name", "kind", "external_id", "sha", "title", "author_name", "source_time", "source_branch", "target_branch", "state", "source", "created_at", "last_seen_at", "fetched_at")
	v["url"] = gitlab.WebURL(row.String("base_url"), row.String("project_path"), row.String("kind"), row.String("external_id"))
	v["matchedPaths"] = codeStrings(row.String("matched_paths_json"))
	var snapshot Object
	must(json.Unmarshal([]byte(row.String("binding_snapshot_json")), &snapshot))
	v["mapping"], v["mergeSha"], v["squashSha"] = snapshot, row["merge_sha"], row["squash_sha"]
	v["verification"] = "VERIFIED"
	return v
}

func (r *Request) codeScope(sid string, writable bool) Object {
	s := r.one(codeScopeSelect+codeScopeVisibility+" AND s.id=?", r.actor(), r.actor(), sid)
	if s == nil {
		missing()
	}
	r.scope(s.String("project_id"), s.String("subsystem_id"), writable)
	if writable {
		b := r.one("SELECT * FROM ts_code_binding WHERE id=?", s.String("binding_id"))
		p := r.codeRepository(s.String("repository_id"))
		c := r.one("SELECT files_json FROM ts_code_change WHERE id=?", s.String("change_id"))
		if !b.Bool("enabled") || !p.Bool("enabled") || !gitlab.BranchMatches(b.String("branch_pattern"), s.String("branch_name")) || !codeFilesMatch(b, codeStrings(c.String("files_json"))) {
			conflict("CODE_MAPPING_CHANGED", "此代码记录不再满足当前映射，请重新核验或选择其他映射")
		}
	}
	return s
}

func codeFilesMatch(binding Object, files []string) bool {
	dirs := codeStrings(binding.String("directories_json"))
	return len(gitlab.MatchFiles(dirs, files)) > 0 || (len(files) == 0 && contains(dirs, "."))
}

func (r *Request) storeCodeChange(repo Object, change gitlab.Change) string {
	old := r.one("SELECT id FROM ts_code_change WHERE repository_id=? AND kind=? AND external_id=?", repo.String("id"), change.Kind, change.ExternalID)
	cid := old.String("id")
	metadata := codeJSON(Object{"workNumbers": change.WorkNumbers, "commentIds": change.CommentIDs, "messageTruncated": change.MessageTruncated})
	if cid == "" {
		cid = id()
		r.exec(`INSERT INTO ts_code_change(id,repository_id,kind,external_id,sha,merge_sha,squash_sha,title,message,author_name,source_time,source_branch,target_branch,state,files_json,metadata_json,fetched_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, cid, repo.String("id"), change.Kind, change.ExternalID, change.SHA, change.MergeSHA, change.SquashSHA, change.Title, change.Message, change.AuthorName, change.SourceTime, change.SourceBranch, change.TargetBranch, change.State, codeJSON(change.Files), metadata, now())
	} else {
		r.exec(`UPDATE ts_code_change SET sha=?,merge_sha=?,squash_sha=?,title=?,message=?,author_name=?,source_time=?,source_branch=?,target_branch=?,state=?,files_json=?,metadata_json=?,fetched_at=? WHERE id=?`, change.SHA, change.MergeSHA, change.SquashSHA, change.Title, change.Message, change.AuthorName, change.SourceTime, change.SourceBranch, change.TargetBranch, change.State, codeJSON(change.Files), metadata, now(), cid)
	}
	return cid
}

func (r *Request) storeCodeScope(binding Object, cid, branch, source string, files []string) string {
	old := r.one("SELECT id FROM ts_code_scope WHERE binding_id=? AND change_id=? AND branch_name=?", binding.String("id"), cid, branch)
	if old != nil {
		r.exec("UPDATE ts_code_scope SET last_seen_at=? WHERE id=?", now(), old.String("id"))
		return old.String("id")
	}
	sid := id()
	r.exec(`INSERT INTO ts_code_scope(id,change_id,binding_id,project_id,subsystem_id,branch_name,matched_paths_json,binding_snapshot_json,source,created_at,last_seen_at) VALUES(?,?,?,?,?,?,?,?,?,?,?)`, sid, cid, binding.String("id"), binding.String("project_id"), nullable(binding.String("subsystem_id")), branch, codeJSON(gitlab.MatchFiles(codeStrings(binding.String("directories_json")), files)), codeJSON(codeBindingView(binding)), source, now(), now())
	return sid
}

func (r *Request) codeBinding(project, bid string) Object {
	b := r.one("SELECT * FROM ts_code_binding WHERE id=? AND project_id=?", bid, project)
	if b == nil || !r.canUseCodeRepository(project, b.String("repository_id")) {
		missing()
	}
	r.scope(project, b.String("subsystem_id"), true)
	if !b.Bool("enabled") {
		conflict("CODE_BINDING_DISABLED", "此代码映射已停用")
	}
	return b
}

func (r *Request) resolveCode(project string) any {
	b := r.body()
	binding := r.codeBinding(project, b.Text("bindingId"))
	if response, replayed := r.replayBrowserMutation(); replayed {
		return response
	}
	repo := r.codeRepository(binding.String("repository_id"))
	client := r.codeClient(repo)
	kind := b.Text("kind")
	ref, err := gitlab.Reference(repo.String("base_url"), repo.String("project_path"), kind, b.Text("reference"))
	codeUpstream(err)
	branch := b.Text("branch")
	if kind == "COMMIT" {
		if branch == "" && !strings.HasSuffix(binding.String("branch_pattern"), "/*") {
			branch = binding.String("branch_pattern")
		}
		if !gitlab.BranchMatches(binding.String("branch_pattern"), branch) {
			invalid("CODE_BRANCH_MISMATCH", "请填写该映射范围内的确切分支")
		}
	}
	r.releaseCodeRead()
	var change gitlab.Change
	if kind == "MR" {
		change, err = client.MergeRequest(r.HTTP.Context(), ref)
		branch = change.TargetBranch
	} else {
		change, err = client.Commit(r.HTTP.Context(), ref)
	}
	codeUpstream(err)
	if kind == "COMMIT" {
		found, err := client.Contains(r.HTTP.Context(), change.SHA, branch)
		codeUpstream(err)
		if !found {
			invalid("CODE_BRANCH_MISMATCH", "该提交不在所选分支中")
		}
	}
	if !gitlab.BranchMatches(binding.String("branch_pattern"), branch) || !codeFilesMatch(binding, change.Files) {
		invalid("CODE_SCOPE_MISMATCH", "代码变更没有命中该映射的分支和系统目录")
	}
	r.resumeCodeWrite()
	current := r.codeBinding(project, binding.String("id"))
	currentRepo := r.codeRepository(repo.String("id"))
	if current.Int("revision") != binding.Int("revision") || currentRepo.Int("revision") != repo.Int("revision") {
		conflict("CODE_MAPPING_CHANGED", "读取期间配置已变化，请重新核验")
	}
	// Concurrent requests may have completed while the GitLab read was in flight.
	if response, replayed := r.replayAIMutation(); replayed {
		return response
	}
	if response, replayed := r.replayBrowserMutation(); replayed {
		return response
	}
	cid := r.storeCodeChange(repo, change)
	sid := r.storeCodeScope(binding, cid, branch, "MANUAL", change.Files)
	r.Status = 201
	return Object{"reference": codeScopeView(r.codeScope(sid, false))}
}

func (r *Request) validateCodeReferences(w Object, ids []string) []string {
	if len(ids) > 10 || len(unique(ids)) != len(ids) {
		invalid("CODE_REFERENCES_INVALID", "每次最多关联 10 条不同的代码记录")
	}
	for _, sid := range ids {
		s := r.codeScope(sid, true)
		if s.String("project_id") != w.String("project_id") || s.String("subsystem_id") != w.String("subsystem_id") {
			invalid("CODE_SCOPE_MISMATCH", "代码关联必须与工作项处于同一项目和系统范围")
		}
	}
	out := append([]string{}, ids...)
	sort.Strings(out)
	return out
}

func (r *Request) linkCode(w Object, comment, sid, actor, source string) string {
	old := r.one("SELECT * FROM ts_code_reference WHERE item_id=? AND comment_key=? AND scope_id=?", w.String("id"), comment, sid)
	if old != nil && old.Bool("enabled") {
		return old.String("id")
	}
	if old != nil && source == "GITLAB" {
		return old.String("id")
	}
	rid := old.String("id")
	if rid == "" {
		rid = id()
		r.exec(`INSERT INTO ts_code_reference(id,item_id,comment_id,comment_key,scope_id,enabled,created_by,source,created_at,updated_at) VALUES(?,?,?,?,?,TRUE,?,?,?,?)`, rid, w.String("id"), nullable(comment), comment, sid, nullable(actor), source, now(), now())
	} else {
		r.exec("UPDATE ts_code_reference SET enabled=TRUE,created_by=?,source=?,updated_at=? WHERE id=?", nullable(actor), source, now(), rid)
	}
	r.exec("INSERT INTO ts_code_link_event(id,reference_id,item_id,actor_id,action,source,note,created_at) VALUES(?,?,?,?,?,?,?,?)", id(), rid, w.String("id"), nullable(actor), "LINKED", source, "关联代码记录", now())
	return rid
}

func workCommentURL(w Object, comment string) string {
	path := "/tasks/" + w.String("work_number")
	if comment != "" {
		path += "?commentId=" + comment
	}
	return path
}

func (r *Request) workCodeReferences(w Object) Rows {
	rows := r.query(codeScopeSelect+` JOIN ts_code_reference cr ON cr.scope_id=s.id`+codeScopeVisibility+" AND cr.item_id=? AND cr.enabled=TRUE ORDER BY cr.created_at,cr.id", r.actor(), r.actor(), w.String("id"))
	links := r.query("SELECT cr.*,u.display_name AS linked_by_name FROM ts_code_reference cr LEFT JOIN ts_user u ON u.id=cr.created_by WHERE cr.item_id=? AND cr.enabled=TRUE ORDER BY cr.created_at,cr.id", w.String("id"))
	byScope := map[string]Object{}
	for _, row := range rows {
		byScope[row.String("id")] = row
	}
	out := Rows{}
	for _, link := range links {
		if link.String("scope_id") == "" {
			out = append(out, codeLinkView(w, link, manualCodeView(w, link)))
			continue
		}
		s := byScope[link.String("scope_id")]
		if s == nil {
			continue
		}
		v := codeScopeView(s)
		codeLinkView(w, link, v)
		out = append(out, v)
	}
	return out
}

func (r *Request) codeCommentViews(w Object, comments Rows) Rows {
	refs := r.workCodeReferences(w)
	out := Rows{}
	for _, comment := range comments {
		v := workCommentView(comment)
		linked := Rows{}
		for _, ref := range refs {
			if ref.String("commentId") == comment.String("id") {
				linked = append(linked, ref)
			}
		}
		v["codeReferences"], v["sourceUrl"] = linked, workCommentURL(w, comment.String("id"))
		out = append(out, v)
	}
	return out
}

func (r *Request) checkCodeReplay(response Object) {
	if v := asObject(response["reference"]); v != nil && v.String("bindingId") != "" {
		r.codeScope(v.String("id"), false)
	}
	for _, v := range aiRows(response["codeReferences"]) {
		if v.String("bindingId") != "" {
			r.codeScope(v.String("id"), false)
		}
	}
	if strings.Contains(r.HTTP.URL.Path, "/code-references") {
		w := r.workRow(r.Params["projectId"], r.Params["itemId"], false)
		if cid := r.body().Text("commentId"); cid != "" && r.one("SELECT id FROM ts_work_comment WHERE item_id=? AND id=?", w.String("id"), cid) == nil {
			missing()
		}
		for _, sid := range r.body().Strings("codeReferences") {
			r.codeScope(sid, false)
		}
		if rid := r.Params["referenceId"]; rid != "" {
			row := r.one("SELECT scope_id FROM ts_code_reference WHERE id=? AND item_id=?", rid, w.String("id"))
			if row == nil {
				missing()
			}
			if row.String("scope_id") != "" {
				r.codeScope(row.String("scope_id"), false)
			}
		}
	}
}

func (r *Request) projectCode(project string) Object {
	r.project(project)
	page, size := r.page()
	q := codeScopeVisibility + " AND s.project_id=?"
	args := []any{r.actor(), r.actor(), project}
	if r.HTTP.URL.Query().Has("subsystemId") {
		sub := r.HTTP.URL.Query().Get("subsystemId")
		r.scope(project, sub, false)
		if sub == "" {
			q += " AND s.subsystem_id IS NULL"
		} else {
			q += " AND s.subsystem_id=?"
			args = append(args, sub)
		}
	}
	if bid := r.HTTP.URL.Query().Get("bindingId"); bid != "" {
		q += " AND s.binding_id=?"
		args = append(args, bid)
	}
	if r.HTTP.URL.Query().Get("unlinked") == "true" {
		q += " AND NOT EXISTS (SELECT 1 FROM ts_code_reference cr WHERE cr.scope_id=s.id AND cr.enabled=TRUE)"
	}
	total := r.count("SELECT COUNT(*) FROM ts_code_scope s JOIN ts_code_change c ON c.id=s.change_id"+q, args...)
	rows := r.query(codeScopeSelect+q+" ORDER BY s.last_seen_at DESC,s.id LIMIT ? OFFSET ?", append(args, size, (page-1)*size)...)
	out := Rows{}
	for _, row := range rows {
		v := codeScopeView(row)
		works := Rows{}
		for _, w := range r.query("SELECT w.*,cr.comment_id FROM ts_code_reference cr JOIN ts_work_item w ON w.id=cr.item_id WHERE cr.scope_id=? AND cr.enabled=TRUE ORDER BY w.work_number", row.String("id")) {
			if w.String("project_id") != project || w.String("subsystem_id") != row.String("subsystem_id") {
				continue
			}
			works = append(works, Object{"id": w["id"], "workNumber": w["work_number"], "title": w["title"], "commentId": w["comment_id"], "sourceUrl": workCommentURL(w, w.String("comment_id"))})
		}
		v["workItems"] = works
		out = append(out, v)
	}
	return paged(out, total, page, size)
}

func (r *Request) findCode() Object {
	sha := strings.ToLower(r.HTTP.URL.Query().Get("sha"))
	if _, err := gitlab.Reference("", "", "COMMIT", sha); err != nil {
		invalid("CODE_SHA_INVALID", "请输入至少 7 位提交 SHA")
	}
	q := codeScopeVisibility + " AND EXISTS (SELECT 1 FROM ts_code_reference cr WHERE cr.scope_id=s.id AND cr.enabled=TRUE) AND (c.sha LIKE ? OR c.merge_sha LIKE ? OR c.squash_sha LIKE ?)"
	args := []any{r.actor(), r.actor(), sha + "%", sha + "%", sha + "%"}
	if rid := r.HTTP.URL.Query().Get("repositoryId"); rid != "" {
		q += " AND c.repository_id=?"
		args = append(args, rid)
	}
	rows := r.query(codeScopeSelect+q+" ORDER BY s.last_seen_at DESC,s.id LIMIT 101", args...)
	out := Rows{}
	seen := map[string]bool{}
	for _, row := range rows {
		if seen[row.String("id")] {
			continue
		}
		seen[row.String("id")] = true
		v := codeScopeView(row)
		if !strings.HasPrefix(v.String("sha"), sha) && !strings.HasPrefix(v.String("mergeSha"), sha) && !strings.HasPrefix(v.String("squashSha"), sha) {
			continue
		}
		for _, w := range r.query("SELECT w.*,cr.comment_id FROM ts_code_reference cr JOIN ts_work_item w ON w.id=cr.item_id WHERE cr.scope_id=? AND cr.enabled=TRUE", row.String("id")) {
			if w.String("project_id") != row.String("project_id") || w.String("subsystem_id") != row.String("subsystem_id") {
				continue
			}
			out = append(out, Object{"reference": v, "item": workSummary(w), "commentId": w["comment_id"], "sourceUrl": workCommentURL(w, w.String("comment_id"))})
		}
	}
	truncated := len(rows) > 100
	if r.HTTP.URL.Query().Get("repositoryId") == "" {
		manual, more := r.findManualCode(sha)
		out = append(out, manual...)
		truncated = truncated || more
	}
	return Object{"items": out, "truncated": truncated}
}

func (a *App) codeReferenceRoutes() {
	a.route("POST", "/api/v1/projects/{projectId}/code/resolve", false, func(r *Request) any { return r.resolveCode(r.Params["projectId"]) })
	a.route("GET", "/api/v1/projects/{projectId}/code", false, func(r *Request) any { return r.projectCode(r.Params["projectId"]) })
	a.route("GET", "/api/v1/code/search", false, func(r *Request) any { return r.findCode() })
	base := "/api/v1/projects/{projectId}/work-items/{itemId}/code-references"
	a.route("GET", base, false, func(r *Request) any {
		w := r.workRow(r.Params["projectId"], r.Params["itemId"], false)
		return Object{"codeReferences": r.workCodeReferences(w)}
	})
	a.route("POST", base, false, func(r *Request) any {
		w := r.workRow(r.Params["projectId"], r.Params["itemId"], true)
		if response, replayed := r.replayBrowserMutation(); replayed {
			return response
		}
		b := r.body()
		cid := b.Text("commentId")
		if cid != "" && r.one("SELECT id FROM ts_work_comment WHERE item_id=? AND id=?", w.String("id"), cid) == nil {
			missing()
		}
		ids := r.validateCodeReferences(w, b.Strings("codeReferences"))
		manual := manualCodeInputs(b, len(ids))
		if len(ids)+len(manual) == 0 {
			invalid("CODE_REFERENCES_REQUIRED", "请输入至少一条代码引用")
		}
		for _, sid := range ids {
			r.linkCode(w, cid, sid, r.actor(), "MANUAL")
		}
		for _, value := range manual {
			r.linkManualCode(w, cid, value)
		}
		return Object{"codeReferences": r.workCodeReferences(w)}
	})
	a.route("POST", base+"/{referenceId}/unlink", false, func(r *Request) any {
		w := r.workRow(r.Params["projectId"], r.Params["itemId"], true)
		if response, replayed := r.replayBrowserMutation(); replayed {
			return response
		}
		ref := r.one("SELECT * FROM ts_code_reference WHERE id=? AND item_id=?", r.Params["referenceId"], w.String("id"))
		if ref == nil {
			missing()
		}
		if ref.String("scope_id") != "" {
			r.codeScope(ref.String("scope_id"), false)
		}
		note := required(r.body().Text("reason"), 500, "请说明解除关联的原因")
		if ref.Bool("enabled") {
			r.exec("UPDATE ts_code_reference SET enabled=FALSE,updated_at=? WHERE id=?", now(), ref.String("id"))
			r.exec("INSERT INTO ts_code_link_event(id,reference_id,item_id,actor_id,action,source,note,created_at) VALUES(?,?,?,?,?,?,?,?)", id(), ref.String("id"), w.String("id"), r.actor(), "UNLINKED", "MANUAL", note, now())
		}
		return Object{"codeReferences": r.workCodeReferences(w)}
	})
	a.route("GET", base+"/events", false, func(r *Request) any {
		w := r.workRow(r.Params["projectId"], r.Params["itemId"], false)
		page, size := r.page()
		q := ` FROM ts_code_link_event e LEFT JOIN ts_user actor ON actor.id=e.actor_id JOIN ts_code_reference cr ON cr.id=e.reference_id WHERE e.item_id=? AND (cr.scope_id IS NULL OR EXISTS (SELECT 1 FROM ts_code_scope s JOIN ts_code_change c ON c.id=s.change_id` + codeScopeVisibility + " AND s.id=cr.scope_id))"
		args := []any{w.String("id"), r.actor(), r.actor()}
		return paged(r.query("SELECT e.id,e.reference_id,e.actor_id,actor.display_name AS actor_name,e.action,e.source,e.note,e.created_at"+q+" ORDER BY e.created_at DESC,e.id LIMIT ? OFFSET ?", append(args, size, (page-1)*size)...), r.count("SELECT COUNT(*)"+q, args...), page, size)
	})
}

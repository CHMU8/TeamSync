package app

import (
	"encoding/json"
	"strconv"
	"strings"
)

const releaseSelect = `SELECT re.*,u.display_name AS owner_name,pub.published_at FROM ts_release re JOIN ts_user u ON u.id=re.owner_id LEFT JOIN ts_release_publication pub ON pub.release_id=re.id`

type releaseSnapshot struct {
	Release   Object `json:"release"`
	WorkItems Rows   `json:"workItems"`
	Documents Rows   `json:"documents"`
}

func (r *Request) releaseRow(project, release string, lock bool) Object {
	r.project(project)
	query := "SELECT * FROM ts_release WHERE project_id=? AND id=?"
	if lock {
		query += " FOR UPDATE"
	}
	row := r.one(query, project, release)
	if row == nil {
		missing()
	}
	return row
}

func (r *Request) releaseSummary(row Object) Object {
	return selected(row, "id", "project_id", "version_label", "title", "owner_id", "owner_name", "target_date", "description", "release_notes", "status", "revision", "created_by", "created_at", "updated_at", "published_at")
}

func releaseWorkView(row Object) Object {
	view := workSummary(row)
	for key, value := range selected(row, "fix_summary", "fix_version", "verification_note", "block_reason") {
		view[key] = value
	}
	return view
}

func releaseChecks(items Rows) Rows {
	checks := Rows{}
	for _, w := range items {
		ready := w.String("status") == "DONE"
		message := "尚未验收完成"
		if w.String("type") == "BUG" {
			ready = contains([]string{"READY_TO_DEPLOY", "CLOSED"}, w.String("status"))
			message = "尚未回归通过"
			if ready && strings.TrimSpace(w.String("verificationNote")) == "" {
				ready = false
				message = "缺少测试回归记录"
			}
		}
		if ready {
			message = "验收或回归已通过"
		}
		if w.Bool("blocked") {
			ready = false
			message += "；仍有阻塞"
		}
		checks = append(checks, Object{"itemId": w["id"], "itemKey": w["itemKey"], "title": w["title"], "passed": ready, "message": message})
	}
	return checks
}

func (r *Request) releaseScopes(project string) map[string]bool {
	out := map[string]bool{"": true}
	for _, s := range r.query("SELECT s.id FROM ts_subsystem s LEFT JOIN ts_subsystem_member sm ON sm.project_id=s.project_id AND sm.subsystem_id=s.id AND sm.user_id=? WHERE s.project_id=? AND (s.restricted=FALSE OR sm.user_id IS NOT NULL)", r.actor(), project) {
		out[s.String("id")] = true
	}
	return out
}

func (r *Request) releaseSources(row Object) (Rows, Rows, bool) {
	project := row.String("project_id")
	scopes := r.releaseScopes(project)
	allWork := r.query("SELECT * FROM ts_work_item WHERE project_id=? AND LOWER(target_version)=? ORDER BY priority,updated_at DESC,id", project, strings.ToLower(row.String("version_label")))
	items, docs := Rows{}, Rows{}
	for _, w := range allWork {
		if scopes[w.String("subsystem_id")] {
			items = append(items, releaseWorkView(w))
		}
	}
	allDocs := r.query(`SELECT l.document_id,l.version_id,d.subsystem_id,d.type,v.title,v.version_label,v.version_number,v.published_at FROM ts_release_document l JOIN ts_document d ON d.project_id=l.project_id AND d.id=l.document_id JOIN ts_document_version v ON v.document_id=l.document_id AND v.id=l.version_id WHERE l.project_id=? AND l.release_id=? ORDER BY l.created_at,l.document_id`, project, row.String("id"))
	for _, d := range allDocs {
		if scopes[d.String("subsystem_id")] {
			docs = append(docs, selected(d, "document_id", "version_id", "subsystem_id", "type", "title", "version_label", "version_number", "published_at"))
		}
	}
	return items, docs, len(items) != len(allWork) || len(docs) != len(allDocs)
}

func (r *Request) visibleReleaseSnapshot(project string, snapshot releaseSnapshot) (Rows, Rows, bool) {
	scopes := r.releaseScopes(project)
	visibleWork, visibleDocs := map[string]bool{}, map[string]bool{}
	for _, w := range r.visibleWork(project) {
		visibleWork[w.String("id")] = true
	}
	for _, d := range r.query("SELECT id,subsystem_id FROM ts_document WHERE project_id=? AND current_version_id IS NOT NULL", project) {
		if scopes[d.String("subsystem_id")] {
			visibleDocs[d.String("id")] = true
		}
	}
	items, docs := Rows{}, Rows{}
	for _, w := range snapshot.WorkItems {
		if visibleWork[w.String("id")] {
			items = append(items, w)
		}
	}
	for _, d := range snapshot.Documents {
		if visibleDocs[d.String("documentId")] {
			docs = append(docs, d)
		}
	}
	return items, docs, len(items) != len(snapshot.WorkItems) || len(docs) != len(snapshot.Documents)
}

func (r *Request) releaseDetail(row Object) Object {
	project, release := row.String("project_id"), row.String("id")
	summary := r.releaseSummary(r.one(releaseSelect+" WHERE re.project_id=? AND re.id=?", project, release))
	items, docs, partial := r.releaseSources(row)
	var publication any
	pub := r.one("SELECT pub.*,u.display_name AS publisher_name FROM ts_release_publication pub JOIN ts_user u ON u.id=pub.published_by WHERE pub.release_id=?", release)
	if pub != nil {
		var snapshot releaseSnapshot
		decoder := json.NewDecoder(strings.NewReader(pub.String("snapshot_json")))
		decoder.UseNumber()
		must(decoder.Decode(&snapshot))
		items, docs, partial = r.visibleReleaseSnapshot(project, snapshot)
		summary = snapshot.Release
		publication = selected(pub, "release_notes", "exception_reason", "published_by", "publisher_name", "published_at")
	}
	canManage := pub == nil && r.project(project).String("status") != "ARCHIVED" && contains(r.roles(project, r.actor()), "MANAGER")
	return Object{"release": summary, "workItems": items, "documents": docs, "checks": releaseChecks(items), "partialAccess": partial, "canManage": canManage, "publication": publication}
}

func releaseRevision(row, b Object) {
	if b["revision"] == nil {
		conflict("STALE_RELEASE", "交付版本已变化，请刷新后重试")
	}
	revision(row, b.Integer("revision", 0, 1<<62), "STALE_RELEASE", "交付版本已变化，请刷新后重试")
}

func (r *Request) writableRelease(project, release string, b Object) Object {
	r.manager(project, true)
	row := r.releaseRow(project, release, true)
	if row.String("status") == "RELEASED" {
		conflict("RELEASE_READ_ONLY", "已发布交付记录不可改写，请创建下一个版本")
	}
	releaseRevision(row, b)
	return row
}

func (r *Request) releaseFields(project string, b, current Object) Object {
	label := required(b.Text("versionLabel"), 64, "请填写交付版本号")
	if current != nil && label != current.String("version_label") {
		invalid("RELEASE_LABEL_IMMUTABLE", "版本号创建后不可改写；可修改交付标题")
	}
	title := trim(b.Text("title"), 200)
	if title == "" {
		title = label
	}
	owner := b.Text("ownerId")
	if owner == "" {
		owner = r.actor()
	}
	if !r.enabledMember(project, owner) {
		invalid("RELEASE_OWNER_INVALID", "交付负责人必须为当前启用的项目成员")
	}
	status := b.Text("status")
	if status == "" {
		status = "PLANNED"
	}
	if !contains([]string{"PLANNED", "READY"}, status) {
		invalid("RELEASE_STATUS_INVALID", "请选择计划中或待发布；登记发布须通过发布清单")
	}
	return Object{"version_label": label, "title": title, "owner_id": owner, "target_date": date(b.Text("targetDate")), "description": trim(b.Text("description"), 20000), "release_notes": trim(b.Text("releaseNotes"), 20000), "status": status}
}

func (r *Request) bumpRelease(row Object, action string) {
	if r.exec("UPDATE ts_release SET revision=revision+1,updated_at=? WHERE id=? AND revision=? AND status<>'RELEASED'", now(), row["id"], row["revision"]) != 1 {
		conflict("STALE_RELEASE", "交付版本已变化，请刷新后重试")
	}
	r.audit(row.String("project_id"), action, row.String("id"))
}

func (r *Request) validateTargetRelease(project, label string, current Object) {
	if label == "" {
		return
	}
	release := r.one("SELECT id,status FROM ts_release WHERE project_id=? AND LOWER(version_label)=?", project, strings.ToLower(label))
	if release != nil && release.String("status") == "RELEASED" && (current == nil || !strings.EqualFold(current.String("target_version"), label)) {
		conflict("RELEASE_READ_ONLY", "该交付版本已经发布，请选择下一个版本")
	}
}

func (r *Request) publishRelease(project, release string) any {
	p := r.manager(project, false)
	row := r.releaseRow(project, release, true)
	b := r.body()
	key := b.Text("requestKey")
	if !ganttID(key) {
		invalid("RELEASE_REQUEST_KEY_INVALID", "发布请求标识不正确，请重试")
	}
	notes := required(b.Text("releaseNotes"), 20000, "请填写本次发布说明")
	exception := trim(b.Text("exceptionReason"), 3000)
	if b["revision"] == nil {
		conflict("STALE_RELEASE", "交付版本已变化，请刷新后重试")
	}
	hash := requestHash(strconv.FormatInt(b.Integer("revision", 0, 1<<62), 10), notes, exception)
	if pub := r.one("SELECT * FROM ts_release_publication WHERE release_id=?", release); pub != nil {
		if pub.String("request_key") == key && pub.String("request_hash") == hash && pub.String("published_by") == r.actor() {
			return r.releaseDetail(row)
		}
		conflict("RELEASE_ALREADY_PUBLISHED", "该版本已发布，不能重复登记或改写")
	}
	if p.String("status") == "ARCHIVED" {
		projectConflict("归档项目只读，请先恢复项目")
	}
	releaseRevision(row, b)
	items, docs, partial := r.releaseSources(row)
	if partial {
		forbidden("发布需要能访问整个版本的关联内容，请由具备完整范围权限的项目经理处理")
	}
	if len(items)+len(docs) == 0 {
		invalid("RELEASE_EMPTY", "请至少关联一个工作项或固定资料版本")
	}
	for _, check := range releaseChecks(items) {
		if !check.Bool("passed") && exception == "" {
			invalid("RELEASE_CHECKS_FAILED", "仍有工作项未验收、BUG 未回归或阻塞；例外发布须填写原因")
		}
	}
	summary := r.releaseSummary(r.one(releaseSelect+" WHERE re.id=?", release))
	at := now()
	summary["status"], summary["releaseNotes"], summary["publishedAt"], summary["revision"], summary["updatedAt"] = "RELEASED", notes, at, row.Int("revision")+1, at
	snapshot, err := json.Marshal(releaseSnapshot{summary, items, docs})
	must(err)
	r.exec("INSERT INTO ts_release_publication(release_id,snapshot_json,release_notes,exception_reason,published_by,published_at,request_key,request_hash) VALUES(?,?,?,?,?,?,?,?)", release, string(snapshot), notes, exception, r.actor(), at, key, hash)
	if r.exec("UPDATE ts_release SET status='RELEASED',release_notes=?,revision=revision+1,updated_at=? WHERE id=? AND revision=? AND status<>'RELEASED'", notes, at, release, row["revision"]) != 1 {
		conflict("STALE_RELEASE", "交付版本已变化，请刷新后重试")
	}
	r.audit(project, "RELEASE_PUBLISHED", release)
	return r.releaseDetail(r.releaseRow(project, release, false))
}

func (a *App) releaseRoutes() {
	base := "/api/v1/projects/{projectId}/releases"
	a.route("GET", base, false, func(r *Request) any {
		project := r.Params["projectId"]
		r.project(project)
		query := " FROM ts_release re WHERE re.project_id=?"
		args := []any{project}
		values := r.HTTP.URL.Query()
		if status := values.Get("status"); status != "" {
			if !contains([]string{"PLANNED", "READY", "RELEASED"}, status) {
				invalid("RELEASE_STATUS_INVALID", "交付状态不正确")
			}
			query += " AND re.status=?"
			args = append(args, status)
		}
		if text := strings.TrimSpace(values.Get("q")); text != "" {
			query += " AND LOWER(CONCAT(re.version_label,' ',re.title)) LIKE ? ESCAPE '!'"
			args = append(args, searchPattern(text))
		}
		page, size := r.page()
		total := r.count("SELECT COUNT(*)"+query, args...)
		out := Rows{}
		for _, row := range r.query(releaseSelect+strings.TrimPrefix(query, " FROM ts_release re")+" ORDER BY re.updated_at DESC,re.id ASC LIMIT ? OFFSET ?", append(args, size, (page-1)*size)...) {
			summary := r.releaseSummary(row)
			detail := r.releaseDetail(row)
			checks := detail["checks"].(Rows)
			passed, blocked := 0, 0
			for _, check := range checks {
				if check.Bool("passed") {
					passed++
				}
			}
			for _, w := range detail["workItems"].(Rows) {
				if w.Bool("blocked") {
					blocked++
				}
			}
			summary["checkTotal"], summary["checkPassed"], summary["checkFailed"], summary["blockedItems"], summary["partialAccess"] = len(checks), passed, len(checks)-passed, blocked, detail["partialAccess"]
			out = append(out, summary)
		}
		return paged(out, total, page, size)
	})
	a.route("GET", base+"/options", false, func(r *Request) any {
		project := r.Params["projectId"]
		r.project(project)
		out := Rows{}
		for _, row := range r.query("SELECT id,version_label,title,status FROM ts_release WHERE project_id=? ORDER BY created_at DESC,id", project) {
			out = append(out, selected(row, "id", "version_label", "title", "status"))
		}
		return out
	})
	a.route("POST", base, false, func(r *Request) any {
		project := r.Params["projectId"]
		r.manager(project, true)
		row := r.releaseFields(project, r.body(), nil)
		if r.count("SELECT COUNT(*) FROM ts_release WHERE project_id=? AND LOWER(version_label)=?", project, strings.ToLower(row.String("version_label"))) > 0 {
			conflict("RELEASE_EXISTS", "此项目已存在同名交付版本")
		}
		row["id"], row["project_id"], row["revision"], row["created_by"], row["created_at"], row["updated_at"] = id(), project, 0, r.actor(), now(), now()
		r.insert("ts_release", row, "id", "project_id", "version_label", "title", "owner_id", "target_date", "description", "release_notes", "status", "revision", "created_by", "created_at", "updated_at")
		r.audit(project, "RELEASE_CREATED", row.String("id"))
		r.Status = 201
		r.Headers.Set("Location", "/api/v1/projects/"+project+"/releases/"+row.String("id"))
		return r.releaseDetail(row)
	})
	a.route("GET", base+"/{releaseId}", false, func(r *Request) any {
		return r.releaseDetail(r.releaseRow(r.Params["projectId"], r.Params["releaseId"], false))
	})
	a.route("PUT", base+"/{releaseId}", false, func(r *Request) any {
		project := r.Params["projectId"]
		b := r.body()
		row := r.writableRelease(project, r.Params["releaseId"], b)
		fields := r.releaseFields(project, b, row)
		r.exec("UPDATE ts_release SET title=?,owner_id=?,target_date=?,description=?,release_notes=?,status=?,revision=revision+1,updated_at=? WHERE id=? AND revision=? AND status<>'RELEASED'", fields["title"], fields["owner_id"], fields["target_date"], fields["description"], fields["release_notes"], fields["status"], now(), row["id"], row["revision"])
		r.audit(project, "RELEASE_UPDATED", row.String("id"))
		return r.releaseDetail(r.releaseRow(project, row.String("id"), false))
	})
	a.route("POST", base+"/{releaseId}/work-items", false, func(r *Request) any {
		project := r.Params["projectId"]
		b := r.body()
		row := r.writableRelease(project, r.Params["releaseId"], b)
		w := r.workRow(project, required(b.Text("itemId"), 36, "请选择工作项"), true)
		if b["itemRevision"] == nil {
			conflict("STALE_WORK_ITEM", "工作项已变化，请刷新后重试")
		}
		revision(w, b.Integer("itemRevision", 0, 1<<62), "STALE_WORK_ITEM", "工作项已变化，请刷新后重试")
		if !strings.EqualFold(w.String("target_version"), row.String("version_label")) {
			r.exec("UPDATE ts_work_item SET target_version=?,revision=revision+1,updated_at=? WHERE id=? AND revision=?", row["version_label"], now(), w["id"], w["revision"])
			r.workEvent(w, "DELIVERY_VERSION_ASSIGNED", "", "", row.String("version_label"))
		}
		r.bumpRelease(row, "RELEASE_WORK_LINKED")
		return r.releaseDetail(r.releaseRow(project, row.String("id"), false))
	})
	a.route("POST", base+"/{releaseId}/work-items/batch", false, func(r *Request) any {
		project := r.Params["projectId"]
		b := r.body()
		items := batchWorkSelection(b)
		row := r.writableRelease(project, r.Params["releaseId"], b)
		work := Rows{}
		for _, item := range items {
			w := r.workRow(project, item.ID, true)
			revision(w, item.Revision, "STALE_WORK_ITEM", "工作项已变化，请刷新后重试")
			work = append(work, w)
		}
		for _, w := range work {
			if !strings.EqualFold(w.String("target_version"), row.String("version_label")) {
				if r.exec("UPDATE ts_work_item SET target_version=?,revision=revision+1,updated_at=? WHERE id=? AND revision=?", row["version_label"], now(), w["id"], w["revision"]) != 1 {
					conflict("STALE_WORK_ITEM", "工作项已变化，请刷新后重试")
				}
				r.workEvent(w, "DELIVERY_VERSION_ASSIGNED", "", "", row.String("version_label"))
			}
		}
		r.bumpRelease(row, "RELEASE_WORK_LINKED")
		return r.releaseDetail(r.releaseRow(project, row.String("id"), false))
	})
	a.route("DELETE", base+"/{releaseId}/work-items/{itemId}", false, func(r *Request) any {
		project := r.Params["projectId"]
		b := r.body()
		row := r.writableRelease(project, r.Params["releaseId"], b)
		w := r.workRow(project, r.Params["itemId"], true)
		if b["itemRevision"] == nil {
			conflict("STALE_WORK_ITEM", "工作项已变化，请刷新后重试")
		}
		revision(w, b.Integer("itemRevision", 0, 1<<62), "STALE_WORK_ITEM", "工作项已变化，请刷新后重试")
		if !strings.EqualFold(w.String("target_version"), row.String("version_label")) {
			missing()
		}
		r.exec("UPDATE ts_work_item SET target_version=NULL,revision=revision+1,updated_at=? WHERE id=? AND revision=?", now(), w["id"], w["revision"])
		r.workEvent(w, "DELIVERY_VERSION_REMOVED", "", "", row.String("version_label"))
		r.bumpRelease(row, "RELEASE_WORK_UNLINKED")
		return r.releaseDetail(r.releaseRow(project, row.String("id"), false))
	})
	a.route("POST", base+"/{releaseId}/documents", false, func(r *Request) any {
		project := r.Params["projectId"]
		b := r.body()
		row := r.writableRelease(project, r.Params["releaseId"], b)
		r.Params["documentId"] = required(b.Text("documentId"), 36, "请选择正式资料")
		d := r.document(false)
		version := required(b.Text("versionId"), 36, "请选择固定资料版本")
		r.documentVersion(d.String("id"), version)
		r.exec("DELETE FROM ts_release_document WHERE release_id=? AND document_id=?", row["id"], d["id"])
		r.exec("INSERT INTO ts_release_document(project_id,release_id,document_id,version_id,added_by,created_at) VALUES(?,?,?,?,?,?)", project, row["id"], d["id"], version, r.actor(), now())
		r.bumpRelease(row, "RELEASE_DOCUMENT_LINKED")
		return r.releaseDetail(r.releaseRow(project, row.String("id"), false))
	})
	a.route("DELETE", base+"/{releaseId}/documents/{documentId}", false, func(r *Request) any {
		project := r.Params["projectId"]
		b := r.body()
		row := r.writableRelease(project, r.Params["releaseId"], b)
		d := r.document(false)
		if r.exec("DELETE FROM ts_release_document WHERE release_id=? AND document_id=?", row["id"], d["id"]) == 0 {
			missing()
		}
		r.bumpRelease(row, "RELEASE_DOCUMENT_UNLINKED")
		return r.releaseDetail(r.releaseRow(project, row.String("id"), false))
	})
	a.route("POST", base+"/{releaseId}/publish", false, func(r *Request) any { return r.publishRelease(r.Params["projectId"], r.Params["releaseId"]) })
}

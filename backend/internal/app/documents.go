package app

import (
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const documentManagerScope = `EXISTS (SELECT 1 FROM ts_project_role r WHERE r.project_id=d.project_id AND r.user_id=? AND r.role_code='MANAGER')`
const documentVisibility = ` FROM ts_document d JOIN ts_project_member pm ON pm.project_id=d.project_id AND pm.user_id=? LEFT JOIN ts_subsystem s ON s.project_id=d.project_id AND s.id=d.subsystem_id LEFT JOIN ts_subsystem_member sm ON sm.project_id=d.project_id AND sm.subsystem_id=d.subsystem_id AND sm.user_id=? WHERE d.project_id=? AND (d.subsystem_id IS NULL OR s.restricted=FALSE OR sm.user_id IS NOT NULL) AND (d.current_version_id IS NOT NULL OR d.author_id=? OR ` + documentManagerScope + `)`

func (r *Request) documentVisibilityQuery() string {
	if !r.administrator() {
		return documentVisibility
	}
	predicate := "FALSE"
	if r.administratorHasRole("MANAGER") {
		predicate = "TRUE"
	}
	return strings.Replace(documentVisibility, documentManagerScope, "(?<>'' AND "+predicate+")", 1)
}

func documentDenied(message string) { abort(403, "DOCUMENT_WRITE_DENIED", message) }
func canPublish(kind string, roles []string) bool {
	if contains(roles, "MANAGER") {
		return true
	}
	switch kind {
	case "PROTOTYPE", "UI":
		return contains(roles, "PRODUCT") || contains(roles, "DESIGN")
	case "API":
		return contains(roles, "DEVELOPMENT")
	case "MARKDOWN":
		return true
	}
	return false
}
func (r *Request) canEditDocument(d Object) bool {
	return d.String("author_id") == r.actor() || contains(r.roles(d.String("project_id"), r.actor()), "MANAGER")
}
func (r *Request) document(edit bool) Object {
	if edit {
		r.project(r.Params["projectId"])
		r.one("SELECT id FROM ts_project WHERE id=? FOR UPDATE", r.Params["projectId"])
	}
	q := "SELECT * FROM ts_document WHERE project_id=? AND id=?"
	if edit {
		q += " FOR UPDATE"
	}
	d := r.one(q, r.Params["projectId"], r.Params["documentId"])
	if d == nil {
		missing()
	}
	r.scope(d.String("project_id"), d.String("subsystem_id"), edit)
	canEdit := r.canEditDocument(d)
	if edit && !canEdit {
		documentDenied("只有资料作者或项目经理可以编辑草稿")
	}
	if !edit && d["current_version_id"] == nil && !canEdit {
		missing()
	}
	return d
}
func (r *Request) documentAttachments(doc, version string) Rows {
	q := "SELECT * FROM ts_document_attachment WHERE document_id=?"
	args := []any{doc}
	if version == "" {
		q += " AND version_id IS NULL"
	} else {
		q += " AND version_id=?"
		args = append(args, version)
	}
	out := Rows{}
	for _, row := range r.query(q+" ORDER BY created_at,id", args...) {
		out = append(out, attachmentView(row))
	}
	return out
}
func (r *Request) documentSummary(d Object) Object {
	editor := r.canEditDocument(d)
	view := selected(d, "id", "project_id", "subsystem_id", "type", "title", "summary", "author_id", "current_version_id", "latest_version_number", "revision", "draft_dirty", "updated_at")
	if !editor {
		view["revision"] = nil
		view["draftDirty"] = false
		if d.String("current_version_id") != "" {
			v := r.one("SELECT title,summary FROM ts_document_version WHERE document_id=? AND id=?", d.String("id"), d.String("current_version_id"))
			view["title"] = v["title"]
			view["summary"] = v["summary"]
		}
	}
	return view
}
func (r *Request) documentVersion(doc, version string) Object {
	v := r.one("SELECT * FROM ts_document_version WHERE document_id=? AND id=?", doc, version)
	if v == nil {
		missing()
	}
	view := selected(v, "id", "version_number", "version_label", "title", "summary", "body", "link_url", "link_kind", "openapi_json", "change_summary", "published_by", "published_at")
	view["attachments"] = r.documentAttachments(doc, version)
	return view
}
func (r *Request) documentDetail(d Object) Object {
	var current, draft any
	if version := d.String("current_version_id"); version != "" {
		current = r.documentVersion(d.String("id"), version)
	}
	if r.canEditDocument(d) {
		draft = Object{"title": d["title"], "summary": d["summary"], "body": d["draft_body"], "linkUrl": d["draft_link_url"], "linkKind": d["draft_link_kind"], "openapiJson": d["draft_openapi_json"], "revision": d["revision"], "attachments": r.documentAttachments(d.String("id"), "")}
	}
	return Object{"document": r.documentSummary(d), "currentVersion": current, "draft": draft, "following": r.count("SELECT COUNT(*) FROM ts_document_follow WHERE document_id=? AND user_id=?", d.String("id"), r.actor()) > 0}
}
func documentFields(kind string, b Object) Object {
	title := strings.TrimSpace(b.Text("title"))
	if title == "" || length(title) > 200 {
		invalid("TITLE_INVALID", "资料标题应为 1 至 200 个字符")
	}
	summary := strings.TrimSpace(b.Text("summary"))
	if length(summary) > 2000 {
		invalid("SUMMARY_INVALID", "资料摘要不能超过 2000 个字符")
	}
	body := b.Text("body")
	if length(body) > 200000 {
		invalid("BODY_TOO_LARGE", "资料正文不能超过 20 万字符")
	}
	link := strings.TrimSpace(b.Text("linkUrl"))
	linkKind := b.Text("linkKind")
	if link != "" {
		if length(link) > 2000 || !contains([]string{"FIXED", "LIVE"}, linkKind) {
			invalid("LINK_INVALID", "请填写有效链接及固定/实时链接类型")
		}
		u, err := url.Parse(link)
		if err != nil || !contains([]string{"http", "https"}, u.Scheme) || u.Hostname() == "" || u.User != nil {
			invalid("LINK_INVALID", "只支持不含登录凭据的 HTTP/HTTPS 链接")
		}
	} else if strings.TrimSpace(linkKind) != "" {
		invalid("LINK_INVALID", "未填写链接时无需选择链接类型")
	}
	var contract any
	source := b.Text("openApiSource")
	if kind != "API" && strings.TrimSpace(source) != "" {
		invalid("OPENAPI_INVALID", "只有接口资料可以导入 OpenAPI 契约")
	}
	if kind == "API" {
		contract = normalizeOpenAPI(source)
	}
	return Object{"title": title, "summary": summary, "body": body, "linkUrl": nullable(link), "linkKind": nullable(linkKind), "openapiJson": contract}
}
func recipients(requested, allowed []string) []string {
	if len(requested) > 100 {
		invalid("RECIPIENTS_INVALID", "收件人过多")
	}
	if len(unique(requested)) != len(requested) {
		invalid("RECIPIENTS_INVALID", "收件人必须具有当前资料的访问权限")
	}
	for _, user := range requested {
		if !contains(allowed, user) {
			invalid("RECIPIENTS_INVALID", "收件人必须具有当前资料的访问权限")
		}
	}
	return requested
}
func (r *Request) scopeOptions(project, subsystem string) Rows {
	out := Rows{}
	for _, m := range r.scopeMembers(project, subsystem) {
		out = append(out, Object{"id": m["id"], "username": m["username"], "displayName": m["displayName"]})
	}
	return out
}
func (r *Request) publishDocument() any {
	d := r.document(true)
	b := r.body()
	rev := b.OptionalInteger("revision", 0, 1<<62, 0)
	if rev < 0 {
		invalid("INVALID_REQUEST", "版本号不正确")
	}
	revision(d, rev, "STALE_DOCUMENT", "草稿已变化，请刷新后重试")
	if !canPublish(d.String("type"), r.roles(d.String("project_id"), r.actor())) {
		documentDenied("当前项目角色不能发布此类资料")
	}
	if !d.Bool("draft_dirty") {
		invalid("NO_DRAFT_CHANGE", "草稿没有待发布的变更")
	}
	label, change := strings.TrimSpace(b.Text("versionLabel")), strings.TrimSpace(b.Text("changeSummary"))
	if label == "" || length(label) > 64 || change == "" || length(change) > 2000 {
		invalid("PUBLICATION_INVALID", "请填写版本号和变更说明")
	}
	doc, project := d.String("id"), d.String("project_id")
	if r.count("SELECT COUNT(*) FROM ts_document_version WHERE document_id=? AND version_label=?", doc, label) > 0 {
		conflict("VERSION_EXISTS", "此版本号已经发布")
	}
	attachments := r.documentAttachments(doc, "")
	if contains([]string{"PROTOTYPE", "UI"}, d.String("type")) && d["draft_link_url"] == nil && len(attachments) == 0 {
		invalid("CONTENT_REQUIRED", "原型或 UI 资料至少需要链接或附件")
	}
	if contains([]string{"MARKDOWN", "API"}, d.String("type")) && strings.TrimSpace(d.String("draft_body")) == "" && d["draft_openapi_json"] == nil && len(attachments) == 0 {
		invalid("CONTENT_REQUIRED", "请填写正文、导入 OpenAPI 契约或上传附件")
	}
	members := r.scopeMembers(project, d.String("subsystem_id"))
	allowed := []string{}
	targets := []string{}
	for _, m := range members {
		allowed = append(allowed, m.String("id"))
		if contains(m.Strings("roles"), "DEVELOPMENT") || contains(m.Strings("roles"), "TEST") {
			targets = append(targets, m.String("id"))
		}
	}
	explicit := recipients(b.Strings("notifyUserIds"), allowed)
	confirm := recipients(b.Strings("confirmUserIds"), allowed)
	for _, follower := range r.strings("SELECT user_id FROM ts_document_follow WHERE document_id=?", doc) {
		if contains(allowed, follower) {
			targets = append(targets, follower)
		}
	}
	targets = unique(append(append(targets, explicit...), confirm...))
	version := id()
	number := d.Int("latest_version_number") + 1
	r.exec("INSERT INTO ts_document_version(id,document_id,version_number,version_label,title,summary,body,link_url,link_kind,openapi_json,change_summary,published_by,published_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)", version, doc, number, label, d["title"], d["summary"], d["draft_body"], d["draft_link_url"], d["draft_link_kind"], d["draft_openapi_json"], change, r.actor(), now())
	r.exec("UPDATE ts_document_attachment SET version_id=? WHERE document_id=? AND version_id IS NULL", version, doc)
	r.exec("UPDATE ts_document SET current_version_id=?,latest_version_number=?,draft_dirty=FALSE,revision=revision+1,updated_at=? WHERE id=? AND revision=?", version, number, now(), doc, rev)
	for _, user := range targets {
		r.documentNotification(user, project, doc, version, "", "PUBLISHED", version, false)
	}
	for _, user := range confirm {
		r.documentNotification(user, project, doc, version, "", "VERSION_CONFIRM", version, true)
	}
	r.audit(project, "DOCUMENT_PUBLISHED", version)
	return r.documentVersion(doc, version)
}

const docCommentSelect = "SELECT c.*,u.display_name AS author_name FROM ts_document_comment c JOIN ts_user u ON u.id=c.author_id WHERE c.document_id=?"

func docCommentView(c Object) Object {
	return selected(c, "id", "document_id", "version_id", "parent_id", "anchor_line", "author_id", "author_name", "body", "resolved", "created_at")
}
func (r *Request) targetDocumentVersion(d Object, version string) string {
	if version == "" {
		version = d.String("current_version_id")
	}
	if version == "" || r.one("SELECT id FROM ts_document_version WHERE document_id=? AND id=?", d.String("id"), version) == nil {
		missing()
	}
	return version
}
func (r *Request) commentDocument() any {
	d := r.document(false)
	r.scope(d.String("project_id"), d.String("subsystem_id"), true)
	b := r.body()
	version := r.targetDocumentVersion(d, b.Text("versionId"))
	body := b.Text("body")
	if strings.TrimSpace(body) == "" || length(body) > 10000 {
		invalid("COMMENT_INVALID", "评论正文应为 1 至 10000 个字符")
	}
	key := b.Text("requestKey")
	if !regexp.MustCompile(`^[A-Za-z0-9._:-]{8,64}$`).MatchString(key) {
		invalid("REQUEST_KEY_INVALID", "请为评论提供有效的幂等键")
	}
	parentID := b.Text("parentId")
	var parent Object
	var anchor any
	anchorString := ""
	if b["anchorLine"] != nil {
		n := b.Integer("anchorLine", 1, 100000)
		anchor = n
		anchorString = strconv.FormatInt(n, 10)
	}
	if parentID != "" {
		parent = r.one(docCommentSelect+" AND c.id=?", d.String("id"), parentID)
		if parent == nil || parent["parent_id"] != nil || parent.String("version_id") != version {
			missing()
		}
		if anchor != nil {
			invalid("ANCHOR_INVALID", "回复沿用原讨论位置")
		}
	}
	allowed := []string{}
	for _, m := range r.scopeMembers(d.String("project_id"), d.String("subsystem_id")) {
		allowed = append(allowed, m.String("id"))
	}
	mentions := recipients(b.Strings("mentionUserIds"), allowed)
	sorted := append([]string{}, mentions...)
	sort.Strings(sorted)
	hash := requestHash(version, parentID, anchorString, strings.TrimSpace(body), strings.Join(sorted, ","))
	existing := r.one(docCommentSelect+" AND c.author_id=? AND c.request_key=?", d.String("id"), r.actor(), key)
	r.Status = 201
	if existing != nil {
		if existing.String("request_hash") != hash {
			conflict("REQUEST_KEY_REUSED", "同一幂等键不能用于不同评论")
		}
		return docCommentView(existing)
	}
	cid := id()
	r.exec("INSERT INTO ts_document_comment(id,document_id,version_id,parent_id,anchor_line,author_id,body,request_key,request_hash,resolved,created_at) VALUES(?,?,?,?,?,?,?,?,?,FALSE,?)", cid, d.String("id"), version, nullable(parentID), anchor, r.actor(), strings.TrimSpace(body), key, hash, now())
	targets := append([]string{}, mentions...)
	if parent != nil && contains(allowed, parent.String("author_id")) {
		targets = append(targets, parent.String("author_id"))
	}
	for _, user := range unique(targets) {
		event := "REPLY"
		if contains(mentions, user) {
			event = "MENTION"
			r.documentNotification(user, d.String("project_id"), d.String("id"), version, cid, event, cid, true)
		}
		r.documentNotification(user, d.String("project_id"), d.String("id"), version, cid, event, cid, false)
	}
	r.audit(d.String("project_id"), "DOCUMENT_COMMENTED", cid)
	return docCommentView(r.one(docCommentSelect+" AND c.id=?", d.String("id"), cid))
}
func (a *App) documentRoutes() {
	base := "/api/v1/projects/{projectId}/documents"
	a.route("GET", base, false, func(r *Request) any {
		pid := r.Params["projectId"]
		r.project(pid)
		page, size := r.page()
		query, args := r.documentListQuery(pid)
		total := r.count("SELECT COUNT(*)"+query, args...)
		args = append(args, size, (page-1)*size)
		out := Rows{}
		for _, d := range r.query("SELECT d.*"+query+" ORDER BY d.updated_at DESC,d.id ASC LIMIT ? OFFSET ?", args...) {
			out = append(out, r.documentSummary(d))
		}
		return paged(out, total, page, size)
	})
	a.route("POST", base, false, func(r *Request) any {
		b := r.body()
		pid, sid := r.Params["projectId"], b.Text("subsystemId")
		r.scope(pid, sid, true)
		kind := b.Text("type")
		if !contains([]string{"PROTOTYPE", "UI", "MARKDOWN", "API"}, kind) {
			invalid("DOCUMENT_TYPE_INVALID", "资料类型不正确")
		}
		if !canPublish(kind, r.roles(pid, r.actor())) {
			documentDenied("当前项目角色不能创建此类资料")
		}
		f := documentFields(kind, b)
		doc := id()
		r.exec("INSERT INTO ts_document(id,project_id,subsystem_id,type,title,summary,draft_body,draft_link_url,draft_link_kind,draft_openapi_json,author_id,revision,latest_version_number,draft_dirty,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,0,0,TRUE,?,?)", doc, pid, nullable(sid), kind, f["title"], f["summary"], f["body"], f["linkUrl"], f["linkKind"], f["openapiJson"], r.actor(), now(), now())
		r.audit(pid, "DOCUMENT_CREATED", doc)
		r.Status = 201
		r.Headers.Set("Location", "/api/v1/projects/"+pid+"/documents/"+doc)
		return r.documentDetail(r.one("SELECT * FROM ts_document WHERE id=?", doc))
	})
	a.route("GET", base+"/{documentId}", false, func(r *Request) any {
		r.Headers.Set("Cache-Control", "no-store")
		return r.documentDetail(r.document(false))
	})
	a.route("PUT", base+"/{documentId}/draft", false, func(r *Request) any {
		d := r.document(true)
		b := r.body()
		rev := b.OptionalInteger("revision", 0, 1<<62, 0)
		if rev < 0 {
			invalid("INVALID_REQUEST", "版本号不正确")
		}
		revision(d, rev, "STALE_DOCUMENT", "草稿已变化，请刷新后重试")
		f := documentFields(d.String("type"), b)
		r.exec("UPDATE ts_document SET title=?,summary=?,draft_body=?,draft_link_url=?,draft_link_kind=?,draft_openapi_json=?,revision=revision+1,draft_dirty=TRUE,updated_at=? WHERE id=? AND revision=?", f["title"], f["summary"], f["body"], f["linkUrl"], f["linkKind"], f["openapiJson"], now(), d.String("id"), rev)
		r.audit(d.String("project_id"), "DOCUMENT_DRAFT_SAVED", d.String("id"))
		return r.documentDetail(r.document(false))
	})
	a.route("POST", base+"/{documentId}/publish", false, func(r *Request) any { return r.publishDocument() })
	a.route("POST", base+"/{documentId}/attachments/reuse", false, func(r *Request) any { return r.reuseDocumentAttachments() })
	a.route("GET", base+"/{documentId}/versions", false, func(r *Request) any {
		d := r.document(false)
		out := Rows{}
		for _, v := range r.query("SELECT id FROM ts_document_version WHERE document_id=? ORDER BY version_number DESC", d.String("id")) {
			out = append(out, r.documentVersion(d.String("id"), v.String("id")))
		}
		return out
	})
	a.route("GET", base+"/{documentId}/versions/{versionId}", false, func(r *Request) any {
		d := r.document(false)
		r.Headers.Set("Cache-Control", "no-store")
		return r.documentVersion(d.String("id"), r.Params["versionId"])
	})
	for _, kind := range []string{"content", "openapi"} {
		k := kind
		a.route("GET", base+"/{documentId}/versions/{versionId}/"+k, false, func(r *Request) any {
			d := r.document(false)
			v := r.documentVersion(d.String("id"), r.Params["versionId"])
			if k == "content" {
				return Download{MIME: "text/markdown;charset=UTF-8", Data: []byte(v.String("body"))}
			}
			if v["openapiJson"] == nil {
				missing()
			}
			return Download{Name: "openapi-" + r.Params["versionId"] + ".json", MIME: "application/json", Data: []byte(v.String("openapiJson"))}
		})
	}
	a.route("GET", base+"/{documentId}/mention-candidates", false, func(r *Request) any {
		d := r.document(false)
		return r.scopeOptions(d.String("project_id"), d.String("subsystem_id"))
	})
	a.route("GET", base+"/{documentId}/comments", false, func(r *Request) any {
		d := r.document(false)
		version := r.targetDocumentVersion(d, r.HTTP.URL.Query().Get("versionId"))
		page, size := r.page()
		if !r.HTTP.URL.Query().Has("size") {
			size = 50
		}
		out := Rows{}
		for _, c := range r.query(docCommentSelect+" AND c.version_id=? ORDER BY c.created_at ASC,c.id ASC LIMIT ? OFFSET ?", d.String("id"), version, size, (page-1)*size) {
			out = append(out, docCommentView(c))
		}
		return paged(out, r.count("SELECT COUNT(*) FROM ts_document_comment WHERE document_id=? AND version_id=?", d.String("id"), version), page, size)
	})
	a.route("POST", base+"/{documentId}/comments", false, func(r *Request) any { return r.commentDocument() })
	a.route("POST", base+"/{documentId}/comments/{commentId}/resolve", false, func(r *Request) any {
		d := r.document(false)
		r.scope(d.String("project_id"), d.String("subsystem_id"), true)
		c := r.one(docCommentSelect+" AND c.id=?", d.String("id"), r.Params["commentId"])
		if c == nil || c["parent_id"] != nil {
			missing()
		}
		if c.String("author_id") != r.actor() && !contains(r.roles(d.String("project_id"), r.actor()), "MANAGER") {
			abort(403, "COMMENT_RESOLVE_DENIED", "只有讨论发起人或项目经理可以处理讨论")
		}
		resolved := r.body().Boolean("resolved")
		r.exec("UPDATE ts_document_comment SET resolved=? WHERE document_id=? AND id=? AND parent_id IS NULL", resolved, d.String("id"), c.String("id"))
		action := "COMMENT_REOPENED"
		if resolved {
			action = "COMMENT_RESOLVED"
		}
		r.audit(d.String("project_id"), action, c.String("id"))
		return docCommentView(r.one(docCommentSelect+" AND c.id=?", d.String("id"), c.String("id")))
	})
	for _, method := range []string{"POST", "DELETE"} {
		m := method
		a.route(m, base+"/{documentId}/follow", false, func(r *Request) any {
			d := r.document(false)
			if m == "POST" {
				if r.count("SELECT COUNT(*) FROM ts_document_follow WHERE document_id=? AND user_id=?", d.String("id"), r.actor()) == 0 {
					r.exec("INSERT INTO ts_document_follow(document_id,user_id,created_at) VALUES(?,?,?)", d.String("id"), r.actor(), now())
				}
			} else {
				r.exec("DELETE FROM ts_document_follow WHERE document_id=? AND user_id=?", d.String("id"), r.actor())
			}
			r.Status = 204
			return nil
		})
	}
	a.route("POST", base+"/{documentId}/attachments", false, func(r *Request) any {
		d := r.document(true)
		r.multipart()
		rev := r.parameterRevision()
		revision(d, rev, "STALE_DOCUMENT", "草稿已变化，请刷新后重试")
		headers := r.HTTP.MultipartForm.File["file"]
		if len(headers) != 1 {
			invalid("INVALID_REQUEST", "请上传一个附件")
		}
		f := r.storeFile(headers[0], false)
		r.exec("INSERT INTO ts_document_attachment(id,document_id,file_name,mime_type,byte_size,sha256,storage_key,uploaded_by,created_at) VALUES(?,?,?,?,?,?,?,?,?)", f["id"], d["id"], f["file_name"], f["mime_type"], f["byte_size"], f["sha256"], f["storage_key"], r.actor(), now())
		r.exec("UPDATE ts_document SET revision=revision+1,draft_dirty=TRUE,updated_at=? WHERE id=? AND revision=?", now(), d["id"], rev)
		r.audit(d.String("project_id"), "DOCUMENT_ATTACHMENT_ADDED", f.String("id"))
		r.Status = 201
		return attachmentView(f)
	})
	a.route("DELETE", base+"/{documentId}/attachments/{attachmentId}", false, func(r *Request) any {
		d := r.document(true)
		rev := r.parameterRevision()
		revision(d, rev, "STALE_DOCUMENT", "草稿已变化，请刷新后重试")
		f := r.one("SELECT * FROM ts_document_attachment WHERE document_id=? AND id=?", d["id"], r.Params["attachmentId"])
		if f == nil || f["version_id"] != nil {
			missing()
		}
		r.exec("DELETE FROM ts_document_attachment WHERE document_id=? AND id=? AND version_id IS NULL", d["id"], f["id"])
		r.exec("UPDATE ts_document SET revision=revision+1,draft_dirty=TRUE,updated_at=? WHERE id=? AND revision=?", now(), d["id"], rev)
		path := r.App.filePath(f.String("storage_key"))
		r.After = append(r.After, func() { removeFile(path) })
		r.audit(d.String("project_id"), "DOCUMENT_ATTACHMENT_REMOVED", f.String("id"))
		r.Status = 204
		return nil
	})
	for _, kind := range []string{"download", "preview"} {
		k := kind
		a.route("GET", base+"/{documentId}/attachments/{attachmentId}/"+k, false, func(r *Request) any {
			d := r.document(false)
			f := r.one("SELECT * FROM ts_document_attachment WHERE document_id=? AND id=?", d["id"], r.Params["attachmentId"])
			if f == nil || (f["version_id"] == nil && !r.canEditDocument(d)) {
				missing()
			}
			if k == "preview" && !strings.HasPrefix(f.String("mime_type"), "image/") {
				missing()
			}
			return Download{Path: r.App.filePath(f.String("storage_key")), Name: f.String("file_name"), MIME: f.String("mime_type"), Inline: k == "preview"}
		})
	}
}

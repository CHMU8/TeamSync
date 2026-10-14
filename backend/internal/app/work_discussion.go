package app

import (
	"encoding/json"
	"io"
	"mime/multipart"
	"regexp"
	"sort"
	"strings"
)

const workCommentSelect = "SELECT c.*,u.display_name AS author_name FROM ts_work_comment c JOIN ts_user u ON u.id=c.author_id WHERE c.item_id=?"

func workCommentView(c Object) Object {
	return selected(c, "id", "item_id", "parent_id", "author_id", "author_name", "body", "created_at")
}
func (r *Request) commentWork() any {
	w := r.workRow(r.Params["projectId"], r.Params["itemId"], true)
	b := r.body()
	body := b.Text("body")
	if strings.TrimSpace(body) == "" || length(body) > 10000 {
		invalid("COMMENT_INVALID", "反馈内容应为 1 至 10000 个字符")
	}
	key := b.Text("requestKey")
	if !regexp.MustCompile(`^[A-Za-z0-9._:-]{8,64}$`).MatchString(key) {
		invalid("REQUEST_KEY_INVALID", "请为反馈提供有效幂等键")
	}
	parentID := b.Text("parentId")
	var parent Object
	if b["parentId"] != nil {
		parent = r.one(workCommentSelect+" AND c.id=?", w["id"], parentID)
		if parent == nil || parent["parent_id"] != nil {
			missing()
		}
	}
	allowed := []string{}
	for _, m := range r.scopeMembers(w.String("project_id"), w.String("subsystem_id")) {
		allowed = append(allowed, m.String("id"))
	}
	mentions := b.Strings("mentionUserIds")
	if len(mentions) > 100 || len(unique(mentions)) != len(mentions) {
		invalid("MENTIONS_INVALID", "@ 成员必须能访问此工作项")
	}
	for _, user := range mentions {
		if !contains(allowed, user) {
			invalid("MENTIONS_INVALID", "@ 成员必须能访问此工作项")
		}
	}
	sorted := append([]string{}, mentions...)
	sort.Strings(sorted)
	hash := requestHash(parentID, strings.TrimSpace(body), strings.Join(sorted, ","))
	codeIDs := b.Strings("codeReferences")
	if len(codeIDs) > 0 {
		if len(codeIDs) > 10 || len(unique(codeIDs)) != len(codeIDs) {
			invalid("CODE_REFERENCES_INVALID", "每次最多关联 10 条不同的代码记录")
		}
		codeIDs = append([]string{}, codeIDs...)
		sort.Strings(codeIDs)
		hash = requestHash(parentID, strings.TrimSpace(body), strings.Join(sorted, ","), strings.Join(codeIDs, ","))
	}
	manual := manualCodeInputs(b, len(codeIDs))
	if len(manual) > 0 {
		hash = requestHash(hash, manualCodeHash(manual))
	}
	existing := r.one(workCommentSelect+" AND c.author_id=? AND c.request_key=?", w["id"], r.actor(), key)
	r.Status = 201
	if existing != nil {
		if existing.String("request_hash") != hash {
			conflict("REQUEST_KEY_REUSED", "同一幂等键不能用于不同反馈")
		}
		for _, sid := range codeIDs {
			r.codeScope(sid, false)
		}
		return r.codeCommentViews(w, Rows{existing})[0]
	}
	r.validateCodeReferences(w, codeIDs)
	cid := id()
	r.exec("INSERT INTO ts_work_comment(id,item_id,parent_id,author_id,body,request_key,request_hash,created_at) VALUES(?,?,?,?,?,?,?,?)", cid, w["id"], nullable(parentID), r.actor(), strings.TrimSpace(body), key, hash, now())
	for _, sid := range codeIDs {
		r.linkCode(w, cid, sid, r.actor(), "MANUAL")
	}
	for _, value := range manual {
		r.linkManualCode(w, cid, value)
	}
	targets := append([]string{}, mentions...)
	targets = append(targets, w.String("owner_id"), w.String("reviewer_id"))
	if w.String("type") == "BUG" {
		targets = append(targets, w.String("reporter_id"))
	}
	if parent != nil {
		targets = append(targets, parent.String("author_id"))
	}
	for _, user := range unique(targets) {
		if contains(allowed, user) {
			event := "COMMENT"
			if contains(mentions, user) {
				event = "MENTION"
			}
			r.workNotification(user, w.String("project_id"), w.String("id"), event, cid)
		}
	}
	r.workEvent(w, "COMMENTED", w.String("status"), w.String("status"), "新增反馈")
	return r.codeCommentViews(w, Rows{r.one(workCommentSelect+" AND c.id=?", w["id"], cid)})[0]
}
func (r *Request) attachWork(project, item string, rev int64, header *multipart.FileHeader) Object {
	w := r.workRow(project, item, true)
	revision(w, rev, "STALE_WORK_ITEM", "工作项已变化，请刷新后重试")
	if contains(terminal, w.String("status")) {
		conflict("WORK_CLOSED", "已结束的工作项不能添加复现材料")
	}
	f := r.storeFile(header, true)
	f["project_id"], f["item_id"] = project, item
	r.insert("ts_work_attachment", f, "id", "project_id", "item_id", "file_name", "mime_type", "byte_size", "sha256", "storage_key", "uploaded_by", "created_at")
	r.exec("UPDATE ts_work_item SET revision=revision+1,updated_at=? WHERE id=? AND revision=?", now(), item, rev)
	r.workEvent(w, "ATTACHMENT_ADDED", w.String("status"), w.String("status"), f.String("file_name"))
	return f
}
func (r *Request) composeWork(create bool) any {
	r.multipart()
	var payload Object
	text := r.HTTP.FormValue("payload")
	if text == "" {
		headers := r.HTTP.MultipartForm.File["payload"]
		if len(headers) != 1 {
			invalid("ATTACHMENT_INVALID", "附件清单不正确")
		}
		file, err := headers[0].Open()
		must(err)
		data, err := io.ReadAll(io.LimitReader(file, 1024*1024+1))
		file.Close()
		must(err)
		if len(data) > 1024*1024 {
			invalid("ATTACHMENT_INVALID", "附件清单过大")
		}
		text = string(data)
	}
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.UseNumber()
	if decoder.Decode(&payload) != nil {
		invalid("INVALID_REQUEST", "附件请求格式不正确")
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		invalid("INVALID_REQUEST", "附件请求格式不正确")
	}
	itemMap, ok := payload["item"].(map[string]any)
	if !ok {
		invalid("ATTACHMENT_INVALID", "附件清单不正确")
	}
	requested := Object(itemMap)
	specs, ok := payload["files"].([]any)
	files := r.HTTP.MultipartForm.File["files"]
	if !ok || len(files) == 0 || len(files) > 8 || len(files) != len(specs) {
		invalid("ATTACHMENT_INVALID", "附件清单不正确；一次最多上传 8 个文件")
	}
	richFields := []string{"description", "acceptanceCriteria", "stepsToReproduce", "expectedResult", "actualResult"}
	rich := []string{}
	for _, key := range richFields {
		rich = append(rich, requested.Text(key))
	}
	seen := map[string]bool{}
	total := int64(0)
	normalizedSpecs := []Object{}
	for i, spec := range specs {
		raw, ok := spec.(map[string]any)
		if !ok {
			invalid("ATTACHMENT_INVALID", "附件标识或文件不正确")
		}
		o := Object(raw)
		sid := o.Text("id")
		if !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`).MatchString(sid) || seen[sid] || files[i].Size <= 0 {
			invalid("ATTACHMENT_INVALID", "附件标识或文件不正确")
		}
		seen[sid] = true
		total += files[i].Size
		inline := false
		if o["inline"] != nil {
			inline = o.Boolean("inline")
		}
		o["inline"] = inline
		if inline && !strings.Contains(strings.Join(rich, "\n"), "teamsync-pending:"+sid) {
			invalid("ATTACHMENT_INVALID", "内嵌图片未在正文中引用")
		}
		normalizedSpecs = append(normalizedSpecs, o)
	}
	if total > maxAttachment {
		invalid("ATTACHMENT_INVALID", "新建时附件总大小不能超过 20 MiB")
	}
	project, item := r.Params["projectId"], r.Params["itemId"]
	var w Object
	if create {
		provisional := Object{}
		for key, value := range requested {
			provisional[key] = value
		}
		provisional["ownerId"], provisional["reviewerId"], provisional["collaboratorIds"], provisional["revision"] = nil, nil, []string{}, nil
		if requested.Text("type") != "BUG" {
			provisional["ownerId"] = r.actor()
		}
		w = r.createWork(project, provisional)
		item = w.String("id")
		if requested["ownerId"] == nil {
			requested["ownerId"] = w["owner_id"]
		}
		if requested["reviewerId"] == nil {
			requested["reviewerId"] = w["reviewer_id"]
		}
	} else {
		w = r.workRow(project, item, false)
		if !r.workDetail(w).Bool("canEdit") {
			abort(403, "WORK_EDIT_DENIED", "无权编辑此工作项")
		}
		if requested["revision"] == nil || requested.Int("revision") != w.Int("revision") {
			conflict("STALE_WORK_ITEM", "工作项已变化，请刷新后重试")
		}
	}
	rev := w.Int("revision")
	replacements := map[string]string{}
	for i, header := range files {
		f := r.attachWork(project, item, rev, header)
		rev++
		spec := normalizedSpecs[i]
		if spec.Bool("inline") {
			if !strings.HasPrefix(f.String("mime_type"), "image/") {
				invalid("ATTACHMENT_INVALID", "内嵌图片必须是受支持的图片文件")
			}
			replacements["teamsync-pending:"+spec.String("id")] = "/api/v1/projects/" + project + "/work-items/" + item + "/attachments/" + f.String("id") + "/preview"
		}
	}
	for _, key := range richFields {
		if requested[key] == nil {
			continue
		}
		value := requested.Text(key)
		for marker, path := range replacements {
			value = strings.ReplaceAll(value, marker, path)
		}
		if strings.Contains(value, "teamsync-pending:") {
			invalid("ATTACHMENT_INVALID", "正文包含未上传的图片引用")
		}
		requested[key] = value
	}
	requested["revision"] = rev
	updated := r.updateWork(project, item, requested)
	if create {
		r.Status = 201
		r.Headers.Set("Location", "/api/v1/projects/"+project+"/work-items/"+item)
	}
	return r.workDetail(updated)
}
func (a *App) workDiscussionRoutes(base string) {
	a.route("GET", base+"/{itemId}/comments", false, func(r *Request) any {
		w := r.workRow(r.Params["projectId"], r.Params["itemId"], false)
		page, size := r.page()
		if !r.HTTP.URL.Query().Has("size") {
			size = 50
		}
		if focus := r.HTTP.URL.Query().Get("commentId"); focus != "" {
			c := r.one("SELECT id,created_at FROM ts_work_comment WHERE item_id=? AND id=?", w["id"], focus)
			if c == nil {
				missing()
			}
			before := r.count("SELECT COUNT(*) FROM ts_work_comment WHERE item_id=? AND (created_at<? OR (created_at=? AND id<?))", w["id"], c["created_at"], c["created_at"], c["id"])
			page = int(before)/size + 1
		}
		out := r.codeCommentViews(w, r.query(workCommentSelect+" ORDER BY c.created_at ASC,c.id ASC LIMIT ? OFFSET ?", w["id"], size, (page-1)*size))
		return paged(out, r.count("SELECT COUNT(*) FROM ts_work_comment WHERE item_id=?", w["id"]), page, size)
	})
	a.route("GET", base+"/{itemId}/comments/{commentId}", false, func(r *Request) any {
		w := r.workRow(r.Params["projectId"], r.Params["itemId"], false)
		c := r.one(workCommentSelect+" AND c.id=?", w["id"], r.Params["commentId"])
		if c == nil {
			missing()
		}
		return r.codeCommentViews(w, Rows{c})[0]
	})
	a.route("POST", base+"/{itemId}/comments", false, func(r *Request) any { return r.commentWork() })
	a.route("POST", base+"/with-attachments", false, func(r *Request) any { return r.composeWork(true) })
	a.route("PUT", base+"/{itemId}/with-attachments", false, func(r *Request) any { return r.composeWork(false) })
	a.route("POST", base+"/{itemId}/attachments", false, func(r *Request) any {
		r.multipart()
		headers := r.HTTP.MultipartForm.File["file"]
		if len(headers) != 1 {
			invalid("INVALID_REQUEST", "请上传一个附件")
		}
		f := r.attachWork(r.Params["projectId"], r.Params["itemId"], r.parameterRevision(), headers[0])
		r.Status = 201
		return attachmentView(f)
	})
	for _, kind := range []string{"download", "preview"} {
		k := kind
		a.route("GET", base+"/{itemId}/attachments/{attachmentId}/"+k, false, func(r *Request) any {
			w := r.workRow(r.Params["projectId"], r.Params["itemId"], false)
			f := r.one("SELECT * FROM ts_work_attachment WHERE item_id=? AND id=?", w["id"], r.Params["attachmentId"])
			if f == nil {
				missing()
			}
			if k == "preview" && !strings.HasPrefix(f.String("mime_type"), "image/") {
				missing()
			}
			return Download{Path: r.App.filePath(f.String("storage_key")), Name: f.String("file_name"), MIME: f.String("mime_type"), Inline: k == "preview"}
		})
	}
}

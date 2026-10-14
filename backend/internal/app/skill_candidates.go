package app

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/CHMU8/TeamSync/backend/internal/skillpack"
)

func (r *Request) workSkillVersions(project string, b Object) Rows {
	versions := Rows{}
	selected := b.Text("skillVersionId")
	if selected != "" {
		s, v := r.skillVersion(selected, false)
		if s.String("work_type") != b.Text("type") {
			invalid("SKILL_TYPE_MISMATCH", "所选 Skill 不适用于此工作项类型")
		}
		versions = append(versions, v)
	}
	policy := r.one("SELECT * FROM ts_project_skill WHERE project_id=? AND work_type=?", project, b.Text("type"))
	if policy != nil && policy.Bool("required") {
		if policy.String("version_id") == "" {
			conflict("SKILL_POLICY_UNAVAILABLE", "项目必需规范的版本不可用，请联系项目经理")
		}
		if selected != policy.String("version_id") {
			_, v := r.skillVersion(policy.String("version_id"), false)
			versions = append(versions, v)
		}
	}
	return versions
}

func (r *Request) enforceWorkSkill(project string, b Object) Rows {
	versions := r.workSkillVersions(project, b)
	for _, v := range versions {
		files := storedSkillFiles(v.String("files_json"))
		text := files["assets/output.schema.json"]
		if text == "" {
			continue
		}
		resolved, err := skillpack.ResolveSchema(text)
		if err != nil {
			conflict("SKILL_SCHEMA_UNAVAILABLE", "Skill 的校验规范不可用，请联系作者")
		}
		content := Object{}
		for k, value := range b {
			if contains([]string{"skillVersionId", "projectId", "itemId", "revision", "requestKey", "previewHash"}, k) {
				continue
			}
			if s, ok := value.(string); ok {
				value = strings.TrimSpace(s)
			}
			content[k] = value
		}
		encoded, err := json.Marshal(content)
		must(err)
		var plain any
		must(json.Unmarshal(encoded, &plain))
		if err := resolved.Validate(plain); err != nil {
			panic(Error{400, "SKILL_OUTPUT_INVALID", "内容未满足 Skill 输出规范：" + err.Error(), Object{"skillVersionId": v.String("id")}})
		}
	}
	return versions
}

func (r *Request) recordWorkSkills(w, input Object) {
	r.recordWorkSkillVersions(w, r.workSkillVersions(w.String("project_id"), input))
}
func (r *Request) recordWorkSkillVersions(w Object, versions Rows) {
	for _, v := range versions {
		r.exec("INSERT INTO ts_skill_work_receipt(id,item_id,version_id,actor_id,item_revision,created_at) VALUES(?,?,?,?,?,?)", id(), w.String("id"), v.String("id"), r.actor(), w.Int("revision"), now())
	}
}

func skillCandidateError(fn func()) (failure *Error) {
	defer func() {
		if cause := recover(); cause != nil {
			if e, ok := cause.(Error); ok && e.Status < 500 {
				failure = &e
			} else {
				panic(cause)
			}
		}
	}()
	fn()
	return nil
}

func candidateItems(b Object) Rows {
	encoded, err := json.Marshal(b["items"])
	must(err)
	var items Rows
	if json.Unmarshal(encoded, &items) != nil || len(items) < 1 || len(items) > 20 {
		invalid("SKILL_ITEMS_INVALID", "每批应包含 1—20 个候选工作项")
	}
	for _, item := range items {
		if item == nil {
			invalid("SKILL_ITEMS_INVALID", "候选工作项不能为空")
		}
	}
	return items
}

func (r *Request) previewSkillWork(project string, b Object) Object {
	r.scope(project, b.Text("subsystemId"), true)
	items := candidateItems(b)
	issues, preview, effective := Rows{}, Rows{}, Rows{}
	titles := map[string]bool{}
	for index, original := range items {
		input := Object{}
		for k, v := range original {
			input[k] = v
		}
		input["subsystemId"] = b["subsystemId"]
		if input["skillVersionId"] == nil && b["skillVersionId"] != nil {
			input["skillVersionId"] = b["skillVersionId"]
		}
		if input["priority"] == nil {
			input["priority"] = int64(2)
		}
		failure := skillCandidateError(func() {
			allowed := aiEditableFields()
			for _, k := range []string{"type", "parentId", "skillVersionId", "subsystemId"} {
				allowed[k] = true
			}
			for key := range input {
				if allowed[key] == nil {
					invalid("SKILL_ITEM_FIELD_INVALID", "候选工作项包含不支持的字段："+key)
				}
			}
			kind := input.Text("type")
			if !contains(workTypes, kind) {
				invalid("TYPE_INVALID", "请选择工作项类型")
			}
			if kind == "REQUIREMENT" && !has(r.roles(project, r.actor()), "PRODUCT", "MANAGER") {
				workDenied("只有产品或项目经理可以创建需求")
			}
			normalized := r.normalizeWork(project, input, nil)
			view := Object{"index": index, "input": input, "normalized": selected(normalized, workUpdateColumns...), "skillVersions": Rows{}}
			for _, v := range r.workSkillVersions(project, input) {
				view["skillVersions"] = append(view["skillVersions"].(Rows), versionView(v, false))
				effective = append(effective, Object{"versionId": v.String("id"), "hash": v.String("content_hash")})
			}
			preview = append(preview, view)
			title := strings.ToLower(normalized.String("title"))
			if titles[title] {
				issues = append(issues, Object{"index": index, "level": "warning", "code": "DUPLICATE_TITLE", "message": "本批次包含相同标题，请确认是否重复拆分"})
			}
			titles[title] = true
			if r.count("SELECT COUNT(*)"+workVisibility+" AND LOWER(w.title)=?", r.actor(), r.actor(), project, title) > 0 {
				issues = append(issues, Object{"index": index, "level": "warning", "code": "EXISTING_TITLE", "message": "当前可见工作项已有相同标题，请检查重复内容"})
			}
			if strings.TrimSpace(input.Text("acceptanceCriteria")) == "" {
				issues = append(issues, Object{"index": index, "level": "warning", "code": "ACCEPTANCE_MISSING", "message": "建议补充可验证的验收标准"})
			}
		})
		if failure != nil {
			issues = append(issues, Object{"index": index, "level": "error", "code": failure.Code, "message": failure.Message, "fields": failure.Fields})
		}
	}
	valid := len(preview) == len(items)
	// Bind the preview to this actor, input and current project policy.
	// This detects changed input/configuration; it is not proof of human consent.
	policies := r.query("SELECT work_type,version_id,required,revision FROM ts_project_skill WHERE project_id=? ORDER BY work_type", project)
	fingerprint, err := json.Marshal(Object{"actorId": r.actor(), "projectId": project, "body": b, "effective": effective, "policies": policies})
	must(err)
	return Object{"valid": valid, "items": preview, "issues": issues, "previewHash": secretHash(string(fingerprint)), "count": len(items), "note": "仅校验和预览，未创建工作项；内容事实与可执行性仍需用户确认。"}
}

func (r *Request) replayBrowserMutation() (Object, bool) {
	if r.AIToken != nil {
		return nil, false
	}
	b := r.body()
	key := b.Text("requestKey")
	if !regexp.MustCompile(`^[A-Za-z0-9._:-]{8,64}$`).MatchString(key) {
		invalid("AI_REQUEST_KEY_REQUIRED", "提交需要唯一 requestKey；只在重试相同操作时复用")
	}
	encoded, err := json.Marshal(b)
	must(err)
	hash := secretHash(r.HTTP.Method + " " + r.HTTP.URL.RequestURI() + "\n" + string(encoded))
	old := r.one("SELECT * FROM ts_ai_mutation WHERE actor_id=? AND request_key=?", r.actor(), key)
	if old != nil {
		if old.String("request_hash") != hash {
			conflict("AI_REQUEST_KEY_REUSED", "请求编号已用于不同操作，请生成新编号")
		}
		var response Object
		must(json.Unmarshal([]byte(old.String("response_json")), &response))
		r.checkSkillReplay(response)
		r.checkCodeReplay(response)
		r.Status = int(old.Int("response_status"))
		r.Headers.Set("Idempotency-Replayed", "true")
		return response, true
	}
	r.AIRequestKey, r.AIRequestHash = key, hash
	return nil, false
}

func (r *Request) checkSkillReplay(response Object) {
	path := r.HTTP.URL.Path
	if !strings.Contains(path, "/skills") && !strings.Contains(path, "/skill-versions") && !strings.HasSuffix(path, "/work-items/apply") {
		return
	}
	if s := asObject(response["skill"]); s != nil {
		r.skillRow(s.String("id"), false)
	}
	if sid := r.Params["skillId"]; sid != "" && r.HTTP.Method == "PUT" {
		r.skillRow(sid, true)
	}
	if vid := r.Params["versionId"]; vid != "" {
		r.skillVersion(vid, false)
	}
	if pid := r.Params["projectId"]; pid != "" {
		if strings.Contains(path, "/skills/") {
			r.manager(pid, true)
		} else {
			r.scope(pid, r.body().Text("subsystemId"), false)
		}
		if strings.HasSuffix(path, "/work-items/apply") {
			for _, item := range aiRows(response["items"]) {
				r.workRow(pid, item.String("id"), false)
			}
		}
	}
}

func (a *App) skillCandidateRoutes() {
	base := "/api/v1/projects/{projectId}/work-items/"
	for _, action := range []string{"validate", "preview"} {
		a.route("POST", base+action, false, func(r *Request) any {
			return r.previewSkillWork(r.Params["projectId"], aiCopy(r.body(), "previewHash", "requestKey"))
		})
	}
	a.route("POST", base+"apply", false, func(r *Request) any {
		if response, replayed := r.replayBrowserMutation(); replayed {
			return response
		}
		pid, b := r.Params["projectId"], r.body()
		previewInput := aiCopy(b, "previewHash", "requestKey")
		preview := r.previewSkillWork(pid, previewInput)
		if !preview.Bool("valid") {
			panic(Error{400, "SKILL_CANDIDATES_INVALID", "候选内容未通过校验，请根据预览问题修改", Object{"issues": preview["issues"]}})
		}
		if b.Text("previewHash") != preview.String("previewHash") {
			conflict("SKILL_PREVIEW_CHANGED", "输入或项目规范已变化，请重新预览再提交")
		}
		items := Rows{}
		for _, p := range preview["items"].(Rows) {
			w := r.createWork(pid, asObject(p["input"]))
			view := workSummary(w)
			view["sourceUrl"] = "/projects/" + pid + "/work-items/" + w.String("id")
			items = append(items, view)
		}
		r.Status = 201
		return Object{"items": items, "count": len(items), "requestKey": b.Text("requestKey"), "note": fmt.Sprintf("已创建 %d 个工作项；Skill 版本关联表示使用了相应规范，不证明模型执行了全部指令。", len(items))}
	})
}

package app

import (
	"encoding/base64"
	"encoding/json"
	"regexp"
	"strings"

	"github.com/CHMU8/TeamSync/backend/internal/skillpack"
)

const skillVisible = `(s.owner_id=? OR ((s.visibility='INSTANCE' OR (s.visibility='PROJECT' AND EXISTS (SELECT 1 FROM ts_project_member m WHERE m.project_id=s.project_id AND m.user_id=?))) AND EXISTS (SELECT 1 FROM ts_skill_version v WHERE v.skill_id=s.id AND v.withdrawn=FALSE)))`

func parseSkillFiles(value any) skillpack.Files {
	encoded, err := json.Marshal(value)
	must(err)
	var files skillpack.Files
	if json.Unmarshal(encoded, &files) != nil {
		invalid("SKILL_FILES_INVALID", "Skill files 应为文件路径与 UTF-8 文本的映射")
	}
	return files
}
func storedSkillFiles(text string) skillpack.Files {
	var files skillpack.Files
	must(json.Unmarshal([]byte(text), &files))
	return files
}
func encodeSkillFiles(files skillpack.Files) string {
	encoded, err := json.Marshal(files)
	must(err)
	return string(encoded)
}
func validateSkillFiles(value any) (skillpack.Files, skillpack.Metadata) {
	files := parseSkillFiles(value)
	meta, err := skillpack.Validate(files)
	if err != nil {
		invalid("SKILL_PACKAGE_INVALID", err.Error())
	}
	return files, meta
}
func (r *Request) skillRow(sid string, edit bool) Object {
	s := r.one("SELECT s.*,u.display_name AS owner_name FROM ts_skill s LEFT JOIN ts_user u ON u.id=s.owner_id WHERE s.id=? AND "+skillVisible, sid, r.actor(), r.actor())
	if s == nil {
		missing()
	}
	if edit && (s.Bool("builtin") || s.String("owner_id") != r.actor()) {
		forbidden("只有作者可以编辑自己的 Skill；内置 Skill 请复制后修改")
	}
	return s
}
func (r *Request) skillVersion(vid string, includeWithdrawn bool) (Object, Object) {
	v := r.one("SELECT * FROM ts_skill_version WHERE id=?", vid)
	if v == nil {
		missing()
	}
	s := r.skillRow(v.String("skill_id"), false)
	if v.Bool("withdrawn") && (!includeWithdrawn || s.String("owner_id") != r.actor()) {
		missing()
	}
	return s, v
}
func versionView(v Object, files bool) Object {
	out := selected(v, "id", "skill_id", "version_label", "content_hash", "release_notes", "withdrawn", "created_at")
	if files {
		out["files"] = storedSkillFiles(v.String("files_json"))
	}
	return out
}
func (r *Request) skillView(s Object) Object {
	out := selected(s, "id", "owner_id", "owner_name", "slug", "title", "description", "work_type", "visibility", "project_id", "source_version_id", "builtin", "revision", "updated_at", "created_at")
	out["canEdit"] = !s.Bool("builtin") && s.String("owner_id") == r.actor()
	out["latestVersion"] = nil
	if v := r.one("SELECT * FROM ts_skill_version WHERE skill_id=? AND withdrawn=FALSE ORDER BY created_at DESC,id DESC LIMIT 1", s.String("id")); v != nil {
		out["latestVersion"] = versionView(v, false)
	}
	out["adoptedVersionId"] = nil
	if v := r.one("SELECT version_id FROM ts_skill_adoption WHERE skill_id=? AND user_id=?", s.String("id"), r.actor()); v != nil {
		out["adoptedVersionId"] = v["version_id"]
	}
	return out
}
func (r *Request) skillDetail(sid string) Object {
	s := r.skillRow(sid, false)
	versions := Rows{}
	q := "SELECT * FROM ts_skill_version WHERE skill_id=?"
	if s.String("owner_id") != r.actor() {
		q += " AND withdrawn=FALSE"
	}
	for _, v := range r.query(q+" ORDER BY created_at DESC,id DESC", sid) {
		versions = append(versions, versionView(v, false))
	}
	out := Object{"skill": r.skillView(s), "versions": versions}
	if s.String("owner_id") == r.actor() {
		out["draftFiles"] = storedSkillFiles(s.String("draft_json"))
	}
	return out
}
func (r *Request) saveSkill(sid string) Object {
	b := r.body()
	files, meta := validateSkillFiles(b["files"])
	slug := b.Text("slug")
	if slug != meta.Name {
		invalid("SKILL_NAME_MISMATCH", "Skill 标识须与 SKILL.md 中的 name 一致")
	}
	title := required(b.Text("title"), 120, "请填写 Skill 名称")
	kind, visibility, project := b.Text("workType"), b.Text("visibility"), b.Text("projectId")
	if !contains(workTypes, kind) || !contains([]string{"PRIVATE", "PROJECT", "INSTANCE"}, visibility) {
		invalid("SKILL_FIELDS_INVALID", "请选择适用类型和共享范围")
	}
	if visibility == "PROJECT" {
		if project == "" {
			invalid("SKILL_PROJECT_REQUIRED", "项目共享需要选择项目")
		}
		r.scope(project, "", true)
	} else if project != "" {
		invalid("SKILL_PROJECT_INVALID", "只有项目共享 Skill 可以设置所属项目")
	}
	if sid == "" {
		sid = id()
		source := b.Text("sourceVersionId")
		if source != "" {
			r.skillVersion(source, false)
		}
		r.exec("INSERT INTO ts_skill(id,owner_id,slug,title,description,work_type,visibility,project_id,draft_json,source_version_id,builtin,revision,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,FALSE,0,?,?)", sid, r.actor(), slug, title, meta.Description, kind, visibility, nullable(project), encodeSkillFiles(files), nullable(source), now(), now())
		r.Status = 201
	} else {
		s := r.skillRow(sid, true)
		if s.String("slug") != slug {
			invalid("SKILL_SLUG_IMMUTABLE", "Skill 标识创建后不可修改；请复制为新 Skill")
		}
		if s.String("work_type") != kind && r.count("SELECT COUNT(*) FROM ts_skill_version WHERE skill_id=?", sid) > 0 {
			invalid("SKILL_TYPE_IMMUTABLE", "已发布 Skill 的适用类型不可修改")
		}
		if s.String("visibility") != visibility || s.String("project_id") != project {
			if r.count("SELECT COUNT(*) FROM ts_project_skill p JOIN ts_skill_version v ON v.id=p.version_id WHERE v.skill_id=?", sid) > 0 {
				conflict("SKILL_IN_USE", "Skill 已被项目配置引用，请先解除项目配置再调整共享范围")
			}
		}
		if r.exec("UPDATE ts_skill SET title=?,description=?,work_type=?,visibility=?,project_id=?,draft_json=?,revision=revision+1,updated_at=? WHERE id=? AND revision=?", title, meta.Description, kind, visibility, nullable(project), encodeSkillFiles(files), now(), sid, b.Integer("revision", 0, 1<<62)) != 1 {
			conflict("SKILL_CONFLICT", "Skill 草稿已变化，请刷新后重试")
		}
	}
	return r.skillDetail(sid)
}
func (r *Request) projectSkillSettings(project string) Object {
	r.project(project)
	items := Rows{}
	for _, kind := range workTypes {
		row := r.one("SELECT * FROM ts_project_skill WHERE project_id=? AND work_type=?", project, kind)
		view := Object{"workType": kind, "versionId": nil, "required": false, "revision": int64(0), "skill": nil, "version": nil}
		if row != nil {
			view["versionId"], view["required"], view["revision"] = row["version_id"], row.Bool("required"), row.Int("revision")
			if row.String("version_id") != "" {
				// A configured version remains discoverable even when withdrawn;
				// execution returns an actionable failure, never silently switches.
				v := r.one("SELECT * FROM ts_skill_version WHERE id=?", row.String("version_id"))
				if v != nil {
					s := r.skillRow(v.String("skill_id"), false)
					view["skill"], view["version"] = r.skillView(s), versionView(v, false)
				}
			}
		}
		items = append(items, view)
	}
	return Object{"items": items, "canManage": contains(r.roles(project, r.actor()), "MANAGER") && r.project(project).String("status") != "ARCHIVED"}
}
func (a *App) skillRoutes() {
	a.route("POST", "/api/v1/skill-packages/inspect", false, func(r *Request) any {
		b := r.body()
		var files skillpack.Files
		if b["archive"] != nil {
			raw := b.Text("archive")
			if len(raw) > (skillpack.MaxBytes+65536)*4/3+8 {
				invalid("SKILL_PACKAGE_TOO_LARGE", "ZIP 包超过大小限制")
			}
			data, err := base64.StdEncoding.DecodeString(raw)
			if err != nil {
				invalid("SKILL_PACKAGE_INVALID", "ZIP 内容格式不正确")
			}
			files, err = skillpack.Unzip(data)
			if err != nil {
				invalid("SKILL_PACKAGE_INVALID", err.Error())
			}
		} else {
			files = parseSkillFiles(b["files"])
		}
		meta, err := skillpack.Validate(files)
		if err != nil {
			invalid("SKILL_PACKAGE_INVALID", err.Error())
		}
		return Object{"files": files, "metadata": meta, "contentHash": skillpack.Hash(files)}
	})
	a.route("GET", "/api/v1/skills", false, func(r *Request) any {
		page, size := r.page()
		where, args := " WHERE "+skillVisible, []any{r.actor(), r.actor()}
		switch r.HTTP.URL.Query().Get("scope") {
		case "mine":
			where += " AND (s.owner_id=? OR EXISTS (SELECT 1 FROM ts_skill_adoption x WHERE x.skill_id=s.id AND x.user_id=?))"
			args = append(args, r.actor(), r.actor())
		case "shared":
			where += " AND s.visibility<>'PRIVATE' AND s.builtin=FALSE AND EXISTS (SELECT 1 FROM ts_skill_version v WHERE v.skill_id=s.id AND v.withdrawn=FALSE)"
		case "builtin":
			where += " AND s.builtin=TRUE"
		case "", "all":
		default:
			invalid("SKILL_SCOPE_INVALID", "Skill 筛选范围不正确")
		}
		if kind := r.HTTP.URL.Query().Get("workType"); kind != "" {
			if !contains(workTypes, kind) {
				invalid("TYPE_INVALID", "适用类型不正确")
			}
			where += " AND s.work_type=?"
			args = append(args, kind)
		}
		if q := trim(r.HTTP.URL.Query().Get("q"), 120); q != "" {
			where += " AND (LOWER(s.title) LIKE ? OR LOWER(s.description) LIKE ? OR LOWER(s.slug) LIKE ?)"
			for range 3 {
				args = append(args, "%"+strings.ToLower(q)+"%")
			}
		}
		total := r.count("SELECT COUNT(*) FROM ts_skill s"+where, args...)
		items := Rows{}
		for _, s := range r.query("SELECT s.*,u.display_name AS owner_name FROM ts_skill s LEFT JOIN ts_user u ON u.id=s.owner_id"+where+" ORDER BY s.updated_at DESC,s.id LIMIT ? OFFSET ?", append(args, size, (page-1)*size)...) {
			items = append(items, r.skillView(s))
		}
		return paged(items, total, page, size)
	})
	a.route("POST", "/api/v1/skills", false, func(r *Request) any { return r.saveSkill("") })
	a.route("GET", "/api/v1/skills/{skillId}", false, func(r *Request) any { return r.skillDetail(r.Params["skillId"]) })
	a.route("PUT", "/api/v1/skills/{skillId}", false, func(r *Request) any { return r.saveSkill(r.Params["skillId"]) })
	a.route("POST", "/api/v1/skills/{skillId}/versions", false, func(r *Request) any {
		sid := r.Params["skillId"]
		s := r.skillRow(sid, true)
		b := r.body()
		revision(s, b.Integer("revision", 0, 1<<62), "SKILL_CONFLICT", "草稿已变化，请刷新后重试")
		label := b.Text("versionLabel")
		if !regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(?:-[a-zA-Z0-9.-]+)?$`).MatchString(label) || len(label) > 32 {
			invalid("SKILL_VERSION_INVALID", "版本应使用 1.0.0 等格式，最多 32 字符")
		}
		if r.count("SELECT COUNT(*) FROM ts_skill_version WHERE skill_id=? AND version_label=?", sid, label) > 0 {
			conflict("SKILL_VERSION_EXISTS", "此版本已存在，已发布版本不可覆盖")
		}
		files := storedSkillFiles(s.String("draft_json"))
		if _, err := skillpack.Validate(files); err != nil {
			invalid("SKILL_PACKAGE_INVALID", err.Error())
		}
		r.exec("INSERT INTO ts_skill_version(id,skill_id,version_label,files_json,content_hash,release_notes,withdrawn,created_at) VALUES(?,?,?,?,?,?,FALSE,?)", id(), sid, label, s.String("draft_json"), skillpack.Hash(files), trim(b.Text("releaseNotes"), 2000), now())
		r.exec("UPDATE ts_skill SET revision=revision+1,updated_at=? WHERE id=?", now(), sid)
		r.Status = 201
		return r.skillDetail(sid)
	})
	a.route("GET", "/api/v1/skill-versions/{versionId}", false, func(r *Request) any {
		s, v := r.skillVersion(r.Params["versionId"], true)
		return Object{"skill": r.skillView(s), "version": versionView(v, true)}
	})
	a.route("GET", "/api/v1/skill-versions/{versionId}/download", false, func(r *Request) any {
		s, v := r.skillVersion(r.Params["versionId"], false)
		data, err := skillpack.Zip(s.String("slug"), storedSkillFiles(v.String("files_json")))
		must(err)
		return Download{Data: data, Name: s.String("slug") + "-" + v.String("version_label") + ".zip", MIME: "application/zip"}
	})
	a.route("POST", "/api/v1/skill-versions/{versionId}/withdraw", false, func(r *Request) any {
		s, v := r.skillVersion(r.Params["versionId"], true)
		r.skillRow(s.String("id"), true)
		if r.count("SELECT COUNT(*) FROM ts_project_skill WHERE version_id=?", v.String("id")) > 0 {
			conflict("SKILL_VERSION_IN_USE", "版本已被项目配置引用，请先解除引用再下架")
		}
		r.exec("UPDATE ts_skill_version SET withdrawn=TRUE WHERE id=?", v.String("id"))
		return r.skillDetail(s.String("id"))
	})
	a.route("POST", "/api/v1/skill-versions/{versionId}/adopt", false, func(r *Request) any {
		s, v := r.skillVersion(r.Params["versionId"], false)
		r.exec("DELETE FROM ts_skill_adoption WHERE user_id=? AND skill_id=?", r.actor(), s.String("id"))
		r.exec("INSERT INTO ts_skill_adoption(user_id,skill_id,version_id,updated_at) VALUES(?,?,?,?)", r.actor(), s.String("id"), v.String("id"), now())
		return r.skillDetail(s.String("id"))
	})
	a.route("GET", "/api/v1/projects/{projectId}/skills", false, func(r *Request) any { return r.projectSkillSettings(r.Params["projectId"]) })
	a.route("PUT", "/api/v1/projects/{projectId}/skills/{workType}", false, func(r *Request) any {
		pid, kind := r.Params["projectId"], r.Params["workType"]
		r.manager(pid, true)
		if !contains(workTypes, kind) {
			invalid("TYPE_INVALID", "适用类型不正确")
		}
		b := r.body()
		vid, required := b.Text("versionId"), b.Boolean("required")
		if required && vid == "" {
			invalid("SKILL_VERSION_REQUIRED", "必需规范需要指定固定版本")
		}
		if vid != "" {
			s, v := r.skillVersion(vid, false)
			if s.String("work_type") != kind || (s.String("visibility") != "INSTANCE" && !(s.String("visibility") == "PROJECT" && s.String("project_id") == pid)) {
				invalid("SKILL_BINDING_INVALID", "项目规范须为相同类型的实例共享或本项目共享 Skill")
			}
			if required && storedSkillFiles(v.String("files_json"))["assets/output.schema.json"] == "" {
				invalid("SKILL_SCHEMA_REQUIRED", "必需规范需要提供输出 Schema")
			}
		}
		old := r.one("SELECT * FROM ts_project_skill WHERE project_id=? AND work_type=?", pid, kind)
		rev := b.Integer("revision", 0, 1<<62)
		if old == nil {
			if rev != 0 {
				conflict("SKILL_BINDING_CONFLICT", "项目配置已变化，请刷新")
			}
			r.exec("INSERT INTO ts_project_skill(project_id,work_type,version_id,required,revision,updated_at) VALUES(?,?,?,?,1,?)", pid, kind, nullable(vid), required, now())
		} else if r.exec("UPDATE ts_project_skill SET version_id=?,required=?,revision=revision+1,updated_at=? WHERE project_id=? AND work_type=? AND revision=?", nullable(vid), required, now(), pid, kind, rev) != 1 {
			conflict("SKILL_BINDING_CONFLICT", "项目配置已变化，请刷新")
		}
		r.audit(pid, "SKILL_CONFIGURED", kind)
		return r.projectSkillSettings(pid)
	})
	a.skillCandidateRoutes()
}

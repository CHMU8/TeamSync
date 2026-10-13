package app

import (
	"strings"
	"time"
)

// LIKE treats the user's input literally, including percent and underscore.
func searchPattern(value string) string {
	value = required(value, 120, "请填写搜索关键词（最多 120 个字符）")
	return "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(strings.ToLower(value)) + "%"
}

func (r *Request) filterScope(query string, args []any, alias, project string) (string, []any) {
	values := r.HTTP.URL.Query()
	if !values.Has("subsystemId") {
		return query, args
	}
	if project == "" {
		invalid("PROJECT_REQUIRED", "按子系统筛选时请先选择项目")
	}
	sid := values.Get("subsystemId")
	if sid == "PUBLIC" {
		sid = ""
	}
	r.scope(project, sid, false)
	if sid == "" {
		return query + " AND " + alias + ".subsystem_id IS NULL", args
	}
	return query + " AND " + alias + ".subsystem_id=?", append(args, sid)
}

func (r *Request) filterWork(query string, args []any) (string, []any) {
	values := r.HTTP.URL.Query()
	for _, f := range []struct{ Name, Column string }{{"type", "type"}, {"status", "status"}, {"ownerId", "owner_id"}, {"targetVersion", "target_version"}} {
		if v := values.Get(f.Name); v != "" {
			if f.Name == "type" && !contains(workTypes, v) {
				invalid("TYPE_INVALID", "工作项类型不正确")
			}
			query += " AND w." + f.Column + "=?"
			args = append(args, v)
		}
	}
	if text := strings.TrimSpace(values.Get("q")); text != "" {
		if number, ok := workNumberSearch(text); ok {
			query += " AND w.work_number=?"
			args = append(args, number)
		} else {
			query += " AND LOWER(CONCAT(w.work_number,' ',w.item_key,' ',w.title,' ',w.description)) LIKE ? ESCAPE '!'"
			args = append(args, searchPattern(text))
		}
	}
	switch values.Get("state") {
	case "", "all":
	case "active":
		query += " AND w.status NOT IN ('DONE','CLOSED','CANCELLED','WONT_FIX')"
	case "finished":
		query += " AND w.status IN ('DONE','CLOSED','CANCELLED','WONT_FIX')"
	default:
		invalid("WORK_STATE_INVALID", "工作完成情况不正确")
	}
	if values.Get("risk") == "blocked" {
		query += " AND w.blocked=TRUE"
	}
	if values.Get("risk") == "overdue" {
		query += " AND w.target_date<? AND w.status NOT IN ('DONE','CLOSED','CANCELLED','WONT_FIX')"
		args = append(args, time.Now().Format("2006-01-02"))
	}
	return query, args
}

func (r *Request) documentSearchParts() (string, string) {
	manager := `EXISTS (SELECT 1 FROM ts_project_role dr WHERE dr.project_id=d.project_id AND dr.user_id=pm.user_id AND dr.role_code='MANAGER')`
	if r.administrator() {
		manager = "FALSE"
		if r.administratorHasRole("MANAGER") {
			manager = "TRUE"
		}
	}
	editor := "(d.author_id=pm.user_id OR " + manager + ")"
	fields := "CASE WHEN " + editor + " THEN d.title ELSE v.title END AS title, CASE WHEN " + editor + " THEN d.summary ELSE v.summary END AS summary, CASE WHEN " + editor + " THEN d.draft_body ELSE v.body END AS body"
	query := ` FROM ts_document d JOIN ts_project_member pm ON pm.project_id=d.project_id AND pm.user_id=? JOIN ts_project p ON p.id=d.project_id LEFT JOIN ts_subsystem s ON s.project_id=d.project_id AND s.id=d.subsystem_id LEFT JOIN ts_subsystem_member sm ON sm.project_id=d.project_id AND sm.subsystem_id=d.subsystem_id AND sm.user_id=? LEFT JOIN ts_document_version v ON v.document_id=d.id AND v.id=d.current_version_id WHERE (d.subsystem_id IS NULL OR s.restricted=FALSE OR sm.user_id IS NOT NULL) AND (d.current_version_id IS NOT NULL OR ` + editor + `)`
	return fields, query
}

func (r *Request) documentListQuery(project string) (string, []any) {
	fields, query := r.documentSearchParts()
	query = " FROM (SELECT d.*, " + strings.ReplaceAll(strings.ReplaceAll(fields, " AS title", " AS visible_title"), " AS summary", " AS visible_summary") + query + " AND d.project_id=?) d WHERE TRUE"
	args := []any{r.actor(), r.actor(), project}
	query, args = r.filterScope(query, args, "d", project)
	values := r.HTTP.URL.Query()
	if kind := values.Get("type"); kind != "" {
		if !contains([]string{"PROTOTYPE", "UI", "MARKDOWN", "API"}, kind) {
			invalid("DOCUMENT_TYPE_INVALID", "资料类型不正确")
		}
		query += " AND d.type=?"
		args = append(args, kind)
	}
	if values.Get("state") == "published" {
		query += " AND d.current_version_id IS NOT NULL"
	}
	if values.Get("state") == "draft" {
		query += " AND d.current_version_id IS NULL"
	}
	if text := strings.TrimSpace(values.Get("q")); text != "" {
		query += " AND LOWER(CONCAT(d.visible_title,' ',COALESCE(d.visible_summary,''),' ',COALESCE(d.body,''))) LIKE ? ESCAPE '!'"
		args = append(args, searchPattern(text))
	}
	return query, args
}

func (a *App) searchRoutes() {
	a.route("GET", "/api/v1/search", false, func(r *Request) any {
		values := r.HTTP.URL.Query()
		pattern := searchPattern(values.Get("q"))
		kind := values.Get("kind")
		if kind == "" {
			kind = "ALL"
		}
		if !contains([]string{"ALL", "WORK", "DOCUMENT", "PROJECT", "RELEASE"}, kind) {
			invalid("SEARCH_KIND_INVALID", "搜索类型不正确")
		}
		project := values.Get("projectId")
		if project != "" {
			r.project(project)
		}
		queries, args := []string{}, []any{}
		if kind == "ALL" || kind == "WORK" {
			q := strings.Replace(workVisibility, " WHERE w.project_id=? AND ", " WHERE ", 1)
			x := []any{r.actor(), r.actor()}
			if project != "" {
				q += " AND w.project_id=?"
				x = append(x, project)
			}
			q, x = r.filterScope(q, x, "w", project)
			if number, ok := workNumberSearch(values.Get("q")); ok {
				q += " AND w.work_number=?"
				x = append(x, number)
			} else {
				q += " AND LOWER(CONCAT(w.work_number,' ',w.item_key,' ',w.title,' ',w.description,' ',COALESCE(w.steps_to_reproduce,''),' ',COALESCE(w.fix_summary,''))) LIKE ? ESCAPE '!'"
				x = append(x, pattern)
			}
			queries = append(queries, "SELECT 'WORK' AS kind,w.id,w.project_id,w.subsystem_id,w.item_key AS item_key,w.work_number,w.type,w.title,w.description AS summary,w.status,w.updated_at"+q)
			args = append(args, x...)
		}
		if kind == "ALL" || kind == "DOCUMENT" {
			fields, q := r.documentSearchParts()
			x := []any{r.actor(), r.actor()}
			if project != "" {
				q += " AND d.project_id=?"
				x = append(x, project)
			}
			q, x = r.filterScope(q, x, "d", project)
			inner := "SELECT d.id,d.project_id,d.subsystem_id,d.type,d.updated_at,d.current_version_id," + fields + q
			queries = append(queries, "SELECT 'DOCUMENT' AS kind,id,project_id,subsystem_id,'' AS item_key,NULL AS work_number,type,title,summary,CASE WHEN current_version_id IS NULL THEN 'DRAFT' ELSE 'PUBLISHED' END AS status,updated_at FROM ("+inner+") ds WHERE LOWER(CONCAT(title,' ',COALESCE(summary,''),' ',COALESCE(body,''))) LIKE ? ESCAPE '!'")
			args = append(args, x...)
			args = append(args, pattern)
		}
		if (kind == "ALL" || kind == "PROJECT") && !values.Has("subsystemId") {
			q := "SELECT 'PROJECT' AS kind,p.id,p.id AS project_id,NULL AS subsystem_id,p.project_key AS item_key,NULL AS work_number,'PROJECT' AS type,p.name AS title,p.description AS summary,p.status,p.created_at AS updated_at FROM ts_project p JOIN ts_project_member pm ON pm.project_id=p.id AND pm.user_id=? WHERE LOWER(CONCAT(p.project_key,' ',p.name,' ',p.description)) LIKE ? ESCAPE '!'"
			x := []any{r.actor(), pattern}
			if project != "" {
				q += " AND p.id=?"
				x = append(x, project)
			}
			queries = append(queries, q)
			args = append(args, x...)
		}
		if (kind == "ALL" || kind == "RELEASE") && !values.Has("subsystemId") {
			q := "SELECT 'RELEASE' AS kind,re.id,re.project_id,NULL AS subsystem_id,re.version_label AS item_key,NULL AS work_number,'RELEASE' AS type,re.title,re.description AS summary,re.status,re.updated_at FROM ts_release re JOIN ts_project_member pm ON pm.project_id=re.project_id AND pm.user_id=? LEFT JOIN ts_release_publication pub ON pub.release_id=re.id WHERE LOWER(CONCAT(re.version_label,' ',re.title,' ',re.description,' ',COALESCE(pub.release_notes,re.release_notes))) LIKE ? ESCAPE '!'"
			x := []any{r.actor(), pattern}
			if project != "" {
				q += " AND re.project_id=?"
				x = append(x, project)
			}
			queries = append(queries, q)
			args = append(args, x...)
		}
		page, size := r.page()
		if len(queries) == 0 {
			return paged(Rows{}, 0, page, size)
		}
		q := " FROM (" + strings.Join(queries, " UNION ALL ") + ") hits"
		total := r.count("SELECT COUNT(*)"+q, args...)
		out := Rows{}
		for _, row := range r.query("SELECT *"+q+" ORDER BY updated_at DESC,kind ASC,id ASC LIMIT ? OFFSET ?", append(args, size, (page-1)*size)...) {
			view := selected(row, "kind", "id", "project_id", "subsystem_id", "item_key", "work_number", "type", "title", "summary", "status", "updated_at")
			text := []rune(row.String("summary"))
			if len(text) > 140 {
				text = append(text[:140], []rune("…")...)
			}
			view["summary"] = string(text)
			out = append(out, view)
		}
		return paged(out, total, page, size)
	})
}

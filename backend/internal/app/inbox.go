package app

func (r *Request) inboxScope(kind string) (string, []any, string, []string) {
	user := r.actor()
	switch kind {
	case "notifications", "todos":
		table, alias := "ts_notification", "n"
		fields := []string{"id", "project_id", "project_key", "document_id", "document_title", "version_id", "version_label", "comment_id", "event_type", "created_at", "read_at"}
		if kind == "todos" {
			table, alias = "ts_todo", "t"
			fields = []string{"id", "project_id", "project_key", "document_id", "document_title", "version_id", "version_label", "comment_id", "kind", "status", "created_at", "completed_at"}
		}
		q := " FROM " + table + " " + alias + " JOIN ts_document d ON d.id=" + alias + ".document_id AND d.project_id=" + alias + ".project_id JOIN ts_project p ON p.id=" + alias + ".project_id JOIN ts_document_version v ON v.id=" + alias + ".version_id AND v.document_id=d.id JOIN ts_project_member pm ON pm.project_id=d.project_id AND pm.user_id=? LEFT JOIN ts_subsystem s ON s.project_id=d.project_id AND s.id=d.subsystem_id LEFT JOIN ts_subsystem_member sm ON sm.project_id=d.project_id AND sm.subsystem_id=d.subsystem_id AND sm.user_id=? WHERE " + alias + ".user_id=? AND (d.subsystem_id IS NULL OR s.restricted=FALSE OR sm.user_id IS NOT NULL)"
		return q, []any{user, user, user}, alias + ".*,p.project_key,v.title AS document_title,v.version_label", fields
	case "project-notifications":
		return " FROM ts_project_join_notification n JOIN ts_project_join_request j ON j.id=n.request_id AND j.project_id=n.project_id JOIN ts_project p ON p.id=n.project_id LEFT JOIN ts_project_member pm ON pm.project_id=n.project_id AND pm.user_id=? WHERE n.user_id=? AND (j.user_id=? OR (pm.user_id IS NOT NULL AND " + r.managerRolePredicate("n.project_id", "pm.user_id") + "))", []any{user, user, user}, "n.*,p.project_key,p.name AS project_name,j.status AS request_status", []string{"id", "request_id", "project_id", "project_key", "project_name", "request_status", "event_type", "created_at", "read_at"}
	case "work-notifications":
		return ` FROM ts_work_notification n JOIN ts_work_item w ON w.id=n.item_id AND w.project_id=n.project_id JOIN ts_project p ON p.id=n.project_id JOIN ts_project_member pm ON pm.project_id=w.project_id AND pm.user_id=? LEFT JOIN ts_subsystem s ON s.project_id=w.project_id AND s.id=w.subsystem_id LEFT JOIN ts_subsystem_member sm ON sm.project_id=w.project_id AND sm.subsystem_id=w.subsystem_id AND sm.user_id=? WHERE n.user_id=? AND (w.subsystem_id IS NULL OR s.restricted=FALSE OR sm.user_id IS NOT NULL)`, []any{user, user, user}, "n.*,p.project_key,w.item_key,w.work_number,w.title AS item_title,w.type AS item_type", []string{"id", "project_id", "project_key", "item_id", "item_key", "work_number", "item_title", "item_type", "event_type", "created_at", "read_at"}
	default:
		return " FROM ts_schedule_notification n JOIN ts_project p ON p.id=n.project_id JOIN ts_project_member pm ON pm.project_id=n.project_id AND pm.user_id=? WHERE n.user_id=?", []any{user, user}, "n.*,p.project_key", []string{"id", "project_id", "project_key", "version_no", "created_at", "read_at"}
	}
}
func (r *Request) inboxCount(kind, extra string) int64 {
	q, args, _, _ := r.inboxScope(kind)
	return r.count("SELECT COUNT(*)"+q+extra, args...)
}
func (r *Request) documentNotification(user, project, document, version, comment, event, source string, todo bool) {
	if user == r.actor() {
		return
	}
	if todo {
		r.exec("INSERT INTO ts_todo(id,user_id,project_id,document_id,version_id,comment_id,kind,source_id,status,created_at) VALUES(?,?,?,?,?,?,?,?,'OPEN',?)", id(), user, project, document, version, nullable(comment), event, source, now())
	} else {
		r.exec("INSERT INTO ts_notification(id,user_id,project_id,document_id,version_id,comment_id,event_type,source_id,created_at) VALUES(?,?,?,?,?,?,?,?,?)", id(), user, project, document, version, nullable(comment), event, source, now())
	}
}
func (r *Request) workNotification(user, project, item, event, source string) {
	if user == "" || user == r.actor() {
		return
	}
	if r.count("SELECT COUNT(*) FROM ts_work_notification WHERE user_id=? AND item_id=? AND event_type=? AND source_id=?", user, item, event, source) > 0 {
		return
	}
	r.exec("INSERT INTO ts_work_notification(id,user_id,project_id,item_id,event_type,source_id,created_at) VALUES(?,?,?,?,?,?,?)", id(), user, project, item, event, source, now())
}
func (a *App) inboxRoutes() {
	a.route("GET", "/api/v1/inbox/counts", false, func(r *Request) any {
		return Object{"unreadNotifications": r.inboxCount("notifications", " AND n.read_at IS NULL"), "openTodos": r.inboxCount("todos", " AND t.status='OPEN'"), "unreadWorkNotifications": r.inboxCount("work-notifications", " AND n.read_at IS NULL"), "unreadScheduleNotifications": r.inboxCount("schedule-notifications", " AND n.read_at IS NULL"), "unreadProjectNotifications": r.inboxCount("project-notifications", " AND n.read_at IS NULL")}
	})
	for _, kind := range []string{"notifications", "todos", "work-notifications", "schedule-notifications", "project-notifications"} {
		k := kind
		a.route("GET", "/api/v1/inbox/"+k, false, func(r *Request) any {
			q, args, selectFields, fields := r.inboxScope(k)
			alias := "n"
			if k == "todos" {
				alias = "t"
				if r.HTTP.URL.Query().Has("status") {
					status := r.HTTP.URL.Query().Get("status")
					if !contains([]string{"OPEN", "DONE", "CANCELLED"}, status) {
						missing()
					}
					q += " AND t.status=?"
					args = append(args, status)
				}
				for _, field := range []string{"documentId", "versionId"} {
					if value := r.HTTP.URL.Query().Get(field); value != "" {
						column := "document_id"
						if field == "versionId" {
							column = "version_id"
						}
						q += " AND t." + column + "=?"
						args = append(args, value)
					}
				}
				if kind := r.HTTP.URL.Query().Get("kind"); kind != "" {
					if !contains([]string{"VERSION_CONFIRM", "MENTION"}, kind) {
						invalid("TODO_KIND_INVALID", "请选择有效的资料待办类型")
					}
					q += " AND t.kind=?"
					args = append(args, kind)
				}
			} else {
				switch r.HTTP.URL.Query().Get("readState") {
				case "", "all":
				case "unread":
					q += " AND n.read_at IS NULL"
				case "read":
					q += " AND n.read_at IS NOT NULL"
				default:
					invalid("INVALID_READ_STATE", "请选择全部、未读或已读通知")
				}
			}
			if project := r.HTTP.URL.Query().Get("projectId"); project != "" {
				if k != "project-notifications" {
					r.project(project)
				}
				q += " AND " + alias + ".project_id=?"
				args = append(args, project)
			}
			page, size := r.page()
			total := r.count("SELECT COUNT(*)"+q, args...)
			args = append(args, size, (page-1)*size)
			out := Rows{}
			for _, row := range r.query("SELECT "+selectFields+q+" ORDER BY "+alias+".created_at DESC,"+alias+".id DESC LIMIT ? OFFSET ?", args...) {
				out = append(out, selected(row, fields...))
			}
			return paged(out, total, page, size)
		})
		if k != "todos" {
			a.route("POST", "/api/v1/inbox/"+k+"/read-batch", false, func(r *Request) any {
				ids := unique(r.body().Strings("ids"))
				if len(ids) == 0 || len(ids) > 100 {
					invalid("INVALID_BATCH_SIZE", "每次请选择 1 至 100 条通知")
				}
				q, args, _, _ := r.inboxScope(k)
				// Validate the entire selection before changing any read state.
				for _, notificationID := range ids {
					if r.one("SELECT n.id"+q+" AND n.id=?", append(append([]any{}, args...), notificationID)...) == nil {
						missing()
					}
				}
				table := "ts_notification"
				if k == "work-notifications" {
					table = "ts_work_notification"
				} else if k == "schedule-notifications" {
					table = "ts_schedule_notification"
				} else if k == "project-notifications" {
					table = "ts_project_join_notification"
				}
				changed := int64(0)
				for _, notificationID := range ids {
					changed += r.exec("UPDATE "+table+" SET read_at=? WHERE id=? AND user_id=? AND read_at IS NULL", now(), notificationID, r.actor())
				}
				return Object{"updated": changed}
			})
		}
		suffix := "read"
		if k == "todos" {
			suffix = "complete"
		}
		a.route("POST", "/api/v1/inbox/"+k+"/{id}/"+suffix, false, func(r *Request) any {
			q, args, _, _ := r.inboxScope(k)
			alias, table := "n", "ts_notification"
			switch k {
			case "todos":
				alias, table = "t", "ts_todo"
			case "work-notifications":
				table = "ts_work_notification"
			case "schedule-notifications":
				table = "ts_schedule_notification"
			case "project-notifications":
				table = "ts_project_join_notification"
			}
			args = append(args, r.Params["id"])
			if r.one("SELECT "+alias+".id"+q+" AND "+alias+".id=?", args...) == nil {
				missing()
			}
			if k == "todos" {
				r.exec("UPDATE ts_todo SET status='DONE',completed_at=? WHERE id=? AND user_id=? AND status='OPEN'", now(), r.Params["id"], r.actor())
			} else {
				r.exec("UPDATE "+table+" SET read_at=? WHERE id=? AND user_id=? AND read_at IS NULL", now(), r.Params["id"], r.actor())
			}
			r.Status = 204
			return nil
		})
	}
}

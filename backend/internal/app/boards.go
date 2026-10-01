package app

import "time"

func (r *Request) visibleWork(project string) Rows {
	return r.query("SELECT w.*"+workVisibility+" ORDER BY w.priority ASC,w.updated_at DESC,w.id ASC", r.actor(), r.actor(), project)
}
func workStats(items Rows) (int, int, int) {
	bugs, blocked, overdue := 0, 0, 0
	today := time.Now().Format("2006-01-02")
	for _, w := range items {
		if contains(terminal, w.String("status")) {
			continue
		}
		if w.String("type") == "BUG" {
			bugs++
		}
		if w.Bool("blocked") {
			blocked++
		}
		if w.String("target_date") != "" && w.String("target_date") < today {
			overdue++
		}
	}
	return bugs, blocked, overdue
}
func boardColumn(status string) string {
	switch status {
	case "IN_PROGRESS", "FIXING":
		return "IN_PROGRESS"
	case "IN_ACCEPTANCE", "VERIFYING", "READY_TO_DEPLOY":
		return "REVIEW"
	case "DONE", "CLOSED", "CANCELLED", "WONT_FIX":
		return "DONE"
	default:
		return "BACKLOG"
	}
}
func (a *App) boardRoutes() {
	a.route("GET", "/api/v1/boards/projects", false, func(r *Request) any {
		page, size := r.page()
		out := Rows{}
		for _, p := range r.query("SELECT p.* FROM ts_project p JOIN ts_project_member m ON m.project_id=p.id WHERE m.user_id=? ORDER BY p.priority ASC,p.created_at DESC,p.id ASC LIMIT ? OFFSET ?", r.actor(), size, (page-1)*size) {
			pid := p.String("id")
			owner := r.one("SELECT u.display_name FROM ts_project_member m JOIN ts_user u ON u.id=m.user_id WHERE m.project_id=? AND m.user_id=?", pid, p.String("owner_id"))
			ownerName := "未指定"
			if owner != nil {
				ownerName = owner.String("display_name")
			}
			items := r.visibleWork(pid)
			parents := map[string]bool{}
			for _, w := range items {
				if w.String("parent_id") != "" && !contains([]string{"CANCELLED", "WONT_FIX"}, w.String("status")) {
					parents[w.String("parent_id")] = true
				}
			}
			completed, leaves := 0, 0
			for _, w := range items {
				if w.String("type") == "TASK" && w.String("status") != "CANCELLED" && !parents[w.String("id")] {
					leaves++
					if w.String("status") == "DONE" {
						completed++
					}
				}
			}
			bugs, blocked, overdue := workStats(items)
			out = append(out, Object{"project": r.projectView(p), "ownerName": ownerName, "canManage": contains(r.roles(pid, r.actor()), "MANAGER"), "completedLeafTasks": completed, "effectiveLeafTasks": leaves, "openBugs": bugs, "blockedItems": blocked, "overdueItems": overdue, "scheduled": r.plan(pid).Int("published_version") > 0})
		}
		return paged(out, r.count("SELECT COUNT(*) FROM ts_project_member WHERE user_id=?", r.actor()), page, size)
	})
	a.route("GET", "/api/v1/boards/projects/{projectId}/work-items", false, func(r *Request) any {
		pid := r.Params["projectId"]
		p := r.project(pid)
		roles := r.roles(pid, r.actor())
		values := r.HTTP.URL.Query()
		backlog, inProgress, review, done := Rows{}, Rows{}, Rows{}, Rows{}
		filtered := Rows{}
		for _, w := range r.visibleWork(pid) {
			if kind := values.Get("type"); kind != "" && kind != w.String("type") {
				continue
			}
			if subsystem := values.Get("subsystemId"); subsystem != "" && ((subsystem == "PUBLIC" && w["subsystem_id"] != nil) || (subsystem != "PUBLIC" && subsystem != w.String("subsystem_id"))) {
				continue
			}
			if owner := values.Get("ownerId"); owner != "" && owner != w.String("owner_id") {
				continue
			}
			if version := values.Get("targetVersion"); version != "" && version != w.String("target_version") {
				continue
			}
			card := selected(w, "id", "item_key", "type", "title", "status", "priority", "severity", "subsystem_id", "owner_id", "target_version", "target_date", "blocked", "revision")
			column := boardColumn(w.String("status"))
			card["column"] = column
			transitions := []string{}
			if p.String("status") != "ARCHIVED" {
				transitions = allowedTransitions(r.actor(), w, roles)
			}
			card["allowedTransitions"] = transitions
			switch column {
			case "BACKLOG":
				backlog = append(backlog, card)
			case "IN_PROGRESS":
				inProgress = append(inProgress, card)
			case "REVIEW":
				review = append(review, card)
			default:
				done = append(done, card)
			}
			filtered = append(filtered, w)
		}
		bugs, blocked, overdue := workStats(filtered)
		return Object{"projectId": pid, "projectKey": p["project_key"], "projectName": p["name"], "backlog": backlog, "inProgress": inProgress, "review": review, "done": done, "openBugs": bugs, "blockedItems": blocked, "overdueItems": overdue}
	})
}

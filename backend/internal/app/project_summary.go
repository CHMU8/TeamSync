package app

func workMetrics(items Rows) Object {
	parents, seen := map[string]bool{}, map[string]bool{}
	for _, w := range items {
		if w.String("parent_id") != "" && !contains([]string{"CANCELLED", "WONT_FIX"}, w.String("status")) {
			parents[w.String("parent_id")] = true
		}
	}
	completed, leaves := 0, 0
	uniqueItems := Rows{}
	for _, w := range items {
		if seen[w.String("id")] {
			continue
		}
		seen[w.String("id")] = true
		uniqueItems = append(uniqueItems, w)
		if w.String("type") == "TASK" && w.String("status") != "CANCELLED" && !parents[w.String("id")] {
			leaves++
			if w.String("status") == "DONE" {
				completed++
			}
		}
	}
	bugs, blocked, overdue := workStats(uniqueItems)
	return Object{"completedLeafTasks": completed, "effectiveLeafTasks": leaves, "openBugs": bugs, "blockedItems": blocked, "overdueItems": overdue}
}

// Traverse only IDs internally. Names, counts and work are returned solely for
// projects where the current user remains a member, even across hidden parents.
func (r *Request) rollupProjects(project string, descendants bool) Rows {
	root := r.project(project)
	if !descendants {
		return Rows{root}
	}
	children := map[string][]string{}
	for _, row := range r.query("SELECT id,parent_id FROM ts_project ORDER BY id") {
		children[row.String("parent_id")] = append(children[row.String("parent_id")], row.String("id"))
	}
	visible := map[string]Object{}
	for _, p := range r.query("SELECT p.* FROM ts_project p JOIN ts_project_member m ON m.project_id=p.id WHERE m.user_id=?", r.actor()) {
		visible[p.String("id")] = p
	}
	queue, seen, out := []string{project}, map[string]bool{}, Rows{}
	for len(queue) > 0 {
		pid := queue[0]
		queue = queue[1:]
		if seen[pid] {
			continue
		}
		seen[pid] = true
		if p := visible[pid]; p != nil {
			out = append(out, p)
		}
		queue = append(queue, children[pid]...)
	}
	return out
}

func (r *Request) projectRollup(project string, descendants bool) Object {
	items, projects := Rows{}, Rows{}
	for _, p := range r.rollupProjects(project, descendants) {
		work := r.visibleWork(p.String("id"))
		items = append(items, work...)
		view := workMetrics(work)
		view["projectId"] = p["id"]
		view["projectName"] = p["name"]
		view["projectKey"] = p["project_key"]
		projects = append(projects, view)
	}
	result := workMetrics(items)
	result["projects"] = projects
	result["projectCount"] = len(projects)
	result["scope"] = "self"
	if descendants {
		result["scope"] = "descendants"
	}
	return result
}

func (r *Request) includeDescendants() bool {
	value := r.HTTP.URL.Query().Get("scope")
	if !contains([]string{"", "self", "descendants"}, value) {
		invalid("SUMMARY_SCOPE_INVALID", "汇总范围不正确")
	}
	return value == "descendants"
}

func (a *App) projectSummaryRoutes() {
	a.route("GET", "/api/v1/projects/{projectId}/summary", false, func(r *Request) any { return r.projectRollup(r.Params["projectId"], r.includeDescendants()) })
}

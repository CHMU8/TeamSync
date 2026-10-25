package app

import "strings"

func (r *Request) myWorkReviewPredicate() string {
	if !r.administrator() {
		return workMineReviewRoles
	}
	switch r.activeAdminRole() {
	case "ALL", "MANAGER":
		return "TRUE"
	case "PRODUCT":
		return "w.type='REQUIREMENT'"
	case "TEST":
		return "w.type='BUG'"
	}
	return "FALSE"
}

func (r *Request) myWorkQuery() (string, []any) {
	values := r.HTTP.URL.Query()
	review := "((w.reviewer_id=pm.user_id AND w.status IN ('IN_REVIEW','IN_ACCEPTANCE','VERIFYING')) OR (" + r.myWorkReviewPredicate() + " AND ((w.type='REQUIREMENT' AND w.status='IN_REVIEW') OR (w.reviewer_id IS NULL AND w.status IN ('IN_ACCEPTANCE','VERIFYING')))))"
	predicate := "(w.owner_id=pm.user_id OR " + review + " OR " + r.unassignedWorkPredicate() + ")"
	switch values.Get("mode") {
	case "", "all":
	case "unassigned":
		predicate = r.unassignedWorkPredicate()
	case "owned":
		predicate = "w.owner_id=pm.user_id"
	case "review":
		predicate = review
	case "created":
		predicate = "w.reporter_id=pm.user_id"
	case "delegated":
		predicate = "w.reviewer_id IS NOT NULL AND w.reviewer_id<>pm.user_id AND " + r.myWorkReviewPredicate() + " AND ((w.type IN ('REQUIREMENT','TASK') AND w.status='IN_ACCEPTANCE') OR (w.type='BUG' AND w.status='VERIFYING'))"
	default:
		invalid("WORK_MODE_INVALID", "我的工作筛选方式不正确")
	}
	q := strings.Replace(workVisibility, " WHERE w.project_id=? AND ", " JOIN ts_project p ON p.id=w.project_id WHERE ", 1) + " AND " + predicate
	args := []any{r.actor(), r.actor()}
	switch values.Get("state") {
	case "", "active":
		q += " AND p.status<>'ARCHIVED' AND w.status NOT IN ('DONE','CLOSED','CANCELLED','WONT_FIX')"
	case "finished":
		q += " AND w.status IN ('DONE','CLOSED','CANCELLED','WONT_FIX')"
	case "all":
	default:
		invalid("WORK_STATE_INVALID", "工作完成情况不正确")
	}
	if pid := values.Get("projectId"); pid != "" {
		r.project(pid)
		q += " AND w.project_id=?"
		args = append(args, pid)
	}
	return r.filterWork(q, args)
}

func (r *Request) workResponsibilities(w Object) []string {
	out := []string{}
	if w.String("owner_id") == "" && !contains(terminal, w.String("status")) && contains(r.roles(w.String("project_id"), r.actor()), "MANAGER") {
		out = append(out, "待分派")
	}
	if w.String("owner_id") == r.actor() {
		out = append(out, "我负责")
	}
	if contains([]string{"IN_REVIEW", "IN_ACCEPTANCE", "VERIFYING"}, w.String("status")) {
		for _, next := range allowedTransitions(r.actor(), w, r.roles(w.String("project_id"), r.actor())) {
			if contains([]string{"DONE", "CONFIRMED", "READY_TO_DEPLOY"}, next) {
				label := map[string]string{"IN_REVIEW": "待我评审", "IN_ACCEPTANCE": "待我验收", "VERIFYING": "待我回归"}[w.String("status")]
				if w.String("status") != "IN_REVIEW" && w.String("reviewer_id") != "" && w.String("reviewer_id") != r.actor() {
					label = map[string]string{"IN_ACCEPTANCE": "可代办验收", "VERIFYING": "可代办回归"}[w.String("status")]
				}
				out = append(out, label)
				break
			}
		}
	}
	if w.String("reporter_id") == r.actor() {
		out = append(out, "我创建")
	}
	return out
}

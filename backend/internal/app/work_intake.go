package app

func (r *Request) managerRolePredicate(project, user string) string {
	if r.administrator() {
		if has(adminRoles(r.activeAdminRole()), "MANAGER") {
			return "TRUE"
		}
		return "FALSE"
	}
	return "EXISTS (SELECT 1 FROM ts_project_role mr WHERE mr.project_id=" + project + " AND mr.user_id=" + user + " AND mr.role_code='MANAGER')"
}
func (r *Request) unassignedWorkPredicate() string {
	return "(w.owner_id IS NULL AND w.status NOT IN ('DONE','CLOSED','CANCELLED','WONT_FIX') AND p.status<>'ARCHIVED' AND " + r.managerRolePredicate("w.project_id", "pm.user_id") + ")"
}
func (r *Request) notifyUnassigned(w Object, source string) {
	if w.String("owner_id") != "" || contains(terminal, w.String("status")) {
		return
	}
	for _, member := range r.scopeMembers(w.String("project_id"), w.String("subsystem_id")) {
		if contains(member.Strings("roles"), "MANAGER") && r.count("SELECT COUNT(*) FROM ts_work_notification WHERE user_id=? AND item_id=? AND event_type='NEEDS_ASSIGNMENT' AND read_at IS NULL", member.String("id"), w["id"]) == 0 {
			r.notifyWork(w, member.String("id"), "NEEDS_ASSIGNMENT", source)
		}
	}
}
func (r *Request) notifyOwnerChange(before, after Object, source string) {
	if before.String("owner_id") == after.String("owner_id") {
		return
	}
	if after.String("owner_id") == "" {
		r.notifyUnassigned(after, source)
	} else {
		r.exec("UPDATE ts_work_notification SET read_at=? WHERE item_id=? AND event_type='NEEDS_ASSIGNMENT' AND read_at IS NULL", now(), after["id"])
		r.notifyWork(after, after.String("owner_id"), "ASSIGNED", source)
	}
	if after.String("reporter_id") != after.String("owner_id") {
		r.notifyWork(after, after.String("reporter_id"), "OWNER_CHANGED", source)
	}
}
func (r *Request) canClaimWork(w Object) bool {
	if w.String("owner_id") != "" || contains(terminal, w.String("status")) || r.project(w.String("project_id")).String("status") == "ARCHIVED" {
		return false
	}
	roles := r.roles(w.String("project_id"), r.actor())
	switch w.String("type") {
	case "REQUIREMENT":
		return has(roles, "PRODUCT", "MANAGER")
	case "BUG":
		return has(roles, "DEVELOPMENT", "MANAGER")
	default:
		return len(roles) > 0
	}
}
func (r *Request) claimWork() Object {
	w := r.workRow(r.Params["projectId"], r.Params["itemId"], true)
	b := r.body()
	revision(w, b.Integer("revision", 0, 1<<62), "STALE_WORK_ITEM", "工作项已变化，请刷新后重试")
	if w.String("owner_id") != "" {
		conflict("WORK_ALREADY_ASSIGNED", "已有成员接手，请刷新后查看负责人")
	}
	if !r.canClaimWork(w) {
		workDenied("当前角色不能接手此类工作")
	}
	r.exec("UPDATE ts_work_item SET owner_id=?,revision=revision+1,updated_at=? WHERE id=?", r.actor(), now(), w["id"])
	after := r.workRow(w.String("project_id"), w.String("id"), false)
	event := r.workEvent(w, "CLAIMED", w.String("status"), w.String("status"), "主动接单，担任主负责人")
	r.notifyOwnerChange(w, after, event)
	return r.workDetail(after)
}

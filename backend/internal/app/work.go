package app

import (
	"strconv"
	"strings"

	"github.com/shopspring/decimal"
)

var workTypes = []string{"REQUIREMENT", "TASK", "BUG"}
var bugStatuses = []string{"NEW", "FIXING", "VERIFYING", "READY_TO_DEPLOY", "CLOSED"}
var terminal = []string{"DONE", "CLOSED", "CANCELLED", "WONT_FIX"}
var workSummaryFields = []string{"id", "project_id", "subsystem_id", "item_key", "work_number", "type", "title", "status", "priority", "severity", "owner_id", "reviewer_id", "parent_id", "blocked", "target_date", "target_version", "revision", "updated_at"}
var workFields = []string{"id", "project_id", "subsystem_id", "item_key", "work_number", "type", "title", "description", "acceptance_criteria", "status", "priority", "severity", "owner_id", "reviewer_id", "reporter_id", "parent_id", "duplicate_of", "target_date", "target_version", "estimated_hours", "blocked", "block_reason", "detected_version", "environment", "steps_to_reproduce", "expected_result", "actual_result", "frequency", "fix_summary", "fix_version", "verification_note", "disposition_type", "disposition_reason", "revision", "created_at", "updated_at", "status_changed_at"}

const workVisibility = ` FROM ts_work_item w JOIN ts_project_member pm ON pm.project_id=w.project_id AND pm.user_id=? LEFT JOIN ts_subsystem s ON s.project_id=w.project_id AND s.id=w.subsystem_id LEFT JOIN ts_subsystem_member sm ON sm.project_id=w.project_id AND sm.subsystem_id=w.subsystem_id AND sm.user_id=? WHERE w.project_id=? AND (w.subsystem_id IS NULL OR s.restricted=FALSE OR sm.user_id IS NOT NULL)`
const workMineReviewRoles = `EXISTS (SELECT 1 FROM ts_project_role r WHERE r.project_id=w.project_id AND r.user_id=pm.user_id AND (r.role_code='MANAGER' OR (w.type='REQUIREMENT' AND r.role_code='PRODUCT') OR (w.type='BUG' AND r.role_code='TEST')))`
const workMine = ` FROM ts_work_item w JOIN ts_project p ON p.id=w.project_id AND p.status<>'ARCHIVED' JOIN ts_project_member pm ON pm.project_id=w.project_id AND pm.user_id=? LEFT JOIN ts_subsystem s ON s.project_id=w.project_id AND s.id=w.subsystem_id LEFT JOIN ts_subsystem_member sm ON sm.project_id=w.project_id AND sm.subsystem_id=w.subsystem_id AND sm.user_id=? WHERE (w.owner_id=pm.user_id OR (w.reviewer_id=pm.user_id AND w.status IN ('IN_REVIEW','IN_ACCEPTANCE','VERIFYING')) OR (` + workMineReviewRoles + ` AND ((w.type='REQUIREMENT' AND w.status='IN_REVIEW') OR (w.reviewer_id IS NULL AND w.status IN ('IN_ACCEPTANCE','VERIFYING'))))) AND w.status NOT IN ('DONE','CLOSED','CANCELLED','WONT_FIX') AND (w.subsystem_id IS NULL OR s.restricted=FALSE OR sm.user_id IS NOT NULL)`

func (r *Request) workMineQuery() string {
	if !r.administrator() {
		return workMine
	}
	predicate := "FALSE"
	switch r.activeAdminRole() {
	case "ALL", "MANAGER":
		predicate = "TRUE"
	case "PRODUCT":
		predicate = "w.type='REQUIREMENT'"
	case "TEST":
		predicate = "w.type='BUG'"
	}
	return strings.Replace(workMine, workMineReviewRoles, "("+predicate+")", 1)
}

func (r *Request) workDelegation(w Object, roles []string) Object {
	principal := ""
	switch w.String("status") {
	case "IN_ACCEPTANCE", "VERIFYING":
		principal = w.String("reviewer_id")
	case "TODO", "CONFIRMED", "IN_PROGRESS", "NEW", "FIXING", "READY_TO_DEPLOY":
		principal = w.String("owner_id")
	}
	if principal == "" || principal == r.actor() || len(allowedTransitions(r.actor(), w, roles)) == 0 {
		return nil
	}
	role := "项目经理"
	if w.String("status") == "VERIFYING" && contains(roles, "TEST") {
		role = "测试"
	}
	if w.String("type") == "REQUIREMENT" && w.String("status") == "IN_ACCEPTANCE" && contains(roles, "PRODUCT") {
		role = "产品"
	}
	name := r.one("SELECT display_name FROM ts_user WHERE id=?", principal).String("display_name")
	return Object{"principalId": principal, "principalName": name, "roleLabel": role}
}
func workSummary(w Object) Object { return selected(w, workSummaryFields...) }
func workDenied(message string)   { abort(403, "WORK_WRITE_DENIED", message) }
func workConflict(message string) { conflict("WORK_CONFLICT", message) }
func has(roles []string, want ...string) bool {
	for _, role := range want {
		if contains(roles, role) {
			return true
		}
	}
	return false
}
func canCoordinate(actor string, w Object, roles []string) bool {
	return contains(roles, "MANAGER") || actor == w.String("owner_id") || (w.String("type") == "REQUIREMENT" && contains(roles, "PRODUCT"))
}
func canEditWork(actor string, w Object, roles []string) bool {
	return canCoordinate(actor, w, roles) || (contains([]string{"TASK", "BUG"}, w.String("type")) && actor == w.String("reporter_id"))
}
func canManageWorkBlock(actor string, w Object, roles []string) bool {
	return (actor == w.String("owner_id") || contains(roles, "MANAGER")) && (!contains(terminal, w.String("status")) || w.Bool("blocked"))
}
func canAssign(roles []string, kind string) bool {
	return contains(roles, "MANAGER") || (kind == "REQUIREMENT" && contains(roles, "PRODUCT")) || (kind == "TASK" && len(roles) > 0) || (kind == "BUG" && has(roles, "TEST", "DEVELOPMENT"))
}
func allowedTransitions(actor string, w Object, roles []string) []string {
	manager, owner, product, tester := contains(roles, "MANAGER"), actor == w.String("owner_id"), contains(roles, "PRODUCT"), contains(roles, "TEST") || actor == w.String("reviewer_id")
	out := []string{}
	switch w.String("type") {
	case "REQUIREMENT":
		switch w.String("status") {
		case "DRAFT":
			if owner || product || manager {
				out = append(out, "IN_REVIEW")
			}
		case "IN_REVIEW":
			if product || manager {
				out = append(out, "CONFIRMED", "DRAFT")
			}
		case "CONFIRMED":
			if owner || manager {
				out = append(out, "IN_PROGRESS")
			}
		case "IN_PROGRESS":
			if owner || manager {
				out = append(out, "IN_ACCEPTANCE")
			}
		case "IN_ACCEPTANCE":
			if product || manager {
				out = append(out, "DONE", "IN_PROGRESS")
			}
		}
	case "TASK":
		switch w.String("status") {
		case "TODO":
			if owner || manager {
				out = append(out, "IN_PROGRESS")
			}
		case "IN_PROGRESS":
			if owner || manager {
				out = append(out, "IN_ACCEPTANCE")
			}
		case "IN_ACCEPTANCE":
			if manager || (w["reviewer_id"] != nil && actor == w.String("reviewer_id")) {
				out = append(out, "DONE", "IN_PROGRESS")
			}
		}
	case "BUG":
		switch w.String("status") {
		case "NEW", "TRIAGE", "REOPENED":
			if owner || manager {
				out = append(out, "FIXING")
			}
		case "FIXING":
			if owner || manager {
				out = append(out, "VERIFYING")
			}
		case "VERIFYING":
			if tester || manager {
				out = append(out, "READY_TO_DEPLOY", "NEW")
			}
		case "READY_TO_DEPLOY":
			if owner || manager {
				out = append(out, "CLOSED")
			}
		case "WONT_FIX", "CLOSED":
			if tester || manager {
				out = append(out, "NEW")
			}
		}
	}
	if manager && w.String("type") != "BUG" && !contains(terminal, w.String("status")) {
		out = append(out, "CANCELLED")
	}
	return out
}
func (r *Request) workRow(project, item string, writable bool) Object {
	if writable {
		r.project(project)
		r.one("SELECT id FROM ts_project WHERE id=? FOR UPDATE", project)
	}
	q := "SELECT * FROM ts_work_item WHERE project_id=? AND id=?"
	if writable {
		q += " FOR UPDATE"
	}
	w := r.one(q, project, item)
	if w == nil {
		missing()
	}
	r.scope(project, w.String("subsystem_id"), writable)
	return w
}
func (r *Request) workDetail(w Object) Object {
	project, item := w.String("project_id"), w.String("id")
	roles := r.roles(project, r.actor())
	activeProject := r.project(project).String("status") != "ARCHIVED"
	writable := activeProject && !contains(terminal, w.String("status"))
	var parent any
	if w.String("parent_id") != "" {
		p := r.one("SELECT * FROM ts_work_item WHERE project_id=? AND id=?", project, w["parent_id"])
		if p != nil && (p.String("subsystem_id") == "" || r.subsystemFor(project, p.String("subsystem_id"), r.actor()) != nil) {
			parent = workSummary(p)
		}
	}
	children, history, docs, attachments := Rows{}, Rows{}, Rows{}, Rows{}
	for _, c := range r.query("SELECT * FROM ts_work_item WHERE project_id=? AND parent_id=? ORDER BY serial_no", project, item) {
		if c.String("subsystem_id") == "" || r.subsystemFor(project, c.String("subsystem_id"), r.actor()) != nil {
			children = append(children, workSummary(c))
		}
	}
	for _, e := range r.query("SELECT e.*,u.display_name AS actor_name FROM ts_work_event e JOIN ts_user u ON u.id=e.actor_id WHERE e.item_id=? ORDER BY e.created_at ASC,e.id ASC", item) {
		history = append(history, selected(e, "id", "actor_id", "actor_name", "action", "from_status", "to_status", "note", "created_at"))
	}
	for _, d := range r.query("SELECT l.document_id,l.version_id,v.version_label,v.title,v.version_number,d.latest_version_number FROM ts_work_document l JOIN ts_document_version v ON v.id=l.version_id AND v.document_id=l.document_id JOIN ts_document d ON d.id=l.document_id WHERE l.item_id=? ORDER BY l.created_at ASC", item) {
		v := selected(d, "document_id", "version_id", "version_label", "title", "version_number")
		v["newerAvailable"] = d.Int("latest_version_number") > d.Int("version_number")
		docs = append(docs, v)
	}
	for _, f := range r.query("SELECT * FROM ts_work_attachment WHERE item_id=? ORDER BY created_at,id", item) {
		attachments = append(attachments, attachmentView(f))
	}
	detail := Object{"item": selected(w, workFields...), "parent": parent, "children": children, "collaboratorIds": r.strings("SELECT user_id FROM ts_work_collaborator WHERE item_id=? ORDER BY user_id", item), "history": history, "documents": docs, "predecessorIds": r.strings("SELECT predecessor_id FROM ts_work_dependency WHERE successor_id=?", item), "dependentIds": r.strings("SELECT successor_id FROM ts_work_dependency WHERE predecessor_id=? ORDER BY successor_id", item), "attachments": attachments, "allowedTransitions": allowedTransitions(r.actor(), w, roles), "delegation": r.workDelegation(w, roles), "canEdit": writable && canEditWork(r.actor(), w, roles), "canCoordinate": writable && canCoordinate(r.actor(), w, roles), "canManageBlock": activeProject && canManageWorkBlock(r.actor(), w, roles)}
	detail["canClaim"] = activeProject && r.canClaimWork(w)
	if activeProject && w.String("owner_id") == "" && !contains(terminal, w.String("status")) {
		managers := []string{}
		for _, member := range r.scopeMembers(project, w.String("subsystem_id")) {
			if contains(member.Strings("roles"), "MANAGER") {
				managers = append(managers, member.String("displayName"))
			}
		}
		detail["assignmentManagers"] = managers
	}
	detail["canSupplementEvidence"] = r.canSupplementBugEvidence(w)
	if w.String("type") == "REQUIREMENT" && w.String("status") == "IN_ACCEPTANCE" {
		detail["acceptancePreview"] = r.requirementAcceptance(w)
	}
	return detail
}
func (r *Request) normalizeWork(project string, b Object, current Object) Object {
	kind := b.Text("type")
	title := required(b.Text("title"), 200, "请填写工作项标题")
	description := trim(b.Text("description"), 20000)
	if description == "" && kind != "BUG" {
		invalid("DESCRIPTION_REQUIRED", "请填写工作项说明")
	}
	criteria := trim(b.Text("acceptanceCriteria"), 10000)
	if b["priority"] == nil || b.Int("priority") < 0 || b.Int("priority") > 3 {
		invalid("PRIORITY_INVALID", "优先级应为 P0 至 P3")
	}
	priority := b.Integer("priority", 0, 3)
	estimate := b.Decimal("estimatedHours")
	var estimated any
	if estimate != nil {
		if estimate.IsNegative() || estimate.GreaterThan(decimal.RequireFromString("999999.99")) || estimate.Exponent() < -2 {
			invalid("ESTIMATE_INVALID", "估算工时格式不正确")
		}
		estimated = *estimate
	}
	severity := ""
	if kind == "BUG" {
		severity = b.Text("severity")
		if !contains([]string{"BLOCKER", "CRITICAL", "MAJOR", "MINOR"}, severity) {
			invalid("SEVERITY_REQUIRED", "BUG 必须选择严重程度")
		}
	}
	normalized := Object{"title": title, "description": description, "acceptance_criteria": criteria, "priority": priority, "severity": nullable(severity), "estimated_hours": estimated, "target_date": date(b.Text("targetDate")), "target_version": nullable(trim(b.Text("targetVersion"), 64))}
	for _, field := range []struct {
		Name, Column string
		Max          int
	}{{"detectedVersion", "detected_version", 64}, {"environment", "environment", 200}, {"stepsToReproduce", "steps_to_reproduce", 10000}, {"expectedResult", "expected_result", 10000}, {"actualResult", "actual_result", 10000}, {"frequency", "frequency", 24}} {
		normalized[field.Column] = nullable(trim(b.Text(field.Name), field.Max))
	}
	if kind == "BUG" {
		for _, field := range []string{"environment", "steps_to_reproduce", "expected_result", "actual_result"} {
			if normalized[field] == nil {
				invalid("BUG_EVIDENCE_REQUIRED", "BUG 须填写环境、复现步骤、预期和实际结果；未知可明确写“未知”")
			}
		}
	}
	members := r.scopeMembers(project, b.Text("subsystemId"))
	eligible := []string{}
	memberRoles := map[string][]string{}
	for _, m := range members {
		uid := m.String("id")
		eligible = append(eligible, uid)
		memberRoles[uid] = m.Strings("roles")
	}
	roles := r.roles(project, r.actor())
	owner, reviewer := b.Text("ownerId"), b.Text("reviewerId")
	if b["ownerId"] == nil && current == nil && kind != "BUG" {
		owner = r.actor()
	}
	if b["reviewerId"] == nil && current == nil && kind == "BUG" {
		reviewer = r.actor()
	}
	if (b["ownerId"] != nil || owner != "") && !contains(eligible, owner) {
		invalid("OWNER_INVALID", "负责人必须可访问此工作项")
	}
	if (b["reviewerId"] != nil || reviewer != "") && !contains(eligible, reviewer) {
		invalid("REVIEWER_INVALID", "验收人必须可访问此工作项")
	}
	if kind == "BUG" {
		if owner != "" && !has(memberRoles[owner], "DEVELOPMENT", "MANAGER") {
			invalid("OWNER_ROLE_INVALID", "BUG 修复负责人须具备研发或经理角色")
		}
		reporter := r.actor()
		if current != nil {
			reporter = current.String("reporter_id")
		}
		if reviewer != "" && reviewer != reporter && !has(memberRoles[reviewer], "TEST", "MANAGER") {
			invalid("REVIEWER_ROLE_INVALID", "BUG 验证人须为报告人、测试或经理")
		}
	}
	if kind == "REQUIREMENT" {
		if owner != "" && !has(memberRoles[owner], "PRODUCT", "MANAGER") {
			invalid("OWNER_ROLE_INVALID", "需求负责人须具备产品或经理角色")
		}
		if reviewer != "" && !has(memberRoles[reviewer], "PRODUCT", "MANAGER") {
			invalid("REVIEWER_ROLE_INVALID", "需求验收人须具备产品或经理角色")
		}
	}
	if current == nil && !canAssign(roles, kind) && ((owner != "" && owner != r.actor()) || (reviewer != "" && reviewer != r.actor())) {
		workDenied("当前角色不能给他人分派工作项或指定验收人")
	}
	collaborators := unique(b.Strings("collaboratorIds"))
	if len(collaborators) > 100 {
		invalid("COLLABORATORS_INVALID", "协作者必须可访问此工作项")
	}
	for _, uid := range collaborators {
		if !contains(eligible, uid) {
			invalid("COLLABORATORS_INVALID", "协作者必须可访问此工作项")
		}
	}
	parent := b.Text("parentId")
	if b["parentId"] != nil {
		p := r.one("SELECT * FROM ts_work_item WHERE project_id=? AND id=?", project, parent)
		if p == nil || !contains([]string{"REQUIREMENT", "TASK"}, p.String("type")) || p.String("subsystem_id") != b.Text("subsystemId") || (current != nil && current.String("id") == parent) {
			invalid("PARENT_INVALID", "父工作项须属于同项目、同子系统的需求或任务")
		}
	}
	if current != nil && current.String("parent_id") != parent {
		invalid("PARENT_IMMUTABLE", "父工作项创建后不能原地改变")
	}
	r.validateTargetRelease(project, normalized.String("target_version"), current)
	normalized["owner_id"], normalized["reviewer_id"], normalized["parent_id"], normalized["collaborators"] = nullable(owner), nullable(reviewer), nullable(parent), collaborators
	normalized["_skill_versions"] = r.enforceWorkSkill(project, b)
	return normalized
}

var workUpdateColumns = []string{"title", "description", "acceptance_criteria", "priority", "severity", "owner_id", "reviewer_id", "parent_id", "target_date", "target_version", "estimated_hours", "detected_version", "environment", "steps_to_reproduce", "expected_result", "actual_result", "frequency"}

func (r *Request) insert(table string, row Object, columns ...string) {
	values := []any{}
	placeholders := []string{}
	for _, c := range columns {
		values = append(values, row[c])
		placeholders = append(placeholders, "?")
	}
	r.exec("INSERT INTO "+table+"("+strings.Join(columns, ",")+") VALUES("+strings.Join(placeholders, ",")+")", values...)
}
func (r *Request) replaceCollaborators(item string, users []string) {
	r.exec("DELETE FROM ts_work_collaborator WHERE item_id=?", item)
	for _, uid := range users {
		r.exec("INSERT INTO ts_work_collaborator(item_id,user_id) VALUES(?,?)", item, uid)
	}
}
func (r *Request) workEvent(w Object, action, from, to, note string) string {
	eid := id()
	r.exec("INSERT INTO ts_work_event(id,item_id,actor_id,action,from_status,to_status,note,created_at) VALUES(?,?,?,?,?,?,?,?)", eid, w.String("id"), r.actor(), action, nullable(from), nullable(to), note, now())
	return eid
}
func (r *Request) reviewRecipients(w Object, to string) []string {
	out := []string{}
	if !contains([]string{"IN_REVIEW", "IN_ACCEPTANCE", "VERIFYING"}, to) {
		return out
	}
	for _, m := range r.scopeMembers(w.String("project_id"), w.String("subsystem_id")) {
		roles := m.Strings("roles")
		if w["reviewer_id"] != nil && to != "IN_REVIEW" {
			if m.String("id") == w.String("reviewer_id") {
				out = append(out, m.String("id"))
			}
		} else if contains(roles, "MANAGER") || (w.String("type") == "REQUIREMENT" && contains(roles, "PRODUCT")) || (w.String("type") == "BUG" && contains(roles, "TEST")) {
			out = append(out, m.String("id"))
		}
	}
	return out
}
func (r *Request) notifyWork(w Object, user, event, source string) {
	if r.enabledMember(w.String("project_id"), user) && (w.String("subsystem_id") == "" || r.subsystemFor(w.String("project_id"), w.String("subsystem_id"), user) != nil) {
		r.workNotification(user, w.String("project_id"), w.String("id"), event, source)
	}
}
func (r *Request) notifyTransition(w Object, to, source string) {
	events := map[string]string{}
	if w.String("owner_id") != "" {
		events[w.String("owner_id")] = "STATUS"
	}
	for _, uid := range r.reviewRecipients(w, to) {
		events[uid] = "VERIFY"
	}
	for uid, event := range events {
		r.notifyWork(w, uid, event, source)
	}
}
func (r *Request) createWork(project string, b Object) Object {
	p := r.scope(project, b.Text("subsystemId"), true)
	kind := b.Text("type")
	if !contains(workTypes, kind) {
		invalid("TYPE_INVALID", "工作项类型不正确")
	}
	if kind == "REQUIREMENT" && !has(r.roles(project, r.actor()), "PRODUCT", "MANAGER") {
		workDenied("只有产品或项目经理可以创建需求")
	}
	r.one("SELECT id FROM ts_project WHERE id=? FOR UPDATE", project)
	w := r.normalizeWork(project, b, nil)
	serial := r.count("SELECT COALESCE(MAX(serial_no),0)+1 FROM ts_work_item WHERE project_id=?", project)
	status := "NEW"
	if kind == "REQUIREMENT" {
		status = "DRAFT"
	}
	if kind == "TASK" {
		status = "TODO"
	}
	if kind == "BUG" && b["status"] != nil {
		status = b.Text("status")
		if !contains(bugStatuses, status) {
			invalid("BUG_STATUS_INVALID", "请选择未修复、修复中、待测试、待部署或已关闭")
		}
	} else if kind != "BUG" && b["status"] != nil && b.Text("status") != status {
		invalid("STATUS_INVALID", "需求和任务使用默认初始状态")
	}
	w["id"], w["project_id"], w["subsystem_id"], w["serial_no"], w["item_key"], w["type"], w["status"], w["reporter_id"] = id(), project, nullable(b.Text("subsystemId")), serial, p.String("project_key")+"-"+strconv.FormatInt(serial, 10), kind, status, r.actor()
	if kind == "BUG" {
		initialBugEvidence(w, b, status)
	}
	w["work_number"] = r.nextWorkNumber()
	w["blocked"], w["block_reason"], w["revision"], w["created_at"], w["updated_at"], w["status_changed_at"] = false, "", int64(0), now(), now(), now()
	columns := append([]string{}, workFields...)
	columns = append(columns, "serial_no")
	r.insert("ts_work_item", w, columns...)
	r.replaceCollaborators(w.String("id"), w.Strings("collaborators"))
	event := r.workEvent(w, "CREATED", "", status, "")
	r.notifyWork(w, w.String("owner_id"), "ASSIGNED", event)
	r.notifyUnassigned(w, event)
	if status == "VERIFYING" {
		r.notifyTransition(w, status, event)
	}
	r.recordWorkSkillVersions(w, w["_skill_versions"].(Rows))
	return r.workRow(project, w.String("id"), false)
}
func (r *Request) prepareWorkUpdate(project, item string, b Object) (Object, Object) {
	w := r.workRow(project, item, true)
	if b["revision"] == nil {
		conflict("STALE_WORK_ITEM", "工作项已变化，请刷新后重试")
	}
	rev := b.Integer("revision", 0, 1<<62)
	revision(w, rev, "STALE_WORK_ITEM", "工作项已变化，请刷新后重试")
	roles := r.roles(project, r.actor())
	if w.String("type") != b.Text("type") || w.String("subsystem_id") != b.Text("subsystemId") {
		invalid("SCOPE_IMMUTABLE", "资料类型与子系统归属不可原地改变")
	}
	if b["status"] != nil && b.Text("status") != w.String("status") {
		invalid("STATUS_UPDATE_REQUIRES_TRANSITION", "请通过工作项详情的状态操作流转")
	}
	if contains(terminal, w.String("status")) {
		workConflict("已结束的工作项不能编辑，请按流程重新打开")
	}
	if !canEditWork(r.actor(), w, roles) {
		workDenied("无权编辑此工作项")
	}
	n := r.normalizeWork(project, b, w)
	if w.String("type") == "REQUIREMENT" && !contains([]string{"DRAFT", "IN_REVIEW"}, w.String("status")) && w.String("acceptance_criteria") != n.String("acceptance_criteria") {
		workConflict("已确认需求的验收标准不可直接改写，请先退回草稿")
	}
	if (w.String("owner_id") != n.String("owner_id") || w.String("reviewer_id") != n.String("reviewer_id")) && !canAssign(roles, w.String("type")) {
		workDenied("只有授权角色可以调整负责人或验收人")
	}
	return w, n
}
func (r *Request) updateWork(project, item string, b Object) Object {
	w, n := r.prepareWorkUpdate(project, item, b)
	return r.writeWorkUpdate(w, n)
}
func (r *Request) writeWorkUpdate(w, n Object) Object {
	project, item, rev := w.String("project_id"), w.String("id"), w.Int("revision")
	sets := []string{}
	args := []any{}
	for _, col := range workUpdateColumns {
		sets = append(sets, col+"=?")
		args = append(args, n[col])
	}
	args = append(args, now(), item, rev)
	if r.exec("UPDATE ts_work_item SET "+strings.Join(sets, ",")+",revision=revision+1,updated_at=? WHERE id=? AND revision=?", args...) != 1 {
		conflict("STALE_WORK_ITEM", "工作项已变化，请刷新后重试")
	}
	r.replaceCollaborators(item, n.Strings("collaborators"))
	updated := r.workRow(project, item, false)
	event := r.workEvent(w, "UPDATED", w.String("status"), w.String("status"), "")
	r.notifyOwnerChange(w, updated, event)
	if n.String("reviewer_id") != w.String("reviewer_id") && contains([]string{"IN_REVIEW", "IN_ACCEPTANCE", "VERIFYING"}, w.String("status")) {
		r.notifyTransition(updated, w.String("status"), event)
	}
	if versions, ok := n["_skill_versions"].(Rows); ok {
		r.recordWorkSkillVersions(updated, versions)
	}
	return updated
}
func (r *Request) transitionWork() any {
	w := r.workRow(r.Params["projectId"], r.Params["itemId"], true)
	b := r.body()
	if b["revision"] == nil {
		conflict("STALE_WORK_ITEM", "工作项已变化，请刷新后重试")
	}
	rev := b.Integer("revision", 0, 1<<62)
	revision(w, rev, "STALE_WORK_ITEM", "工作项已变化，请刷新后重试")
	to := b.Text("toStatus")
	if !contains(allowedTransitions(r.actor(), w, r.roles(w.String("project_id"), r.actor())), to) {
		workDenied("当前角色或状态不允许此流转")
	}
	if contains([]string{"IN_REVIEW", "IN_ACCEPTANCE", "VERIFYING"}, to) && len(r.reviewRecipients(w, to)) == 0 {
		invalid("REVIEWER_REQUIRED", "当前范围内没有可接手的验收人，请先编辑工作项指定验收人或补充相应成员授权")
	}
	note := trim(b.Text("note"), 2000)
	note = r.checkRequirementAcceptance(w, b, note)
	if ((contains([]string{"DRAFT", "IN_PROGRESS", "REOPENED", "CANCELLED"}, to) && !contains([]string{"DRAFT", "TODO", "CONFIRMED", "TRIAGE"}, w.String("status"))) || to == "CANCELLED") && note == "" {
		invalid("REASON_REQUIRED", "退回、重开或取消须填写原因")
	}
	if w.String("type") == "BUG" && to == "NEW" && note == "" {
		invalid("REASON_REQUIRED", "测试退回或重新打开须填写原因")
	}
	fixSummary, fixVersion, verification, disposition, reason, duplicate := w["fix_summary"], w["fix_version"], w["verification_note"], w["disposition_type"], w["disposition_reason"], w["duplicate_of"]
	if w.String("type") == "BUG" {
		if to == "VERIFYING" {
			fixSummary = required(b.Text("fixSummary"), 10000, "请填写修复说明")
			fixVersion = required(b.Text("fixVersion"), 64, "请填写可验证的修复版本")
		}
		if contains([]string{"READY_TO_DEPLOY", "NEW"}, to) && w.String("status") == "VERIFYING" {
			verification = required(b.Text("verificationNote"), 10000, "请填写测试回归记录")
		}
		if to == "WONT_FIX" {
			kind := b.Text("dispositionType")
			if !contains([]string{"DUPLICATE", "NOT_BUG", "CANNOT_REPRODUCE", "OTHER"}, kind) {
				invalid("DISPOSITION_REQUIRED", "请选择不处理类别")
			}
			disposition = kind
			reason = required(b.Text("dispositionReason"), 2000, "不处理缺陷须填写原因")
			duplicate = nullable(b.Text("duplicateOf"))
			if kind == "DUPLICATE" {
				if duplicate == nil {
					invalid("DUPLICATE_REQUIRED", "重复缺陷必须关联原 BUG")
				}
				other := r.workRow(w.String("project_id"), b.Text("duplicateOf"), false)
				if other.String("type") != "BUG" || other.String("id") == w.String("id") {
					invalid("DUPLICATE_INVALID", "重复缺陷必须关联同项目可访问的另一条 BUG")
				}
			} else if b["duplicateOf"] != nil {
				invalid("DUPLICATE_INVALID", "仅重复缺陷可关联原 BUG")
			}
		}
		if to == "FIXING" && w["owner_id"] == nil {
			invalid("OWNER_REQUIRED", "修复前须指派研发负责人")
		}
	}
	r.exec("UPDATE ts_work_item SET status=?,fix_summary=?,fix_version=?,verification_note=?,disposition_type=?,disposition_reason=?,duplicate_of=?,revision=revision+1,updated_at=?,status_changed_at=? WHERE id=? AND revision=?", to, fixSummary, fixVersion, verification, disposition, reason, duplicate, now(), now(), w["id"], rev)
	if delegation := r.workDelegation(w, r.roles(w.String("project_id"), r.actor())); delegation != nil {
		name := func(value string) string { return strings.Join(strings.Fields(value), " ") }
		note = "代办记录：" + name(r.User.String("display_name")) + "以" + delegation.String("roleLabel") + "身份代" + name(delegation.String("principalName")) + "处理。\n\n" + note
	}
	event := r.workEvent(w, "STATUS_CHANGED", w.String("status"), to, note)
	r.notifyTransition(w, to, event)
	if w.String("owner_id") == "" && !contains(terminal, to) {
		updated := r.workRow(w.String("project_id"), w.String("id"), false)
		r.notifyUnassigned(updated, event)
	}
	return r.workDetail(r.workRow(w.String("project_id"), w.String("id"), false))
}
func (a *App) workRoutes() {
	base := "/api/v1/projects/{projectId}/work-items"
	a.route("GET", base+"/tree", false, func(r *Request) any { return r.workTreePage() })
	a.route("GET", base, false, func(r *Request) any {
		project := r.Params["projectId"]
		p := r.project(project)
		roles := r.roles(project, r.actor())
		q := workVisibility
		args := []any{r.actor(), r.actor(), project}
		values := r.HTTP.URL.Query()
		if values.Has("subsystemId") {
			subsystem := values.Get("subsystemId")
			r.scope(project, subsystem, false)
			if subsystem == "" {
				q += " AND w.subsystem_id IS NULL"
			} else {
				q += " AND w.subsystem_id=?"
				args = append(args, subsystem)
			}
		}
		q, args = r.filterWork(q, args)
		page, size := r.page()
		total := r.count("SELECT COUNT(*)"+q, args...)
		args = append(args, size, (page-1)*size)
		out := Rows{}
		for _, w := range r.query("SELECT w.*"+q+" ORDER BY w.priority ASC,w.updated_at DESC,w.id ASC LIMIT ? OFFSET ?", args...) {
			view := workSummary(w)
			view["canEdit"] = p.String("status") != "ARCHIVED" && !contains(terminal, w.String("status")) && canEditWork(r.actor(), w, roles)
			out = append(out, view)
		}
		return paged(out, total, page, size)
	})
	a.route("GET", "/api/v1/work-items/mine", false, func(r *Request) any {
		page, size := r.page()
		query, args := r.myWorkQuery()
		out := Rows{}
		total := r.count("SELECT COUNT(*)"+query, args...)
		for _, w := range r.query("SELECT w.*,p.name AS project_name"+query+" ORDER BY w.priority ASC,w.updated_at DESC,w.id ASC LIMIT ? OFFSET ?", append(args, size, (page-1)*size)...) {
			view := workSummary(w)
			view["projectName"] = w["project_name"]
			view["responsibilityReasons"] = r.workResponsibilities(w)
			view["canEdit"] = r.project(w.String("project_id")).String("status") != "ARCHIVED" && !contains(terminal, w.String("status")) && canEditWork(r.actor(), w, r.roles(w.String("project_id"), r.actor()))
			view["allowedTransitions"] = allowedTransitions(r.actor(), w, r.roles(w.String("project_id"), r.actor()))
			out = append(out, view)
		}
		result := paged(out, total, page, size)
		result["canTriage"] = r.count("SELECT COUNT(*) FROM ts_project_member pm JOIN ts_project p ON p.id=pm.project_id WHERE pm.user_id=? AND p.status<>'ARCHIVED' AND "+r.managerRolePredicate("p.id", "pm.user_id"), r.actor()) > 0
		return result
	})
	a.route("GET", "/api/v1/work-items/{reference}", false, func(r *Request) any { return r.workDetail(r.workByReference(r.Params["reference"])) })
	a.route("GET", base+"/eligible-members", false, func(r *Request) any {
		return r.scopeOptions(r.Params["projectId"], r.HTTP.URL.Query().Get("subsystemId"))
	})
	a.route("POST", base, false, func(r *Request) any {
		w := r.createWork(r.Params["projectId"], r.body())
		r.Status = 201
		r.Headers.Set("Location", "/api/v1/projects/"+w.String("project_id")+"/work-items/"+w.String("id"))
		return r.workDetail(w)
	})
	a.route("POST", base+"/batch-preview", false, func(r *Request) any { return r.batchWork(true) })
	a.route("POST", base+"/batch", false, func(r *Request) any { return r.batchWork(false) })
	a.route("GET", base+"/{itemId}", false, func(r *Request) any { return r.workDetail(r.workRow(r.Params["projectId"], r.Params["itemId"], false)) })
	a.route("PUT", base+"/{itemId}", false, func(r *Request) any {
		return r.workDetail(r.updateWork(r.Params["projectId"], r.Params["itemId"], r.body()))
	})
	a.route("POST", base+"/{itemId}/transition", false, func(r *Request) any { return r.transitionWork() })
	a.route("POST", base+"/{itemId}/claim", false, func(r *Request) any { return r.claimWork() })
	a.route("PUT", base+"/{itemId}/bug-evidence", false, func(r *Request) any { return r.supplementBugEvidence() })
	a.route("GET", base+"/{itemId}/acceptance-preview", false, func(r *Request) any {
		return r.requirementAcceptance(r.workRow(r.Params["projectId"], r.Params["itemId"], false))
	})
	a.route("PUT", base+"/{itemId}/blocked", false, func(r *Request) any {
		w := r.workRow(r.Params["projectId"], r.Params["itemId"], true)
		b := r.body()
		if b["revision"] == nil {
			conflict("STALE_WORK_ITEM", "工作项已变化，请刷新后重试")
		}
		rev := b.Integer("revision", 0, 1<<62)
		revision(w, rev, "STALE_WORK_ITEM", "工作项已变化，请刷新后重试")
		if r.actor() != w.String("owner_id") && !contains(r.roles(w.String("project_id"), r.actor()), "MANAGER") {
			workDenied("只有负责人或项目经理可以标记阻塞")
		}
		if b["blocked"] == nil {
			invalid("BLOCK_INVALID", "阻塞标记不正确")
		}
		blocked := b.Boolean("blocked")
		if contains(terminal, w.String("status")) && (blocked || !w.Bool("blocked")) {
			workConflict("已结束的工作项只能解除已有阻塞，不能新增阻塞")
		}
		reason := ""
		action := "UNBLOCKED"
		if blocked {
			reason = required(b.Text("reason"), 2000, "阻塞时须填写原因")
			action = "BLOCKED"
		}
		r.exec("UPDATE ts_work_item SET blocked=?,block_reason=?,revision=revision+1,updated_at=? WHERE id=? AND revision=?", blocked, reason, now(), w["id"], rev)
		r.workEvent(w, action, w.String("status"), w.String("status"), reason)
		return r.workDetail(r.workRow(w.String("project_id"), w.String("id"), false))
	})
	a.route("POST", base+"/{itemId}/document-links", false, func(r *Request) any {
		w := r.workRow(r.Params["projectId"], r.Params["itemId"], true)
		if !canCoordinate(r.actor(), w, r.roles(w.String("project_id"), r.actor())) {
			workDenied("无权为此工作项关联资料")
		}
		b := r.body()
		doc, version := b.Text("documentId"), b.Text("versionId")
		d := r.one("SELECT * FROM ts_document WHERE project_id=? AND id=?", w["project_id"], doc)
		if d == nil {
			missing()
		}
		r.scope(w.String("project_id"), d.String("subsystem_id"), false)
		if d["current_version_id"] == nil && !r.canEditDocument(d) {
			missing()
		}
		if d["subsystem_id"] != nil && d.String("subsystem_id") != w.String("subsystem_id") {
			invalid("SCOPE_MISMATCH", "不能将受限子系统资料关联到更宽或其他范围")
		}
		r.documentVersion(doc, version)
		r.exec("INSERT INTO ts_work_document(project_id,item_id,document_id,version_id,created_by,created_at) VALUES(?,?,?,?,?,?)", w["project_id"], w["id"], doc, version, r.actor(), now())
		r.workEvent(w, "DOCUMENT_LINKED", w.String("status"), w.String("status"), "关联固定资料版本")
		return r.workDetail(w)
	})
	a.route("POST", base+"/{itemId}/dependencies", false, func(r *Request) any {
		w := r.workRow(r.Params["projectId"], r.Params["itemId"], true)
		if !canCoordinate(r.actor(), w, r.roles(w.String("project_id"), r.actor())) {
			workDenied("无权设置任务依赖")
		}
		before := r.workRow(w.String("project_id"), r.body().Text("predecessorId"), false)
		if before.String("id") == w.String("id") || before.String("subsystem_id") != w.String("subsystem_id") {
			invalid("DEPENDENCY_INVALID", "依赖必须属于同一项目和子系统，且不能指向自身")
		}
		pending := []string{w.String("id")}
		visited := map[string]bool{}
		for len(pending) > 0 {
			current := pending[0]
			pending = pending[1:]
			if current == before.String("id") {
				workConflict("任务依赖不能形成循环")
			}
			if !visited[current] {
				visited[current] = true
				pending = append(pending, r.strings("SELECT successor_id FROM ts_work_dependency WHERE predecessor_id=?", current)...)
			}
			if len(visited) > 10000 {
				workConflict("依赖关系过多，无法安全验证")
			}
		}
		r.exec("INSERT INTO ts_work_dependency(project_id,predecessor_id,successor_id,created_by,created_at) VALUES(?,?,?,?,?)", w["project_id"], before["id"], w["id"], r.actor(), now())
		r.workEvent(w, "DEPENDENCY_ADDED", w.String("status"), w.String("status"), "新增前置任务")
		return r.workDetail(w)
	})
	a.workDiscussionRoutes(base)
}

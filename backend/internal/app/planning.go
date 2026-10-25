package app

import (
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

func planningStale() { conflict("STALE_SCHEDULE", "排期已变化，请刷新后重试") }
func (r *Request) planEditor(project string) Object {
	p := r.one("SELECT * FROM ts_project WHERE id=? FOR UPDATE", project)
	if p == nil {
		missing()
	}
	r.scope(project, "", true)
	if !r.enabledMember(project, r.actor()) {
		missing()
	}
	return p
}
func (r *Request) planManager(project string, writable bool) Object {
	p := r.scope(project, "", writable)
	if !contains(r.roles(project, r.actor()), "MANAGER") {
		abort(403, "PLAN_MANAGER_REQUIRED", "只有项目经理可以发布正式排期和管理团队容量")
	}
	return p
}
func hours(value *decimal.Decimal) decimal.Decimal {
	if value == nil || value.Exponent() < -2 || value.IsNegative() || value.GreaterThan(decimal.NewFromInt(24)) {
		invalid("HOURS_INVALID", "工时须为 0 至 24，最多两位小数")
	}
	return *value
}
func planningText(value string) string {
	value = strings.TrimSpace(value)
	if length(value) > 2000 {
		invalid("TEXT_TOO_LONG", "说明超过长度限制")
	}
	return value
}
func parseDay(value string) time.Time {
	day, err := time.Parse("2006-01-02", value)
	if err != nil {
		invalid("INVALID_REQUEST", "日期格式不正确")
	}
	return day
}
func weekMonday(day time.Time) time.Time {
	offset := (int(day.Weekday()) + 6) % 7
	return day.AddDate(0, 0, -offset)
}
func weekStart(value string) time.Time {
	day := parseDay(value)
	if day.Weekday() != time.Monday {
		invalid("WEEK_INVALID", "请选择周一作为一周的开始日期")
	}
	return day
}
func (r *Request) scheduleSettings(lock bool) Object {
	q := "SELECT weekday_hours,weekend_hours,revision FROM ts_schedule_settings WHERE id=1"
	if lock {
		q += " FOR UPDATE"
	}
	return r.one(q)
}
func (r *Request) plan(project string) Object {
	return r.one("SELECT * FROM ts_schedule_plan WHERE project_id=?", project)
}
func (r *Request) allocations(project string, published bool) Rows {
	if !published {
		return r.query("SELECT item_id,user_id,work_date,hours FROM ts_schedule_draft WHERE project_id=? ORDER BY work_date,item_id,user_id", project)
	}
	return r.query("SELECT a.item_id,a.user_id,a.work_date,a.hours FROM ts_schedule_allocation a JOIN ts_schedule_plan p ON p.project_id=a.project_id AND p.published_version=a.version_no WHERE a.project_id=? ORDER BY a.work_date,a.item_id,a.user_id", project)
}
func (r *Request) visibleAllocations(project string, from time.Time, published bool) Rows {
	table, join := "ts_schedule_draft", ""
	if published {
		table = "ts_schedule_allocation"
		join = "JOIN ts_schedule_plan plan ON plan.project_id=a.project_id AND plan.published_version=a.version_no"
	}
	out := Rows{}
	for _, row := range r.query("SELECT a.item_id,w.item_key,w.title,w.type,w.status,w.subsystem_id,w.owner_id,a.user_id,a.work_date,a.hours FROM "+table+" a "+join+" JOIN ts_work_item w ON w.project_id=a.project_id AND w.id=a.item_id JOIN ts_project_member viewer ON viewer.project_id=a.project_id AND viewer.user_id=? LEFT JOIN ts_subsystem s ON s.project_id=w.project_id AND s.id=w.subsystem_id LEFT JOIN ts_subsystem_member grant_row ON grant_row.project_id=w.project_id AND grant_row.subsystem_id=w.subsystem_id AND grant_row.user_id=? WHERE a.project_id=? AND a.work_date>=? AND a.work_date<? AND (w.subsystem_id IS NULL OR s.restricted=FALSE OR grant_row.user_id IS NOT NULL) ORDER BY a.work_date,w.priority,w.item_key,a.user_id", r.actor(), r.actor(), project, from.Format("2006-01-02"), from.AddDate(0, 0, 7).Format("2006-01-02")) {
		out = append(out, selected(row, "item_id", "item_key", "title", "type", "status", "subsystem_id", "owner_id", "user_id", "work_date", "hours"))
	}
	return out
}
func (r *Request) week(project string, from time.Time) Object {
	projectRow := r.project(project)
	manager := contains(r.roles(project, r.actor()), "MANAGER")
	canEdit := projectRow.String("status") != "ARCHIVED" && r.enabledMember(project, r.actor())
	p := r.plan(project)
	rev := int64(-1)
	draft, history := Rows{}, Rows{}
	if canEdit || manager {
		rev = p.Int("draft_revision")
		draft = r.visibleAllocations(project, from, false)
	}
	if manager {
		for _, v := range r.query("SELECT version_no,reason,conflict_reason,published_by,published_at FROM ts_schedule_version WHERE project_id=? ORDER BY version_no DESC LIMIT 20", project) {
			history = append(history, selected(v, "version_no", "reason", "conflict_reason", "published_by", "published_at"))
		}
	}
	return Object{"weekStart": from.Format("2006-01-02"), "draftRevision": rev, "publishedVersion": p.Int("published_version"), "canManage": manager, "canEdit": canEdit, "draft": draft, "published": r.visibleAllocations(project, from, true), "history": history}
}
func (r *Request) validateAllocation(project string, w Object, user string) {
	r.validateAllocationTarget(project, w, user, false)
}
func (r *Request) validateAllocationTarget(project string, w Object, user string, retained bool) {
	if !contains([]string{"TASK", "BUG"}, w.String("type")) {
		invalid("SCHEDULE_ITEM_INVALID", "只允许为未结束的任务或 BUG 排期")
	}
	if contains(terminal, w.String("status")) && !retained {
		invalid("SCHEDULE_ITEM_INVALID", "工作项 "+w.String("item_key")+"（"+w.String("title")+"）已结束，不能新增或修改排期；请移除尚未发布的草案安排")
	}
	if r.count("SELECT COUNT(*) FROM ts_work_item WHERE project_id=? AND parent_id=? AND status NOT IN ('DONE','CLOSED','CANCELLED','WONT_FIX')", project, w["id"]) > 0 {
		invalid("SCHEDULE_PARENT_INVALID", "父任务由子任务汇总，请为具体子任务排期")
	}
	if user != w.String("owner_id") && r.count("SELECT COUNT(*) FROM ts_work_collaborator WHERE item_id=? AND user_id=?", w["id"], user) == 0 {
		invalid("SCHEDULE_MEMBER_INVALID", "排期成员须为工作项负责人或协作者")
	}
	if !r.enabledMember(project, user) || (w.String("subsystem_id") != "" && r.subsystemFor(project, w.String("subsystem_id"), user) == nil) {
		invalid("SCHEDULE_MEMBER_INVALID", "排期成员须仍可访问工作项")
	}
}

const publishedHours = `SELECT COALESCE(SUM(a.hours),0) AS hours FROM ts_schedule_allocation a JOIN ts_schedule_plan p ON p.project_id=a.project_id AND p.published_version=a.version_no JOIN ts_project project ON project.id=a.project_id AND project.status<>'ARCHIVED' JOIN ts_project_member member ON member.project_id=a.project_id AND member.user_id=a.user_id JOIN ts_user user_account ON user_account.id=a.user_id AND user_account.enabled=TRUE WHERE a.user_id=? AND a.work_date=?`

func (r *Request) totalHours(user, day, except string) decimal.Decimal {
	q := publishedHours
	args := []any{user, day}
	if except != "" {
		q += " AND a.project_id<>?"
		args = append(args, except)
	}
	value := r.one(q, args...).Decimal("hours")
	if value == nil {
		return decimal.Zero
	}
	return *value
}
func defaultHours(settings Object, day time.Time) decimal.Decimal {
	key := "weekday_hours"
	if day.Weekday() == time.Saturday || day.Weekday() == time.Sunday {
		key = "weekend_hours"
	}
	return *settings.Decimal(key)
}
func capacityValues(settings, override Object, day time.Time) (decimal.Decimal, decimal.Decimal, decimal.Decimal, decimal.Decimal) {
	base := defaultHours(settings, day)
	leave, reserved := decimal.Zero, decimal.Zero
	if override != nil {
		if override["base_hours"] != nil {
			base = *override.Decimal("base_hours")
		}
		leave = *override.Decimal("leave_hours")
		reserved = *override.Decimal("reserved_hours")
	}
	available := decimal.Max(base.Sub(leave).Sub(reserved), decimal.Zero)
	return base, leave, reserved, available
}
func (r *Request) capacity(project string, from time.Time) Rows {
	r.planManager(project, false)
	settings := r.scheduleSettings(false)
	visible := map[string]decimal.Decimal{}
	for _, row := range r.visibleAllocations(project, from, true) {
		key := row.String("userId") + ":" + row.String("workDate")
		visible[key] = visible[key].Add(*row.Decimal("hours"))
	}
	out := Rows{}
	for _, member := range r.members(project) {
		if !member.Bool("enabled") {
			continue
		}
		for offset := 0; offset < 7; offset++ {
			day := from.AddDate(0, 0, offset)
			stamp := day.Format("2006-01-02")
			user := member.String("id")
			override := r.one("SELECT * FROM ts_capacity_day WHERE user_id=? AND work_date=?", user, stamp)
			base, leave, reserved, available := capacityValues(settings, override, day)
			total := r.totalHours(user, stamp, "")
			projectHours := visible[user+":"+stamp]
			var rev, baseOverride any
			if override != nil {
				rev = override["revision"]
				baseOverride = override["base_hours"]
			}
			out = append(out, Object{"userId": user, "displayName": member["displayName"], "workDate": stamp, "baseHours": base, "baseOverrideHours": baseOverride, "leaveHours": leave, "reservedHours": reserved, "availableHours": available, "visibleProjectHours": projectHours, "otherHours": decimal.Max(total.Sub(projectHours), decimal.Zero), "totalHours": total, "overloaded": total.GreaterThan(available), "revision": rev})
		}
	}
	return out
}
func (r *Request) planConflicts(project string, draft Rows, settings Object) Rows {
	out := Rows{}
	personHours := map[string]decimal.Decimal{}
	earliest, latest := map[string]string{}, map[string]string{}
	for _, entry := range draft {
		personKey := entry.String("user_id") + ":" + entry.String("work_date")
		personHours[personKey] = personHours[personKey].Add(*entry.Decimal("hours"))
		item, day := entry.String("item_id"), entry.String("work_date")
		if earliest[item] == "" || day < earliest[item] {
			earliest[item] = day
		}
		if latest[item] == "" || day > latest[item] {
			latest[item] = day
		}
		w := r.one("SELECT target_date FROM ts_work_item WHERE project_id=? AND id=?", project, item)
		if w.String("target_date") != "" && day > w.String("target_date") {
			out = append(out, Object{"code": "AFTER_TARGET_DATE", "userId": entry["user_id"], "itemId": item, "workDate": day, "plannedHours": entry["hours"], "availableHours": nil})
		}
	}
	keys := []string{}
	for key := range personHours {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		sep := strings.LastIndex(key, ":")
		user, day := key[:sep], key[sep+1:]
		override := r.one("SELECT * FROM ts_capacity_day WHERE user_id=? AND work_date=?", user, day)
		_, _, _, available := capacityValues(settings, override, parseDay(day))
		total := personHours[key].Add(r.totalHours(user, day, project))
		if total.GreaterThan(available) {
			out = append(out, Object{"code": "OVER_CAPACITY", "userId": user, "itemId": nil, "workDate": day, "plannedHours": total, "availableHours": available})
		}
	}
	for _, dep := range r.query("SELECT predecessor_id,successor_id FROM ts_work_dependency WHERE project_id=?", project) {
		end, start := latest[dep.String("predecessor_id")], earliest[dep.String("successor_id")]
		if end != "" && start != "" && end > start {
			out = append(out, Object{"code": "DEPENDENCY_DATE", "userId": nil, "itemId": dep["successor_id"], "workDate": start, "plannedHours": nil, "availableHours": nil})
		}
	}
	return out
}
func allocationFingerprint(rows Rows) string {
	keys := []string{}
	for _, row := range rows {
		keys = append(keys, row.String("item_id")+":"+row.String("user_id")+":"+row.String("work_date")+":"+row.Decimal("hours").String())
	}
	sort.Strings(keys)
	return strings.Join(keys, "\n")
}
func (r *Request) publishPlan() any {
	project := r.Params["projectId"]
	r.planManager(project, true)
	settings := r.scheduleSettings(true)
	r.one("SELECT id FROM ts_project WHERE id=? FOR UPDATE", project)
	plan := r.plan(project)
	b := r.body()
	if plan == nil || plan.Int("draft_revision") != b.OptionalInteger("revision", 0, 1<<62, 0) {
		planningStale()
	}
	draft, before := r.allocations(project, false), r.allocations(project, true)
	if len(draft) == 0 && plan.Int("published_version") == 0 {
		invalid("PLAN_EMPTY", "请先编制至少一条任务排期")
	}
	reason := planningText(b.Text("reason"))
	if plan.Int("published_version") > 0 && reason == "" {
		invalid("REASON_REQUIRED", "调整已发布排期须填写变更原因")
	}
	if allocationFingerprint(draft) == allocationFingerprint(before) {
		invalid("PLAN_UNCHANGED", "草案与已发布计划相同")
	}
	r.validateScheduleDraft(project, draft, before)
	conflicts := r.planConflicts(project, draft, settings)
	if preview := b.Text("previewToken"); preview != "" && preview != schedulePreviewToken(plan, draft, before, conflicts) {
		conflict("STALE_SCHEDULE_PREVIEW", "草案、已发布版本或人员容量已变化，请重新预览后发布")
	}
	conflictReason := planningText(b.Text("conflictReason"))
	if len(conflicts) > 0 && conflictReason == "" {
		conflict("PLAN_CONFLICT_REASON_REQUIRED", "计划存在人员超载、目标日期或依赖冲突，请填写保留冲突的原因")
	}
	version := plan.Int("published_version") + 1
	publishedAt := now()
	r.exec("INSERT INTO ts_schedule_version(project_id,version_no,reason,conflict_reason,published_by,published_at) VALUES(?,?,?,?,?,?)", project, version, reason, conflictReason, r.actor(), publishedAt)
	for _, entry := range draft {
		r.exec("INSERT INTO ts_schedule_allocation(project_id,version_no,item_id,user_id,work_date,hours) VALUES(?,?,?,?,?,?)", project, version, entry["item_id"], entry["user_id"], entry["work_date"], entry["hours"])
	}
	if r.exec("UPDATE ts_schedule_plan SET published_version=published_version+1,updated_by=?,updated_at=? WHERE project_id=? AND draft_revision=? AND published_version=?", r.actor(), publishedAt, project, plan["draft_revision"], plan["published_version"]) != 1 {
		planningStale()
	}
	targets := []string{}
	for _, entry := range append(before, draft...) {
		targets = append(targets, entry.String("user_id"))
	}
	for _, user := range unique(targets) {
		if user != r.actor() && r.enabledMember(project, user) {
			r.exec("INSERT INTO ts_schedule_notification(id,project_id,version_no,user_id,created_at) VALUES(?,?,?,?,?)", id(), project, version, user, publishedAt)
		}
	}
	return Object{"version": version, "conflicts": conflicts, "publishedAt": publishedAt}
}
func (a *App) planningRoutes() {
	base := "/api/v1/projects/{projectId}/schedule"
	a.route("GET", base+"/publish-preview", false, func(r *Request) any { return r.schedulePreview(r.Params["projectId"]) })
	a.route("GET", "/api/v1/planning/settings", false, func(r *Request) any {
		return selected(r.scheduleSettings(false), "weekday_hours", "weekend_hours", "revision")
	})
	a.route("PUT", "/api/v1/planning/settings", false, func(r *Request) any {
		r.admin()
		b := r.body()
		settings := r.scheduleSettings(true)
		if settings.Int("revision") != b.OptionalInteger("revision", 0, 1<<62, 0) {
			planningStale()
		}
		weekday, weekend := hours(b.Decimal("weekdayHours")), hours(b.Decimal("weekendHours"))
		if r.exec("UPDATE ts_schedule_settings SET weekday_hours=?,weekend_hours=?,revision=revision+1 WHERE id=1 AND revision=?", weekday, weekend, settings["revision"]) != 1 {
			planningStale()
		}
		return selected(r.scheduleSettings(false), "weekday_hours", "weekend_hours", "revision")
	})
	a.route("GET", base, false, func(r *Request) any {
		return r.week(r.Params["projectId"], weekStart(r.HTTP.URL.Query().Get("weekStart")))
	})
	a.route("PUT", base+"/draft", false, func(r *Request) any {
		project := r.Params["projectId"]
		r.planEditor(project)
		b := r.body()
		item, user, day := b.Text("itemId"), b.Text("userId"), b.Text("workDate")
		if b["itemId"] == nil || b["userId"] == nil || b["workDate"] == nil {
			invalid("SCHEDULE_ENTRY_INVALID", "请选择工作项、成员和日期")
		}
		parsed := parseDay(day)
		value := hours(b.Decimal("hours"))
		w := r.workRow(project, item, false)
		if value.IsPositive() {
			r.validateAllocation(project, w, user)
		}
		r.one("SELECT id FROM ts_project WHERE id=? FOR UPDATE", project)
		plan := r.plan(project)
		if plan == nil {
			r.exec("INSERT INTO ts_schedule_plan(project_id,updated_by,updated_at) VALUES(?,?,?)", project, r.actor(), now())
			plan = r.plan(project)
		}
		if plan.Int("draft_revision") != b.OptionalInteger("revision", 0, 1<<62, 0) {
			planningStale()
		}
		r.exec("DELETE FROM ts_schedule_draft WHERE project_id=? AND item_id=? AND user_id=? AND work_date=?", project, item, user, day)
		if value.IsPositive() {
			r.exec("INSERT INTO ts_schedule_draft(project_id,item_id,user_id,work_date,hours) VALUES(?,?,?,?,?)", project, item, user, day, value)
		}
		if r.exec("UPDATE ts_schedule_plan SET draft_revision=draft_revision+1,updated_by=?,updated_at=? WHERE project_id=? AND draft_revision=?", r.actor(), now(), project, plan["draft_revision"]) != 1 {
			planningStale()
		}
		return r.week(project, weekMonday(parsed))
	})
	a.route("POST", base+"/publish", false, func(r *Request) any { return r.publishPlan() })
	a.route("GET", base+"/capacity", false, func(r *Request) any {
		return r.capacity(r.Params["projectId"], weekStart(r.HTTP.URL.Query().Get("weekStart")))
	})
	a.route("PUT", base+"/capacity/{memberId}/{date}", false, func(r *Request) any {
		project, user, day := r.Params["projectId"], r.Params["memberId"], r.Params["date"]
		r.planManager(project, true)
		parsed := parseDay(day)
		if !r.enabledMember(project, user) {
			missing()
		}
		b := r.body()
		var baseHours any
		if b["baseHours"] != nil {
			baseHours = hours(b.Decimal("baseHours"))
		}
		leave, reserved := hours(b.Decimal("leaveHours")), hours(b.Decimal("reservedHours"))
		r.scheduleSettings(true)
		current := r.one("SELECT * FROM ts_capacity_day WHERE user_id=? AND work_date=?", user, day)
		if current == nil {
			if b["revision"] != nil {
				planningStale()
			}
			r.exec("INSERT INTO ts_capacity_day(user_id,work_date,base_hours,leave_hours,reserved_hours,updated_by,updated_at) VALUES(?,?,?,?,?,?,?)", user, day, baseHours, leave, reserved, r.actor(), now())
		} else {
			if b["revision"] == nil || current.Int("revision") != b.OptionalInteger("revision", 0, 1<<62, 0) {
				planningStale()
			}
			if r.exec("UPDATE ts_capacity_day SET base_hours=?,leave_hours=?,reserved_hours=?,revision=revision+1,updated_by=?,updated_at=? WHERE user_id=? AND work_date=? AND revision=?", baseHours, leave, reserved, r.actor(), now(), user, day, current["revision"]) != 1 {
				planningStale()
			}
		}
		for _, row := range r.capacity(project, weekMonday(parsed)) {
			if row.String("userId") == user && row.String("workDate") == day {
				return row
			}
		}
		missing()
		return nil
	})
	a.boardRoutes()
}

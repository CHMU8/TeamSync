package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strings"

	"github.com/google/uuid"
)

type ganttTaskInput struct {
	ID           string  `json:"id"`
	ParentID     *string `json:"parentId"`
	SubsystemID  *string `json:"subsystemId"`
	SourceWorkID *string `json:"sourceWorkId"`
	OwnerID      *string `json:"ownerId"`
	Title        string  `json:"title"`
	Notes        string  `json:"notes"`
	StartDate    *string `json:"startDate"`
	EndDate      *string `json:"endDate"`
	Progress     int     `json:"progress"`
	Priority     *int    `json:"priority"`
	ActualStart  *string `json:"actualStartDate"`
	ActualEnd    *string `json:"actualEndDate"`
	Status       string  `json:"status"`
	Milestone    bool    `json:"milestone"`
	SortOrder    int     `json:"sortOrder"`
}
type ganttDependencyInput struct {
	PredecessorID string `json:"predecessorId"`
	SuccessorID   string `json:"successorId"`
	LagDays       int    `json:"lagDays"`
}
type ganttInput struct {
	Tasks        []ganttTaskInput       `json:"tasks"`
	Dependencies []ganttDependencyInput `json:"dependencies"`
}

func ganttID(value string) bool {
	u, err := uuid.Parse(value)
	return err == nil && len(value) == 36 && u.String() == value
}
func ganttString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
func ganttPointer(value *string) *string {
	if value == nil || strings.TrimSpace(*value) == "" {
		return nil
	}
	text := strings.TrimSpace(*value)
	return &text
}
func ganttInvalid(message string) { invalid("GANTT_INVALID", message) }
func (r *Request) ganttCanEdit(project Object) bool {
	return project.String("status") != "ARCHIVED" && r.enabledMember(project.String("id"), r.actor())
}
func (r *Request) ganttPlan(project string, planIDs ...string) Object {
	listing := r.ganttPlans(project)
	plan := r.one("SELECT * FROM ts_gantt_plan WHERE project_id=? AND active_slot=1", project)
	if len(planIDs) > 0 && planIDs[0] != "" {
		plan = r.ganttPlanRow(project, planIDs[0])
	}
	result := Object{"id": nil, "name": "项目计划", "status": nil, "revision": int64(0), "updatedAt": nil, "updatedBy": nil,
		"canEdit": listing["canEdit"], "plans": listing["plans"], "activePlanId": listing["activePlanId"], "tasks": Rows{}, "dependencies": Rows{}}
	if plan != nil {
		for key, value := range ganttPlanSummary(plan) {
			result[key] = value
		}
	} else {
		return result
	}
	planID := plan.String("id")
	visible := map[string]bool{}
	rows := r.query(`SELECT t.*,w.item_key AS source_work_key,w.work_number AS source_work_number,w.status AS source_work_status,
		w.title AS source_work_title,w.owner_id AS source_work_owner_id,w.target_date AS source_work_target_date,u.display_name AS source_work_owner_name FROM ts_gantt_task t
		LEFT JOIN ts_subsystem s ON s.project_id=t.project_id AND s.id=t.subsystem_id
		LEFT JOIN ts_subsystem_member m ON m.project_id=s.project_id AND m.subsystem_id=s.id AND m.user_id=?
		LEFT JOIN ts_work_item w ON w.project_id=t.project_id AND w.id=t.source_work_id
		LEFT JOIN ts_user u ON u.id=w.owner_id
		LEFT JOIN ts_subsystem ws ON ws.project_id=w.project_id AND ws.id=w.subsystem_id
		LEFT JOIN ts_subsystem_member wm ON wm.project_id=ws.project_id AND wm.subsystem_id=ws.id AND wm.user_id=?
		WHERE t.project_id=? AND t.plan_id=? AND (t.subsystem_id IS NULL OR s.restricted=FALSE OR m.user_id IS NOT NULL)
		AND (t.source_work_id IS NULL OR (w.id IS NOT NULL AND (w.subsystem_id IS NULL OR ws.restricted=FALSE OR wm.user_id IS NOT NULL)))
		ORDER BY t.sort_order,t.id`, r.actor(), r.actor(), project, planID)
	for _, task := range rows {
		visible[task.String("id")] = true
	}
	tasks := Rows{}
	published := map[string]Object{}
	for _, row := range r.query(`SELECT a.item_id,SUM(a.hours) AS hours,MIN(a.work_date) AS first_date,MAX(a.work_date) AS last_date FROM ts_schedule_allocation a JOIN ts_schedule_plan plan ON plan.project_id=a.project_id AND plan.published_version=a.version_no WHERE a.project_id=? GROUP BY a.item_id`, project) {
		published[row.String("item_id")] = row
	}
	for _, task := range rows {
		view := selected(task, "id", "parent_id", "subsystem_id", "source_work_id", "owner_id", "title", "notes", "start_date", "end_date", "progress", "priority", "actual_start_date", "actual_end_date", "status", "milestone", "sort_order", "source_work_key", "source_work_number", "source_work_status", "source_work_title", "source_work_owner_id", "source_work_owner_name")
		if !visible[task.String("parent_id")] {
			view["parentId"] = nil
		}
		view["sourceWorkTargetDate"] = task["source_work_target_date"]
		view["sourceScheduledHours"], view["sourceScheduleFirstDate"], view["sourceScheduleLastDate"] = 0, nil, nil
		if hours := published[task.String("source_work_id")]; hours != nil {
			view["sourceScheduledHours"], view["sourceScheduleFirstDate"], view["sourceScheduleLastDate"] = hours["hours"], hours["first_date"], hours["last_date"]
		}
		tasks = append(tasks, view)
	}
	edges := Rows{}
	for _, edge := range r.query("SELECT predecessor_id,successor_id,lag_days FROM ts_gantt_dependency WHERE project_id=? AND plan_id=? ORDER BY predecessor_id,successor_id", project, planID) {
		if visible[edge.String("predecessor_id")] && visible[edge.String("successor_id")] {
			edges = append(edges, selected(edge, "predecessor_id", "successor_id", "lag_days"))
		}
	}
	result["tasks"], result["dependencies"] = tasks, edges
	return result
}

// Validate the complete graph before any row is replaced. Summary values are
// derived by the client from visible children, never stored as hidden totals.
func validateGantt(input *ganttInput) []int {
	if len(input.Tasks) > 1000 || len(input.Dependencies) > 4000 {
		ganttInvalid("一个计划最多包含 1000 个任务和 4000 条依赖")
	}
	byID, children := map[string]int{}, map[string][]string{}
	for index := range input.Tasks {
		task := &input.Tasks[index]
		task.Title, task.Notes = strings.TrimSpace(task.Title), strings.TrimSpace(task.Notes)
		task.ParentID, task.SubsystemID = ganttPointer(task.ParentID), ganttPointer(task.SubsystemID)
		task.SourceWorkID, task.OwnerID = ganttPointer(task.SourceWorkID), ganttPointer(task.OwnerID)
		task.StartDate, task.EndDate = ganttPointer(task.StartDate), ganttPointer(task.EndDate)
		task.ActualStart, task.ActualEnd = ganttPointer(task.ActualStart), ganttPointer(task.ActualEnd)
		if !ganttID(task.ID) || task.Title == "" || length(task.Title) > 200 || length(task.Notes) > 2000 {
			ganttInvalid("任务需要有效编号和名称，名称最多 200 字，备注最多 2000 字")
		}
		if _, exists := byID[task.ID]; exists {
			ganttInvalid("计划中的任务编号不能重复")
		}
		byID[task.ID] = index
		if task.Progress < 0 || task.Progress > 100 || task.SortOrder < 0 || task.SortOrder > 100000 {
			ganttInvalid("进度须为 0 至 100 的整数，任务顺序不能为负数")
		}
		if task.Priority != nil && (*task.Priority < 1 || *task.Priority > 3) {
			ganttInvalid("优先级须为高、中、低，或留空")
		}
		if !contains([]string{"NOT_STARTED", "IN_PROGRESS", "PAUSED", "DONE"}, task.Status) {
			ganttInvalid("任务状态不正确")
		}
		if (task.StartDate == nil) != (task.EndDate == nil) {
			ganttInvalid("请同时填写开始日期和完成日期，或同时留空")
		}
		if task.StartDate != nil {
			start, end := parseDay(*task.StartDate), parseDay(*task.EndDate)
			if start.Year() < 2000 || end.Year() > 2099 || end.Before(start) || end.Sub(start).Hours()/24 > 3650 {
				ganttInvalid("日期须在 2000 至 2099 年内，完成日期不能早于开始日期，单项工期最多十年")
			}
			if task.Milestone && !start.Equal(end) {
				ganttInvalid("里程碑的开始日期与完成日期须相同")
			}
		}
		for _, actual := range []*string{task.ActualStart, task.ActualEnd} {
			if actual == nil {
				continue
			}
			day := parseDay(*actual)
			if day.Year() < 2000 || day.Year() > 2099 {
				ganttInvalid("实际日期须在 2000 至 2099 年内")
			}
		}
		if task.ActualStart != nil && task.ActualEnd != nil {
			if *task.ActualEnd < *task.ActualStart {
				ganttInvalid("实际结束时间不能早于实际开始时间")
			}
			if task.Milestone && *task.ActualStart != *task.ActualEnd {
				ganttInvalid("里程碑的实际开始和结束须在同一天")
			}
		}
		if task.ParentID != nil {
			children[*task.ParentID] = append(children[*task.ParentID], task.ID)
		}
	}
	state, order := map[string]int{}, []int{}
	var visit func(string, int)
	visit = func(taskID string, depth int) {
		if depth > 8 || state[taskID] == 1 {
			ganttInvalid("任务层级不能循环，最多支持八层")
		}
		if state[taskID] == 2 {
			return
		}
		index, exists := byID[taskID]
		if !exists {
			ganttInvalid("上级任务须属于当前计划")
		}
		state[taskID] = 1
		task := &input.Tasks[index]
		if task.ParentID != nil {
			parentIndex, ok := byID[*task.ParentID]
			if !ok {
				ganttInvalid("上级任务须属于当前计划")
			}
			parent := input.Tasks[parentIndex]
			if parent.Milestone || parent.SubsystemID != nil && ganttString(parent.SubsystemID) != ganttString(task.SubsystemID) {
				ganttInvalid("里程碑不能包含子任务，受限范围的子任务须与上级处于同一范围")
			}
			visit(*task.ParentID, depth+1)
		}
		state[taskID] = 2
		order = append(order, index)
	}
	for _, task := range input.Tasks {
		visit(task.ID, 1)
		depth, cursor := 1, task.ParentID
		for cursor != nil {
			depth++
			if depth > 8 {
				ganttInvalid("任务层级最多支持八层")
			}
			cursor = input.Tasks[byID[*cursor]].ParentID
		}
	}
	for index := range input.Tasks {
		if len(children[input.Tasks[index].ID]) > 0 {
			input.Tasks[index].StartDate, input.Tasks[index].EndDate = nil, nil
			input.Tasks[index].Progress = 0
		}
	}
	seen, next := map[string]bool{}, map[string][]string{}
	for _, edge := range input.Dependencies {
		_, from := byID[edge.PredecessorID]
		_, to := byID[edge.SuccessorID]
		key := edge.PredecessorID + ":" + edge.SuccessorID
		if !from || !to || edge.PredecessorID == edge.SuccessorID || seen[key] || edge.LagDays < 0 || edge.LagDays > 365 {
			ganttInvalid("依赖须连接当前计划的不同任务，不能重复，间隔须为 0 至 365 天")
		}
		if len(children[edge.PredecessorID]) > 0 || len(children[edge.SuccessorID]) > 0 {
			ganttInvalid("请在具体子任务或里程碑之间建立依赖")
		}
		seen[key] = true
		next[edge.PredecessorID] = append(next[edge.PredecessorID], edge.SuccessorID)
	}
	state = map[string]int{}
	var dependencyVisit func(string)
	dependencyVisit = func(taskID string) {
		if state[taskID] == 1 {
			ganttInvalid("任务依赖不能形成循环")
		}
		if state[taskID] == 2 {
			return
		}
		state[taskID] = 1
		for _, successor := range next[taskID] {
			dependencyVisit(successor)
		}
		state[taskID] = 2
	}
	for _, task := range input.Tasks {
		dependencyVisit(task.ID)
	}
	return order
}

func (r *Request) saveGantt(project string, planIDs ...string) Object {
	r.planEditor(project)
	body := r.body()
	plan := r.one("SELECT * FROM ts_gantt_plan WHERE project_id=? AND active_slot=1 FOR UPDATE", project)
	if len(planIDs) > 0 && planIDs[0] != "" {
		plan = r.ganttPlanRow(project, planIDs[0])
	} else if _, supplied := body["planId"]; !supplied && r.count("SELECT COUNT(*) FROM ts_gantt_plan WHERE project_id=?", project) > 1 {
		abort(409, "GANTT_CLIENT_OUTDATED", "项目已启用多计划表，请刷新页面后再保存")
	}
	planID := ""
	if plan != nil {
		planID = plan.String("id")
	}
	if _, supplied := body["planId"]; supplied && body.Text("planId") != planID {
		conflict("GANTT_ACTIVE_CHANGED", "计划表已变化，请重新加载后再保存")
	}
	if plan == nil && r.count("SELECT COUNT(*) FROM ts_gantt_plan WHERE project_id=?", project) > 0 {
		conflict("GANTT_ACTIVE_REQUIRED", "请先选择或启用一张计划表")
	}
	expected := body.Integer("revision", 0, 1<<53-1)
	key := body.Text("requestKey")
	if !ganttID(key) || body["tasks"] == nil || body["dependencies"] == nil {
		ganttInvalid("请提供当前修订号、保存请求编号及完整任务和依赖")
	}
	rawTasks, ok := body["tasks"].([]any)
	if !ok {
		ganttInvalid("任务列表格式不正确")
	}
	for _, raw := range rawTasks {
		row, valid := raw.(map[string]any)
		if !valid {
			ganttInvalid("任务字段格式不正确")
		}
		for _, field := range []string{"priority", "actualStartDate", "actualEndDate", "status"} {
			if _, exists := row[field]; !exists {
				abort(409, "GANTT_CLIENT_OUTDATED", "甘特页面已更新，请刷新后再保存计划")
			}
		}
	}
	encoded, err := json.Marshal(body)
	must(err)
	var input ganttInput
	if err := json.Unmarshal(encoded, &input); err != nil {
		ganttInvalid("计划字段格式不正确")
	}
	if len(input.Tasks) > 1000 || len(input.Dependencies) > 4000 {
		ganttInvalid("一个计划最多包含 1000 个任务和 4000 条依赖")
	}
	canonical, err := json.Marshal(input)
	must(err)
	sum := sha256.Sum256(canonical)
	hash := hex.EncodeToString(sum[:])
	if plan != nil && plan.String("request_key") == key && plan.String("request_actor_id") == r.actor() {
		if plan.String("request_hash") != hash {
			conflict("GANTT_REQUEST_REUSED", "同一保存请求不能用于不同的计划内容")
		}
		return r.ganttPlan(project, planID)
	}
	if plan == nil && expected != 0 || plan != nil && plan.Int("revision") != expected {
		conflict("STALE_GANTT", "计划已被其他人更新，请重新加载后再编辑")
	}
	if plan == nil {
		planID = id()
	}
	previous := map[string]Object{}
	previousRows := r.query("SELECT * FROM ts_gantt_task WHERE project_id=? AND plan_id=? ORDER BY sort_order,id", project, planID)
	for _, task := range previousRows {
		previous[task.String("id")] = task
	}
	requestedIDs := []string{}
	for _, task := range input.Tasks {
		requestedIDs = append(requestedIDs, task.ID)
	}
	where, args := idSet("id", requestedIDs)
	if r.count("SELECT COUNT(*) FROM ts_gantt_task WHERE project_id=? AND plan_id<>? AND "+where, append([]any{project, planID}, args...)...) > 0 {
		ganttInvalid("任务编号属于其他计划表，请重新添加任务")
	}
	visible := map[string]bool{}
	if plan != nil {
		for _, task := range r.ganttPlan(project, planID)["tasks"].(Rows) {
			visible[task.String("id")] = true
		}
	}
	summaries := map[string]bool{}
	for _, task := range input.Tasks {
		if task.ParentID != nil {
			summaries[*task.ParentID] = true
		}
	}
	for index := range input.Tasks {
		task := &input.Tasks[index]
		if previous[task.ID] != nil && !visible[task.ID] {
			abort(403, "GANTT_SCOPE_REQUIRED", "不能修改当前无权访问的计划内容")
		}
		task.SubsystemID, task.SourceWorkID, task.OwnerID = ganttPointer(task.SubsystemID), ganttPointer(task.SourceWorkID), ganttPointer(task.OwnerID)
		if task.SourceWorkID != nil {
			work := r.workRow(project, *task.SourceWorkID, false)
			scope := work.String("subsystem_id")
			task.SubsystemID = ganttPointer(&scope)
			old := previous[task.ID]
			if old != nil && old.String("source_work_id") == *task.SourceWorkID {
				statusChanged := task.Status != old.String("status") && !(summaries[task.ID] && task.Status == "NOT_STARTED")
				if strings.TrimSpace(task.Title) != old.String("title") || ganttString(task.OwnerID) != old.String("owner_id") || statusChanged {
					invalid("GANTT_LINKED_FIELDS_READONLY", "关联任务的名称、业务负责人和工作状态由来源工作项维护，请进入工作项修改")
				}
			} else {
				task.Title = work.String("title")
				owner := work.String("owner_id")
				task.OwnerID = ganttPointer(&owner)
				if task.OwnerID != nil && (!r.enabledMember(project, owner) || task.SubsystemID != nil && r.subsystemFor(project, *task.SubsystemID, owner) == nil) {
					task.OwnerID = nil
				}
			}
		}
		r.scope(project, ganttString(task.SubsystemID), true)
		if task.OwnerID != nil {
			old := previous[task.ID]
			unchanged := old != nil && old.String("owner_id") == *task.OwnerID && old.String("subsystem_id") == ganttString(task.SubsystemID)
			if !unchanged && (!r.enabledMember(project, *task.OwnerID) || task.SubsystemID != nil && r.subsystemFor(project, *task.SubsystemID, *task.OwnerID) == nil) {
				ganttInvalid("负责人须为能访问该范围的启用项目成员")
			}
		}
	}
	// The client submits its visible graph. Validate it before restoring hidden
	// rows so guessed private IDs cannot become parents or dependency endpoints.
	validateGantt(&input)
	input = preserveHiddenGantt(input, previousRows, r.query("SELECT predecessor_id,successor_id,lag_days FROM ts_gantt_dependency WHERE project_id=? AND plan_id=?", project, planID), visible)
	order := validateGantt(&input)
	if plan == nil {
		r.exec("INSERT INTO ts_gantt_plan(id,project_id,name,active_slot,revision,updated_by,updated_at) VALUES(?,?,'项目计划',1,0,?,?)", planID, project, r.actor(), now())
	}
	r.writeGanttGraph(project, planID, input, order)
	r.exec("UPDATE ts_gantt_plan SET revision=revision+1,updated_by=?,updated_at=?,request_key=?,request_hash=?,request_actor_id=? WHERE project_id=? AND id=?", r.actor(), now(), key, hash, r.actor(), project, planID)
	r.audit(project, "GANTT_PLAN_SAVED", planID)
	return r.ganttPlan(project, planID)
}

func (r *Request) writeGanttGraph(project, planID string, input ganttInput, order []int) {
	r.exec("DELETE FROM ts_gantt_task WHERE project_id=? AND plan_id=?", project, planID)
	for _, index := range order {
		task := input.Tasks[index]
		var priority any
		if task.Priority != nil {
			priority = *task.Priority
		}
		r.exec(`INSERT INTO ts_gantt_task(project_id,plan_id,id,parent_id,subsystem_id,source_work_id,owner_id,title,notes,start_date,end_date,progress,priority,actual_start_date,actual_end_date,status,milestone,sort_order) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			project, planID, task.ID, nullable(ganttString(task.ParentID)), nullable(ganttString(task.SubsystemID)), nullable(ganttString(task.SourceWorkID)), nullable(ganttString(task.OwnerID)), task.Title, task.Notes, nullable(ganttString(task.StartDate)), nullable(ganttString(task.EndDate)), task.Progress, priority, nullable(ganttString(task.ActualStart)), nullable(ganttString(task.ActualEnd)), task.Status, task.Milestone, task.SortOrder)
	}
	sort.Slice(input.Dependencies, func(i, j int) bool {
		a, b := input.Dependencies[i], input.Dependencies[j]
		return a.PredecessorID+":"+a.SuccessorID < b.PredecessorID+":"+b.SuccessorID
	})
	for _, edge := range input.Dependencies {
		r.exec("INSERT INTO ts_gantt_dependency(project_id,plan_id,predecessor_id,successor_id,lag_days) VALUES(?,?,?,?,?)", project, planID, edge.PredecessorID, edge.SuccessorID, edge.LagDays)
	}
}

func storedGanttTask(row Object) ganttTaskInput {
	optional := func(key string) *string {
		if row[key] == nil || row.String(key) == "" {
			return nil
		}
		value := row.String(key)
		return &value
	}
	var priority *int
	if row["priority"] != nil {
		value := int(row.Int("priority"))
		priority = &value
	}
	return ganttTaskInput{ID: row.String("id"), ParentID: optional("parent_id"), SubsystemID: optional("subsystem_id"),
		SourceWorkID: optional("source_work_id"), OwnerID: optional("owner_id"), Title: row.String("title"), Notes: row.String("notes"),
		StartDate: optional("start_date"), EndDate: optional("end_date"), Progress: int(row.Int("progress")), Priority: priority,
		ActualStart: optional("actual_start_date"), ActualEnd: optional("actual_end_date"), Status: row.String("status"),
		Milestone: row.Bool("milestone"), SortOrder: int(row.Int("sort_order"))}
}

func preserveHiddenGantt(input ganttInput, previous Rows, edges Rows, visible map[string]bool) ganttInput {
	submitted := map[string]*ganttTaskInput{}
	for index := range input.Tasks {
		submitted[input.Tasks[index].ID] = &input.Tasks[index]
	}
	stored := map[string]ganttTaskInput{}
	for _, row := range previous {
		stored[row.String("id")] = storedGanttTask(row)
	}
	protectedLink := func() {
		conflict("GANTT_HIDDEN_DEPENDENCY", "此任务与当前不可见的计划内容有关联，请保留它或联系项目负责人调整关联")
	}
	for _, row := range previous {
		old := storedGanttTask(row)
		if !visible[old.ID] {
			if parent := ganttString(old.ParentID); visible[parent] && submitted[parent] == nil {
				protectedLink()
			}
			if parent := ganttString(old.ParentID); visible[parent] && submitted[parent] != nil {
				current, original := submitted[parent], stored[parent]
				if ganttString(current.StartDate) != ganttString(original.StartDate) || ganttString(current.EndDate) != ganttString(original.EndDate) || current.Progress != original.Progress || current.Milestone != original.Milestone {
					protectedLink()
				}
			}
			continue
		}
		if current := submitted[old.ID]; current != nil && old.ParentID != nil && !visible[*old.ParentID] && current.ParentID == nil {
			current.ParentID = old.ParentID
		}
	}
	for _, edge := range edges {
		from, to := edge.String("predecessor_id"), edge.String("successor_id")
		if visible[from] && visible[to] {
			continue
		}
		if visible[from] && submitted[from] == nil || visible[to] && submitted[to] == nil {
			protectedLink()
		}
		input.Dependencies = append(input.Dependencies, ganttDependencyInput{PredecessorID: from, SuccessorID: to, LagDays: int(edge.Int("lag_days"))})
	}
	for _, row := range previous {
		if !visible[row.String("id")] {
			input.Tasks = append(input.Tasks, storedGanttTask(row))
		}
	}
	return input
}

func (a *App) ganttRoutes() {
	a.route("GET", "/api/v1/projects/{projectId}/gantt", false, func(r *Request) any {
		return r.ganttPlan(r.Params["projectId"])
	})
	a.route("PUT", "/api/v1/projects/{projectId}/gantt", false, func(r *Request) any {
		return r.saveGantt(r.Params["projectId"])
	})
	base := "/api/v1/projects/{projectId}/gantt/plans"
	a.route("GET", base, false, func(r *Request) any { return r.ganttPlans(r.Params["projectId"]) })
	a.route("POST", base, false, func(r *Request) any { return r.createGanttPlan(r.Params["projectId"]) })
	a.route("GET", base+"/{planId}", false, func(r *Request) any { return r.ganttPlan(r.Params["projectId"], r.Params["planId"]) })
	a.route("PUT", base+"/{planId}", false, func(r *Request) any { return r.saveGantt(r.Params["projectId"], r.Params["planId"]) })
	a.route("PUT", base+"/{planId}/name", false, func(r *Request) any { return r.renameGanttPlan(r.Params["projectId"], r.Params["planId"]) })
	a.route("POST", base+"/{planId}/activate", false, func(r *Request) any { return r.activateGanttPlan(r.Params["projectId"], r.Params["planId"]) })
}

package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

func ganttPlanSummary(plan Object) Object {
	view := selected(plan, "id", "name", "revision", "updated_at", "updated_by")
	view["status"] = "INACTIVE"
	if plan["active_slot"] != nil {
		view["status"] = "ACTIVE"
	}
	return view
}

func (r *Request) ganttPlans(project string) Object {
	p := r.project(project)
	// Keep plan metadata and its graph in the same project snapshot while a
	// concurrent editor or activation waits for this read transaction to finish.
	r.one("SELECT id FROM ts_project WHERE id=? FOR SHARE", project)
	plans := Rows{}
	var active any
	for _, plan := range r.query("SELECT * FROM ts_gantt_plan WHERE project_id=? ORDER BY CASE WHEN active_slot=1 THEN 0 ELSE 1 END,name,id", project) {
		plans = append(plans, ganttPlanSummary(plan))
		if plan["active_slot"] != nil {
			active = plan["id"]
		}
	}
	return Object{"plans": plans, "activePlanId": active, "canEdit": r.ganttCanEdit(p)}
}

func (r *Request) ganttPlanRow(project, planID string) Object {
	plan := r.one("SELECT * FROM ts_gantt_plan WHERE project_id=? AND id=?", project, planID)
	if plan == nil {
		missing()
	}
	return plan
}

func (r *Request) createGanttPlan(project string) Object {
	r.planEditor(project)
	b := r.body()
	planID, name := b.Text("id"), required(b.Text("name"), 200, "请填写计划表名称（最多 200 字）")
	if !ganttID(planID) {
		ganttInvalid("请提供有效的计划表编号")
	}
	sourceID := b.Text("sourcePlanId")
	sourceRevision := int64(0)
	if sourceID != "" {
		if !ganttID(sourceID) || b["sourceRevision"] == nil {
			ganttInvalid("复制计划表须提供来源计划表和当前修订号")
		}
		sourceRevision = b.Integer("sourceRevision", 0, 1<<53-1)
	}
	encoded, err := json.Marshal(Object{"id": planID, "name": name, "sourcePlanId": sourceID, "sourceRevision": sourceRevision})
	must(err)
	sum := sha256.Sum256(encoded)
	hash := hex.EncodeToString(sum[:])
	if existing := r.one("SELECT * FROM ts_gantt_plan WHERE id=?", planID); existing != nil {
		if existing.String("project_id") != project || existing.String("creation_actor_id") != r.actor() || existing.String("creation_hash") != hash {
			conflict("GANTT_CREATE_REUSED", "此创建请求已使用，请刷新计划表列表后重试")
		}
		return r.ganttPlan(project, planID)
	}
	if r.count("SELECT COUNT(*) FROM ts_gantt_plan WHERE project_id=? AND LOWER(name)=LOWER(?)", project, name) > 0 {
		conflict("GANTT_PLAN_NAME_EXISTS", "此项目已有同名计划表，请使用不同名称")
	}
	input := ganttInput{Tasks: []ganttTaskInput{}, Dependencies: []ganttDependencyInput{}}
	if sourceID != "" {
		source := r.ganttPlanRow(project, sourceID)
		if source.Int("revision") != sourceRevision {
			conflict("STALE_GANTT", "来源计划表已变化，请重新加载后再复制")
		}
		// Copy only the graph visible to this actor, just like an export. New
		// task IDs keep subsequent edits and deep links isolated from the source.
		data, err := json.Marshal(r.ganttPlan(project, sourceID))
		must(err)
		must(json.Unmarshal(data, &input))
		mapping := map[string]string{}
		for _, task := range input.Tasks {
			mapping[task.ID] = id()
		}
		for index := range input.Tasks {
			task := &input.Tasks[index]
			task.ID = mapping[task.ID]
			if task.ParentID != nil {
				parent := mapping[*task.ParentID]
				task.ParentID = ganttPointer(&parent)
			}
			if task.OwnerID != nil && (!r.enabledMember(project, *task.OwnerID) || task.SubsystemID != nil && r.subsystemFor(project, *task.SubsystemID, *task.OwnerID) == nil) {
				task.OwnerID = nil
			}
		}
		for index := range input.Dependencies {
			edge := &input.Dependencies[index]
			edge.PredecessorID, edge.SuccessorID = mapping[edge.PredecessorID], mapping[edge.SuccessorID]
		}
	}
	order := validateGantt(&input)
	var active any
	if r.count("SELECT COUNT(*) FROM ts_gantt_plan WHERE project_id=?", project) == 0 {
		active = 1
	}
	r.exec("INSERT INTO ts_gantt_plan(id,project_id,name,active_slot,revision,updated_by,updated_at,creation_actor_id,creation_hash) VALUES(?,?,?,?,0,?,?,?,?)", planID, project, name, active, r.actor(), now(), r.actor(), hash)
	r.writeGanttGraph(project, planID, input, order)
	r.audit(project, "GANTT_PLAN_CREATED", planID)
	r.Status = 201
	return r.ganttPlan(project, planID)
}

func (r *Request) renameGanttPlan(project, planID string) Object {
	r.planEditor(project)
	plan := r.ganttPlanRow(project, planID)
	b := r.body()
	name := required(b.Text("name"), 200, "请填写计划表名称（最多 200 字）")
	if plan.String("name") == name {
		return r.ganttPlan(project, planID)
	}
	if b["revision"] == nil || plan.Int("revision") != b.Integer("revision", 0, 1<<53-1) {
		conflict("STALE_GANTT", "计划表已变化，请重新加载后再命名")
	}
	if r.count("SELECT COUNT(*) FROM ts_gantt_plan WHERE project_id=? AND id<>? AND LOWER(name)=LOWER(?)", project, planID, name) > 0 {
		conflict("GANTT_PLAN_NAME_EXISTS", "此项目已有同名计划表，请使用不同名称")
	}
	r.exec("UPDATE ts_gantt_plan SET name=?,revision=revision+1,updated_by=?,updated_at=? WHERE project_id=? AND id=?", name, r.actor(), now(), project, planID)
	r.audit(project, "GANTT_PLAN_RENAMED", planID)
	return r.ganttPlan(project, planID)
}

func (r *Request) activateGanttPlan(project, planID string) Object {
	r.planEditor(project)
	plan := r.ganttPlanRow(project, planID)
	b := r.body()
	if plan["active_slot"] != nil {
		return r.ganttPlan(project, planID)
	}
	if _, supplied := b["expectedActivePlanId"]; !supplied {
		ganttInvalid("请提供当前使用中的计划表编号")
	}
	active := r.one("SELECT id FROM ts_gantt_plan WHERE project_id=? AND active_slot=1", project)
	current := ""
	if active != nil {
		current = active.String("id")
	}
	if current != b.Text("expectedActivePlanId") {
		conflict("GANTT_ACTIVE_CHANGED", "使用中的计划表已变化，请重新加载后再切换")
	}
	if b["revision"] == nil || plan.Int("revision") != b.Integer("revision", 0, 1<<53-1) {
		conflict("STALE_GANTT", "计划表已变化，请重新加载后再启用")
	}
	// The project row lock serializes switches; the unique active slot also
	// enforces the invariant for every database writer, including concurrent ones.
	r.exec("UPDATE ts_gantt_plan SET active_slot=NULL,revision=revision+1,updated_by=?,updated_at=?,request_key=NULL,request_hash=NULL,request_actor_id=NULL WHERE project_id=? AND active_slot=1", r.actor(), now(), project)
	r.exec("UPDATE ts_gantt_plan SET active_slot=1,revision=revision+1,updated_by=?,updated_at=?,request_key=NULL,request_hash=NULL,request_actor_id=NULL WHERE project_id=? AND id=?", r.actor(), now(), project, planID)
	r.audit(project, "GANTT_PLAN_ACTIVATED", planID)
	return r.ganttPlan(project, planID)
}

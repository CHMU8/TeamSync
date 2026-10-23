package app

import (
	"context"
	"reflect"
	"testing"

	"github.com/CHMU8/TeamSync/backend/internal/config"
)

// This suite is called only by the guarded disposable-database integration test.
func testProjectGantt(t *testing.T, c config.Config, store *Store, admin *apiClient, clients map[string]*apiClient, users map[string]string, adminID string) {
	ctx := context.Background()
	one := func(q string, args ...any) Object { return store.One(ctx, store.DB, q, args...) }
	create := func(t *testing.T, title string) string {
		p := object(admin.call("POST", "/api/v1/projects", Object{"name": title}).expect(t, 201).O()["project"])
		base := "/api/v1/projects/" + p.String("id")
		for role, user := range users {
			admin.call("POST", base+"/members", Object{"userId": user, "roles": []string{role}}).expect(t, 201)
		}
		t.Cleanup(func() {
			preview := admin.call("GET", base+"/deletion-preview", nil).expect(t, 200).O()
			admin.call("DELETE", base, Object{"confirmName": p["name"], "confirmationToken": preview["confirmationToken"]}).expect(t, 204)
		})
		return base
	}
	task := func(title string) Object {
		return Object{"id": id(), "title": title, "notes": "真实隔离数据库", "startDate": "2026-10-02", "endDate": "2026-10-04", "progress": 20, "priority": nil, "actualStartDate": nil, "actualEndDate": nil, "status": "IN_PROGRESS", "milestone": false, "sortOrder": 0}
	}
	payload := func(revision int64, tasks Rows, edges Rows) Object {
		return Object{"revision": revision, "requestKey": id(), "tasks": tasks, "dependencies": edges}
	}
	t.Run("gantt_roundtrip_preserves_work_and_retries_are_idempotent", func(t *testing.T) {
		base := create(t, "独立甘特持久化验证")
		manager := clients["MANAGER"]
		empty := manager.call("GET", base+"/gantt", nil).expect(t, 200).O()
		if !empty.Bool("canEdit") || empty.Int("revision") != 0 || len(objects(empty["tasks"])) != 0 {
			t.Fatal("an empty project acquired fabricated plan data")
		}
		work := object(admin.call("POST", base+"/work-items", Object{"type": "TASK", "title": "现有业务任务", "description": "业务状态应独立", "priority": 2, "ownerId": users["DEVELOPMENT"]}).expect(t, 201).O()["item"])
		group, linked, milestone := task("交付阶段"), task("关联任务"), task("上线里程碑")
		linked["parentId"], linked["sourceWorkId"], linked["ownerId"] = group["id"], work["id"], users["DEVELOPMENT"]
		milestone["parentId"], milestone["milestone"], milestone["endDate"], milestone["sortOrder"] = group["id"], true, "2026-10-02", 2
		linked["sortOrder"] = 1
		edges := Rows{{"predecessorId": linked["id"], "successorId": milestone["id"], "lagDays": 2}}
		body := payload(0, Rows{group, linked, milestone}, edges)
		saved := manager.call("PUT", base+"/gantt", body).expect(t, 200).O()
		if saved.Int("revision") != 1 || len(objects(saved["tasks"])) != 3 || len(objects(saved["dependencies"])) != 1 {
			t.Fatal("complete graph did not persist atomically")
		}
		rows := objects(saved["tasks"])
		if _, ok := rows[1]["milestone"].(bool); !ok {
			t.Fatal("milestone was not returned as a JSON boolean")
		}
		if rows[0]["startDate"] != nil || rows[0]["endDate"] != nil || rows[0].Int("progress") != 0 || rows[1].String("sourceWorkKey") != work.String("itemKey") || rows[1].String("startDate") != "2026-10-02" {
			t.Fatal("summary totals or linked work metadata were incorrectly stored")
		}
		if manager.call("PUT", base+"/gantt", body).expect(t, 200).O().Int("revision") != 1 {
			t.Fatal("retry incremented the plan revision")
		}
		pid := one("SELECT project_id FROM ts_gantt_task WHERE id=?", linked["id"]).String("project_id")
		if one("SELECT COUNT(*) AS total FROM ts_audit_event WHERE project_id=? AND action='GANTT_PLAN_SAVED'", pid).Int("total") != 1 {
			t.Fatal("retry duplicated audit events")
		}
		linked["title"] = rows[1]["title"]
		linked["progress"] = 85
		manager.call("PUT", base+"/gantt", body).expect(t, 409)
		manager.call("PUT", base+"/gantt", payload(0, Rows{group, linked, milestone}, edges)).expect(t, 409)
		manager.call("PUT", base+"/gantt", payload(1, Rows{group, linked, milestone}, edges)).expect(t, 200)
		actual := object(admin.call("GET", base+"/work-items/"+work.String("id"), nil).expect(t, 200).O()["item"])
		if actual.String("status") != work.String("status") || actual.Int("revision") != work.Int("revision") {
			t.Fatal("changing independent plan progress changed its source work")
		}
		if one("SELECT updated_by FROM ts_gantt_plan WHERE project_id=?", pid).String("updated_by") != users["MANAGER"] {
			t.Fatal("save audit did not retain actual manager identity")
		}
	})
	t.Run("linked_business_fields_are_live_and_plan_cannot_edit_them", func(t *testing.T) {
		base := create(t, "关联计划单一业务来源")
		input := Object{"type": "TASK", "title": "业务名称一", "description": "保持业务和计划分工", "priority": 2, "ownerId": users["DEVELOPMENT"]}
		work := object(admin.call("POST", base+"/work-items", input).expect(t, 201).O()["item"])
		linked := task("手工副本")
		linked["sourceWorkId"] = work["id"]
		saved := clients["MANAGER"].call("PUT", base+"/gantt", payload(0, Rows{linked}, Rows{})).expect(t, 200).O()
		stored := objects(saved["tasks"])[0]
		input["title"], input["ownerId"], input["revision"] = "业务名称二", users["TEST"], work["revision"]
		work = object(admin.call("PUT", base+"/work-items/"+work.String("id"), input).expect(t, 200).O()["item"])
		work = object(admin.call("POST", base+"/work-items/"+work.String("id")+"/transition", Object{"toStatus": "IN_PROGRESS", "revision": work["revision"]}).expect(t, 200).O()["item"])
		current := objects(clients["MANAGER"].call("GET", base+"/gantt", nil).expect(t, 200).O()["tasks"])[0]
		if current.String("sourceWorkTitle") != "业务名称二" || current.String("sourceWorkOwnerId") != users["TEST"] || current.String("sourceWorkStatus") != "IN_PROGRESS" || current.String("title") != stored.String("title") {
			t.Fatal("live business source did not stay separate from historical plan storage")
		}
		for _, field := range []string{"title", "ownerId", "status"} {
			changed := Object{}
			for key, value := range current {
				changed[key] = value
			}
			changed[field] = map[string]any{"title": "计划乱改业务名称", "ownerId": users["MANAGER"], "status": "DONE"}[field]
			response := clients["MANAGER"].call("PUT", base+"/gantt", payload(1, Rows{changed}, Rows{})).expect(t, 400).Error
			if response.String("code") != "GANTT_LINKED_FIELDS_READONLY" {
				t.Fatal("linked business edit failed for an unrelated reason")
			}
		}
		current["startDate"], current["endDate"], current["progress"] = "2026-10-06", "2026-10-09", 70
		clients["MANAGER"].call("PUT", base+"/gantt", payload(1, Rows{current}, Rows{})).expect(t, 200)
		actual := object(admin.call("GET", base+"/work-items/"+work.String("id"), nil).expect(t, 200).O()["item"])
		if actual.Int("revision") != work.Int("revision") || actual.String("title") != work.String("title") || actual.String("ownerId") != work.String("ownerId") || actual.String("status") != work.String("status") {
			t.Fatal("a plan-only date/progress edit changed its business source")
		}
		child := task("下级计划任务")
		child["parentId"] = current["id"]
		current["status"], current["startDate"], current["endDate"], current["progress"] = "NOT_STARTED", nil, nil, 0
		clients["MANAGER"].call("PUT", base+"/gantt", payload(2, Rows{current, child}, Rows{})).expect(t, 200)
	})
	t.Run("gantt_invalid_graph_rolls_back_without_losing_existing_tasks", func(t *testing.T) {
		base := create(t, "甘特图完整图校验")
		a, b := task("任务 A"), task("任务 B")
		admin.call("PUT", base+"/gantt", payload(0, Rows{a, b}, Rows{})).expect(t, 200)
		bad := []Rows{
			{task("")},
			{a, a},
			{Object{"id": a["id"], "title": "不存在上级", "parentId": id()}},
			{Object{"id": a["id"], "title": "非法日期", "startDate": "2026-02-30", "endDate": "2026-03-01"}},
			{Object{"id": a["id"], "title": "半个日期", "startDate": "2026-10-02"}},
			{Object{"id": a["id"], "title": "非法里程碑", "milestone": true, "startDate": "2026-10-02", "endDate": "2026-10-03"}},
			{Object{"id": a["id"], "title": "过量进度", "progress": 101}},
			{Object{"id": a["id"], "title": "循环 A", "parentId": b["id"]}, Object{"id": b["id"], "title": "循环 B", "parentId": a["id"]}},
			{Object{"id": a["id"], "title": "非法负责人", "ownerId": id()}},
		}
		for _, tasks := range bad {
			defaults := Object{"priority": nil, "actualStartDate": nil, "actualEndDate": nil, "status": "NOT_STARTED"}
			for _, row := range tasks {
				for key, fallback := range defaults {
					if _, exists := row[key]; !exists {
						row[key] = fallback
					}
				}
			}
			admin.call("PUT", base+"/gantt", payload(1, tasks, Rows{})).expect(t, 400)
		}
		for _, edges := range []Rows{
			{{"predecessorId": a["id"], "successorId": a["id"], "lagDays": 0}},
			{{"predecessorId": a["id"], "successorId": b["id"], "lagDays": 0}, {"predecessorId": b["id"], "successorId": a["id"], "lagDays": 0}},
			{{"predecessorId": a["id"], "successorId": b["id"], "lagDays": 366}},
		} {
			admin.call("PUT", base+"/gantt", payload(1, Rows{a, b}, edges)).expect(t, 400)
		}
		other := create(t, "甘特工作项关联边界")
		work := object(admin.call("POST", other+"/work-items", Object{"type": "TASK", "title": "其他项目任务", "description": "禁止跨项目关联", "priority": 2}).expect(t, 201).O()["item"])
		foreign := task("跨项目关联")
		foreign["sourceWorkId"] = work["id"]
		admin.call("PUT", base+"/gantt", payload(1, Rows{foreign}, Rows{})).expect(t, 404)
		actual := admin.call("GET", base+"/gantt", nil).expect(t, 200).O()
		if actual.Int("revision") != 1 || len(objects(actual["tasks"])) != 2 {
			t.Fatal("invalid graph replaced or changed the existing plan")
		}
	})
	t.Run("gantt_selected_columns_roundtrip_and_legacy_client_cannot_clear_them", func(t *testing.T) {
		base := create(t, "甘特补充列与旧客户端保护")
		first, milestone := task("手动实绩"), task("交付点")
		first["priority"], first["actualStartDate"], first["actualEndDate"], first["status"] = 1, "2026-10-03", "2026-10-05", "PAUSED"
		milestone["milestone"], milestone["startDate"], milestone["endDate"] = true, "2026-10-08", "2026-10-08"
		milestone["priority"], milestone["actualStartDate"], milestone["actualEndDate"], milestone["status"], milestone["progress"] = 3, "2026-10-08", "2026-10-08", "DONE", 100
		body := payload(0, Rows{first, milestone}, Rows{{"predecessorId": first["id"], "successorId": milestone["id"], "lagDays": 1}})
		saved := admin.call("PUT", base+"/gantt", body).expect(t, 200).O()
		if saved.Int("revision") != 1 || len(objects(saved["dependencies"])) != 1 {
			t.Fatal("new columns or dependency failed to save")
		}
		rows := objects(admin.call("GET", base+"/gantt", nil).expect(t, 200).O()["tasks"])
		byID := map[string]Object{}
		for _, row := range rows {
			byID[row.String("id")] = row
		}
		actualFirst, actualMilestone := byID[first.String("id")], byID[milestone.String("id")]
		if actualFirst.Int("priority") != 1 || actualFirst.String("actualStartDate") != "2026-10-03" || actualFirst.String("actualEndDate") != "2026-10-05" || actualFirst.String("status") != "PAUSED" || actualMilestone.String("status") != "DONE" || actualMilestone.Int("progress") != 100 {
			t.Fatal("priority, actual dates or independent status were not returned")
		}
		if admin.call("PUT", base+"/gantt", body).expect(t, 200).O().Int("revision") != 1 {
			t.Fatal("retry changed the revision for the expanded graph")
		}
		oldClient := Object{}
		for key, value := range first {
			if key != "priority" && key != "actualStartDate" && key != "actualEndDate" && key != "status" {
				oldClient[key] = value
			}
		}
		admin.call("PUT", base+"/gantt", payload(1, Rows{oldClient}, Rows{})).expect(t, 409)
		for _, change := range []Object{
			{"priority": 0},
			{"priority": 4},
			{"status": "UNKNOWN"},
			{"actualStartDate": "2026-02-30"},
			{"actualStartDate": "2026-10-06", "actualEndDate": "2026-10-05"},
		} {
			bad := Object{}
			for key, value := range first {
				bad[key] = value
			}
			for key, value := range change {
				bad[key] = value
			}
			admin.call("PUT", base+"/gantt", payload(1, Rows{bad}, Rows{})).expect(t, 400)
		}
		actual := admin.call("GET", base+"/gantt", nil).expect(t, 200).O()
		preserved := map[string]Object{}
		for _, row := range objects(actual["tasks"]) {
			preserved[row.String("id")] = row
		}
		if actual.Int("revision") != 1 || len(preserved) != 2 || preserved[first.String("id")].String("status") != "PAUSED" {
			t.Fatal("invalid or old-client writes changed the saved graph")
		}
	})
	t.Run("every_project_role_can_edit_plan_and_stale_writes_still_conflict", func(t *testing.T) {
		base := create(t, "团队共同编制计划")
		var revision int64
		for _, role := range projectRoles {
			view := clients[role].call("GET", base+"/gantt", nil).expect(t, 200).O()
			if !view.Bool("canEdit") {
				t.Fatal("project member was offered a read-only plan: " + role)
			}
			rows := objects(view["tasks"])
			if len(rows) == 0 {
				rows = Rows{task("团队共同维护任务")}
			}
			rows[0]["notes"] = "由 " + role + " 保存"
			body := payload(revision, rows, Rows{})
			result := clients[role].call("PUT", base+"/gantt", body).expect(t, 200).O()
			revision++
			if result.Int("revision") != revision {
				t.Fatal("member save did not advance revision")
			}
			clients[role].call("PUT", base+"/gantt", payload(revision-1, rows, Rows{})).expect(t, 409)
		}
		outside := object(admin.call("POST", "/api/v1/projects", Object{"name": "未加入的计划"}).expect(t, 201).O()["project"])
		outsideBase := "/api/v1/projects/" + outside.String("id")
		clients["DESIGN"].call("GET", outsideBase+"/gantt", nil).expect(t, 404)
		clients["DESIGN"].call("PUT", outsideBase+"/gantt", payload(0, Rows{task("越权任务")}, Rows{})).expect(t, 404)
		preview := admin.call("GET", outsideBase+"/deletion-preview", nil).expect(t, 200).O()
		admin.call("DELETE", outsideBase, Object{"confirmName": outside["name"], "confirmationToken": preview["confirmationToken"]}).expect(t, 204)
	})
	t.Run("member_plan_save_preserves_hidden_tasks_and_cross_scope_dependencies", func(t *testing.T) {
		base := create(t, "甘特可见范围编辑")
		private := object(clients["MANAGER"].call("POST", base+"/subsystems", Object{"name": "受限计划", "restricted": true, "memberIds": []string{adminID}}).expect(t, 201).O()["subsystem"])
		group, public, hidden := task("公共汇总"), task("公开计划"), task("保密计划")
		public["parentId"], public["sortOrder"] = group["id"], 1
		hidden["parentId"], hidden["subsystemId"], hidden["sortOrder"] = group["id"], private["id"], 2
		edges := Rows{{"predecessorId": public["id"], "successorId": hidden["id"], "lagDays": 0}}
		admin.call("PUT", base+"/gantt", payload(0, Rows{group, public, hidden}, edges)).expect(t, 200)
		before := one("SELECT * FROM ts_gantt_task WHERE id=?", hidden["id"])
		view := clients["DESIGN"].call("GET", base+"/gantt", nil).expect(t, 200).O()
		visible := objects(view["tasks"])
		if !view.Bool("canEdit") || len(visible) != 2 || len(objects(view["dependencies"])) != 0 || visible[0]["startDate"] != nil {
			t.Fatal("visible editing leaked a hidden task or aggregate")
		}
		visible[1]["notes"] = "设计成员维护公开任务"
		saved := clients["DESIGN"].call("PUT", base+"/gantt", payload(1, visible, Rows{})).expect(t, 200).O()
		if saved.Int("revision") != 2 || !reflect.DeepEqual(before, one("SELECT * FROM ts_gantt_task WHERE id=?", hidden["id"])) {
			t.Fatal("saving visible graph changed hidden task fields")
		}
		if one("SELECT COUNT(*) AS total FROM ts_gantt_dependency WHERE project_id=?", before["project_id"]).Int("total") != 1 {
			t.Fatal("hidden dependency was removed")
		}
		clients["DESIGN"].call("PUT", base+"/gantt", payload(2, Rows{}, Rows{})).expect(t, 409)
		clients["DESIGN"].call("PUT", base+"/gantt", payload(2, Rows{visible[0]}, Rows{})).expect(t, 409)
		clients["DESIGN"].call("PUT", base+"/gantt", payload(2, append(visible, hidden), Rows{})).expect(t, 403)
		forged := Object{}
		for k, v := range visible[1] {
			forged[k] = v
		}
		forged["subsystemId"] = private["id"]
		clients["DESIGN"].call("PUT", base+"/gantt", payload(2, Rows{visible[0], forged}, Rows{})).expect(t, 404)
		store.Exec(ctx, store.DB, "DELETE FROM ts_subsystem_member WHERE subsystem_id=? AND user_id=?", private["id"], users["MANAGER"])
		managerView := clients["MANAGER"].call("GET", base+"/gantt", nil).expect(t, 200).O()
		if !managerView.Bool("canEdit") {
			t.Fatal("manager could not edit their visible scope")
		}
		clients["MANAGER"].call("PUT", base+"/gantt", payload(2, objects(managerView["tasks"]), Rows{})).expect(t, 200)
		admin.call("POST", "/api/v1/auth/role", Object{"role": "DESIGN"}).expect(t, 200)
		t.Cleanup(func() { admin.call("POST", "/api/v1/auth/role", Object{"role": "ALL"}).expect(t, 200) })
		own := admin.call("GET", base+"/gantt", nil).expect(t, 200).O()
		if !own.Bool("canEdit") {
			t.Fatal("selected non-manager role lost team plan editing")
		}
		admin.call("PUT", base+"/gantt", payload(3, objects(own["tasks"]), objects(own["dependencies"]))).expect(t, 200)
		admin.call("POST", "/api/v1/auth/role", Object{"role": "ALL"}).expect(t, 200)
		if !reflect.DeepEqual(before, one("SELECT * FROM ts_gantt_task WHERE id=?", hidden["id"])) {
			t.Fatal("hidden task did not survive later saves")
		}
	})
	t.Run("hidden_children_cannot_be_removed_or_changed_through_visible_parent", func(t *testing.T) {
		base := create(t, "受限子任务保护")
		private := object(admin.call("POST", base+"/subsystems", Object{"name": "私有任务", "restricted": true, "memberIds": []string{adminID}}).expect(t, 201).O()["subsystem"])
		parent, hidden := task("公开父任务"), task("隐藏子任务")
		hidden["parentId"], hidden["subsystemId"] = parent["id"], private["id"]
		admin.call("PUT", base+"/gantt", payload(0, Rows{parent, hidden}, Rows{})).expect(t, 200)
		view := clients["DESIGN"].call("GET", base+"/gantt", nil).expect(t, 200).O()
		rows := objects(view["tasks"])
		if len(rows) != 1 {
			t.Fatal("hidden child was exposed")
		}
		rows[0]["startDate"], rows[0]["endDate"] = "2026-10-02", "2026-10-06"
		clients["DESIGN"].call("PUT", base+"/gantt", payload(1, rows, Rows{})).expect(t, 409)
		clients["DESIGN"].call("PUT", base+"/gantt", payload(1, Rows{}, Rows{})).expect(t, 409)
		after := admin.call("GET", base+"/gantt", nil).expect(t, 200).O()
		if after.Int("revision") != 1 || len(objects(after["tasks"])) != 2 {
			t.Fatal("rejected parent change damaged private graph")
		}
	})
	t.Run("gantt_archive_is_readonly_and_empty_replace_is_persistent", func(t *testing.T) {
		base := create(t, "甘特归档和清空计划")
		admin.call("PUT", base+"/gantt", payload(0, Rows{task("已有任务")}, Rows{})).expect(t, 200)
		admin.call("POST", base+"/archive", Object{"revision": 0}).expect(t, 200)
		if admin.call("GET", base+"/gantt", nil).expect(t, 200).O().Bool("canEdit") {
			t.Fatal("archived project offered editable plans")
		}
		admin.call("PUT", base+"/gantt", payload(1, Rows{}, Rows{})).expect(t, 409)
		admin.call("POST", base+"/restore", Object{"revision": 1}).expect(t, 200)
		admin.call("PUT", base+"/gantt", payload(1, Rows{}, Rows{})).expect(t, 200)
		view := admin.call("GET", base+"/gantt", nil).expect(t, 200).O()
		if view.Int("revision") != 2 || len(objects(view["tasks"])) != 0 || len(objects(view["dependencies"])) != 0 {
			t.Fatal("clearing the graph did not persist")
		}
	})
	t.Run("gantt_deletion_preview_is_invalidated_and_subsystem_removes_only_its_tasks", func(t *testing.T) {
		base := create(t, "甘特删除边界")
		sub := object(admin.call("POST", base+"/subsystems", Object{"name": "计划子系统", "restricted": false}).expect(t, 201).O()["subsystem"])
		before := admin.call("GET", base+"/deletion-preview", nil).expect(t, 200).O()
		inside, outside := task("范围内计划"), task("范围外计划")
		inside["subsystemId"], outside["sortOrder"] = sub["id"], 1
		body := payload(0, Rows{inside, outside}, Rows{{"predecessorId": inside["id"], "successorId": outside["id"], "lagDays": 0}})
		admin.call("PUT", base+"/gantt", body).expect(t, 200)
		admin.call("DELETE", base, Object{"confirmName": before["name"], "confirmationToken": before["confirmationToken"]}).expect(t, 409)
		preview := admin.call("GET", base+"/deletion-preview", nil).expect(t, 200).O()
		if preview.Int("ganttPlanCount") != 1 || preview.Int("ganttTaskCount") != 2 {
			t.Fatal("project deletion omitted persisted gantt tasks")
		}
		path := base + "/subsystems/" + sub.String("id")
		preview = admin.call("GET", path+"/deletion-preview", nil).expect(t, 200).O()
		if preview.Int("ganttTaskCount") != 1 {
			t.Fatal("subsystem deletion included another task scope")
		}
		admin.call("DELETE", path, Object{"confirmName": sub["name"], "confirmationToken": preview["confirmationToken"]}).expect(t, 204)
		remaining := admin.call("GET", base+"/gantt", nil).expect(t, 200).O()
		if remaining.Int("revision") != 2 || len(objects(remaining["tasks"])) != 1 || objects(remaining["tasks"])[0].String("id") != outside.String("id") || len(objects(remaining["dependencies"])) != 0 {
			t.Fatal("subsystem deletion failed to update revision or preserve outside tasks")
		}
		admin.call("PUT", base+"/gantt", body).expect(t, 409)
	})
	testMultipleGanttPlans(t, c, store, admin, clients, users, adminID)
}

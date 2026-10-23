package app

import (
	"context"
	"net/url"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/CHMU8/TeamSync/backend/internal/config"
)

func testMultipleGanttPlans(t *testing.T, c config.Config, store *Store, admin *apiClient, clients map[string]*apiClient, users map[string]string, adminID string) {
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
	table := func(t *testing.T, base, name string) Object {
		return admin.call("POST", base+"/gantt/plans", Object{"id": id(), "name": name}).expect(t, 201).O()
	}
	task := func(title string) Object {
		return Object{"id": id(), "title": title, "notes": "多计划隔离验证", "startDate": "2026-10-23", "endDate": "2026-10-25", "progress": 30, "priority": 2, "actualStartDate": nil, "actualEndDate": nil, "status": "IN_PROGRESS", "milestone": false, "sortOrder": 0}
	}
	save := func(t *testing.T, base string, plan Object, tasks Rows, edges Rows) Object {
		return admin.call("PUT", base+"/gantt/plans/"+plan.String("id"), Object{"planId": plan["id"], "revision": plan["revision"], "requestKey": id(), "tasks": tasks, "dependencies": edges}).expect(t, 200).O()
	}
	activate := func(plan Object, active any) Object {
		return Object{"revision": plan["revision"], "expectedActivePlanId": active}
	}
	t.Run("multiple_plans_default_active_and_graphs_stay_isolated", func(t *testing.T) {
		base := create(t, "多计划内容隔离")
		a := table(t, base, "当前交付计划")
		if a.String("status") != "ACTIVE" || a.String("activePlanId") != a.String("id") {
			t.Fatal("first table was not active")
		}
		first, second := task("当前任务 A"), task("当前任务 B")
		second["sortOrder"] = 1
		a = save(t, base, a, Rows{first, second}, Rows{{"predecessorId": first["id"], "successorId": second["id"], "lagDays": 1}})
		b := table(t, base, "备选交付计划")
		admin.call("POST", base+"/gantt/plans", Object{"id": id(), "name": "备选交付计划"}).expect(t, 409)
		bTask := task("备选任务")
		b = save(t, base, b, Rows{bTask}, Rows{})
		if b.String("status") != "INACTIVE" || b.String("activePlanId") != a.String("id") {
			t.Fatal("creating an alternative changed active table")
		}
		current := admin.call("GET", base+"/gantt", nil).expect(t, 200).O()
		if current.String("id") != a.String("id") || len(objects(current["tasks"])) != 2 || len(objects(current["plans"])) != 2 {
			t.Fatal("default lookup merged or replaced plans")
		}
		b = admin.call("POST", base+"/gantt/plans/"+b.String("id")+"/activate", activate(b, a["id"])).expect(t, 200).O()
		if admin.call("GET", base+"/gantt", nil).expect(t, 200).O().String("id") != b.String("id") {
			t.Fatal("default lookup did not follow active plan")
		}
		preserved := admin.call("GET", base+"/gantt/plans/"+a.String("id"), nil).expect(t, 200).O()
		if preserved.String("status") != "INACTIVE" || !reflect.DeepEqual(preserved["tasks"], a["tasks"]) || !reflect.DeepEqual(preserved["dependencies"], a["dependencies"]) {
			t.Fatal("switch changed the former active graph")
		}
		stale := Object{"planId": a["id"], "revision": a["revision"], "requestKey": id(), "tasks": Rows{}, "dependencies": Rows{}}
		admin.call("PUT", base+"/gantt", stale).expect(t, 409)
		delete(stale, "planId")
		admin.call("PUT", base+"/gantt", stale).expect(t, 409)
		// Foreign task IDs may never be imported into another table by accident.
		admin.call("PUT", base+"/gantt/plans/"+b.String("id"), Object{"planId": b["id"], "revision": b["revision"], "requestKey": id(), "tasks": Rows{first}, "dependencies": Rows{}}).expect(t, 400)
		pid := strings.TrimPrefix(base, "/api/v1/projects/")
		if _, err := store.DB.ExecContext(ctx, store.SQL("UPDATE ts_gantt_task SET parent_id=? WHERE project_id=? AND id=?"), first["id"], pid, bTask["id"]); err == nil {
			t.Fatal("database accepted a cross-table parent")
		}
		if _, err := store.DB.ExecContext(ctx, store.SQL("INSERT INTO ts_gantt_dependency(project_id,plan_id,predecessor_id,successor_id,lag_days) VALUES(?,?,?,?,0)"), pid, b["id"], first["id"], bTask["id"]); err == nil {
			t.Fatal("database accepted a cross-table dependency")
		}
		if _, err := store.DB.ExecContext(ctx, store.SQL("UPDATE ts_gantt_plan SET active_slot=1 WHERE id=?"), a["id"]); err == nil {
			t.Fatal("database accepted two active plans")
		}
		if one("SELECT COUNT(*) AS total FROM ts_gantt_plan WHERE project_id=? AND active_slot=1", pid).Int("total") != 1 {
			t.Fatal("active plan invariant changed after rejected writes")
		}
		b = admin.call("PUT", base+"/gantt/plans/"+b.String("id")+"/name", Object{"name": "最终交付计划", "revision": b["revision"]}).expect(t, 200).O()
		if b.String("name") != "最终交付计划" || objects(b["tasks"])[0].String("id") != bTask.String("id") {
			t.Fatal("rename modified plan contents")
		}
	})
	t.Run("plan_activation_concurrency_detects_stale_selection", func(t *testing.T) {
		base := create(t, "并发启用计划")
		a, b, d := table(t, base, "初始计划"), table(t, base, "方案 B"), table(t, base, "方案 C")
		results := make(chan apiResult, 2)
		start := make(chan struct{})
		var wait sync.WaitGroup
		for index, plan := range []Object{b, d} {
			wait.Add(1)
			go func(client *apiClient, plan Object) {
				defer wait.Done()
				<-start
				results <- client.call("POST", base+"/gantt/plans/"+plan.String("id")+"/activate", activate(plan, a["id"]))
			}([]*apiClient{clients["MANAGER"], clients["DESIGN"]}[index], plan)
		}
		close(start)
		wait.Wait()
		close(results)
		statuses := []int{}
		for result := range results {
			statuses = append(statuses, result.Status)
		}
		sort.Ints(statuses)
		if !reflect.DeepEqual(statuses, []int{200, 409}) {
			t.Fatalf("concurrent switches: %v", statuses)
		}
		listing := objects(admin.call("GET", base+"/gantt/plans", nil).expect(t, 200).O()["plans"])
		activeCount := 0
		for _, plan := range listing {
			if plan.String("status") == "ACTIVE" {
				activeCount++
			}
		}
		if len(listing) != 3 || activeCount != 1 {
			t.Fatal("concurrent switch lost tables or active uniqueness")
		}
	})
	t.Run("copy_plan_preserves_visible_graph_and_is_idempotent", func(t *testing.T) {
		base := create(t, "复制计划权限边界")
		sub := object(admin.call("POST", base+"/subsystems", Object{"name": "受限计划范围", "restricted": true, "memberIds": []string{adminID, users["MANAGER"]}}).expect(t, 201).O()["subsystem"])
		a := table(t, base, "原始计划")
		first, second, hidden := task("公开任务一"), task("公开任务二"), task("受限任务")
		second["sortOrder"], hidden["subsystemId"], hidden["sortOrder"] = 1, sub["id"], 2
		a = save(t, base, a, Rows{first, second, hidden}, Rows{{"predecessorId": first["id"], "successorId": second["id"], "lagDays": 2}})
		input := Object{"id": id(), "name": "可见内容副本", "sourcePlanId": a["id"], "sourceRevision": a["revision"]}
		copied := clients["DESIGN"].call("POST", base+"/gantt/plans", input).expect(t, 201).O()
		if copied.String("status") != "INACTIVE" || len(objects(copied["tasks"])) != 2 || len(objects(copied["dependencies"])) != 1 {
			t.Fatal("copy leaked hidden tasks or lost visible dependencies")
		}
		for _, row := range objects(copied["tasks"]) {
			if row.String("id") == first.String("id") || row.String("id") == second.String("id") || row.String("title") == "受限任务" {
				t.Fatal("copy reused source identity or exposed hidden content")
			}
		}
		if clients["DESIGN"].call("POST", base+"/gantt/plans", input).expect(t, 200).O().String("id") != copied.String("id") {
			t.Fatal("retry created another table")
		}
		input["name"] = "复用编号篡改请求"
		clients["DESIGN"].call("POST", base+"/gantt/plans", input).expect(t, 409)
		old := admin.call("GET", base+"/gantt/plans/"+a.String("id"), nil).expect(t, 200).O()
		if !reflect.DeepEqual(old["tasks"], a["tasks"]) || old.Int("revision") != a.Int("revision") {
			t.Fatal("copy changed source plan")
		}
	})
	t.Run("plan_management_respects_projects_and_archives", func(t *testing.T) {
		base := create(t, "计划表权限")
		a, b := table(t, base, "当前"), table(t, base, "备用")
		other := create(t, "其他项目计划")
		clients["DESIGN"].call("GET", other+"/gantt/plans/"+a.String("id"), nil).expect(t, 404)
		clients["DESIGN"].call("POST", other+"/gantt/plans/"+a.String("id")+"/activate", activate(a, nil)).expect(t, 404)
		admin.call("POST", base+"/archive", Object{"revision": 0}).expect(t, 200)
		if admin.call("GET", base+"/gantt/plans", nil).expect(t, 200).O().Bool("canEdit") {
			t.Fatal("archived plan management was writable")
		}
		admin.call("POST", base+"/gantt/plans", Object{"id": id(), "name": "不允许新建"}).expect(t, 409)
		admin.call("PUT", base+"/gantt/plans/"+b.String("id")+"/name", Object{"name": "不允许改名", "revision": b["revision"]}).expect(t, 409)
		admin.call("POST", base+"/gantt/plans/"+b.String("id")+"/activate", activate(b, a["id"])).expect(t, 409)
	})
	t.Run("subsystem_deletion_only_invalidates_affected_plan_tables", func(t *testing.T) {
		base := create(t, "多计划删除范围")
		sub := object(admin.call("POST", base+"/subsystems", Object{"name": "待删除范围", "restricted": false}).expect(t, 201).O()["subsystem"])
		a, b := table(t, base, "受影响计划"), table(t, base, "保留计划")
		inside, outside := task("范围内任务"), task("公共任务")
		inside["subsystemId"] = sub["id"]
		a = save(t, base, a, Rows{inside}, Rows{})
		b = save(t, base, b, Rows{outside}, Rows{})
		preview := admin.call("GET", base+"/deletion-preview", nil).expect(t, 200).O()
		if preview.Int("ganttPlanCount") != 2 || preview.Int("ganttTaskCount") != 2 {
			t.Fatal("deletion preview did not include all tables")
		}
		path := base + "/subsystems/" + sub.String("id")
		preview = admin.call("GET", path+"/deletion-preview", nil).expect(t, 200).O()
		admin.call("DELETE", path, Object{"confirmName": sub["name"], "confirmationToken": preview["confirmationToken"]}).expect(t, 204)
		changed := admin.call("GET", base+"/gantt/plans/"+a.String("id"), nil).expect(t, 200).O()
		unchanged := admin.call("GET", base+"/gantt/plans/"+b.String("id"), nil).expect(t, 200).O()
		if changed.Int("revision") != a.Int("revision")+1 || len(objects(changed["tasks"])) != 0 || unchanged.Int("revision") != b.Int("revision") || !reflect.DeepEqual(unchanged["tasks"], b["tasks"]) {
			t.Fatal("scope deletion crossed plan boundaries")
		}
	})
	t.Run("v18_plan_migration_preserves_graph_and_revision", func(t *testing.T) {
		base := create(t, "旧计划迁移验证")
		pid := strings.TrimPrefix(base, "/api/v1/projects/")
		a := table(t, base, "旧计划")
		parent, child, next := task("原阶段"), task("原任务"), task("后续任务")
		child["parentId"], child["sortOrder"], next["sortOrder"] = parent["id"], 1, 2
		a = save(t, base, a, Rows{parent, child, next}, Rows{{"predecessorId": child["id"], "successorId": next["id"], "lagDays": 2}})
		name := "teamsync_test_plans_" + strings.ReplaceAll(id(), "-", "")
		store.Exec(ctx, store.DB, "CREATE DATABASE "+name)
		legacy := c
		u, err := url.Parse(strings.TrimPrefix(c.URL, "jdbc:"))
		if err != nil {
			t.Fatal(err)
		}
		u.Path = "/" + name
		legacy.URL = "jdbc:" + u.String()
		legacy.DSN, err = config.ConnectionString(legacy.Vendor, legacy.URL, legacy.User, legacy.Password)
		if err != nil {
			t.Fatal(err)
		}
		legacy.MigrationTarget = 18
		if err := Migrate(legacy); err != nil {
			t.Fatal(err)
		}
		old, err := Open(legacy)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { old.DB.Close(); store.Exec(ctx, store.DB, "DROP DATABASE "+name) }()
		insert := func(table string, row Object) {
			columns := make([]string, 0, len(row))
			for column := range row {
				columns = append(columns, column)
			}
			sort.Strings(columns)
			args := []any{}
			for _, column := range columns {
				value := row[column]
				if legacy.Vendor == "mysql" && strings.HasSuffix(column, "_at") {
					if text, ok := value.(string); ok {
						if stamp, err := time.Parse(time.RFC3339Nano, text); err == nil {
							value = stamp.UTC().Format("2006-01-02 15:04:05.999999")
						}
					}
				}
				args = append(args, value)
			}
			old.Exec(ctx, old.DB, "INSERT INTO "+table+"("+strings.Join(columns, ",")+") VALUES("+strings.TrimSuffix(strings.Repeat("?,", len(columns)), ",")+")", args...)
		}
		for _, row := range store.Query(ctx, store.DB, "SELECT * FROM ts_user ORDER BY id") {
			insert("ts_user", row)
		}
		insert("ts_project", one("SELECT * FROM ts_project WHERE id=?", pid))
		plan := one("SELECT * FROM ts_gantt_plan WHERE id=?", a["id"])
		for _, column := range []string{"id", "name", "active_slot", "creation_actor_id", "creation_hash"} {
			delete(plan, column)
		}
		insert("ts_gantt_plan", plan)
		// Topological order is retained when importing the self-referencing rows.
		for _, taskID := range []any{parent["id"], child["id"], next["id"]} {
			row := one("SELECT * FROM ts_gantt_task WHERE project_id=? AND id=?", pid, taskID)
			delete(row, "plan_id")
			insert("ts_gantt_task", row)
		}
		for _, row := range store.Query(ctx, store.DB, "SELECT * FROM ts_gantt_dependency WHERE project_id=?", pid) {
			delete(row, "plan_id")
			insert("ts_gantt_dependency", row)
		}
		before := map[string]Rows{}
		order := map[string]string{"ts_gantt_plan": "project_id", "ts_gantt_task": "project_id,id", "ts_gantt_dependency": "project_id,predecessor_id,successor_id"}
		for table, columns := range order {
			before[table] = old.Query(ctx, old.DB, "SELECT * FROM "+table+" ORDER BY "+columns)
		}
		// A deployed application reconnects after schema migration; do not
		// reuse PostgreSQL prepared SELECT * statements from the old schema.
		old.DB.Close()
		legacy.MigrationTarget = 0
		if err := Migrate(legacy); err != nil {
			t.Fatal(err)
		}
		if err := Migrate(legacy); err != nil {
			t.Fatal(err)
		}
		old, err = Open(legacy)
		if err != nil {
			t.Fatal(err)
		}
		for table, rows := range before {
			actual := old.Query(ctx, old.DB, "SELECT * FROM "+table+" ORDER BY "+order[table])
			for _, row := range actual {
				if table == "ts_gantt_plan" {
					if row.String("id") != pid || row.String("name") != "项目计划" || row.Int("active_slot") != 1 {
						t.Fatal("legacy plan was not activated")
					}
					for _, column := range []string{"id", "name", "active_slot", "creation_actor_id", "creation_hash"} {
						delete(row, column)
					}
				} else {
					if row.String("plan_id") != pid {
						t.Fatal("legacy task association changed")
					}
					delete(row, "plan_id")
				}
			}
			if !reflect.DeepEqual(actual, rows) {
				t.Fatalf("migration changed existing fields in %s", table)
			}
		}
	})
}

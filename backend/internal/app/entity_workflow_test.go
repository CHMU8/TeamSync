package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/CHMU8/TeamSync/backend/internal/config"
)

// Called only by the guarded, disposable real-database integration suite.
func testEntityWorkflow(t *testing.T, c config.Config, store *Store, admin, outsideAdmin *apiClient, clients map[string]*apiClient, users map[string]string, adminID string) {
	ctx := context.Background()
	one := func(q string, args ...any) Object { return store.One(ctx, store.DB, q, args...) }
	exec := func(q string, args ...any) { store.Exec(ctx, store.DB, q, args...) }
	manager, developer, designer := clients["MANAGER"], clients["DEVELOPMENT"], clients["DESIGN"]
	createProject := func(t *testing.T, name string) Object {
		p := object(admin.call("POST", "/api/v1/projects", Object{"name": name}).expect(t, 201).O()["project"])
		if p.String("creatorId") != adminID || p.String("creatorName") != "测试管理员" || !p.Bool("canDelete") {
			t.Fatal("project creation did not expose its actual creator")
		}
		for role, uid := range users {
			admin.call("POST", "/api/v1/projects/"+p.String("id")+"/members", Object{"userId": uid, "roles": []string{role}}).expect(t, 201)
		}
		return p
	}
	confirm := func(t *testing.T, actor *apiClient, path string) {
		preview := actor.call("GET", path+"/deletion-preview", nil).expect(t, 200).O()
		actor.call("DELETE", path, Object{"confirmName": preview["name"], "confirmationToken": preview["confirmationToken"]}).expect(t, 204)
	}
	bugInput := func(sid string, status string) Object {
		return Object{"type": "BUG", "subsystemId": nullable(sid), "title": "五状态缺陷", "fixSummary": "历史修复说明", "fixVersion": "v1", "verificationNote": "历史回归记录", "status": status, "priority": 1, "severity": "MAJOR", "environment": "测试环境", "stepsToReproduce": "打开页面", "expectedResult": "正确显示", "actualResult": "出现异常"}
	}
	t.Run("subsystem_work_creation_defaults_and_five_bug_states", func(t *testing.T) {
		p := createProject(t, "子系统工作范围验证")
		base := "/api/v1/projects/" + p.String("id")
		sub := object(manager.call("POST", base+"/subsystems", Object{"name": "业务子系统", "restricted": false}).expect(t, 201).O()["subsystem"])
		sid := sub.String("id")
		if sub.String("creatorId") != users["MANAGER"] || sub.String("creatorName") != "MANAGER" || !sub.Bool("canDelete") || sub.String("createdAt") == "" {
			t.Fatal("subsystem creation response omitted its actual creator")
		}
		requirement := Object{"type": "REQUIREMENT", "subsystemId": sid, "title": "无需验收标准的需求", "description": "业务需求说明", "priority": 2}
		item := object(clients["PRODUCT"].call("POST", base+"/work-items", requirement).expect(t, 201).O()["item"])
		if item.String("acceptanceCriteria") != "" || item.String("subsystemId") != sid {
			t.Fatal("requirement did not preserve the requested scope without acceptance criteria")
		}
		first := ""
		for _, state := range bugStatuses {
			w := object(designer.call("POST", base+"/work-items", bugInput(sid, state)).expect(t, 201).O()["item"])
			if w.String("status") != state || w.String("reviewerId") != users["DESIGN"] || w.String("subsystemId") != sid || w.String("description") != "" || w["targetDate"] != nil || w["estimatedHours"] != nil {
				t.Fatal("BUG state, self-reviewer default, or omitted fields were not preserved")
			}
			if state == "NEW" {
				first = w.String("id")
			}
		}
		designer.call("POST", base+"/work-items", bugInput(sid, "TRIAGE")).expect(t, 400)
		other := object(manager.call("POST", base+"/subsystems", Object{"name": "独立子系统", "restricted": false}).expect(t, 201).O()["subsystem"])
		designer.call("POST", base+"/work-items", bugInput(other.String("id"), "NEW")).expect(t, 201)
		designer.call("POST", base+"/work-items", bugInput("", "NEW")).expect(t, 201)
		rows := designer.call("GET", base+"/work-items?subsystemId="+sid, nil).expect(t, 200).O()
		if rows.Int("total") != 6 {
			t.Fatal("subsystem list included another scope")
		}
		for _, w := range objects(rows["items"]) {
			if w.String("subsystemId") != sid {
				t.Fatal("another subsystem's work leaked into the list")
			}
		}
		if designer.call("GET", base+"/work-items?subsystemId=", nil).expect(t, 200).O().Int("total") != 1 {
			t.Fatal("explicit public-area filter included subsystem work")
		}
		private := object(manager.call("POST", base+"/subsystems", Object{"name": "受限区域", "restricted": true, "memberIds": []string{users["MANAGER"]}}).expect(t, 201).O()["subsystem"])
		designer.call("GET", base+"/work-items?subsystemId="+private.String("id"), nil).expect(t, 404)
		invalid := bugInput(sid, "CLOSED")
		invalid["revision"] = 0
		designer.call("PUT", base+"/work-items/"+first, invalid).expect(t, 400)
		confirm(t, admin, base)
	})

	// Build the real attachment/version/comment/dependency/schedule graph that
	// must disappear atomically when its project or subsystem is deleted.
	graph := func(t *testing.T, pid, sid string) []string {
		base := "/api/v1/projects/" + pid
		input := Object{"type": "TASK", "subsystemId": nullable(sid), "title": "待删除任务", "description": "任务说明", "priority": 2, "ownerId": users["DEVELOPMENT"], "reviewerId": users["TEST"]}
		parent := object(admin.call("POST", base+"/work-items", input).expect(t, 201).O()["item"])
		input["parentId"] = parent["id"]
		child := object(admin.call("POST", base+"/work-items", input).expect(t, 201).O()["item"])
		delete(input, "parentId")
		other := object(admin.call("POST", base+"/work-items", input).expect(t, 201).O()["item"])
		childPath := base + "/work-items/" + child.String("id")
		admin.call("POST", base+"/work-items/"+other.String("id")+"/dependencies", Object{"predecessorId": child["id"]}).expect(t, 200)
		png := []byte{0x89, 'P', 'N', 'G', 13, 10, 26, 10, 0, 0, 0, 0}
		file := admin.upload("POST", childPath+"/attachments?revision=0", nil, "file", "work.png", png).expect(t, 201).O()
		comment := admin.call("POST", childPath+"/comments", Object{"body": "工作评论", "requestKey": id(), "mentionUserIds": []string{users["DEVELOPMENT"]}}).expect(t, 201).O()
		developer.call("POST", childPath+"/comments", Object{"body": "回复", "parentId": comment["id"], "requestKey": id()}).expect(t, 201)
		doc := object(admin.call("POST", base+"/documents", Object{"type": "MARKDOWN", "subsystemId": nullable(sid), "title": "待删除资料", "body": "文档正文"}).expect(t, 201).O()["document"])
		docPath := base + "/documents/" + doc.String("id")
		docFile := admin.upload("POST", docPath+"/attachments?revision=0", nil, "file", "document.png", png).expect(t, 201).O()
		version := admin.call("POST", docPath+"/publish", Object{"revision": 1, "versionLabel": "v1", "changeSummary": "固定版本", "confirmUserIds": []string{users["DEVELOPMENT"]}}).expect(t, 200).O()
		docComment := admin.call("POST", docPath+"/comments", Object{"body": "资料评论", "requestKey": id(), "mentionUserIds": []string{users["DEVELOPMENT"]}}).expect(t, 201).O()
		developer.call("POST", docPath+"/comments", Object{"body": "资料回复", "parentId": docComment["id"], "requestKey": id()}).expect(t, 201)
		admin.call("POST", childPath+"/document-links", Object{"documentId": doc["id"], "versionId": version["id"]}).expect(t, 200)
		admin.call("PUT", base+"/schedule/draft", Object{"revision": 0, "itemId": child["id"], "userId": users["DEVELOPMENT"], "workDate": "2026-11-02", "hours": 1}).expect(t, 200)
		admin.call("POST", base+"/schedule/publish", Object{"revision": 1}).expect(t, 200)
		return []string{one("SELECT storage_key FROM ts_work_attachment WHERE id=?", file["id"]).String("storage_key"), one("SELECT storage_key FROM ts_document_attachment WHERE id=?", docFile["id"]).String("storage_key")}
	}
	assertFilesRemoved := func(t *testing.T, keys []string) {
		for _, key := range keys {
			if _, err := os.Stat(filepath.Join(c.FileDir, key)); !os.IsNotExist(err) {
				t.Fatal("deleted entity retained an attachment file")
			}
		}
	}
	t.Run("creator_can_cascade_delete_child_after_owner_and_role_change", func(t *testing.T) {
		root := createProject(t, "级联删除父项目")
		base := "/api/v1/projects/" + root.String("id")
		child := object(manager.call("POST", "/api/v1/projects", Object{"name": "创建者子项目", "parentId": root["id"]}).expect(t, 201).O()["project"])
		childBase := "/api/v1/projects/" + child.String("id")
		grand := object(manager.call("POST", "/api/v1/projects", Object{"name": "孙项目", "parentId": child["id"]}).expect(t, 201).O()["project"])
		sub := object(manager.call("POST", childBase+"/subsystems", Object{"name": "含内容子系统", "restricted": false}).expect(t, 201).O()["subsystem"])
		keys := graph(t, child.String("id"), sub.String("id"))
		admin.call("PUT", childBase, Object{"name": child["name"], "description": "", "priority": 2, "status": "ACTIVE", "ownerId": users["DEVELOPMENT"], "revision": 0}).expect(t, 200)
		admin.call("PUT", childBase+"/members/"+users["MANAGER"]+"/roles", Object{"roles": []string{"DESIGN"}}).expect(t, 200)
		view := object(manager.call("GET", childBase, nil).expect(t, 200).O()["project"])
		if view.String("creatorId") != users["MANAGER"] || view.String("creatorName") != "MANAGER" || !view.Bool("canDelete") {
			t.Fatal("ownership transfer changed creator or creator deletion authority")
		}
		developer.call("GET", childBase+"/deletion-preview", nil).expect(t, 403)
		developer.call("DELETE", childBase, Object{"confirmName": child["name"], "confirmationToken": "forged"}).expect(t, 403)
		preview := manager.call("GET", childBase+"/deletion-preview", nil).expect(t, 200).O()
		if preview.Int("childProjectCount") != 1 || preview.Int("subsystemCount") != 1 || preview.Int("workItemCount") != 3 || preview.Int("documentCount") != 1 || preview.Int("attachmentCount") != 2 {
			t.Fatal("cascade deletion preview did not enumerate its scope")
		}
		manager.call("DELETE", childBase, Object{"confirmName": "错误名称", "confirmationToken": preview["confirmationToken"]}).expect(t, 400)
		admin.call("POST", childBase+"/work-items", Object{"type": "TASK", "title": "确认期间新增", "description": "不能无声扩大删除范围", "priority": 2}).expect(t, 201)
		manager.call("DELETE", childBase, Object{"confirmName": child["name"], "confirmationToken": preview["confirmationToken"]}).expect(t, 409)
		for _, key := range keys {
			if _, err := os.Stat(filepath.Join(c.FileDir, key)); err != nil {
				t.Fatal("rejected confirmation removed an attachment")
			}
		}
		confirm(t, manager, childBase)
		assertFilesRemoved(t, keys)
		admin.call("GET", childBase, nil).expect(t, 404)
		admin.call("GET", "/api/v1/projects/"+grand.String("id"), nil).expect(t, 404)
		admin.call("GET", base, nil).expect(t, 200)
		if one("SELECT COUNT(*) AS total FROM ts_account_audit WHERE actor_id=? AND action=?", users["MANAGER"], "PROJECT_DELETED_"+child.String("id")).Int("total") != 1 {
			t.Fatal("deletion audit lost the actual creator identity")
		}
		confirm(t, outsideAdmin, base)
	})
	t.Run("administrator_subsystem_delete_removes_links_and_preserves_other_scope", func(t *testing.T) {
		p := createProject(t, "子系统删除边界")
		base := "/api/v1/projects/" + p.String("id")
		sub := object(manager.call("POST", base+"/subsystems", Object{"name": "待删除子系统", "restricted": false}).expect(t, 201).O()["subsystem"])
		subPath := base + "/subsystems/" + sub.String("id")
		keys := graph(t, p.String("id"), sub.String("id"))
		inside := object(designer.call("POST", base+"/work-items", bugInput(sub.String("id"), "NEW")).expect(t, 201).O()["item"])
		outside := object(designer.call("POST", base+"/work-items", bugInput("", "NEW")).expect(t, 201).O()["item"])
		exec("UPDATE ts_work_item SET duplicate_of=? WHERE id=?", inside["id"], outside["id"])
		preview := outsideAdmin.call("GET", subPath+"/deletion-preview", nil).expect(t, 200).O()
		if preview.Int("workItemCount") != 4 || preview.Int("documentCount") != 1 {
			t.Fatal("subsystem preview counted another scope")
		}
		outsideAdmin.call("DELETE", subPath, Object{"confirmName": sub["name"], "confirmationToken": preview["confirmationToken"]}).expect(t, 204)
		assertFilesRemoved(t, keys)
		admin.call("GET", subPath, nil).expect(t, 404)
		remaining := object(designer.call("GET", base+"/work-items/"+outside.String("id"), nil).expect(t, 200).O()["item"])
		if remaining.String("status") != "NEW" || remaining["duplicateOf"] != nil || remaining.String("title") != "五状态缺陷" {
			t.Fatal("deleting subsystem changed another area's work rather than detaching its deleted reference")
		}
		if one("SELECT COUNT(*) AS total FROM ts_schedule_allocation WHERE project_id=?", p["id"]).Int("total") != 0 {
			t.Fatal("deleted subsystem retained schedule allocations")
		}
		confirm(t, admin, base)
	})
}

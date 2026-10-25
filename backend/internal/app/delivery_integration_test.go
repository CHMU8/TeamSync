package app

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// These fixtures run only in TestRealDatabaseBusinessFlows' disposable databases.
func testDeliveryAndRollups(t *testing.T, store *Store, admin, outsider *apiClient, clients map[string]*apiClient, users map[string]string, adminID string) {
	one := func(q string, args ...any) Object { return store.One(context.Background(), store.DB, q, args...) }
	project := func(t *testing.T, name, parent string) Object {
		admin.t = t
		b := Object{"name": name}
		if parent != "" {
			b["parentId"] = parent
		}
		p := object(admin.call("POST", "/api/v1/projects", b).expect(t, 201).O()["project"])
		if parent == "" {
			for _, role := range []string{"DEVELOPMENT", "TEST", "MANAGER"} {
				admin.call("POST", "/api/v1/projects/"+p.String("id")+"/members", Object{"userId": users[role], "roles": []string{role}}).expect(t, 201)
			}
		}
		return p
	}
	release := func(t *testing.T, pid, label string) Object {
		return admin.call("POST", "/api/v1/projects/"+pid+"/releases", Object{"versionLabel": label, "title": "交付验证 " + label, "ownerId": adminID, "description": "项目交付范围"}).expect(t, 201).O()
	}
	makeTask := func(t *testing.T, pid, title, label, scope, parent string) Object {
		return object(admin.call("POST", "/api/v1/projects/"+pid+"/work-items", Object{"type": "TASK", "title": title, "description": "交付测试说明", "priority": 2, "ownerId": adminID, "subsystemId": nullable(scope), "parentId": nullable(parent), "targetVersion": nullable(label)}).expect(t, 201).O()["item"])
	}
	transition := func(t *testing.T, actor *apiClient, pid string, w Object, status string, extra Object) Object {
		body := Object{"revision": w["revision"], "toStatus": status, "note": "隔离测试流转"}
		for k, v := range extra {
			body[k] = v
		}
		return object(actor.call("POST", "/api/v1/projects/"+pid+"/work-items/"+w.String("id")+"/transition", body).expect(t, 200).O()["item"])
	}
	finish := func(t *testing.T, pid string, w Object) Object {
		for _, status := range []string{"IN_PROGRESS", "IN_ACCEPTANCE", "DONE"} {
			w = transition(t, admin, pid, w, status, nil)
		}
		return w
	}
	document := func(t *testing.T, pid, title, scope string) (Object, Object) {
		d := object(admin.call("POST", "/api/v1/projects/"+pid+"/documents", Object{"type": "MARKDOWN", "title": title, "body": "固定正式内容", "subsystemId": nullable(scope)}).expect(t, 201).O()["document"])
		v := admin.call("POST", "/api/v1/projects/"+pid+"/documents/"+d.String("id")+"/publish", Object{"revision": 0, "versionLabel": "首版", "changeSummary": "正式资料"}).expect(t, 200).O()
		return d, v
	}
	removeProject := func(t *testing.T, p Object) {
		base := "/api/v1/projects/" + p.String("id")
		preview := admin.call("GET", base+"/deletion-preview", nil).expect(t, 200).O()
		admin.call("DELETE", base, Object{"confirmName": preview["name"], "confirmationToken": preview["confirmationToken"]}).expect(t, 204)
	}
	resetClients := func(t *testing.T) {
		admin.t = t
		outsider.t = t
		for _, c := range clients {
			c.t = t
		}
	}

	t.Run("project_rollup_visible_descendants_leaves_and_risk_drilldowns", func(t *testing.T) {
		resetClients(t)
		dev := clients["DEVELOPMENT"]
		p := project(t, "父项目汇总验证", "")
		pid := p.String("id")
		child := project(t, "可访问子项目", pid)
		cid := child.String("id")
		parentTask := makeTask(t, cid, "父任务", "", "", "")
		leaf := makeTask(t, cid, "有效子任务", "", "", parentTask.String("id"))
		admin.call("PUT", "/api/v1/projects/"+cid+"/work-items/"+leaf.String("id")+"/blocked", Object{"revision": 0, "blocked": true, "reason": "依赖未就绪"}).expect(t, 200)
		private := object(admin.call("POST", "/api/v1/projects/"+cid+"/subsystems", Object{"name": "不可见子系统", "restricted": true, "memberIds": []string{adminID}}).expect(t, 201).O()["subsystem"])
		makeTask(t, cid, "不可见任务", "", private.String("id"), "")
		hidden := project(t, "不可见中间项目", pid)
		hid := hidden.String("id")
		grand := project(t, "可访问孙项目", hid)
		gid := grand.String("id")
		finish(t, gid, makeTask(t, gid, "孙项目完成任务", "", "", ""))
		makeTask(t, hid, "不可见中间项目任务", "", "", "")
		admin.call("DELETE", "/api/v1/projects/"+hid+"/members/"+users["DEVELOPMENT"], nil).expect(t, 204)
		self := dev.call("GET", "/api/v1/projects/"+pid+"/summary?scope=self", nil).expect(t, 200).O()
		full := dev.call("GET", "/api/v1/projects/"+pid+"/summary?scope=descendants", nil).expect(t, 200).O()
		if self.Int("effectiveLeafTasks") != 0 || full.Int("effectiveLeafTasks") != 2 || full.Int("completedLeafTasks") != 1 || full.Int("blockedItems") != 1 || full.Int("projectCount") != 3 {
			t.Fatal("rollup lost descendants, double-counted parents, or included hidden work", full)
		}
		body, _ := json.Marshal(full)
		if strings.Contains(string(body), "不可见") {
			t.Fatal("rollup leaked a hidden project or subsystem")
		}
		if dev.call("GET", "/api/v1/projects/"+cid+"/work-items?risk=blocked&state=active", nil).expect(t, 200).O().Int("total") != 1 {
			t.Fatal("risk drilldown disagreed with rollup")
		}
		portfolio := dev.call("GET", "/api/v1/boards/projects?scope=descendants&size=100", nil).expect(t, 200).O()
		found := false
		for _, card := range objects(portfolio["items"]) {
			if object(card["project"]).String("id") == pid {
				found = true
				if card.Int("effectiveLeafTasks") != 2 {
					t.Fatal("portfolio used different rollup rules")
				}
			}
		}
		if !found {
			t.Fatal("parent missing from portfolio")
		}
		outsider.call("GET", "/api/v1/projects/"+pid+"/summary?scope=descendants", nil).expect(t, 404)
		removeProject(t, p)
	})

	t.Run("delivery_publication_pins_work_evidence_documents_and_retry", func(t *testing.T) {
		resetClients(t)
		p := project(t, "发布与恢复验证", "")
		pid := p.String("id")
		base := "/api/v1/projects/" + pid
		detail := release(t, pid, "v7.0")
		re := object(detail["release"])
		relPath := base + "/releases/" + re.String("id")
		work := finish(t, pid, makeTask(t, pid, "发布验收任务", "v7.0", "", ""))
		bug := object(admin.call("POST", base+"/work-items", Object{"type": "BUG", "title": "发布回归缺陷", "priority": 1, "severity": "MAJOR", "ownerId": users["DEVELOPMENT"], "reviewerId": users["TEST"], "targetVersion": "v7.0", "environment": "隔离环境", "stepsToReproduce": "打开页面", "expectedResult": "正常", "actualResult": "异常"}).expect(t, 201).O()["item"])
		bug = transition(t, admin, pid, bug, "FIXING", nil)
		bug = transition(t, admin, pid, bug, "VERIFYING", Object{"fixSummary": "修复验证原因", "fixVersion": "build-7"})
		bug = transition(t, admin, pid, bug, "READY_TO_DEPLOY", Object{"verificationNote": "测试回归通过，留存本版证据"})
		doc, version := document(t, pid, "固定首版资料", "")
		detail = admin.call("POST", relPath+"/documents", Object{"revision": 0, "documentId": doc["id"], "versionId": version["id"]}).expect(t, 200).O()
		re = object(detail["release"])
		beforeTask := admin.call("GET", base+"/work-items/"+work.String("id"), nil).expect(t, 200).O()
		beforeBug := admin.call("GET", base+"/work-items/"+bug.String("id"), nil).expect(t, 200).O()
		input := Object{"revision": re["revision"], "releaseNotes": "已完成本次交付检查", "exceptionReason": "", "requestKey": id()}
		published := admin.call("POST", relPath+"/publish", input).expect(t, 200).O()
		if object(published["release"]).String("status") != "RELEASED" || object(published["publication"]).String("publishedBy") != adminID {
			t.Fatal("publication lost status or actual publisher")
		}
		if !reflect.DeepEqual(beforeTask, admin.call("GET", base+"/work-items/"+work.String("id"), nil).O()) || !reflect.DeepEqual(beforeBug, admin.call("GET", base+"/work-items/"+bug.String("id"), nil).O()) {
			t.Fatal("publication changed work states, evidence, or events")
		}
		if retry := admin.call("POST", relPath+"/publish", input).expect(t, 200).O(); !reflect.DeepEqual(published, retry) {
			t.Fatal("same publication retry produced a different record")
		}
		if one("SELECT COUNT(*) AS total FROM ts_release_publication WHERE release_id=?", re["id"]).Int("total") != 1 {
			t.Fatal("publication retry duplicated snapshot")
		}
		admin.call("POST", relPath+"/publish", Object{"revision": re["revision"], "releaseNotes": "改写已发布说明", "requestKey": id()}).expect(t, 409)
		admin.call("PUT", relPath, Object{"revision": object(published["release"])["revision"], "versionLabel": "v7.0", "title": "改写", "ownerId": adminID}).expect(t, 409)
		admin.call("POST", relPath+"/documents", Object{"revision": object(published["release"])["revision"], "documentId": doc["id"], "versionId": version["id"]}).expect(t, 409)
		makeRejected := Object{"type": "TASK", "title": "不应加入已发布版本", "description": "拒绝后不落库", "priority": 2, "targetVersion": "v7.0"}
		admin.call("POST", base+"/work-items", makeRejected).expect(t, 409)
		snapshotBefore := one("SELECT snapshot_json FROM ts_release_publication WHERE release_id=?", re["id"]).String("snapshot_json")
		bug = transition(t, admin, pid, bug, "CLOSED", nil)
		bug = transition(t, clients["TEST"], pid, bug, "NEW", nil)
		next := object(release(t, pid, "v8.0")["release"])
		admin.call("POST", base+"/releases/"+next.String("id")+"/work-items", Object{"revision": 0, "itemId": work["id"], "itemRevision": work["revision"]}).expect(t, 200)
		admin.call("PUT", base+"/documents/"+doc.String("id")+"/draft", Object{"revision": 1, "title": "后续正式资料", "body": "后续正文"}).expect(t, 200)
		admin.call("POST", base+"/documents/"+doc.String("id")+"/publish", Object{"revision": 2, "versionLabel": "第二版", "changeSummary": "后续更新"}).expect(t, 200)
		after := admin.call("GET", relPath, nil).expect(t, 200).O()
		if one("SELECT snapshot_json FROM ts_release_publication WHERE release_id=?", re["id"]).String("snapshot_json") != snapshotBefore {
			t.Fatal("published snapshot was rewritten")
		}
		for _, item := range objects(after["workItems"]) {
			if item.String("id") == bug.String("id") && (item.String("status") != "READY_TO_DEPLOY" || item.String("verificationNote") != "测试回归通过，留存本版证据") {
				t.Fatal("publication followed later bug transitions")
			}
			if item.String("id") == work.String("id") && item.String("targetVersion") != "v7.0" {
				t.Fatal("publication followed reassignment to another release")
			}
		}
		if objects(after["documents"])[0].String("versionId") != version.String("id") || objects(after["documents"])[0].String("title") != "固定首版资料" {
			t.Fatal("publication followed a newer document version")
		}
		// Keep this one complete sample for the real backup/restore HTTP drill.
	})

	t.Run("delivery_manager_exception_keeps_unfinished_work_unchanged", func(t *testing.T) {
		resetClients(t)
		p := project(t, "经理例外发布验证", "")
		pid := p.String("id")
		base := "/api/v1/projects/" + pid
		detail := release(t, pid, "exception-1")
		re := object(detail["release"])
		path := base + "/releases/" + re.String("id")
		work := makeTask(t, pid, "未完成交付任务", "exception-1", "", "")
		bug := object(admin.call("POST", base+"/work-items", Object{"type": "BUG", "status": "READY_TO_DEPLOY", "fixSummary": "历史修复", "fixVersion": "v1", "verificationNote": "历史回归", "title": "历史待部署但没有回归记录", "targetVersion": "exception-1", "priority": 1, "severity": "MAJOR", "environment": "未知", "stepsToReproduce": "未知", "expectedResult": "未知", "actualResult": "未知"}).expect(t, 201).O()["item"])
		store.Exec(context.Background(), store.DB, "UPDATE ts_work_item SET verification_note=NULL WHERE id=?", bug["id"])
		input := Object{"revision": 0, "releaseNotes": "灰度交付说明", "requestKey": id()}
		clients["DEVELOPMENT"].call("POST", path+"/publish", input).expect(t, 403)
		clients["MANAGER"].call("POST", path+"/publish", input).expect(t, 400)
		if one("SELECT COUNT(*) AS total FROM ts_release_publication WHERE release_id=?", re["id"]).Int("total") != 0 {
			t.Fatal("failed checks still published")
		}
		input["exceptionReason"] = "限范围灰度交付，未完成部分另行跟进"
		published := clients["MANAGER"].call("POST", path+"/publish", input).expect(t, 200).O()
		pub := object(published["publication"])
		if pub.String("exceptionReason") != input.Text("exceptionReason") || pub.String("publishedBy") != users["MANAGER"] {
			t.Fatal("exception reason or actual manager missing")
		}
		if object(admin.call("GET", base+"/work-items/"+work.String("id"), nil).O()["item"]).String("status") != "TODO" || object(admin.call("GET", base+"/work-items/"+bug.String("id"), nil).O()["item"]).String("status") != "READY_TO_DEPLOY" {
			t.Fatal("exception bypassed original work transitions")
		}
		for _, check := range objects(published["checks"]) {
			if check.Bool("passed") {
				t.Fatal("exception falsely marked acceptance or regression complete")
			}
		}
		removeProject(t, p)
	})

	t.Run("delivery_permissions_are_rechecked_for_published_snapshots", func(t *testing.T) {
		resetClients(t)
		p := project(t, "发布权限边界验证", "")
		pid := p.String("id")
		base := "/api/v1/projects/" + pid
		s := object(admin.call("POST", base+"/subsystems", Object{"name": "受限发布范围", "restricted": true, "memberIds": []string{adminID, users["DEVELOPMENT"]}}).expect(t, 201).O()["subsystem"])
		detail := release(t, pid, "private-1")
		re := object(detail["release"])
		path := base + "/releases/" + re.String("id")
		secretTitle := "绝密交付任务" + id()
		finish(t, pid, makeTask(t, pid, secretTitle, "private-1", s.String("id"), ""))
		doc, version := document(t, pid, "绝密固定资料"+id(), s.String("id"))
		detail = admin.call("POST", path+"/documents", Object{"revision": 0, "documentId": doc["id"], "versionId": version["id"]}).expect(t, 200).O()
		re = object(detail["release"])
		partial := clients["MANAGER"].call("GET", path, nil).expect(t, 200).O()
		if !partial.Bool("partialAccess") || len(objects(partial["workItems"])) != 0 || len(objects(partial["documents"])) != 0 {
			t.Fatal("manager role bypassed subsystem permission")
		}
		input := Object{"revision": re["revision"], "releaseNotes": "项目可见的发布说明", "exceptionReason": "例外也不能绕过范围权限", "requestKey": id()}
		clients["MANAGER"].call("POST", path+"/publish", input).expect(t, 403)
		admin.call("POST", path+"/publish", input).expect(t, 200)
		if len(objects(clients["DEVELOPMENT"].call("GET", path, nil).O()["workItems"])) != 1 {
			t.Fatal("authorized reader could not inspect the publication")
		}
		admin.call("PUT", base+"/subsystems/"+s.String("id"), Object{"name": s["name"], "restricted": true, "memberIds": []string{adminID}}).expect(t, 200)
		hidden := clients["DEVELOPMENT"].call("GET", path, nil).expect(t, 200).O()
		encoded, _ := json.Marshal(hidden)
		if !hidden.Bool("partialAccess") || len(objects(hidden["workItems"])) != 0 || len(objects(hidden["documents"])) != 0 || strings.Contains(string(encoded), secretTitle) || strings.Contains(string(encoded), doc.String("title")) {
			t.Fatal("published snapshot leaked revoked work or document permissions")
		}
		outsider.call("GET", path, nil).expect(t, 404)
		removeProject(t, p)
	})

	t.Run("delivery_revision_identity_scope_and_deletion_confirmation", func(t *testing.T) {
		resetClients(t)
		p := project(t, "交付并发与删除验证", "")
		pid := p.String("id")
		base := "/api/v1/projects/" + pid
		detail := release(t, pid, "RC.1")
		re := object(detail["release"])
		path := base + "/releases/" + re.String("id")
		admin.call("POST", base+"/releases", Object{"versionLabel": "rc.1"}).expect(t, 409)
		input := Object{"revision": 0, "versionLabel": "RC.1", "title": "新的交付标题", "ownerId": adminID, "status": "READY"}
		admin.call("PUT", path, input).expect(t, 200)
		admin.call("PUT", path, input).expect(t, 409)
		input["revision"] = 1
		input["versionLabel"] = "RC.2"
		admin.call("PUT", path, input).expect(t, 400)
		other := project(t, "跨项目交付边界", "")
		otherWork := makeTask(t, other.String("id"), "另一个项目任务", "", "", "")
		otherDoc, otherVersion := document(t, other.String("id"), "另一个项目资料", "")
		admin.call("POST", path+"/work-items", Object{"revision": 1, "itemId": otherWork["id"], "itemRevision": 0}).expect(t, 404)
		admin.call("POST", path+"/documents", Object{"revision": 1, "documentId": otherDoc["id"], "versionId": otherVersion["id"]}).expect(t, 404)
		preview := admin.call("GET", base+"/deletion-preview", nil).expect(t, 200).O()
		if preview.Int("releaseCount") != 1 {
			t.Fatal("deletion preview omitted delivery records")
		}
		release(t, pid, "RC.3")
		admin.call("DELETE", base, Object{"confirmName": preview["name"], "confirmationToken": preview["confirmationToken"]}).expect(t, 409)
		removeProject(t, p)
		removeProject(t, other)
		if one("SELECT COUNT(*) AS total FROM ts_release WHERE project_id=?", pid).Int("total") != 0 {
			t.Fatal("project deletion left delivery records")
		}
	})

	t.Run("delivery_subsystem_deletion_invalidates_preparation_and_preserves_public_work", func(t *testing.T) {
		resetClients(t)
		p := project(t, "发布局部删除验证", "")
		pid := p.String("id")
		base := "/api/v1/projects/" + pid
		s := object(admin.call("POST", base+"/subsystems", Object{"name": "将移除的交付模块", "restricted": false}).expect(t, 201).O()["subsystem"])
		detail := release(t, pid, "scope-1")
		re := object(detail["release"])
		path := base + "/releases/" + re.String("id")
		inside := makeTask(t, pid, "局部交付任务", "scope-1", s.String("id"), "")
		outside := makeTask(t, pid, "公共交付任务", "scope-1", "", "")
		doc, version := document(t, pid, "局部交付资料", s.String("id"))
		detail = admin.call("POST", path+"/documents", Object{"revision": 0, "documentId": doc["id"], "versionId": version["id"]}).expect(t, 200).O()
		scopePath := base + "/subsystems/" + s.String("id")
		preview := admin.call("GET", scopePath+"/deletion-preview", nil).expect(t, 200).O()
		admin.call("DELETE", scopePath, Object{"confirmName": preview["name"], "confirmationToken": preview["confirmationToken"]}).expect(t, 204)
		after := admin.call("GET", path, nil).expect(t, 200).O()
		if object(after["release"]).Int("revision") != 2 || len(objects(after["workItems"])) != 1 || objects(after["workItems"])[0].String("id") != outside.String("id") || len(objects(after["documents"])) != 0 {
			t.Fatal("scope deletion changed unrelated delivery content or retained stale preparation")
		}
		admin.call("GET", base+"/work-items/"+inside.String("id"), nil).expect(t, 404)
		removeProject(t, p)
	})
}

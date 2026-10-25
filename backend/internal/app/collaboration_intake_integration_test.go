package app

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
)

func testCollaborationIntake(t *testing.T, store *Store, admin *apiClient, clients map[string]*apiClient, users map[string]string, adminID string) {
	project := func(name string) string {
		p := object(admin.call("POST", "/api/v1/projects", Object{"name": name}).expect(t, 201).O()["project"])
		for role, user := range users {
			admin.call("POST", "/api/v1/projects/"+p.String("id")+"/members", Object{"userId": user, "roles": []string{role}}).expect(t, 201)
		}
		return p.String("id")
	}
	bug := func(title string) Object {
		return Object{"type": "BUG", "title": title, "priority": 2, "severity": "MAJOR", "environment": "隔离测试", "stepsToReproduce": "复现步骤", "expectedResult": "正常", "actualResult": "异常"}
	}
	move := func(c *apiClient, base string, w Object, to string, b Object) Object {
		body := Object{"revision": w["revision"], "toStatus": to}
		for k, v := range b {
			body[k] = v
		}
		return object(c.call("POST", base+"/work-items/"+w.String("id")+"/transition", body).expect(t, 200).O()["item"])
	}
	t.Run("intake_scoped_queue_notifications_and_atomic_claim", func(t *testing.T) {
		pid := project("待分派与接单")
		base := "/api/v1/projects/" + pid
		manager, dev, designer := clients["MANAGER"], clients["DEVELOPMENT"], clients["DESIGN"]
		w := object(designer.call("POST", base+"/work-items", bug("待接单 BUG")).expect(t, 201).O()["item"])
		mine := manager.call("GET", "/api/v1/work-items/mine?mode=unassigned&projectId="+pid, nil).expect(t, 200).O()
		if mine.Int("total") != 1 || !mine.Bool("canTriage") || objects(mine["items"])[0].String("id") != w.String("id") {
			t.Fatal("manager unassigned queue omitted a report")
		}
		if manager.call("GET", "/api/v1/work-items/mine?projectId="+pid, nil).expect(t, 200).O().Int("total") != 1 {
			t.Fatal("default follow-up omitted unassigned work")
		}
		if dev.call("GET", "/api/v1/work-items/mine?mode=unassigned&projectId="+pid, nil).expect(t, 200).O().Int("total") != 0 {
			t.Fatal("non-manager gained the manager queue")
		}
		notices := objects(manager.call("GET", "/api/v1/inbox/work-notifications?projectId="+pid+"&readState=unread", nil).expect(t, 200).O()["items"])
		if len(notices) != 1 || notices[0].String("eventType") != "NEEDS_ASSIGNMENT" {
			t.Fatal("manager did not receive assignment reminder")
		}
		path := base + "/work-items/" + w.String("id")
		designer.call("POST", path+"/claim", Object{"revision": 0}).expect(t, 403)
		var wg sync.WaitGroup
		results := make(chan apiResult, 2)
		for _, actor := range []*apiClient{manager, dev} {
			wg.Add(1)
			go func(c *apiClient) { defer wg.Done(); results <- c.call("POST", path+"/claim", Object{"revision": 0}) }(actor)
		}
		wg.Wait()
		close(results)
		success, stale := 0, 0
		for result := range results {
			if result.Status == 200 {
				success++
			} else if result.Status == 409 {
				stale++
			} else {
				t.Fatalf("claim failed: %s", result.Body)
			}
		}
		if success != 1 || stale != 1 {
			t.Fatal("two users claimed the same report")
		}
		if manager.call("GET", "/api/v1/work-items/mine?mode=unassigned&projectId="+pid, nil).expect(t, 200).O().Int("total") != 0 {
			t.Fatal("assigned work remained in queue")
		}
		n := objects(designer.call("GET", "/api/v1/inbox/work-notifications?projectId="+pid, nil).expect(t, 200).O()["items"])
		if len(n) != 1 || n[0].String("eventType") != "OWNER_CHANGED" {
			t.Fatal("reporter cannot learn who received the work")
		}
		private := object(admin.call("POST", base+"/subsystems", Object{"name": "受限区", "restricted": true, "memberIds": []string{adminID, users["DESIGN"]}}).expect(t, 201).O()["subsystem"])
		input := bug("受限待分派")
		input["subsystemId"] = private["id"]
		hidden := object(designer.call("POST", base+"/work-items", input).expect(t, 201).O()["item"])
		manager.call("POST", base+"/work-items/"+hidden.String("id")+"/claim", Object{"revision": 0}).expect(t, 404)
		if manager.call("GET", "/api/v1/work-items/mine?mode=unassigned&projectId="+pid, nil).expect(t, 200).O().Int("total") != 0 {
			t.Fatal("queue leaked a restricted report")
		}
	})
	t.Run("historical_bug_evidence_required_and_append_only", func(t *testing.T) {
		pid := project("历史 BUG 证据")
		base := "/api/v1/projects/" + pid
		for _, status := range []string{"VERIFYING", "READY_TO_DEPLOY", "CLOSED"} {
			input := bug("历史阶段 " + status)
			input["status"] = status
			clients["TEST"].call("POST", base+"/work-items", input).expect(t, 400)
			input["fixSummary"], input["fixVersion"] = "历史真实修复", "build-42"
			if status != "VERIFYING" {
				clients["TEST"].call("POST", base+"/work-items", input).expect(t, 400)
				input["verificationNote"] = "历史报告回归通过"
			}
			created := clients["TEST"].call("POST", base+"/work-items", input).expect(t, 201).O()
			w := object(created["item"])
			if w.String("status") != status || w.String("fixVersion") != "build-42" {
				t.Fatal("historical state lost evidence")
			}
		}
		input := bug("旧库已关闭缺陷")
		input["status"], input["ownerId"], input["fixSummary"], input["fixVersion"], input["verificationNote"] = "CLOSED", users["DEVELOPMENT"], "已有修复说明", "build-old", "旧回归"
		w := object(clients["TEST"].call("POST", base+"/work-items", input).expect(t, 201).O()["item"])
		store.Exec(context.Background(), store.DB, "UPDATE ts_work_item SET fix_summary=' 已有修复说明 ',fix_version=' ',verification_note=' ' WHERE id=?", w["id"])
		path := base + "/work-items/" + w.String("id")
		data := clients["TEST"].call("GET", path, nil).expect(t, 200).O()
		if !data.Bool("canSupplementEvidence") || data.Bool("canEdit") {
			t.Fatal("legacy closed work has no narrow evidence repair action")
		}
		body := Object{"revision": 0, "fixSummary": "已有修复说明", "fixVersion": "build-old", "verificationNote": "从历史报告确认通过", "evidenceSource": "测试报告编号 QA-42"}
		clients["DESIGN"].call("PUT", path+"/bug-evidence", body).expect(t, 403)
		body["fixSummary"] = "覆盖旧证据"
		clients["TEST"].call("PUT", path+"/bug-evidence", body).expect(t, 409)
		body["fixSummary"] = "已有修复说明"
		result := clients["TEST"].call("PUT", path+"/bug-evidence", body).expect(t, 200).O()
		item := object(result["item"])
		if item.String("status") != "CLOSED" || item.String("fixSummary") != " 已有修复说明 " || item.String("verificationNote") != "从历史报告确认通过" || result.Bool("canSupplementEvidence") {
			t.Fatal("supplement changed status or failed to fill evidence")
		}
		found := false
		for _, event := range objects(result["history"]) {
			if event.String("action") == "BUG_EVIDENCE_SUPPLEMENTED" && strings.Contains(event.String("note"), "QA-42") {
				found = true
			}
		}
		if !found {
			t.Fatal("supplement lacks evidence provenance")
		}
		clients["TEST"].call("PUT", path+"/bug-evidence", body).expect(t, 409)
	})
	t.Run("requirement_acceptance_reviews_descendants_and_rechecks_snapshot", func(t *testing.T) {
		pid := project("需求验收子项检查")
		base := "/api/v1/projects/" + pid
		product := clients["PRODUCT"]
		req := object(product.call("POST", base+"/work-items", Object{"type": "REQUIREMENT", "title": "父需求", "description": "验收清单", "priority": 2}).expect(t, 201).O()["item"])
		child := object(admin.call("POST", base+"/work-items", Object{"type": "TASK", "title": "子任务", "description": "未完成实现", "priority": 2, "parentId": req["id"], "ownerId": users["DEVELOPMENT"]}).expect(t, 201).O()["item"])
		input := bug("孙级 BUG")
		input["parentId"] = child["id"]
		defect := object(clients["TEST"].call("POST", base+"/work-items", input).expect(t, 201).O()["item"])
		for _, to := range []string{"IN_REVIEW", "CONFIRMED", "IN_PROGRESS", "IN_ACCEPTANCE"} {
			req = move(product, base, req, to, nil)
		}
		path := base + "/work-items/" + req.String("id")
		preview := product.call("GET", path+"/acceptance-preview", nil).expect(t, 200).O()
		if preview.Int("unfinishedItems") != 1 || preview.Int("openBugs") != 1 || len(objects(preview["items"])) != 2 {
			t.Fatal("acceptance omitted nested work")
		}
		payload := Object{"revision": req["revision"], "toStatus": "DONE"}
		product.call("POST", path+"/transition", payload).expect(t, 409)
		payload["acceptanceToken"] = preview["previewToken"]
		product.call("POST", path+"/transition", payload).expect(t, 400)
		child = move(admin, base, child, "IN_PROGRESS", nil)
		payload["acceptanceExceptionReason"] = "子任务下期完成，当前阶段验收"
		product.call("POST", path+"/transition", payload).expect(t, 409)
		payload["acceptanceToken"] = product.call("GET", path+"/acceptance-preview", nil).expect(t, 200).O()["previewToken"]
		done := product.call("POST", path+"/transition", payload).expect(t, 200).O()
		if object(done["item"]).String("status") != "DONE" {
			t.Fatal("explicit exception did not complete parent")
		}
		if object(admin.call("GET", base+"/work-items/"+defect.String("id"), nil).expect(t, 200).O()["item"]).String("status") != "NEW" {
			t.Fatal("parent acceptance silently closed a bug")
		}
		found := false
		for _, event := range objects(done["history"]) {
			if strings.Contains(event.String("note"), "例外验收：子任务下期完成") {
				found = true
			}
		}
		if !found {
			t.Fatal("exception not recorded")
		}
	})
	t.Run("project_join_requires_valid_link_manager_approval_and_explicit_roles", func(t *testing.T) {
		pid := project("自助加入验证")
		base := "/api/v1/projects/" + pid
		manager := clients["MANAGER"]
		candidate := newAPIClient(t, admin.url)
		const password = "join-test-only"
		user := candidate.call("POST", "/api/v1/auth/register", Object{"username": "joincandidate", "displayName": "加入申请人", "password": password}).expect(t, 201).O()
		candidate.login("joincandidate", password)
		candidate.call("GET", base, nil).expect(t, 404)
		clients["TEST"].call("POST", base+"/join-link", Object{"revision": 0}).expect(t, 403)
		link := manager.call("POST", base+"/join-link", Object{"revision": 0}).expect(t, 200).O()
		code := strings.TrimPrefix(link.String("path"), "/join/")
		metadata := manager.call("GET", base+"/join-link", nil).expect(t, 200).O()
		encoded, _ := json.Marshal(metadata)
		if strings.Contains(string(encoded), code) {
			t.Fatal("persisted metadata leaked invitation secret")
		}
		candidate.call("GET", "/api/v1/project-join/invitations/"+strings.Repeat("x", 43), nil).expect(t, 404)
		candidate.call("GET", "/api/v1/project-join/invitations/"+code, nil).expect(t, 200)
		input := Object{"code": code, "message": "参与测试工作", "requestedRoles": []string{"TEST"}}
		request := candidate.call("POST", "/api/v1/project-join/requests", input).expect(t, 201).O()
		if candidate.call("POST", "/api/v1/project-join/requests", input).expect(t, 200).O().String("id") != request.String("id") {
			t.Fatal("retry duplicated join request")
		}
		candidate.call("GET", base, nil).expect(t, 404)
		notices := objects(manager.call("GET", "/api/v1/inbox/project-notifications?projectId="+pid, nil).expect(t, 200).O()["items"])
		if len(notices) != 1 || notices[0].String("eventType") != "REQUESTED" {
			t.Fatal("manager missing join reminder")
		}
		path := base + "/join-requests/" + request.String("id") + "/decision"
		clients["TEST"].call("POST", path, Object{"revision": 0, "approve": true, "roles": []string{"MANAGER"}}).expect(t, 403)
		manager.call("POST", path, Object{"revision": 0, "approve": false}).expect(t, 400)
		manager.call("POST", path, Object{"revision": 0, "approve": false, "reason": "请说明具体项目职责"}).expect(t, 200)
		if candidate.call("GET", "/api/v1/project-join/requests", nil).expect(t, 200).O().Int("total") != 1 {
			t.Fatal("applicant cannot follow decision")
		}
		request = candidate.call("POST", "/api/v1/project-join/requests", input).expect(t, 201).O()
		manager.call("POST", path, Object{"revision": 0, "approve": true, "roles": []string{"TEST"}}).expect(t, 409)
		manager.call("POST", path, Object{"revision": request["revision"], "approve": true, "roles": []string{}}).expect(t, 400)
		approved := manager.call("POST", path, Object{"revision": request["revision"], "approve": true, "roles": []string{"TEST"}}).expect(t, 200).O()
		if !approved.Bool("membershipActive") || len(approved.Strings("roles")) != 1 || approved.Strings("roles")[0] != "TEST" || len(objects(approved["history"])) != 4 {
			t.Fatal("approval lost explicit roles or request history")
		}
		candidate.call("GET", base, nil).expect(t, 200)
		candidate.call("POST", base+"/join-link", Object{"revision": 1}).expect(t, 403)
		if candidate.call("GET", "/api/v1/inbox/project-notifications", nil).expect(t, 200).O().Int("total") != 2 {
			t.Fatal("applicant missing decision notices")
		}
		if candidate.call("GET", "/api/v1/auth/me", nil).expect(t, 200).O().Bool("platformAdmin") {
			t.Fatal("approval escalated platform permissions")
		}
		private := object(admin.call("POST", base+"/subsystems", Object{"name": "需单独授权", "restricted": true, "memberIds": []string{adminID}}).expect(t, 201).O()["subsystem"])
		candidate.call("GET", base+"/subsystems/"+private.String("id"), nil).expect(t, 404)
		admin.call("DELETE", base+"/members/"+user.String("id"), nil).expect(t, 204)
		request = candidate.call("POST", "/api/v1/project-join/requests", input).expect(t, 201).O()
		candidate.call("POST", "/api/v1/project-join/requests/"+request.String("id")+"/cancel", Object{"revision": request["revision"]}).expect(t, 200)
		manager.call("DELETE", base+"/join-link", Object{"revision": 1}).expect(t, 204)
		candidate.call("POST", "/api/v1/project-join/requests", input).expect(t, 404)
	})
}

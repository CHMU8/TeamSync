package app

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"
)

// These writes run only inside the guarded disposable PostgreSQL/MySQL suite.
func testUsabilityCorrections(t *testing.T, admin, outsideAdmin *apiClient, clients map[string]*apiClient, users map[string]string, adminID string) {
	encode := func(value any) string {
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	project := func(name string) string {
		p := object(admin.call("POST", "/api/v1/projects", Object{"name": name}).expect(t, 201).O()["project"])
		pid := p.String("id")
		for role, uid := range users {
			admin.call("POST", "/api/v1/projects/"+pid+"/members", Object{"userId": uid, "roles": []string{role}}).expect(t, 201)
		}
		return pid
	}
	t.Run("usability_schedule_retains_published_hours_after_work_finishes", func(t *testing.T) {
		pid := project("已完成任务不阻断后续排期")
		base := "/api/v1/projects/" + pid
		manager, developer := clients["MANAGER"], clients["DEVELOPMENT"]
		create := func(title string) Object {
			return object(manager.call("POST", base+"/work-items", Object{"type": "TASK", "title": title, "description": "保留历史投入，发布后续安排", "priority": 2, "ownerId": users["DEVELOPMENT"]}).expect(t, 201).O()["item"])
		}
		finished := create("已发布后完成的任务")
		allocation := Object{"revision": 0, "itemId": finished["id"], "userId": users["DEVELOPMENT"], "workDate": "2026-11-02", "hours": 2}
		manager.call("PUT", base+"/schedule/draft", allocation).expect(t, 200)
		manager.call("POST", base+"/schedule/publish", Object{"revision": 1}).expect(t, 200)
		for _, status := range []string{"IN_PROGRESS", "IN_ACCEPTANCE", "DONE"} {
			actor := developer
			if status == "DONE" {
				actor = manager
			}
			finished = object(actor.call("POST", base+"/work-items/"+finished.String("id")+"/transition", Object{"revision": finished["revision"], "toStatus": status}).expect(t, 200).O()["item"])
		}
		next := create("后续新任务")
		manager.call("PUT", base+"/schedule/draft", Object{"revision": 1, "itemId": next["id"], "userId": users["DEVELOPMENT"], "workDate": "2026-11-09", "hours": 3}).expect(t, 200)
		preview := manager.call("GET", base+"/schedule/publish-preview", nil).expect(t, 200).O()
		changes := objects(preview["changes"])
		if len(changes) != 1 || changes[0].String("itemId") != next.String("id") {
			t.Fatal("unchanged published hours should not be treated as a new allocation")
		}
		manager.call("POST", base+"/schedule/publish", Object{"revision": 2, "reason": "安排下一周", "previewToken": preview["previewToken"]}).expect(t, 200)
		previousWeek := manager.call("GET", base+"/schedule?weekStart=2026-11-02", nil).expect(t, 200).O()
		rows := objects(previousWeek["published"])
		if previousWeek.Int("publishedVersion") != 2 || len(rows) != 1 || rows[0].String("itemId") != finished.String("id") || rows[0].Int("hours") != 2 {
			t.Fatal("republishing lost the completed task's original hours")
		}
		allocation["revision"], allocation["hours"] = 2, 4
		manager.call("PUT", base+"/schedule/draft", allocation).expect(t, 400)
		allocation["workDate"] = "2026-11-10"
		manager.call("PUT", base+"/schedule/draft", allocation).expect(t, 400)
		// An unpublished draft whose task finishes remains invalid, and the error
		// identifies that task instead of making the manager search every week.
		unpublished := create("尚未发布即完成的任务")
		manager.call("PUT", base+"/schedule/draft", Object{"revision": 2, "itemId": unpublished["id"], "userId": users["DEVELOPMENT"], "workDate": "2026-11-16", "hours": 1}).expect(t, 200)
		unpublished = object(manager.call("POST", base+"/work-items/"+unpublished.String("id")+"/transition", Object{"revision": unpublished["revision"], "toStatus": "CANCELLED", "note": "不再执行"}).expect(t, 200).O()["item"])
		failure := manager.call("GET", base+"/schedule/publish-preview", nil).expect(t, 400)
		if !strings.Contains(failure.Error.String("message"), unpublished.String("itemKey")) {
			t.Fatal("invalid unpublished allocation did not identify the ended task")
		}
		manager.call("POST", base+"/schedule/publish", Object{"revision": 3, "reason": "不能绕过预览校验"}).expect(t, 400)
		manager.call("PUT", base+"/schedule/draft", Object{"revision": 3, "itemId": unpublished["id"], "userId": users["DEVELOPMENT"], "workDate": "2026-11-16", "hours": 0}).expect(t, 200)
		allocation["revision"], allocation["workDate"], allocation["hours"] = 4, "2026-11-02", 0
		manager.call("PUT", base+"/schedule/draft", allocation).expect(t, 200)
		preview = manager.call("GET", base+"/schedule/publish-preview", nil).expect(t, 200).O()
		manager.call("POST", base+"/schedule/publish", Object{"revision": 5, "reason": "明确移除旧投入", "previewToken": preview["previewToken"]}).expect(t, 200)
		if len(objects(manager.call("GET", base+"/schedule?weekStart=2026-11-02", nil).expect(t, 200).O()["published"])) != 0 {
			t.Fatal("explicit removal of completed work allocation failed")
		}
	})
	t.Run("usability_terminal_work_can_clear_existing_block_without_reopening", func(t *testing.T) {
		pid := project("已结束工作的阻塞清理")
		base := "/api/v1/projects/" + pid
		developer, tester, manager := clients["DEVELOPMENT"], clients["TEST"], clients["MANAGER"]
		for _, end := range []string{"DONE", "CANCELLED", "CLOSED"} {
			input := Object{"type": "TASK", "title": "解除残留阻塞 " + end, "description": "保留工作项终态与历史", "priority": 2, "ownerId": users["DEVELOPMENT"], "reviewerId": users["TEST"], "targetVersion": end}
			if end == "CLOSED" {
				input["type"], input["severity"], input["environment"] = "BUG", "MAJOR", "测试环境"
				input["stepsToReproduce"], input["expectedResult"], input["actualResult"] = "复现", "正常", "异常"
			}
			w := object(admin.call("POST", base+"/work-items", input).expect(t, 201).O()["item"])
			path := base + "/work-items/" + w.String("id")
			w = object(developer.call("PUT", path+"/blocked", Object{"revision": w["revision"], "blocked": true, "reason": "等待接口联调"}).expect(t, 200).O()["item"])
			states := []string{"IN_PROGRESS", "IN_ACCEPTANCE", "DONE"}
			if end == "CANCELLED" {
				states = []string{"CANCELLED"}
			} else if end == "CLOSED" {
				states = []string{"FIXING", "VERIFYING", "READY_TO_DEPLOY", "CLOSED"}
			}
			for _, to := range states {
				actor := developer
				if to == "DONE" || to == "READY_TO_DEPLOY" {
					actor = tester
				} else if to == "CANCELLED" {
					actor = manager
				}
				w = object(actor.call("POST", path+"/transition", Object{"revision": w["revision"], "toStatus": to, "note": "实测流转", "fixSummary": "已修复", "fixVersion": "v1", "verificationNote": "回归通过"}).expect(t, 200).O()["item"])
			}
			view := developer.call("GET", path, nil).expect(t, 200).O()
			release := object(manager.call("POST", base+"/releases", Object{"versionLabel": end, "title": "解除阻塞后的交付检查", "ownerId": users["MANAGER"], "status": "READY"}).expect(t, 201).O()["release"])
			releasePath := base + "/releases/" + release.String("id")
			if objects(manager.call("GET", releasePath, nil).expect(t, 200).O()["checks"])[0].Bool("passed") {
				t.Fatal("a remaining block must still fail release readiness")
			}
			if view.Bool("canEdit") || !view.Bool("canManageBlock") || !w.Bool("blocked") {
				t.Fatal("terminal work must keep content read-only while allowing its owner to clear a remaining block")
			}
			if clients["PRODUCT"].call("GET", path, nil).expect(t, 200).O().Bool("canManageBlock") {
				t.Fatal("unrelated product member gained block management permission")
			}
			tester.call("PUT", path+"/blocked", Object{"revision": w["revision"], "blocked": false}).expect(t, 403)
			developer.call("PUT", path+"/blocked", Object{"revision": 0, "blocked": false}).expect(t, 409)
			developer.call("PUT", path+"/blocked", Object{"revision": w["revision"], "blocked": true, "reason": "不可重新阻塞终态工作"}).expect(t, 409)
			cleared := developer.call("PUT", path+"/blocked", Object{"revision": w["revision"], "blocked": false}).expect(t, 200).O()
			item := object(cleared["item"])
			if item.String("status") != end || item.Bool("blocked") || item.String("blockReason") != "" || item.Int("revision") != w.Int("revision")+1 || cleared.Bool("canManageBlock") {
				t.Fatal("clearing a block changed the terminal workflow or left an invalid action")
			}
			found := false
			for _, event := range objects(cleared["history"]) {
				if event.String("action") == "UNBLOCKED" && event.String("actorId") == users["DEVELOPMENT"] && event.String("toStatus") == end {
					found = true
				}
			}
			if !found {
				t.Fatal("clearing a terminal block omitted its audit history")
			}
			if end != "CANCELLED" && !objects(manager.call("GET", releasePath, nil).expect(t, 200).O()["checks"])[0].Bool("passed") {
				t.Fatal("cleared work still blocks release readiness")
			}
		}
		w := object(admin.call("POST", base+"/work-items", Object{"type": "TASK", "title": "归档仍只读", "description": "归档后不可解阻", "priority": 2, "ownerId": users["DEVELOPMENT"]}).expect(t, 201).O()["item"])
		path := base + "/work-items/" + w.String("id")
		w = object(developer.call("PUT", path+"/blocked", Object{"revision": w["revision"], "blocked": true, "reason": "等待处理"}).expect(t, 200).O()["item"])
		admin.call("POST", base+"/archive", Object{"revision": 0}).expect(t, 200)
		if developer.call("GET", path, nil).expect(t, 200).O().Bool("canManageBlock") {
			t.Fatal("archived project exposed an unblock action")
		}
		developer.call("PUT", path+"/blocked", Object{"revision": w["revision"], "blocked": false}).expect(t, 409)
	})
	t.Run("usability_delegation_readiness_and_scope", func(t *testing.T) {
		pid := project("岗位代办与可见就绪度")
		base := "/api/v1/projects/" + pid
		sub := object(admin.call("POST", base+"/subsystems", Object{"name": "仅管理员可读", "restricted": true, "memberIds": []string{adminID}}).expect(t, 201).O()["subsystem"])
		bugInput := func(sid string) Object {
			return Object{"type": "BUG", "title": "指定经理的回归", "status": "VERIFYING", "fixSummary": "修复说明", "fixVersion": "v1", "priority": 1, "severity": "MAJOR", "environment": "隔离环境", "stepsToReproduce": "打开页面", "expectedResult": "正确", "actualResult": "异常", "ownerId": users["DEVELOPMENT"], "reviewerId": users["MANAGER"], "targetVersion": "v1", "subsystemId": nullable(sid)}
		}
		bug := object(admin.call("POST", base+"/work-items", bugInput("")).expect(t, 201).O()["item"])
		private := bugInput(sub.String("id"))
		private["ownerId"] = adminID
		private["reviewerId"] = adminID
		hidden := object(admin.call("POST", base+"/work-items", private).expect(t, 201).O()["item"])
		path := base + "/work-items/" + bug.String("id")
		detail := clients["TEST"].call("GET", path, nil).expect(t, 200).O()
		delegate := object(detail["delegation"])
		if delegate.String("principalId") != users["MANAGER"] || delegate.String("roleLabel") != "测试" {
			t.Fatal("same-role delegation omitted its assigned principal or role")
		}
		mine := clients["TEST"].call("GET", "/api/v1/work-items/mine?mode=delegated&projectId="+pid, nil).expect(t, 200).O()
		if mine.Int("total") != 1 || objects(mine["items"])[0].String("id") != bug.String("id") || !strings.Contains(encode(mine), "可代办回归") {
			t.Fatal("delegated work includes hidden work or omits the responsibility")
		}
		clients["TEST"].call("GET", base+"/work-items/"+hidden.String("id"), nil).expect(t, 404)
		clients["TEST"].call("POST", path+"/transition", Object{"revision": bug.Int("revision"), "toStatus": "READY_TO_DEPLOY", "verificationNote": "隔离回归通过"}).expect(t, 200)
		history := objects(clients["TEST"].call("GET", path, nil).expect(t, 200).O()["history"])
		found := false
		for _, event := range history {
			if event.String("action") == "STATUS_CHANGED" && event.String("actorId") == users["TEST"] && strings.Contains(event.String("note"), "代MANAGER处理") {
				found = true
			}
		}
		if !found {
			t.Fatal("history did not distinguish delegated handling")
		}
		admin.call("POST", base+"/releases", Object{"versionLabel": "v1", "title": "就绪检查", "ownerId": users["MANAGER"], "status": "READY"}).expect(t, 201)
		visible := objects(clients["TEST"].call("GET", base+"/releases", nil).expect(t, 200).O()["items"])[0]
		if visible.Int("checkTotal") != 1 || visible.Int("checkPassed") != 1 || !visible.Bool("partialAccess") {
			t.Fatal("release readiness includes unauthorized work")
		}
		full := objects(admin.call("GET", base+"/releases", nil).expect(t, 200).O()["items"])[0]
		if full.Int("checkTotal") != 2 || full.Int("checkFailed") != 1 {
			t.Fatal("release readiness omitted a pending regression")
		}
		foreign := object(outsideAdmin.call("POST", "/api/v1/projects", Object{"name": "不可泄露的账号项目"}).expect(t, 201).O()["project"])
		outsideAdmin.call("POST", "/api/v1/projects/"+foreign.String("id")+"/members", Object{"userId": users["TEST"], "roles": []string{"TEST"}}).expect(t, 201)

		foundAccount := false
		for page := 1; page <= 10; page++ {
			accounts := admin.call("GET", fmt.Sprintf("/api/v1/users?page=%d", page), nil).expect(t, 200).O()
			for _, account := range objects(accounts["items"]) {
				if account.String("id") == users["TEST"] {
					foundAccount = true
					if strings.Contains(encode(account), foreign.String("id")) || !strings.Contains(encode(account), pid) {
						t.Fatal("account projects leaked an inaccessible project or omitted the visible membership")
					}
				}
			}
			if foundAccount || page*20 >= int(accounts.Int("total")) {
				break
			}
		}
		if !foundAccount {
			t.Fatal("test account missing from account overview")
		}

	})
	t.Run("usability_reading_confirmation_exact_version", func(t *testing.T) {
		pid := project("固定版本阅读确认")
		base := "/api/v1/projects/" + pid
		docs, versions := []string{}, []string{}
		for _, title := range []string{"阅读资料一", "阅读资料二"} {
			d := object(admin.call("POST", base+"/documents", Object{"type": "MARKDOWN", "title": title, "body": "正式正文"}).expect(t, 201).O()["document"])
			v := admin.call("POST", base+"/documents/"+d.String("id")+"/publish", Object{"revision": 0, "versionLabel": "v1", "changeSummary": "隔离发布", "confirmUserIds": []string{users["TEST"]}}).expect(t, 200).O()
			docs = append(docs, d.String("id"))
			versions = append(versions, v.String("id"))
		}
		query := "/api/v1/inbox/todos?status=OPEN&projectId=" + pid + "&documentId=" + docs[0] + "&versionId=" + versions[0] + "&kind=VERSION_CONFIRM"
		before := clients["TEST"].call("GET", "/api/v1/inbox/notifications?projectId="+pid+"&readState=unread", nil).expect(t, 200).O().Int("total")
		todos := clients["TEST"].call("GET", query, nil).expect(t, 200).O()
		if todos.Int("total") != 1 {
			t.Fatal("document confirmation query did not isolate one fixed version")
		}
		clients["TEST"].call("POST", "/api/v1/inbox/todos/"+objects(todos["items"])[0].String("id")+"/complete", nil).expect(t, 204)
		if clients["TEST"].call("GET", query, nil).expect(t, 200).O().Int("total") != 0 {
			t.Fatal("reading confirmation was not completed")
		}
		remaining := clients["TEST"].call("GET", "/api/v1/inbox/todos?status=OPEN&projectId="+pid, nil).expect(t, 200).O()
		if remaining.Int("total") != 1 || objects(remaining["items"])[0].String("documentId") != docs[1] {
			t.Fatal("confirming one document changed an unrelated todo")
		}
		if clients["TEST"].call("GET", "/api/v1/inbox/notifications?projectId="+pid+"&readState=unread", nil).expect(t, 200).O().Int("total") != before {
			t.Fatal("reading confirmation changed notification read state")
		}
	})
	t.Run("usability_schedule_preview_cross_week_and_stale_capacity", func(t *testing.T) {
		pid := project("完整草案发布预览")
		base := "/api/v1/projects/" + pid
		w := object(admin.call("POST", base+"/work-items", Object{"type": "TASK", "title": "跨周任务", "description": "预览真实投入差异", "priority": 1, "ownerId": users["DEVELOPMENT"], "targetDate": "2026-11-03"}).expect(t, 201).O()["item"])
		manager := clients["MANAGER"]
		manager.call("PUT", base+"/schedule/draft", Object{"revision": 0, "itemId": w["id"], "userId": users["DEVELOPMENT"], "workDate": "2026-11-02", "hours": 2}).expect(t, 200)
		manager.call("PUT", base+"/schedule/draft", Object{"revision": 1, "itemId": w["id"], "userId": users["DEVELOPMENT"], "workDate": "2026-11-09", "hours": 3}).expect(t, 200)
		clients["TEST"].call("GET", base+"/schedule/publish-preview", nil).expect(t, 403)
		var initialRevision any
		for _, day := range objects(manager.call("GET", base+"/schedule/capacity?weekStart=2026-11-09", nil).expect(t, 200).Data) {
			if day.String("userId") == users["DEVELOPMENT"] && day.String("workDate") == "2026-11-09" {
				initialRevision = day["revision"]
			}
		}
		manager.call("PUT", base+"/schedule/capacity/"+users["DEVELOPMENT"]+"/2026-11-09", Object{"revision": initialRevision, "baseHours": 8, "leaveHours": 0, "reservedHours": 0}).expect(t, 200)
		preview := manager.call("GET", base+"/schedule/publish-preview", nil).expect(t, 200).O()
		if len(objects(preview["changes"])) != 2 || preview.String("dateFrom") != "2026-11-02" || preview.String("dateTo") != "2026-11-09" || len(objects(preview["conflicts"])) == 0 {
			t.Fatal("preview did not include both weeks and target-date conflicts")
		}
		if manager.call("GET", base+"/schedule?weekStart=2026-11-02", nil).expect(t, 200).O().Int("publishedVersion") != 0 {
			t.Fatal("preview published data")
		}
		var revision any
		for _, day := range objects(manager.call("GET", base+"/schedule/capacity?weekStart=2026-11-09", nil).expect(t, 200).Data) {
			if day.String("userId") == users["DEVELOPMENT"] && day.String("workDate") == "2026-11-09" {
				revision = day["revision"]
			}
		}
		manager.call("PUT", base+"/schedule/capacity/"+users["DEVELOPMENT"]+"/2026-11-09", Object{"revision": revision, "baseHours": 0, "leaveHours": 0, "reservedHours": 0}).expect(t, 200)
		payload := Object{"revision": preview.Int("draftRevision"), "previewToken": preview.String("previewToken"), "reason": "隔离验证", "conflictReason": "只验证原子发布"}
		manager.call("POST", base+"/schedule/publish", payload).expect(t, 409)
		fresh := manager.call("GET", base+"/schedule/publish-preview", nil).expect(t, 200).O()
		payload["previewToken"] = fresh["previewToken"]
		manager.call("POST", base+"/schedule/publish", payload).expect(t, 200)
		if manager.call("GET", base+"/schedule?weekStart=2026-11-09", nil).expect(t, 200).O().Int("publishedVersion") != 1 {
			t.Fatal("fresh preview did not publish the complete cross-week draft")
		}
	})
	t.Run("usability_account_candidate_search_and_join", func(t *testing.T) {
		pid := project("新账号继续加入项目")
		base := "/api/v1/projects/" + pid
		candidate := admin.call("POST", "/api/v1/users", Object{"username": "uxcandidate", "displayName": "候选_%成员", "password": "123456"}).expect(t, 201).O()
		manager := clients["MANAGER"]
		for _, text := range []string{"UXCANDIDATE", "_%"} {
			found := objects(manager.call("GET", base+"/candidate-users?query="+url.QueryEscape(text), nil).expect(t, 200).Data)
			if len(found) != 1 || found[0].String("id") != candidate.String("id") {
				t.Fatal("literal candidate search failed across database dialects")
			}
		}
		clients["TEST"].call("GET", base+"/candidate-users?query=uxcandidate", nil).expect(t, 403)
		manager.call("POST", base+"/members", Object{"userId": candidate["id"], "roles": []string{"DESIGN"}}).expect(t, 201)
		if len(objects(manager.call("GET", base+"/candidate-users?query=uxcandidate", nil).expect(t, 200).Data)) != 0 {
			t.Fatal("already joined members must be excluded from candidates")
		}
	})
}

package app

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/CHMU8/TeamSync/backend/internal/config"
)

func testTreeAndReports(t *testing.T, c config.Config, store *Store, admin, outsider *apiClient, clients map[string]*apiClient, users map[string]string, adminID string) {
	t.Run("tree_and_evidence_drafts", func(t *testing.T) {
		reset := func(t *testing.T) {
			admin.t = t
			outsider.t = t
			for _, client := range clients {
				client.t = t
			}
		}
		reset(t)
		p := object(admin.call("POST", "/api/v1/projects", Object{"name": "树形与草稿验证"}).expect(t, 201).O()["project"])
		pid := p.String("id")
		base := "/api/v1/projects/" + pid
		workBase := base + "/work-items"
		for _, role := range []string{"DEVELOPMENT", "TEST", "MANAGER"} {
			admin.call("POST", base+"/members", Object{"userId": users[role], "roles": []string{role}}).expect(t, 201)
		}
		dev := clients["DEVELOPMENT"]
		exec := func(q string, args ...any) { store.Exec(context.Background(), store.DB, q, args...) }
		one := func(q string, args ...any) Object { return store.One(context.Background(), store.DB, q, args...) }
		hasID := func(rows Rows, wid string) bool {
			for _, row := range rows {
				if row.String("id") == wid {
					return true
				}
			}
			return false
		}
		makeWork := func(t *testing.T, kind, title, parent, scope, owner, version string, extra Object) Object {
			b := Object{"type": kind, "title": title, "description": "隔离验证正文", "priority": 2, "ownerId": nullable(owner), "parentId": nullable(parent), "subsystemId": nullable(scope), "targetVersion": version}
			if kind == "BUG" {
				b["severity"], b["environment"], b["stepsToReproduce"], b["expectedResult"], b["actualResult"] = "MAJOR", "隔离环境", "打开验证页面", "正常展示", "展示异常"
			}
			for key, value := range extra {
				b[key] = value
			}
			return object(admin.call("POST", workBase, b).expect(t, 201).O()["item"])
		}
		transition := func(t *testing.T, w Object, status string, extra Object) Object {
			b := Object{"revision": w["revision"], "toStatus": status, "note": "隔离验证流转"}
			for key, value := range extra {
				b[key] = value
			}
			return object(admin.call("POST", workBase+"/"+w.String("id")+"/transition", b).expect(t, 200).O()["item"])
		}
		finish := func(t *testing.T, w Object) Object {
			for _, status := range []string{"IN_PROGRESS", "IN_ACCEPTANCE", "DONE"} {
				w = transition(t, w, status, nil)
			}
			return w
		}
		verifyBug := func(t *testing.T, w Object) Object {
			w = transition(t, w, "FIXING", nil)
			w = transition(t, w, "VERIFYING", Object{"fixVersion": "build-evidence", "fixSummary": "登记的修复说明"})
			return transition(t, w, "READY_TO_DEPLOY", Object{"verificationNote": "成员登记的回归证据"})
		}
		document := func(t *testing.T, title, scope string) (Object, Object) {
			d := object(admin.call("POST", base+"/documents", Object{"type": "MARKDOWN", "title": title, "body": "正式固定正文", "subsystemId": nullable(scope)}).expect(t, 201).O()["document"])
			v := admin.call("POST", base+"/documents/"+d.String("id")+"/publish", Object{"revision": 0, "versionLabel": "文档首版", "changeSummary": "已登记的正式发布", "notifyUserIds": []string{adminID}, "confirmUserIds": []string{adminID}}).expect(t, 200).O()
			return d, v
		}
		scope := object(admin.call("POST", base+"/subsystems", Object{"name": "草稿受限范围", "restricted": true, "memberIds": []string{adminID}}).expect(t, 201).O()["subsystem"])
		req := makeWork(t, "REQUIREMENT", "上级需求", "", "", adminID, "", nil)
		task := makeWork(t, "TASK", "子任务", req.String("id"), "", users["DEVELOPMENT"], "", nil)
		bug := makeWork(t, "BUG", "needle 层级缺陷", task.String("id"), "", users["DEVELOPMENT"], "", nil)
		sibling := makeWork(t, "TASK", "未匹配的兄弟", req.String("id"), "", adminID, "", nil)
		other := makeWork(t, "TASK", "独立任务", "", "", adminID, "", nil)
		hidden := makeWork(t, "TASK", "保密草稿工作", "", scope.String("id"), adminID, "", nil)
		flatten := func(nodes Rows) Rows {
			out := Rows{}
			stack := append(Rows{}, nodes...)
			for len(stack) > 0 {
				node := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				out = append(out, node)
				stack = append(stack, objects(node["children"])...)
			}
			return out
		}

		t.Run("tree_filters_root_pagination_and_visibility", func(t *testing.T) {
			reset(t)
			filtered := dev.call("GET", workBase+"/tree?type=BUG&q=needle", nil).expect(t, 200).O()
			roots := objects(filtered["items"])
			if filtered.Int("total") != 1 || filtered.Int("matchedTotal") != 1 || len(roots) != 1 || roots[0].String("id") != req.String("id") || roots[0].Bool("matchesFilter") {
				t.Fatal("filtered tree lost ancestor context", filtered)
			}
			nested := objects(roots[0]["children"])
			if len(nested) != 1 || nested[0].String("id") != task.String("id") || nested[0].Bool("matchesFilter") {
				t.Fatal("unmatched sibling was returned", nested)
			}
			leaf := objects(nested[0]["children"])[0]
			if leaf.String("id") != bug.String("id") || !leaf.Bool("matchesFilter") || !leaf.Bool("canEdit") {
				t.Fatal("matching BUG missing permission", leaf)
			}
			gotFamily := false
			for _, page := range []string{"1", "2"} {
				result := dev.call("GET", workBase+"/tree?size=1&page="+page, nil).expect(t, 200).O()
				if result.Int("total") != 2 || result.Int("matchedTotal") != 5 {
					t.Fatal("hidden work counted", result)
				}
				for _, node := range flatten(objects(result["items"])) {
					if node.String("id") == req.String("id") {
						gotFamily = true
						if len(flatten(objects(node["children"]))) != 3 {
							t.Fatal("family split across root pages")
						}
					}
					if node.String("id") == hidden.String("id") {
						t.Fatal("tree leaked private scope")
					}
				}
			}
			if !gotFamily {
				t.Fatal("parent family disappeared")
			}
			dev.call("GET", workBase+"/tree?subsystemId="+scope.String("id"), nil).expect(t, 404)
			outsider.call("GET", workBase+"/tree", nil).expect(t, 404)
			admin.call("POST", base+"/archive", Object{"revision": 0}).expect(t, 200)
			for _, node := range flatten(objects(admin.call("GET", workBase+"/tree", nil).expect(t, 200).O()["items"])) {
				if node.Bool("canEdit") {
					t.Fatal("archived tree exposed bulk editing")
				}
			}
			admin.call("POST", base+"/restore", Object{"revision": 1}).expect(t, 200)
		})

		reset(t)
		task = finish(t, task)
		hidden = finish(t, hidden)
		bug = verifyBug(t, bug)
		bug = transition(t, bug, "CLOSED", nil)
		bug = transition(t, bug, "NEW", nil)
		other = transition(t, other, "CANCELLED", nil)
		makeWork(t, "BUG", "导入的初始关闭状态", "", "", adminID, "", Object{"status": "CLOSED", "fixSummary": "历史修复", "fixVersion": "v1", "verificationNote": "历史回归通过"})
		dev.call("POST", workBase+"/"+req.String("id")+"/comments", Object{"body": "本人参与的反馈", "requestKey": id()}).expect(t, 201)
		publicDoc, publicVersion := document(t, "固定资料首版", "")
		privateDoc, privateVersion := document(t, "保密草稿资料", scope.String("id"))
		draftDoc := object(admin.call("POST", base+"/documents", Object{"type": "MARKDOWN", "title": "未发布正文不可作为正式资料", "body": "尚未发布"}).expect(t, 201).O()["document"])
		start, _ := reportWeek("", now())
		historicalStart := start.AddDate(0, 0, -7)
		stamp := historicalStart.Add(time.Hour)
		week := historicalStart.Format(time.DateOnly)
		exec("UPDATE ts_work_item SET created_at=? WHERE project_id=?", stamp.UTC(), pid)
		for _, node := range store.Query(context.Background(), store.DB, "SELECT id FROM ts_work_item WHERE project_id=?", pid) {
			exec("UPDATE ts_work_event SET created_at=? WHERE item_id=?", stamp.UTC(), node["id"])
		}
		exec("UPDATE ts_document_version SET published_at=? WHERE document_id=? OR document_id=?", stamp.UTC(), publicDoc["id"], privateDoc["id"])
		pending := makeWork(t, "TASK", "本周之后的当前待跟进", "", "", users["DEVELOPMENT"], "", Object{"targetDate": now().In(reportZone).AddDate(0, 0, -1).Format(time.DateOnly)})
		admin.call("PUT", workBase+"/"+pending.String("id")+"/blocked", Object{"revision": 0, "blocked": true, "reason": "真实登记阻塞"}).expect(t, 200)
		reportPath := "/api/v1/reports/weekly?scope=project&projectId=" + pid + "&weekStart=" + week
		t.Run("weekly_evidence_current_snapshot_and_no_fabricated_completion", func(t *testing.T) {
			reset(t)
			report := dev.call("GET", reportPath, nil).expect(t, 200).O()
			completed := objects(report["completed"])
			if len(completed) != 1 || completed[0].String("id") != task.String("id") || completed[0].String("completionEventId") == "" {
				t.Fatal("completion was fabricated from current status or cancelled/reopened work", completed)
			}
			if object(report["period"]).String("timeZone") != "Asia/Shanghai" || !strings.Contains(report.String("markdown"), "当前待跟进") || !strings.Contains(report.String("markdown"), "待确认") {
				t.Fatal("report omitted time or unknown-fact boundary", report)
			}
			if !hasID(objects(report["pendingNow"]), pending.String("id")) || hasID(objects(report["created"]), pending.String("id")) {
				t.Fatal("historical progress mixed with current snapshot")
			}
			if object(report["counts"]).Int("blockedNow") != 1 || object(report["counts"]).Int("overdueNow") != 1 {
				t.Fatal("current pending risks not included")
			}
			if len(objects(report["documents"])) != 1 || objects(report["documents"])[0].String("id") != publicVersion.String("id") {
				t.Fatal("document draft or hidden version appeared")
			}
			encoded, _ := json.Marshal(report)
			for _, value := range []string{hidden.String("itemKey"), privateDoc.String("title"), draftDoc.String("title")} {
				if strings.Contains(string(encoded), value) {
					t.Fatal("draft leaked invisible or unpublished evidence")
				}
			}
			for _, key := range []string{"created", "completed", "progress", "pendingNow"} {
				for _, item := range objects(report[key]) {
					if !strings.Contains(item.String("sourceUrl"), "/work-items/"+item.String("id")) || item.String("itemKey") == "" {
						t.Fatal("work lacks real source", item)
					}
				}
			}
			mine := dev.call("GET", "/api/v1/reports/weekly?projectId="+pid+"&weekStart="+week, nil).expect(t, 200).O()
			if mine.String("scope") != "mine" || !hasID(objects(mine["progress"]), req.String("id")) || hasID(objects(mine["progress"]), sibling.String("id")) {
				t.Fatal("personal report scope ignored actual participation")
			}
			short := dev.call("GET", reportPath+"&limit=1", nil).expect(t, 200).O()
			if !short.Bool("truncated") || len(objects(short["progress"])) != 1 || object(short["counts"]).Int("withActivity") <= 1 {
				t.Fatal("truncation hid complete visible counts")
			}
			dev.call("GET", "/api/v1/reports/weekly?scope=project", nil).expect(t, 400)
			dev.call("GET", reportPath+"&limit=101", nil).expect(t, 400)
			dev.call("GET", "/api/v1/reports/weekly?weekStart=2026-10-06", nil).expect(t, 400)
			outsider.call("GET", reportPath, nil).expect(t, 404)
		})

		reset(t)
		release := object(admin.call("POST", base+"/releases", Object{"versionLabel": "draft-evidence-v1", "title": "交付说明草稿验证", "ownerId": adminID}).expect(t, 201).O()["release"])
		releasePath := base + "/releases/" + release.String("id")
		releaseTask := makeWork(t, "TASK", "待验收交付任务", "", "", adminID, "draft-evidence-v1", nil)
		releaseBug := verifyBug(t, makeWork(t, "BUG", "有真实登记回归的 BUG", "", "", users["DEVELOPMENT"], "draft-evidence-v1", nil))
		releasePrivate := makeWork(t, "TASK", "保密交付任务", "", scope.String("id"), adminID, "draft-evidence-v1", nil)
		admin.call("POST", releasePath+"/documents", Object{"revision": 0, "documentId": publicDoc["id"], "versionId": publicVersion["id"]}).expect(t, 200)
		admin.call("POST", releasePath+"/documents", Object{"revision": 1, "documentId": privateDoc["id"], "versionId": privateVersion["id"]}).expect(t, 200)
		t.Run("release_draft_checks_fixed_snapshot_and_current_visibility", func(t *testing.T) {
			reset(t)
			draft := dev.call("GET", releasePath+"/draft-notes", nil).expect(t, 200).O()
			if !draft.Bool("draft") || !draft.Bool("partialAccess") || !strings.Contains(draft.String("markdown"), "不代表版本已经发布") || !strings.Contains(draft.String("markdown"), "成员填写的回归记录") {
				t.Fatal("release draft claimed publication or real tests")
			}
			if objects(draft["checks"])[0].String("sourceUrl") == "" {
				t.Fatal("readiness check lacks source")
			}
			releaseTask = finish(t, releaseTask)
			releasePrivate = finish(t, releasePrivate)
			admin.call("POST", releasePath+"/publish", Object{"revision": 2, "releaseNotes": "实际登记的交付说明", "requestKey": id()}).expect(t, 200)
			frozen := one("SELECT snapshot_json FROM ts_release_publication WHERE release_id=?", release["id"]).String("snapshot_json")
			releaseBug = transition(t, releaseBug, "CLOSED", nil)
			releaseBug = transition(t, releaseBug, "NEW", nil)
			docPath := base + "/documents/" + publicDoc.String("id")
			admin.call("PUT", docPath+"/draft", Object{"revision": 1, "title": "后续资料第二版", "body": "新版内容"}).expect(t, 200)
			admin.call("POST", docPath+"/publish", Object{"revision": 2, "versionLabel": "文档第二版", "changeSummary": "后续更新"}).expect(t, 200)
			snapshot := dev.call("GET", releasePath+"/draft-notes", nil).expect(t, 200).O()
			if object(snapshot["release"]).String("status") != "RELEASED" || objects(snapshot["documents"])[0].String("versionId") != publicVersion.String("id") || !strings.Contains(snapshot.String("markdown"), "发布时固定") {
				t.Fatal("release draft followed later document state")
			}
			for _, item := range objects(snapshot["workItems"]) {
				if item.String("id") == releaseBug.String("id") && item.String("status") != "READY_TO_DEPLOY" {
					t.Fatal("release draft followed reopened BUG")
				}
			}
			admin.call("PUT", base+"/subsystems/"+scope.String("id"), Object{"name": scope["name"], "restricted": true, "memberIds": []string{adminID, users["DEVELOPMENT"]}}).expect(t, 200)
			full := dev.call("GET", releasePath+"/draft-notes", nil).expect(t, 200).O()
			if full.Bool("partialAccess") || len(objects(full["workItems"])) != 3 {
				t.Fatal("newly authorized evidence not visible")
			}
			admin.call("PUT", base+"/subsystems/"+scope.String("id"), Object{"name": scope["name"], "restricted": true, "memberIds": []string{adminID}}).expect(t, 200)
			partial := dev.call("GET", releasePath+"/draft-notes", nil).expect(t, 200).O()
			encoded, _ := json.Marshal(partial)
			if !partial.Bool("partialAccess") || strings.Contains(string(encoded), releasePrivate.String("itemKey")) || strings.Contains(string(encoded), privateDoc.String("title")) {
				t.Fatal("revoked scope still leaked frozen evidence")
			}
			if frozen != one("SELECT snapshot_json FROM ts_release_publication WHERE release_id=?", release["id"]).String("snapshot_json") {
				t.Fatal("draft generation changed publication")
			}
			outsider.call("GET", releasePath+"/draft-notes", nil).expect(t, 404)
		})

		t.Run("readonly_mcp_tools_real_sources_and_no_business_writes", func(t *testing.T) {
			reset(t)
			server := httptest.NewServer(New(c, store))
			defer server.Close()
			aiDev := &apiClient{t: t, client: dev.client, url: server.URL}
			minted := aiDev.call("POST", "/api/v1/ai/tokens", Object{"name": "草稿只读验证", "accessMode": "read", "expiresInDays": 7}).expect(t, 201).O()
			secret, tokenID := minted.String("secret"), object(minted["token"]).String("id")
			session := aiTestClient(t, server.URL, secret)
			state := func() Object {
				return one("SELECT (SELECT COUNT(*) FROM ts_work_event) AS event_count,(SELECT COUNT(*) FROM ts_notification WHERE read_at IS NOT NULL) AS notification_reads,(SELECT COUNT(*) FROM ts_todo WHERE status='DONE') AS completed_todos,(SELECT COUNT(*) FROM ts_release_publication) AS publication_count,(SELECT SUM(revision) FROM ts_work_item) AS work_revisions")
			}
			before := state()
			tree := object(aiTestCall(t, session, "get_work_tree", Object{"projectId": pid, "type": "BUG", "q": "needle"}, 200)["data"])
			for _, node := range flatten(objects(tree["items"])) {
				if node.String("sourceUrl") != server.URL+"/projects/"+pid+"/work-items/"+node.String("id") {
					t.Fatal("MCP tree source missing", node)
				}
			}
			aiTestCall(t, session, "read_url", Object{"url": server.URL + "/projects/" + pid + "/work-items?view=tree&type=BUG&q=needle"}, 200)
			report := object(aiTestCall(t, session, "draft_weekly_report", Object{"scope": "project", "projectId": pid, "weekStart": week}, 200)["data"])
			if !report.Bool("draft") || objects(report["completed"])[0].String("id") != task.String("id") {
				t.Fatal("MCP report lost HTTP evidence")
			}
			notes := object(aiTestCall(t, session, "draft_release_notes", Object{"projectId": pid, "releaseId": release["id"]}, 200)["data"])
			if !notes.Bool("draft") || !notes.Bool("partialAccess") || !strings.Contains(notes.String("markdown"), publicVersion.String("id")) {
				t.Fatal("MCP release draft lost fixed sources")
			}
			if !reflect.DeepEqual(before, state()) {
				t.Fatal("read-only draft changed work, publication, inbox or todo")
			}
			aiDev.call("DELETE", "/api/v1/ai/tokens/"+tokenID, nil).expect(t, 204)
			aiTestHTTP(t, server.URL, secret, "GET", reportPath, nil, "").expect(t, 401)
			aiTestHTTP(t, server.URL, secret, "GET", releasePath+"/draft-notes", nil, "").expect(t, 401)
		})
	})
}

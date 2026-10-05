package app

import (
	"context"
	"testing"
)

func testWorkBatch(t *testing.T, store *Store, admin *apiClient, clients map[string]*apiClient, users map[string]string, adminID string) {
	t.Run("work_batch_preview_atomicity_permissions_and_release_membership", func(t *testing.T) {
		admin.t = t
		dev := clients["DEVELOPMENT"]
		dev.t = t
		one := func(q string, args ...any) Object { return store.One(context.Background(), store.DB, q, args...) }
		p := object(admin.call("POST", "/api/v1/projects", Object{"name": "批量工作项验证"}).expect(t, 201).O()["project"])
		pid := p.String("id")
		projectBase := "/api/v1/projects/" + pid
		base := projectBase + "/work-items"
		for _, role := range []string{"DEVELOPMENT", "MANAGER", "TEST"} {
			admin.call("POST", projectBase+"/members", Object{"userId": users[role], "roles": []string{role}}).expect(t, 201)
		}
		makeTask := func(title, owner, scope string) Object {
			return object(admin.call("POST", base, Object{"type": "TASK", "title": title, "description": "必须保留的正文", "priority": 1, "ownerId": owner, "reviewerId": users["TEST"], "subsystemId": nullable(scope), "collaboratorIds": []string{adminID}}).expect(t, 201).O()["item"])
		}
		first, second := makeTask("批量任务一", users["DEVELOPMENT"], ""), makeTask("批量任务二", users["DEVELOPMENT"], "")
		selection := func(items ...Object) []Object {
			out := []Object{}
			for _, item := range items {
				out = append(out, Object{"id": item["id"], "revision": item["revision"]})
			}
			return out
		}
		payload := Object{"items": selection(first, second), "changes": Object{"ownerId": users["MANAGER"], "targetDate": "2026-11-02", "targetVersion": "next"}}
		eventsBefore := one("SELECT COUNT(*) AS total FROM ts_work_event WHERE item_id=?", first["id"]).Int("total")
		preview := admin.call("POST", base+"/batch-preview", payload).expect(t, 200).O()
		if !preview.Bool("preview") || preview.Int("updated") != 2 {
			t.Fatal("batch preview missing changes", preview)
		}
		if one("SELECT revision FROM ts_work_item WHERE id=?", first["id"]).Int("revision") != 0 || one("SELECT COUNT(*) AS total FROM ts_work_event WHERE item_id=?", first["id"]).Int("total") != eventsBefore {
			t.Fatal("preview wrote business data")
		}
		if admin.call("POST", base+"/batch", payload).expect(t, 200).O().Int("updated") != 2 {
			t.Fatal("batch did not update both items")
		}
		for _, item := range []Object{first, second} {
			updated := object(admin.call("GET", base+"/"+item.String("id"), nil).expect(t, 200).O()["item"])
			if updated.Int("revision") != 1 || updated.String("ownerId") != users["MANAGER"] || updated.String("description") != "必须保留的正文" || updated.String("reviewerId") != users["TEST"] || updated.String("targetDate") != "2026-11-02" {
				t.Fatal("batch overwrote fields outside the selected patch", updated)
			}
			if one("SELECT COUNT(*) AS total FROM ts_work_notification WHERE item_id=? AND user_id=? AND event_type='ASSIGNED'", item["id"], users["MANAGER"]).Int("total") != 1 {
				t.Fatal("batch reassignment lost the existing notification rule")
			}
		}
		first["revision"], second["revision"] = 1, 1
		badSelection := selection(first, second)
		badSelection[1]["revision"] = 0
		admin.call("POST", base+"/batch", Object{"items": badSelection, "changes": Object{"targetDate": "2026-12-01"}}).expect(t, 409)
		for _, item := range []Object{first, second} {
			if one("SELECT target_date FROM ts_work_item WHERE id=?", item["id"]).String("target_date") != "2026-11-02" {
				t.Fatal("stale batch partially changed another item")
			}
		}
		admin.call("POST", base+"/batch", Object{"items": selection(first), "changes": Object{"status": "DONE"}}).expect(t, 400)
		admin.call("POST", base+"/batch", Object{"items": selection(first, first), "changes": Object{"targetVersion": "next2"}}).expect(t, 400)
		owned := makeTask("开发可编辑任务", users["DEVELOPMENT"], "")
		dev.call("POST", base+"/batch", Object{"items": selection(owned, first), "changes": Object{"targetDate": "2026-12-01"}}).expect(t, 403)
		if one("SELECT revision FROM ts_work_item WHERE id=?", owned["id"]).Int("revision") != 0 {
			t.Fatal("denied batch changed an otherwise permitted item")
		}
		scope := object(admin.call("POST", projectBase+"/subsystems", Object{"name": "批量受限范围", "restricted": true, "memberIds": []string{adminID, users["TEST"]}}).expect(t, 201).O()["subsystem"])
		hidden := makeTask("隐藏任务", adminID, scope.String("id"))
		dev.call("POST", base+"/batch-preview", Object{"items": selection(owned, hidden), "changes": Object{"targetDate": "2026-12-01"}}).expect(t, 404)
		list := dev.call("GET", base+"?size=100", nil).expect(t, 200).O()
		for _, item := range objects(list["items"]) {
			if item.String("id") == owned.String("id") && !item.Bool("canEdit") {
				t.Fatal("owned work missing bulk selection permission")
			}
			if item.String("id") == first.String("id") && item.Bool("canEdit") {
				t.Fatal("another owner's work exposed bulk edit permission")
			}
		}
		release := admin.call("POST", projectBase+"/releases", Object{"versionLabel": "batch-v1", "title": "批量交付", "ownerId": adminID}).expect(t, 201).O()
		rid := object(release["release"]).String("id")
		rbase := projectBase + "/releases/" + rid
		badRelease := Object{"items": badSelection, "revision": 0}
		admin.call("POST", rbase+"/work-items/batch", badRelease).expect(t, 409)
		if one("SELECT target_version FROM ts_work_item WHERE id=?", first["id"]).String("target_version") != "next" {
			t.Fatal("release batch partially linked items")
		}
		joined := admin.call("POST", rbase+"/work-items/batch", Object{"items": selection(first, second), "revision": 0}).expect(t, 200).O()
		if len(objects(joined["workItems"])) != 2 || object(joined["release"]).Int("revision") != 1 {
			t.Fatal("batch release membership did not update once", joined)
		}
		admin.call("POST", rbase+"/publish", Object{"revision": 1, "releaseNotes": "批量交付验证", "exceptionReason": "隔离测试保留未验收示例", "requestKey": id()}).expect(t, 200)
		admin.call("POST", rbase+"/work-items/batch", Object{"items": selection(owned), "revision": 2}).expect(t, 409)
		admin.call("POST", base+"/batch", Object{"items": selection(owned), "changes": Object{"targetVersion": "batch-v1"}}).expect(t, 409)
		if one("SELECT revision FROM ts_work_item WHERE id=?", owned["id"]).Int("revision") != 0 {
			t.Fatal("published target check changed work")
		}
	})
}

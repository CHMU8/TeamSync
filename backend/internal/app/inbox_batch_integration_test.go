package app

import (
	"context"
	"testing"
)

func testInboxBatch(t *testing.T, store *Store, admin *apiClient, clients map[string]*apiClient, users map[string]string, adminID string) {
	t.Run("notification_filters_and_atomic_bulk_read_preserve_todos_and_permissions", func(t *testing.T) {
		admin.t = t
		dev := clients["DEVELOPMENT"]
		dev.t = t
		exec := func(q string, args ...any) { store.Exec(context.Background(), store.DB, q, args...) }
		one := func(q string, args ...any) Object { return store.One(context.Background(), store.DB, q, args...) }
		p := object(admin.call("POST", "/api/v1/projects", Object{"name": "通知批量处理验证"}).expect(t, 201).O()["project"])
		pid := p.String("id")
		base := "/api/v1/projects/" + pid
		admin.call("POST", base+"/members", Object{"userId": users["DEVELOPMENT"], "roles": []string{"DEVELOPMENT"}}).expect(t, 201)
		scope := object(admin.call("POST", base+"/subsystems", Object{"name": "通知受限范围", "restricted": true, "memberIds": []string{adminID}}).expect(t, 201).O()["subsystem"])
		work := func(subsystem string) string {
			return object(admin.call("POST", base+"/work-items", Object{"type": "TASK", "title": "消息关联任务", "description": "通知测试", "priority": 2, "ownerId": adminID, "subsystemId": nullable(subsystem)}).expect(t, 201).O()["item"]).String("id")
		}
		publicWork, privateWork := work(""), work(scope.String("id"))
		document := func(subsystem string) (string, string) {
			d := object(admin.call("POST", base+"/documents", Object{"type": "MARKDOWN", "title": "消息关联资料", "body": "正文", "subsystemId": nullable(subsystem)}).expect(t, 201).O()["document"])
			v := admin.call("POST", base+"/documents/"+d.String("id")+"/publish", Object{"revision": 0, "versionLabel": "v1", "changeSummary": "发布"}).expect(t, 200).O()
			return d.String("id"), v.String("id")
		}
		publicDoc, publicVersion := document("")
		privateDoc, privateVersion := document(scope.String("id"))
		// Replace only this fixture's publication notices with the explicit set below.
		exec("DELETE FROM ts_notification WHERE project_id=?", pid)
		exec("INSERT INTO ts_schedule_plan(project_id,draft_revision,published_version,updated_by,updated_at) VALUES(?,0,3,?,?)", pid, adminID, now())
		for version := 1; version <= 3; version++ {
			exec("INSERT INTO ts_schedule_version(project_id,version_no,reason,conflict_reason,published_by,published_at) VALUES(?,?,'通知测试','',?,?)", pid, version, adminID, now())
		}
		todoID := id()
		exec("INSERT INTO ts_todo(id,user_id,project_id,document_id,version_id,kind,source_id,status,created_at) VALUES(?,?,?,?,?,'VERSION_CONFIRM',?,'OPEN',?)", todoID, users["DEVELOPMENT"], pid, publicDoc, publicVersion, id(), now())
		for _, kind := range []string{"notifications", "work-notifications", "schedule-notifications"} {
			version := 0
			table := map[string]string{"notifications": "ts_notification", "work-notifications": "ts_work_notification", "schedule-notifications": "ts_schedule_notification"}[kind]
			seed := func(user string, hidden bool) string {
				nid := id()
				switch kind {
				case "notifications":
					did, vid := publicDoc, publicVersion
					if hidden {
						did, vid = privateDoc, privateVersion
					}
					exec("INSERT INTO ts_notification(id,user_id,project_id,document_id,version_id,event_type,source_id,created_at) VALUES(?,?,?,?,?,'PUBLISHED',?,?)", nid, user, pid, did, vid, id(), now())
				case "work-notifications":
					wid := publicWork
					if hidden {
						wid = privateWork
					}
					exec("INSERT INTO ts_work_notification(id,user_id,project_id,item_id,event_type,source_id,created_at) VALUES(?,?,?,?,'STATUS',?,?)", nid, user, pid, wid, id(), now())
				case "schedule-notifications":
					version++
					exec("INSERT INTO ts_schedule_notification(id,user_id,project_id,version_no,created_at) VALUES(?,?,?,?,?)", nid, user, pid, version, now())
				}
				return nid
			}
			first, second := seed(users["DEVELOPMENT"], false), seed(users["DEVELOPMENT"], false)
			foreign := seed(users["TEST"], false)
			endpoint := "/api/v1/inbox/" + kind
			if kind != "schedule-notifications" {
				hidden := seed(users["DEVELOPMENT"], true)
				dev.call("POST", endpoint+"/read-batch", Object{"ids": []string{first, hidden}}).expect(t, 404)
			}
			dev.call("POST", endpoint+"/read-batch", Object{"ids": []string{first, foreign}}).expect(t, 404)
			if one("SELECT read_at FROM "+table+" WHERE id=?", first)["read_at"] != nil {
				t.Fatal("failed selection partially changed read state", kind)
			}
			if dev.call("GET", endpoint+"?projectId="+pid+"&readState=unread", nil).expect(t, 200).O().Int("total") != 2 {
				t.Fatal("unread filter leaked hidden or foreign notifications", kind)
			}
			dev.call("GET", endpoint+"?readState=invalid", nil).expect(t, 400)
			dev.call("POST", endpoint+"/read-batch", Object{"ids": []string{}}).expect(t, 400)
			if dev.call("POST", endpoint+"/read-batch", Object{"ids": []string{first, second}}).expect(t, 200).O().Int("updated") != 2 {
				t.Fatal("bulk read did not update selected notifications", kind)
			}
			if dev.call("POST", endpoint+"/read-batch", Object{"ids": []string{first, second}}).expect(t, 200).O().Int("updated") != 0 {
				t.Fatal("bulk read retry was not idempotent", kind)
			}
			if dev.call("GET", endpoint+"?projectId="+pid+"&readState=read", nil).expect(t, 200).O().Int("total") != 2 {
				t.Fatal("read filter incorrect", kind)
			}
			if one("SELECT read_at FROM "+table+" WHERE id=?", foreign)["read_at"] != nil {
				t.Fatal("bulk read changed another user's notification", kind)
			}
		}
		if one("SELECT status FROM ts_todo WHERE id=?", todoID).String("status") != "OPEN" {
			t.Fatal("marking notifications read completed a confirmation todo")
		}
		dev.call("POST", "/api/v1/inbox/todos/read-batch", Object{"ids": []string{todoID}}).expect(t, 404)
	})
}

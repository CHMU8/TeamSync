package app

import (
	"fmt"
	"net/url"
	"testing"
)

func testSearchAndPersonalWork(t *testing.T, admin, outsider *apiClient, clients map[string]*apiClient, users map[string]string) {
	t.Run("search_all_pages_draft_privacy_scopes_and_personal_filters", func(t *testing.T) {
		for _, client := range clients {
			client.t = t
		}
		admin.t = t
		outsider.t = t
		dev := clients["DEVELOPMENT"]
		p := object(admin.call("POST", "/api/v1/projects", Object{"name": "搜索与责任筛选验收"}).expect(t, 201).O()["project"])
		pid := p.String("id")
		base := "/api/v1/projects/" + pid
		for _, role := range []string{"DEVELOPMENT", "TEST", "MANAGER"} {
			admin.call("POST", base+"/members", Object{"userId": users[role], "roles": []string{role}}).expect(t, 201)
		}
		sid := object(admin.call("POST", base+"/subsystems", Object{"name": "学生端", "restricted": false}).expect(t, 201).O()["subsystem"]).String("id")
		private := object(admin.call("POST", base+"/subsystems", Object{"name": "受限范围", "restricted": true, "memberIds": []string{users["MANAGER"], admin.call("GET", "/api/v1/auth/me", nil).expect(t, 200).O().String("id")}}).expect(t, 201).O()["subsystem"]).String("id")
		needle := "关键词" + id() + "%_"
		createTask := func(owner, scope string) Object {
			reviewer := users["TEST"]
			if scope == private {
				reviewer = users["MANAGER"]
			}
			return object(admin.call("POST", base+"/work-items", Object{"type": "TASK", "title": needle, "description": "可见说明", "priority": 2, "ownerId": owner, "reviewerId": reviewer, "subsystemId": nullable(scope)}).expect(t, 201).O()["item"])
		}
		own := createTask(users["DEVELOPMENT"], sid)
		createTask(users["MANAGER"], private)
		createTask(users["DEVELOPMENT"], "")
		delegated := object(dev.call("POST", base+"/work-items", Object{"type": "TASK", "title": needle + " 我创建", "description": "委派说明", "priority": 2, "ownerId": users["MANAGER"]}).expect(t, 201).O()["item"])
		for i := 0; i < 25; i++ {
			admin.call("POST", base+"/documents", Object{"type": "MARKDOWN", "title": fmt.Sprintf("%s 资料%d", needle, i), "body": "公开正文", "subsystemId": sid}).expect(t, 201)
		}
		doc := object(admin.call("POST", base+"/documents", Object{"type": "MARKDOWN", "title": "正式标题", "body": "正式内容"}).expect(t, 201).O()["document"])
		docPath := base + "/documents/" + doc.String("id")
		admin.call("POST", docPath+"/publish", Object{"revision": 0, "versionLabel": "确认版", "changeSummary": "首版"}).expect(t, 200)
		admin.call("PUT", docPath+"/draft", Object{"revision": 1, "title": "隐藏草稿标题", "body": needle + " 私有正文"}).expect(t, 200)
		search := func(c *apiClient, q, extra string) Object {
			return c.call("GET", "/api/v1/search?q="+url.QueryEscape(q)+"&projectId="+pid+extra, nil).expect(t, 200).O()
		}
		if search(dev, needle, "").Int("total") != 3 {
			t.Fatal("search leaked another author's drafts or a restricted subsystem")
		}
		if search(dev, "正式内容", "&kind=DOCUMENT").Int("total") != 1 || search(dev, "隐藏草稿标题", "").Int("total") != 0 {
			t.Fatal("published reader saw unpublished content")
		}
		if search(admin, needle, "&kind=DOCUMENT&size=20").Int("total") != 26 {
			t.Fatal("search did not count all pages")
		}
		second := search(admin, needle, "&kind=DOCUMENT&size=20&page=2")
		if len(objects(second["items"])) != 6 {
			t.Fatal("search page 2 missing documents")
		}
		if search(dev, needle, "&subsystemId="+sid).Int("total") != 1 || search(dev, needle, "&subsystemId=PUBLIC").Int("total") != 2 {
			t.Fatal("scope filtering mixed public and subsystem work")
		}
		dev.call("GET", "/api/v1/search?q=x&projectId="+pid+"&subsystemId="+private, nil).expect(t, 404)
		outsider.call("GET", "/api/v1/search?q="+url.QueryEscape(needle), nil).expect(t, 200)
		if outsider.call("GET", "/api/v1/search?q="+url.QueryEscape(needle), nil).O().Int("total") != 0 {
			t.Fatal("nonmember search exposed project content")
		}
		outsider.call("GET", "/api/v1/search?q=x&projectId="+pid, nil).expect(t, 404)
		if dev.call("GET", base+"/documents?state=published&q="+url.QueryEscape("隐藏草稿"), nil).expect(t, 200).O().Int("total") != 0 {
			t.Fatal("document filter leaked draft title")
		}
		if admin.call("GET", base+"/documents?subsystemId="+sid+"&size=100", nil).expect(t, 200).O().Int("total") != 25 {
			t.Fatal("document scope filter incomplete")
		}
		mine := func(mode, extra string) Object {
			return dev.call("GET", "/api/v1/work-items/mine?projectId="+pid+"&mode="+mode+extra, nil).expect(t, 200).O()
		}
		if mine("owned", "").Int("total") != 2 {
			t.Fatal("owned filter included inaccessible or delegated work")
		}
		created := mine("created", "")
		if created.Int("total") != 1 || objects(created["items"])[0].String("id") != delegated.String("id") {
			t.Fatal("created filter lost delegated task")
		}
		if mine("review", "").Int("total") != 0 {
			t.Fatal("review filter included work without review responsibility")
		}
		admin.call("PUT", base+"/work-items/"+own.String("id")+"/blocked", Object{"revision": 0, "blocked": true, "reason": "验收阻塞"}).expect(t, 200)
		if mine("owned", "&risk=blocked").Int("total") != 1 || mine("owned", "&type=BUG").Int("total") != 0 {
			t.Fatal("personal risk/type filters failed")
		}
		ownPath := base + "/work-items/" + own.String("id")
		for rev, status := range []string{"IN_PROGRESS", "IN_ACCEPTANCE", "DONE"} {
			admin.call("POST", ownPath+"/transition", Object{"revision": rev + 1, "toStatus": status}).expect(t, 200)
		}
		if mine("owned", "").Int("total") != 1 || mine("owned", "&state=finished").Int("total") != 1 {
			t.Fatal("completed history filtering failed")
		}
		preview := admin.call("GET", base+"/deletion-preview", nil).expect(t, 200).O()
		admin.call("DELETE", base, Object{"confirmName": preview["name"], "confirmationToken": preview["confirmationToken"]}).expect(t, 204)
	})
}

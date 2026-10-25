package app

import (
	"encoding/json"
	"regexp"
	"time"
)

func joinRoles(value string) []string {
	roles := []string{}
	_ = json.Unmarshal([]byte(value), &roles)
	return roles
}
func (r *Request) joinRequestView(row Object) Object {
	view := selected(row, "id", "project_id", "user_id", "status", "message", "decision_note", "decided_by", "decided_at", "revision", "created_at", "updated_at")
	view["requestedRoles"] = joinRoles(row.String("requested_roles"))
	p := r.one("SELECT project_key,name,status FROM ts_project WHERE id=?", row["project_id"])
	u := r.one("SELECT username,display_name,enabled FROM ts_user WHERE id=?", row["user_id"])
	view["projectName"], view["projectKey"], view["projectStatus"] = p["name"], p["project_key"], p["status"]
	view["username"], view["displayName"], view["accountEnabled"] = u["username"], u["display_name"], u["enabled"]
	view["membershipActive"] = r.enabledMember(row.String("project_id"), row.String("user_id"))
	view["roles"] = r.assignedRoles(row.String("project_id"), row.String("user_id"))
	history := Rows{}
	for _, event := range r.query("SELECT e.*,u.display_name AS actor_name FROM ts_project_join_event e JOIN ts_user u ON u.id=e.actor_id WHERE e.request_id=? ORDER BY e.created_at,e.id", row["id"]) {
		history = append(history, selected(event, "id", "actor_name", "action", "note", "created_at"))
	}
	view["history"] = history
	return view
}
func (r *Request) joinEvent(row Object, action, note string) {
	eid := id()
	r.exec("INSERT INTO ts_project_join_event(id,request_id,actor_id,action,note,created_at) VALUES(?,?,?,?,?,?)", eid, row["id"], r.actor(), action, note, now())
	recipients := []string{row.String("user_id")}
	if action == "REQUESTED" {
		recipients = []string{}
		for _, m := range r.members(row.String("project_id")) {
			if m.Bool("enabled") && contains(m.Strings("roles"), "MANAGER") {
				recipients = append(recipients, m.String("id"))
			}
		}
	}
	if action != "REQUESTED" {
		r.exec("UPDATE ts_project_join_notification SET read_at=? WHERE request_id=? AND event_type='REQUESTED' AND read_at IS NULL", now(), row["id"])
	}
	for _, user := range unique(recipients) {
		if user == r.actor() {
			continue
		}
		r.exec("INSERT INTO ts_project_join_notification(id,request_id,project_id,user_id,event_type,source_id,created_at) VALUES(?,?,?,?,?,?,?)", id(), row["id"], row["project_id"], user, action, eid, now())
	}
}
func (r *Request) completeJoinRequestOnMembership(project, user string, roles []string) {
	row := r.one("SELECT * FROM ts_project_join_request WHERE project_id=? AND user_id=? AND status='PENDING' FOR UPDATE", project, user)
	if row == nil {
		return
	}
	r.exec("UPDATE ts_project_join_request SET status='APPROVED',decision_note=?,decided_by=?,decided_at=?,updated_at=?,revision=revision+1 WHERE id=?", "已确认项目角色并加入；受限子系统仍需单独授权", r.actor(), now(), now(), row["id"])
	r.joinEvent(row, "APPROVED", "已加入项目，角色："+joinRoleNames(roles))
}
func joinRoleNames(roles []string) string {
	labels := map[string]string{"PRODUCT": "产品", "DESIGN": "UI 设计", "DEVELOPMENT": "研发", "TEST": "测试", "MANAGER": "项目经理"}
	out := ""
	for _, role := range roles {
		if out != "" {
			out += "、"
		}
		out += labels[role]
	}
	return out
}
func (r *Request) joinInvitation(secret string, lock bool) Object {
	if !regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`).MatchString(secret) {
		missing()
	}
	hash := secretHash("project-join:" + secret)
	row := r.one("SELECT l.*,p.name,p.project_key,p.status FROM ts_project_join_link l JOIN ts_project p ON p.id=l.project_id WHERE l.token_hash=? AND l.expires_at>? AND p.status<>'ARCHIVED'", hash, now())
	if row == nil {
		missing()
	}
	if lock {
		r.one("SELECT id FROM ts_project WHERE id=? FOR UPDATE", row["project_id"])
		row = r.one("SELECT l.*,p.name,p.project_key,p.status FROM ts_project_join_link l JOIN ts_project p ON p.id=l.project_id WHERE l.token_hash=? AND l.expires_at>? AND p.status<>'ARCHIVED'", hash, now())
		if row == nil {
			missing()
		}
	}
	return row
}
func (a *App) projectJoinRoutes() {
	base := "/api/v1/projects/{projectId}"
	a.route("GET", base+"/join-link", false, func(r *Request) any {
		pid := r.Params["projectId"]
		r.manager(pid, false)
		row := r.one("SELECT * FROM ts_project_join_link WHERE project_id=?", pid)
		if row == nil {
			return Object{"revision": 0, "enabled": false, "expiresAt": nil}
		}
		out := selected(row, "revision", "created_at", "expires_at")
		out["enabled"] = r.count("SELECT COUNT(*) FROM ts_project_join_link WHERE project_id=? AND token_hash IS NOT NULL AND expires_at>?", pid, now()) > 0
		return out
	})
	a.route("POST", base+"/join-link", false, func(r *Request) any {
		pid := r.Params["projectId"]
		r.manager(pid, true)
		b := r.body()
		row := r.one("SELECT * FROM ts_project_join_link WHERE project_id=?", pid)
		rev := int64(0)
		if row != nil {
			rev = row.Int("revision")
		}
		if b.Integer("revision", 0, 1<<62) != rev {
			conflict("STALE_JOIN_LINK", "申请链接已变化，请刷新后重试")
		}
		days := b.OptionalInteger("validDays", 1, 30, 7)
		secret := token()
		expires := now().Add(time.Duration(days) * 24 * time.Hour)
		if row == nil {
			r.exec("INSERT INTO ts_project_join_link(project_id,token_hash,revision,created_by,created_at,expires_at) VALUES(?,?,1,?,?,?)", pid, secretHash("project-join:"+secret), r.actor(), now(), expires)
		} else {
			r.exec("UPDATE ts_project_join_link SET token_hash=?,revision=revision+1,created_by=?,created_at=?,expires_at=? WHERE project_id=?", secretHash("project-join:"+secret), r.actor(), now(), expires, pid)
		}
		r.audit(pid, "PROJECT_JOIN_LINK_CREATED", pid)
		return Object{"path": "/join/" + secret, "expiresAt": expires, "revision": rev + 1, "enabled": true}
	})
	a.route("DELETE", base+"/join-link", false, func(r *Request) any {
		pid := r.Params["projectId"]
		r.manager(pid, true)
		row := r.one("SELECT * FROM ts_project_join_link WHERE project_id=?", pid)
		if row == nil {
			missing()
		}
		revision(row, r.body().Integer("revision", 0, 1<<62), "STALE_JOIN_LINK", "申请链接已变化，请刷新后重试")
		r.exec("UPDATE ts_project_join_link SET token_hash=NULL,expires_at=?,revision=revision+1 WHERE project_id=?", now(), pid)
		r.audit(pid, "PROJECT_JOIN_LINK_REVOKED", pid)
		r.Status = 204
		return nil
	})
	a.route("GET", "/api/v1/project-join/invitations/{code}", false, func(r *Request) any {
		row := r.joinInvitation(r.Params["code"], false)
		pid := row.String("project_id")
		managers := []string{}
		for _, m := range r.query("SELECT u.display_name FROM ts_project_role pr JOIN ts_user u ON u.id=pr.user_id WHERE pr.project_id=? AND pr.role_code='MANAGER' AND u.enabled=TRUE ORDER BY u.display_name", pid) {
			managers = append(managers, m.String("display_name"))
		}
		return Object{"projectId": pid, "projectName": row["name"], "projectKey": row["project_key"], "expiresAt": row["expires_at"], "managers": managers, "isMember": r.enabledMember(pid, r.actor()), "roles": r.assignedRoles(pid, r.actor())}
	})
	a.route("POST", "/api/v1/project-join/requests", false, func(r *Request) any {
		b := r.body()
		link := r.joinInvitation(b.Text("code"), true)
		pid := link.String("project_id")
		if r.enabledMember(pid, r.actor()) {
			conflict("ALREADY_PROJECT_MEMBER", "你已加入此项目，可直接进入项目空间")
		}
		message := required(b.Text("message"), 1000, "请说明你的岗位和加入项目的目的")
		roles := validRoles(b.Strings("requestedRoles"))
		encoded, err := json.Marshal(roles)
		must(err)
		row := r.one("SELECT * FROM ts_project_join_request WHERE project_id=? AND user_id=? FOR UPDATE", pid, r.actor())
		if row != nil && row.String("status") == "PENDING" {
			return r.joinRequestView(row)
		}
		if row == nil {
			row = Object{"id": id(), "project_id": pid, "user_id": r.actor()}
			r.exec("INSERT INTO ts_project_join_request(id,project_id,user_id,status,message,requested_roles,decision_note,revision,created_at,updated_at) VALUES(?,?,?,'PENDING',?,?,'',0,?,?)", row["id"], pid, r.actor(), message, string(encoded), now(), now())
		} else {
			r.exec("UPDATE ts_project_join_request SET status='PENDING',message=?,requested_roles=?,decision_note='',decided_by=NULL,decided_at=NULL,revision=revision+1,updated_at=? WHERE id=?", message, string(encoded), now(), row["id"])
		}
		r.joinEvent(row, "REQUESTED", message)
		r.Status = 201
		return r.joinRequestView(r.one("SELECT * FROM ts_project_join_request WHERE id=?", row["id"]))
	})
	a.route("GET", "/api/v1/project-join/requests", false, func(r *Request) any {
		page, size := r.page()
		items := Rows{}
		for _, row := range r.query("SELECT * FROM ts_project_join_request WHERE user_id=? ORDER BY updated_at DESC,id LIMIT ? OFFSET ?", r.actor(), size, (page-1)*size) {
			items = append(items, r.joinRequestView(row))
		}
		return paged(items, r.count("SELECT COUNT(*) FROM ts_project_join_request WHERE user_id=?", r.actor()), page, size)
	})
	a.route("POST", "/api/v1/project-join/requests/{requestId}/cancel", false, func(r *Request) any {
		row := r.one("SELECT * FROM ts_project_join_request WHERE id=? AND user_id=?", r.Params["requestId"], r.actor())
		if row == nil {
			missing()
		}
		r.one("SELECT id FROM ts_project WHERE id=? FOR UPDATE", row["project_id"])
		row = r.one("SELECT * FROM ts_project_join_request WHERE id=? FOR UPDATE", row["id"])
		revision(row, r.body().Integer("revision", 0, 1<<62), "STALE_JOIN_REQUEST", "申请状态已变化，请刷新")
		if row.String("status") != "PENDING" {
			conflict("JOIN_REQUEST_RESOLVED", "此申请已经处理")
		}
		r.exec("UPDATE ts_project_join_request SET status='CANCELLED',revision=revision+1,updated_at=? WHERE id=?", now(), row["id"])
		r.joinEvent(row, "CANCELLED", "申请人撤回申请")
		return r.joinRequestView(r.one("SELECT * FROM ts_project_join_request WHERE id=?", row["id"]))
	})
	a.route("GET", base+"/join-requests", false, func(r *Request) any {
		pid := r.Params["projectId"]
		r.manager(pid, false)
		status := r.HTTP.URL.Query().Get("status")
		if status == "" {
			status = "PENDING"
		}
		if !contains([]string{"PENDING", "APPROVED", "REJECTED", "CANCELLED"}, status) {
			invalid("JOIN_STATUS_INVALID", "请选择有效申请状态")
		}
		page, size := r.page()
		items := Rows{}
		for _, row := range r.query("SELECT * FROM ts_project_join_request WHERE project_id=? AND status=? ORDER BY updated_at,id LIMIT ? OFFSET ?", pid, status, size, (page-1)*size) {
			items = append(items, r.joinRequestView(row))
		}
		return paged(items, r.count("SELECT COUNT(*) FROM ts_project_join_request WHERE project_id=? AND status=?", pid, status), page, size)
	})
	a.route("POST", base+"/join-requests/{requestId}/decision", false, func(r *Request) any {
		pid := r.Params["projectId"]
		r.manager(pid, true)
		b := r.body()
		row := r.one("SELECT * FROM ts_project_join_request WHERE project_id=? AND id=? FOR UPDATE", pid, r.Params["requestId"])
		if row == nil {
			missing()
		}
		revision(row, b.Integer("revision", 0, 1<<62), "STALE_JOIN_REQUEST", "申请状态已变化，请刷新后处理")
		if row.String("status") != "PENDING" {
			conflict("JOIN_REQUEST_RESOLVED", "此申请已经处理")
		}
		if b.Boolean("approve") {
			roles := validRoles(b.Strings("roles"))
			if r.one("SELECT id FROM ts_user WHERE id=? AND enabled=TRUE", row["user_id"]) == nil {
				conflict("JOIN_ACCOUNT_UNAVAILABLE", "申请账号已停用，请先处理账号状态")
			}
			if r.enabledMember(pid, row.String("user_id")) {
				conflict("ALREADY_PROJECT_MEMBER", "此成员已加入项目，请刷新成员列表")
			}
			r.exec("INSERT INTO ts_project_member(project_id,user_id,joined_at) VALUES(?,?,?)", pid, row["user_id"], now())
			for _, role := range roles {
				r.exec("INSERT INTO ts_project_role(project_id,user_id,role_code) VALUES(?,?,?)", pid, row["user_id"], role)
			}
			r.completeJoinRequestOnMembership(pid, row.String("user_id"), roles)
			r.audit(pid, "PROJECT_MEMBER_ADDED", row.String("user_id"))
		} else {
			reason := required(b.Text("reason"), 1000, "请填写拒绝原因，方便申请人了解下一步")
			r.exec("UPDATE ts_project_join_request SET status='REJECTED',decision_note=?,decided_by=?,decided_at=?,revision=revision+1,updated_at=? WHERE id=?", reason, r.actor(), now(), now(), row["id"])
			r.joinEvent(row, "REJECTED", reason)
		}
		return r.joinRequestView(r.one("SELECT * FROM ts_project_join_request WHERE id=?", row["id"]))
	})
}

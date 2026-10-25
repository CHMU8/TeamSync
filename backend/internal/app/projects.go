package app

import (
	"strconv"
	"strings"
	"unicode"

	"github.com/mozillazg/go-pinyin"
)

var projectRoles = []string{"PRODUCT", "DESIGN", "DEVELOPMENT", "TEST", "MANAGER"}
var projectStatuses = []string{"PLANNING", "ACTIVE", "PAUSED", "COMPLETED"}

func (r *Request) projectView(p Object) Object {
	return r.entityCreatorView(selected(p, "id", "parent_id", "project_key", "name", "description", "priority", "status", "owner_id", "target_date", "created_at", "revision", "creator_id"), p)
}
func (r *Request) subsystemView(s Object) Object {
	return r.entityCreatorView(selected(s, "id", "project_id", "name", "description", "owner_id", "restricted", "creator_id", "created_at"), s)
}
func (r *Request) entityCreatorView(view, entity Object) Object {
	view["creatorName"] = nil
	if creator := entity.String("creator_id"); creator != "" {
		if user := r.one("SELECT display_name FROM ts_user WHERE id=?", creator); user != nil {
			view["creatorName"] = user["display_name"]
		}
	}
	view["canDelete"] = r.administrator() || entity.String("creator_id") != "" && entity.String("creator_id") == r.actor()
	return view
}
func projectConflict(message string) { conflict("PROJECT_CONFLICT", message) }
func (r *Request) assignedRoles(project, user string) []string {
	return r.strings("SELECT role_code FROM ts_project_role WHERE project_id=? AND user_id=? ORDER BY role_code", project, user)
}
func (r *Request) roles(project, user string) []string {
	if user == r.actor() && r.administrator() && r.enabledMember(project, user) {
		return adminRoles(r.activeAdminRole())
	}
	return r.assignedRoles(project, user)
}
func (r *Request) project(project string) Object {
	p := r.one("SELECT p.* FROM ts_project p JOIN ts_project_member m ON m.project_id=p.id WHERE p.id=? AND m.user_id=?", project, r.actor())
	if p == nil {
		missing()
	}
	return p
}
func (r *Request) projectDetail(project string) Object {
	return Object{"project": r.projectView(r.project(project)), "roles": r.roles(project, r.actor())}
}
func (r *Request) manager(project string, writable bool) Object {
	p := r.one("SELECT * FROM ts_project WHERE id=? FOR UPDATE", project)
	if p == nil {
		missing()
	}
	r.project(project)
	if !contains(r.roles(project, r.actor()), "MANAGER") {
		abort(403, "PROJECT_MANAGER_REQUIRED", "需要此项目的经理权限")
	}
	if writable && p.String("status") == "ARCHIVED" {
		projectConflict("归档项目只读，请先恢复项目")
	}
	return p
}
func (r *Request) subsystemFor(project, subsystem, user string) Object {
	return r.one(`SELECT s.* FROM ts_subsystem s JOIN ts_project_member m ON m.project_id=s.project_id LEFT JOIN ts_subsystem_member g ON g.project_id=s.project_id AND g.subsystem_id=s.id AND g.user_id=m.user_id WHERE s.project_id=? AND s.id=? AND m.user_id=? AND (s.restricted=FALSE OR g.user_id IS NOT NULL)`, project, subsystem, user)
}
func (r *Request) scope(project, subsystem string, writable bool) Object {
	p := r.project(project)
	if subsystem != "" && r.subsystemFor(project, subsystem, r.actor()) == nil {
		missing()
	}
	if writable && p.String("status") == "ARCHIVED" {
		projectConflict("归档项目只读，请先恢复项目")
	}
	return p
}
func (r *Request) members(project string) Rows {
	out := Rows{}
	for _, m := range r.query(`SELECT u.id,u.username,u.display_name,u.enabled,u.platform_admin FROM ts_project_member m JOIN ts_user u ON u.id=m.user_id WHERE m.project_id=? ORDER BY m.joined_at ASC,u.username ASC`, project) {
		v := selected(m, "id", "username", "display_name", "enabled")
		assigned := r.assignedRoles(project, m.String("id"))
		v["assignedRoles"], v["roles"] = assigned, assigned
		if m.Bool("platform_admin") && m.Bool("enabled") {
			v["roles"] = adminRoles("ALL")
		}
		out = append(out, v)
	}
	return out
}
func (r *Request) scopeMembers(project, subsystem string) Rows {
	r.scope(project, subsystem, false)
	out := Rows{}
	for _, m := range r.members(project) {
		if m.Bool("enabled") && (subsystem == "" || r.subsystemFor(project, subsystem, m.String("id")) != nil) {
			out = append(out, m)
		}
	}
	return out
}
func (r *Request) enabledMember(project, user string) bool {
	return r.count("SELECT COUNT(*) FROM ts_project_member m JOIN ts_user u ON u.id=m.user_id WHERE m.project_id=? AND m.user_id=? AND u.enabled=TRUE", project, user) > 0
}
func (r *Request) enabledManagers(project string) int64 {
	return r.count("SELECT COUNT(*) FROM ts_project_role r JOIN ts_user u ON u.id=r.user_id WHERE r.project_id=? AND r.role_code='MANAGER' AND u.enabled=TRUE", project)
}
func (r *Request) activeAssignments(project, subsystem, user string) int64 {
	q := "SELECT COUNT(*) FROM ts_work_item WHERE project_id=? AND (owner_id=? OR reviewer_id=?) AND status NOT IN ('DONE','CLOSED','CANCELLED','WONT_FIX')"
	args := []any{project, user, user}
	if subsystem != "" {
		q += " AND subsystem_id=?"
		args = append(args, subsystem)
	}
	return r.count(q, args...)
}
func (r *Request) audit(project, action, target string) {
	r.exec("INSERT INTO ts_audit_event(id,project_id,actor_id,action,target_id,created_at) VALUES(?,?,?,?,?,?)", id(), project, r.actor(), action, target, now())
}
func validRoles(roles []string) []string {
	if len(roles) == 0 || len(roles) > 5 {
		invalid("ROLES_INVALID", "请至少选择一个有效项目角色")
	}
	for _, role := range roles {
		if !contains(projectRoles, role) {
			invalid("ROLES_INVALID", "请至少选择一个有效项目角色")
		}
	}
	if len(unique(roles)) != len(roles) {
		invalid("ROLES_INVALID", "项目角色不能重复")
	}
	return roles
}
func revision(p Object, expected int64, code, message string) {
	if p.Int("revision") != expected {
		conflict(code, message)
	}
}
func projectKey(name string) string {
	key := ""
	run := ""
	flush := func() {
		if run == "" {
			return
		}
		if run == strings.ToUpper(run) {
			key += run
		} else {
			letters := []rune(run)
			key += strings.ToUpper(string(letters[0]))
			for i := 1; i < len(letters); i++ {
				if unicode.IsUpper(letters[i]) && unicode.IsLower(letters[i-1]) {
					key += string(letters[i])
				}
			}
		}
		run = ""
	}
	args := pinyin.NewArgs()
	args.Heteronym = true
	for _, ch := range name {
		if ch < 128 && (unicode.IsLetter(ch) || unicode.IsDigit(ch)) {
			run += string(ch)
			continue
		}
		flush()
		if unicode.Is(unicode.Han, ch) {
			readings := pinyin.SinglePinyin(ch, args)
			if len(readings) > 0 && len(readings[0]) > 0 {
				key += strings.ToUpper(readings[0][:1])
			}
		}
	}
	flush()
	if key == "" {
		key = "P"
	}
	if len(key) > 12 {
		key = key[:12]
	}
	return key
}
func (r *Request) subsystemSettings(s Object) Object {
	return Object{"subsystem": r.subsystemView(s), "memberIds": r.strings("SELECT user_id FROM ts_subsystem_member WHERE project_id=? AND subsystem_id=? ORDER BY user_id", s.String("project_id"), s.String("id"))}
}
func (r *Request) changeSubsystem(create bool) any {
	project := r.Params["projectId"]
	r.manager(project, true)
	b := r.body()
	name := required(b.Text("name"), 100, "请填写子系统名称")
	description := trim(b.Text("description"), 2000)
	owner := b.Text("ownerId")
	restricted := b.Boolean("restricted")
	if owner != "" && !r.enabledMember(project, owner) {
		projectConflict("子系统负责人必须是可用的项目成员")
	}
	grants := []string{}
	if restricted {
		grants = unique(b.Strings("memberIds"))
		if len(grants) == 0 {
			projectConflict("受限子系统至少需要授权一名成员")
		}
		if owner != "" && !contains(grants, owner) {
			projectConflict("子系统负责人也必须在授权成员中")
		}
		for _, user := range grants {
			if !r.enabledMember(project, user) {
				projectConflict("授权成员必须是可用的项目成员")
			}
		}
	}
	sid := r.Params["subsystemId"]
	if create {
		sid = id()
		r.exec("INSERT INTO ts_subsystem(id,project_id,name,description,owner_id,restricted,creator_id,created_at) VALUES(?,?,?,?,?,?,?,?)", sid, project, name, description, nullable(owner), restricted, r.actor(), now())
		r.Status = 201
	} else {
		if r.one("SELECT id FROM ts_subsystem WHERE project_id=? AND id=?", project, sid) == nil {
			missing()
		}
		if restricted {
			for _, member := range r.members(project) {
				user := member.String("id")
				if !contains(grants, user) {
					if r.activeAssignments(project, sid, user) > 0 {
						projectConflict("请先转交该成员在子系统内负责或待验收的工作项，再收回授权")
					}
					r.exec("UPDATE ts_todo SET status='CANCELLED' WHERE project_id=? AND user_id=? AND status='OPEN' AND document_id IN (SELECT id FROM ts_document WHERE project_id=? AND subsystem_id=?)", project, user, project, sid)
				}
			}
		}
		r.exec("UPDATE ts_subsystem SET name=?,description=?,owner_id=?,restricted=? WHERE project_id=? AND id=?", name, description, nullable(owner), restricted, project, sid)
		r.exec("DELETE FROM ts_subsystem_member WHERE project_id=? AND subsystem_id=?", project, sid)
	}
	for _, user := range grants {
		r.exec("INSERT INTO ts_subsystem_member(project_id,subsystem_id,user_id) VALUES(?,?,?)", project, sid, user)
	}
	action := "SUBSYSTEM_UPDATED"
	if create {
		action = "SUBSYSTEM_CREATED"
	}
	r.audit(project, action, sid)
	return r.subsystemSettings(r.one("SELECT * FROM ts_subsystem WHERE project_id=? AND id=?", project, sid))
}
func (a *App) projectRoutes() {
	a.route("GET", "/api/v1/projects", false, func(r *Request) any {
		page, size := r.page()
		out := Rows{}
		for _, p := range r.query("SELECT p.* FROM ts_project p JOIN ts_project_member m ON m.project_id=p.id WHERE m.user_id=? ORDER BY p.priority ASC,p.created_at DESC,p.id ASC LIMIT ? OFFSET ?", r.actor(), size, (page-1)*size) {
			out = append(out, r.projectView(p))
		}
		return paged(out, r.count("SELECT COUNT(*) FROM ts_project_member WHERE user_id=?", r.actor()), page, size)
	})
	a.route("GET", "/api/v1/projects/tree", false, func(r *Request) any {
		out := Rows{}
		for _, p := range r.query("SELECT p.* FROM ts_project p JOIN ts_project_member m ON m.project_id=p.id WHERE m.user_id=? ORDER BY p.created_at ASC,p.id ASC", r.actor()) {
			out = append(out, Object{"project": r.projectView(p), "canCreateChild": p.String("status") != "ARCHIVED" && contains(r.roles(p.String("id"), r.actor()), "MANAGER")})
		}
		return out
	})
	a.route("GET", "/api/v1/projects/{projectId}", false, func(r *Request) any { return r.projectDetail(r.Params["projectId"]) })
	a.route("POST", "/api/v1/projects", false, func(r *Request) any {
		b := r.body()
		parent := b.Text("parentId")
		if b["parentId"] == nil {
			r.admin()
		} else {
			r.manager(parent, true)
		}
		name := required(b.Text("name"), 100, "请填写项目名称")
		description := trim(b.Text("description"), 2000)
		priority := int64(2)
		if b["priority"] != nil {
			priority = b.Integer("priority", 0, 3)
		}
		base := projectKey(name)
		key := base
		for seq := 2; r.count("SELECT COUNT(*) FROM ts_project WHERE project_key=?", key) > 0; seq++ {
			suffix := strconv.Itoa(seq)
			key = base
			if len(key) > 12-len(suffix) {
				key = key[:12-len(suffix)]
			}
			key += suffix
		}
		pid := id()
		r.exec("INSERT INTO ts_project(id,parent_id,project_key,name,description,priority,status,owner_id,created_at,revision,creator_id) VALUES(?,?,?,?,?,?,'PLANNING',?,?,0,?)", pid, nullable(parent), key, name, description, priority, r.actor(), now(), r.actor())
		if parent == "" {
			r.exec("INSERT INTO ts_project_member(project_id,user_id,joined_at) VALUES(?,?,?)", pid, r.actor(), now())
			r.exec("INSERT INTO ts_project_role(project_id,user_id,role_code) VALUES(?,?,'MANAGER')", pid, r.actor())
		} else {
			for _, member := range r.members(parent) {
				if !member.Bool("enabled") {
					continue
				}
				user := member.String("id")
				r.exec("INSERT INTO ts_project_member(project_id,user_id,joined_at) VALUES(?,?,?)", pid, user, now())
				for _, role := range r.assignedRoles(parent, user) {
					r.exec("INSERT INTO ts_project_role(project_id,user_id,role_code) VALUES(?,?,?)", pid, user, role)
				}
			}
		}
		r.audit(pid, "PROJECT_CREATED", pid)
		r.Status = 201
		r.Headers.Set("Location", "/api/v1/projects/"+pid)
		return r.projectDetail(pid)
	})
	a.route("PUT", "/api/v1/projects/{projectId}", false, func(r *Request) any {
		pid := r.Params["projectId"]
		p := r.manager(pid, true)
		b := r.body()
		rev := b.Integer("revision", 0, 1<<62)
		revision(p, rev, "STALE_PROJECT", "项目信息已变化，请刷新后重试")
		status := b.Text("status")
		if !contains(projectStatuses, status) {
			invalid("STATUS_INVALID", "项目状态不正确")
		}
		owner := b.Text("ownerId")
		if !r.enabledMember(pid, owner) {
			projectConflict("项目负责人必须是可用的项目成员")
		}
		r.exec("UPDATE ts_project SET name=?,description=?,priority=?,status=?,owner_id=?,target_date=?,revision=revision+1 WHERE id=? AND revision=?", required(b.Text("name"), 100, "请填写项目名称"), trim(b.Text("description"), 2000), b.Integer("priority", 0, 3), status, owner, date(b.Text("targetDate")), pid, rev)
		r.audit(pid, "PROJECT_UPDATED", pid)
		return r.projectDetail(pid)
	})
	for _, kind := range []string{"archive", "restore"} {
		k := kind
		a.route("POST", "/api/v1/projects/{projectId}/"+k, false, func(r *Request) any {
			pid := r.Params["projectId"]
			p := r.manager(pid, k == "archive")
			rev := r.body().Integer("revision", 0, 1<<62)
			revision(p, rev, "STALE_PROJECT", "项目信息已变化，请刷新后重试")
			if k == "archive" {
				if r.count("SELECT COUNT(*) FROM ts_project WHERE parent_id=? AND status<>'ARCHIVED'", pid) > 0 {
					projectConflict("请先归档当前项目下的子项目")
				}
				if r.exec("UPDATE ts_project SET status_before_archive=status,status='ARCHIVED',revision=revision+1 WHERE id=? AND revision=? AND status<>'ARCHIVED'", pid, rev) != 1 {
					projectConflict("项目已归档或状态已变化")
				}
				r.exec("UPDATE ts_todo SET status='CANCELLED' WHERE project_id=? AND status='OPEN'", pid)
				r.audit(pid, "PROJECT_ARCHIVED", pid)
			} else {
				if parent := p.String("parent_id"); parent != "" {
					q := r.one("SELECT status FROM ts_project WHERE id=? FOR UPDATE", parent)
					if q.String("status") == "ARCHIVED" {
						projectConflict("请先恢复上级项目")
					}
				}
				if r.exec("UPDATE ts_project SET status=COALESCE(status_before_archive,'PLANNING'),status_before_archive=NULL,revision=revision+1 WHERE id=? AND revision=? AND status='ARCHIVED'", pid, rev) != 1 {
					projectConflict("项目尚未归档或状态已变化")
				}
				r.audit(pid, "PROJECT_RESTORED", pid)
			}
			return r.projectDetail(pid)
		})
	}
	a.route("GET", "/api/v1/projects/{projectId}/members", false, func(r *Request) any { pid := r.Params["projectId"]; r.project(pid); return r.members(pid) })
	a.route("GET", "/api/v1/projects/{projectId}/candidate-users", false, func(r *Request) any {
		pid := r.Params["projectId"]
		r.manager(pid, false)
		q := strings.ToLower(strings.TrimSpace(r.HTTP.URL.Query().Get("query")))
		out := Rows{}
		if length(q) < 2 || length(q) > 100 {
			return out
		}
		pattern := searchPattern(q)
		for _, u := range r.query("SELECT u.id,u.username,u.display_name FROM ts_user u WHERE u.enabled=TRUE AND NOT EXISTS (SELECT 1 FROM ts_project_member pm WHERE pm.project_id=? AND pm.user_id=u.id) AND (LOWER(u.username) LIKE ? ESCAPE '!' OR LOWER(u.display_name) LIKE ? ESCAPE '!') ORDER BY u.username ASC LIMIT 20", pid, pattern, pattern) {
			out = append(out, selected(u, "id", "username", "display_name"))
		}
		return out
	})
	for _, create := range []bool{true, false} {
		add := create
		method, pattern := "PUT", "/api/v1/projects/{projectId}/members/{memberId}/roles"
		if add {
			method, pattern = "POST", "/api/v1/projects/{projectId}/members"
		}
		a.route(method, pattern, false, func(r *Request) any {
			pid := r.Params["projectId"]
			r.manager(pid, true)
			b := r.body()
			user := r.Params["memberId"]
			if add {
				user = b.Text("userId")
			}
			roles := validRoles(b.Strings("roles"))
			exists := r.count("SELECT COUNT(*) FROM ts_project_member WHERE project_id=? AND user_id=?", pid, user) > 0
			if add {
				if r.one("SELECT id FROM ts_user WHERE id=? AND enabled=TRUE", user) == nil {
					missing()
				}
				if exists {
					projectConflict("此成员已在项目中")
				}
				r.exec("INSERT INTO ts_project_member(project_id,user_id,joined_at) VALUES(?,?,?)", pid, user, now())
				r.Status = 201
			} else {
				if !exists {
					missing()
				}
				if contains(r.assignedRoles(pid, user), "MANAGER") && !contains(roles, "MANAGER") && r.enabledManagers(pid) <= 1 {
					projectConflict("项目必须保留至少一名可用的经理")
				}
				if contains(roles, "MANAGER") && !r.enabledMember(pid, user) {
					projectConflict("停用账号不能担任项目经理")
				}
				r.exec("DELETE FROM ts_project_role WHERE project_id=? AND user_id=?", pid, user)
			}
			for _, role := range roles {
				r.exec("INSERT INTO ts_project_role(project_id,user_id,role_code) VALUES(?,?,?)", pid, user, role)
			}
			action := "PROJECT_MEMBER_ROLES_CHANGED"
			if add {
				action = "PROJECT_MEMBER_ADDED"
			}
			r.audit(pid, action, user)
			if add {
				r.completeJoinRequestOnMembership(pid, user, roles)
			}
			for _, member := range r.members(pid) {
				if member.String("id") == user {
					return member
				}
			}
			missing()
			return nil
		})
	}
	a.route("DELETE", "/api/v1/projects/{projectId}/members/{memberId}", false, func(r *Request) any {
		pid, user := r.Params["projectId"], r.Params["memberId"]
		p := r.manager(pid, true)
		if r.count("SELECT COUNT(*) FROM ts_project_member WHERE project_id=? AND user_id=?", pid, user) == 0 {
			missing()
		}
		if p.String("owner_id") == user {
			projectConflict("请先转交项目负责人，再移出该成员")
		}
		if contains(r.assignedRoles(pid, user), "MANAGER") && r.enabledManagers(pid) <= 1 {
			projectConflict("项目必须保留至少一名可用的经理")
		}
		if r.activeAssignments(pid, "", user) > 0 {
			projectConflict("请先转交其负责或待验收的工作项，再移出成员")
		}
		r.exec("DELETE FROM ts_subsystem_member WHERE project_id=? AND user_id=?", pid, user)
		r.exec("UPDATE ts_todo SET status='CANCELLED' WHERE project_id=? AND user_id=? AND status='OPEN'", pid, user)
		r.exec("UPDATE ts_subsystem SET owner_id=NULL WHERE project_id=? AND owner_id=?", pid, user)
		r.exec("DELETE FROM ts_project_role WHERE project_id=? AND user_id=?", pid, user)
		r.exec("DELETE FROM ts_project_member WHERE project_id=? AND user_id=?", pid, user)
		r.audit(pid, "PROJECT_MEMBER_REMOVED", user)
		r.Status = 204
		return nil
	})
	a.route("GET", "/api/v1/projects/{projectId}/subsystems", false, func(r *Request) any {
		pid := r.Params["projectId"]
		r.project(pid)
		out := Rows{}
		for _, s := range r.query("SELECT * FROM ts_subsystem WHERE project_id=? ORDER BY name ASC", pid) {
			if r.subsystemFor(pid, s.String("id"), r.actor()) != nil {
				out = append(out, r.subsystemView(s))
			}
		}
		return out
	})
	a.route("GET", "/api/v1/projects/{projectId}/subsystems/manage", false, func(r *Request) any {
		pid := r.Params["projectId"]
		r.manager(pid, false)
		out := Rows{}
		for _, s := range r.query("SELECT * FROM ts_subsystem WHERE project_id=? ORDER BY name ASC", pid) {
			out = append(out, r.subsystemSettings(s))
		}
		return out
	})
	a.route("GET", "/api/v1/projects/{projectId}/subsystems/{subsystemId}", false, func(r *Request) any {
		pid, sid := r.Params["projectId"], r.Params["subsystemId"]
		r.project(pid)
		s := r.subsystemFor(pid, sid, r.actor())
		if s == nil {
			missing()
		}
		return r.subsystemView(s)
	})
	a.route("POST", "/api/v1/projects/{projectId}/subsystems", false, func(r *Request) any { return r.changeSubsystem(true) })
	a.route("PUT", "/api/v1/projects/{projectId}/subsystems/{subsystemId}", false, func(r *Request) any { return r.changeSubsystem(false) })
	a.entityDeletionRoutes()
}

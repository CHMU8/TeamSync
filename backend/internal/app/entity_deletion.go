package app

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

type deletionScope struct {
	Kind                                               string
	Root                                               Object
	Projects, Subsystems, Work, Documents, Attachments Rows
	GanttPlans, GanttTasks                             Rows
	Releases, ReleaseDocuments                         Rows
}

func rowIDs(rows Rows) []string {
	out := []string{}
	for _, row := range rows {
		out = append(out, row.String("id"))
	}
	return out
}

func idSet(column string, values []string) (string, []any) {
	if len(values) == 0 {
		return "FALSE", []any{}
	}
	args := []any{}
	for _, value := range values {
		args = append(args, value)
	}
	return column + " IN (" + strings.TrimSuffix(strings.Repeat("?,", len(values)), ",") + ")", args
}

func (r *Request) deleteAuthority(entity Object) {
	if !r.administrator() && (entity.String("creator_id") == "" || entity.String("creator_id") != r.actor()) {
		abort(403, "ENTITY_DELETE_DENIED", "只有创建者或管理员可以删除")
	}
}

func (r *Request) deletionScope(project, subsystem string) deletionScope {
	p := r.one("SELECT * FROM ts_project WHERE id=?", project)
	if p == nil {
		missing()
	}
	scope := deletionScope{Kind: "PROJECT", Root: p, Projects: Rows{p}, Subsystems: Rows{}, Work: Rows{}, Documents: Rows{}, Attachments: Rows{}}
	if subsystem != "" {
		s := r.one("SELECT * FROM ts_subsystem WHERE project_id=? AND id=?", project, subsystem)
		if s == nil {
			missing()
		}
		scope.Kind, scope.Root, scope.Projects, scope.Subsystems = "SUBSYSTEM", s, Rows{}, Rows{s}
		r.deleteAuthority(s)
	} else {
		r.deleteAuthority(p)
		seen := map[string]bool{project: true}
		for index := 0; index < len(scope.Projects); index++ {
			for _, child := range r.query("SELECT * FROM ts_project WHERE parent_id=? ORDER BY id", scope.Projects[index].String("id")) {
				if seen[child.String("id")] {
					projectConflict("项目层级异常，请先核验项目关系")
				}
				seen[child.String("id")] = true
				scope.Projects = append(scope.Projects, child)
			}
		}
		q, args := idSet("project_id", rowIDs(scope.Projects))
		scope.Subsystems = r.query("SELECT * FROM ts_subsystem WHERE "+q+" ORDER BY id", args...)
	}
	q, args := idSet("project_id", rowIDs(scope.Projects))
	if subsystem != "" {
		q, args = "project_id=? AND subsystem_id=?", []any{project, subsystem}
	}
	if r.HTTP.Method == "DELETE" {
		for _, p := range scope.Projects {
			r.one("SELECT id FROM ts_project WHERE id=? FOR UPDATE", p["id"])
		}
	}
	scope.Work = r.query("SELECT id,revision,updated_at,target_version FROM ts_work_item WHERE "+q+" ORDER BY id", args...)
	scope.Documents = r.query("SELECT id,revision,current_version_id,updated_at FROM ts_document WHERE "+q+" ORDER BY id", args...)
	scope.GanttTasks = r.query("SELECT id,project_id,plan_id,subsystem_id FROM ts_gantt_task WHERE "+q+" ORDER BY project_id,plan_id,id", args...)
	planWhere, planArgs := idSet("project_id", rowIDs(scope.Projects))
	if subsystem != "" {
		planWhere, planArgs = "project_id=?", []any{project}
	}
	scope.GanttPlans = r.query("SELECT id,project_id,name,active_slot,revision,updated_at FROM ts_gantt_plan WHERE "+planWhere+" ORDER BY project_id,id", planArgs...)
	workWhere, workArgs := idSet("item_id", rowIDs(scope.Work))
	docWhere, docArgs := idSet("document_id", rowIDs(scope.Documents))
	scope.Attachments = append(scope.Attachments, r.query("SELECT id,storage_key,sha256,byte_size FROM ts_work_attachment WHERE "+workWhere+" ORDER BY id", workArgs...)...)
	scope.Attachments = append(scope.Attachments, r.query("SELECT id,storage_key,sha256,byte_size FROM ts_document_attachment WHERE "+docWhere+" ORDER BY id", docArgs...)...)
	releaseWhere, releaseArgs := idSet("re.project_id", rowIDs(scope.Projects))
	if subsystem != "" {
		workWhere, workArgs := idSet("w.id", rowIDs(scope.Work))
		docWhere, docArgs := idSet("l.document_id", rowIDs(scope.Documents))
		releaseWhere = "re.project_id=? AND (EXISTS (SELECT 1 FROM ts_work_item w WHERE w.project_id=re.project_id AND LOWER(w.target_version)=LOWER(re.version_label) AND " + workWhere + ") OR EXISTS (SELECT 1 FROM ts_release_document l WHERE l.release_id=re.id AND " + docWhere + "))"
		releaseArgs = append(append([]any{project}, workArgs...), docArgs...)
	}
	scope.Releases = r.query("SELECT re.id,re.project_id,re.version_label,re.status,re.revision,re.updated_at,pub.request_hash AS publication_hash FROM ts_release re LEFT JOIN ts_release_publication pub ON pub.release_id=re.id WHERE "+releaseWhere+" ORDER BY re.id", releaseArgs...)
	refWhere, refArgs := idSet("release_id", rowIDs(scope.Releases))
	scope.ReleaseDocuments = r.query("SELECT release_id,document_id,version_id FROM ts_release_document WHERE "+refWhere+" ORDER BY release_id,document_id", refArgs...)
	return scope
}

func (r *Request) deletionToken(scope deletionScope) string {
	data, err := json.Marshal(Object{"kind": scope.Kind, "root": scope.Root, "projects": scope.Projects, "subsystems": scope.Subsystems, "work": scope.Work, "documents": scope.Documents, "attachments": scope.Attachments, "ganttPlans": scope.GanttPlans, "ganttTasks": scope.GanttTasks, "releases": scope.Releases, "releaseDocuments": scope.ReleaseDocuments, "actor": r.actor()})
	must(err)
	key := ""
	if r.AIToken != nil {
		key = r.AIToken.String("token_hash")
	} else if r.Session != nil {
		key = r.Session.CSRF
	}
	if key == "" {
		forbidden("需要有效的登录身份")
	}
	hash := hmac.New(sha256.New, []byte(key))
	_, _ = hash.Write(data)
	return hex.EncodeToString(hash.Sum(nil))
}

func (r *Request) deletionPreview(scope deletionScope) Object {
	children := len(scope.Projects) - 1
	if children < 0 {
		children = 0
	}
	plans := len(scope.GanttPlans)
	if scope.Kind != "PROJECT" {
		plans = 0
	}
	releases := 0
	if scope.Kind == "PROJECT" {
		releases = len(scope.Releases)
	}
	return Object{"id": scope.Root["id"], "name": scope.Root["name"], "kind": scope.Kind, "childProjectCount": children, "subsystemCount": len(scope.Subsystems), "workItemCount": len(scope.Work), "documentCount": len(scope.Documents), "attachmentCount": len(scope.Attachments), "ganttPlanCount": plans, "ganttTaskCount": len(scope.GanttTasks), "releaseCount": releases, "confirmationToken": r.deletionToken(scope)}
}

func (r *Request) deleteRows(table, column string, ids []string) {
	if len(ids) == 0 {
		return
	}
	q, args := idSet(column, ids)
	r.exec("DELETE FROM "+table+" WHERE "+q, args...)
}

func (r *Request) removeDeletedFiles(files Rows) {
	keys := []string{}
	for _, file := range files {
		keys = append(keys, file.String("storage_key"))
	}
	for _, key := range unique(keys) {
		if r.count("SELECT COUNT(*) FROM ts_work_attachment WHERE storage_key=?", key)+r.count("SELECT COUNT(*) FROM ts_document_attachment WHERE storage_key=?", key) > 0 {
			continue
		}
		if key == "" || filepath.Base(key) != key || key == "." || key == ".." {
			projectConflict("附件存储路径异常，删除尚未执行")
		}
		path := filepath.Join(r.App.Config.FileDir, key)
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
			projectConflict("附件存储路径异常，删除尚未执行")
		}
		r.After = append(r.After, func() { removeFile(path) })
	}
}

func (r *Request) deleteEntity(scope deletionScope) {
	b := r.body()
	if b.Text("confirmName") != scope.Root.String("name") || b.Text("confirmationToken") == "" {
		invalid("DELETE_CONFIRMATION_REQUIRED", "请在确认影响范围后填写对象名称，完成二次确认")
	}
	if b.Text("confirmationToken") != r.deletionToken(scope) {
		conflict("DELETE_SCOPE_CHANGED", "对象或关联内容已变化，请重新查看删除范围并确认")
	}
	workIDs, docIDs, projectIDs := rowIDs(scope.Work), rowIDs(scope.Documents), rowIDs(scope.Projects)
	if scope.Kind == "SUBSYSTEM" {
		for _, release := range scope.Releases {
			if release.String("status") != "RELEASED" {
				r.exec("UPDATE ts_release SET revision=revision+1,updated_at=? WHERE id=? AND status<>'RELEASED'", now(), release["id"])
			}
		}
		where, args := idSet("source_work_id", workIDs)
		args = append([]any{scope.Root["project_id"], scope.Root["id"]}, args...)
		// A scope deletion changes an independent plan too. Invalidate stale
		// editors and old retry keys before the owning FK cascades run.
		r.exec("UPDATE ts_gantt_plan SET revision=revision+1,updated_by=?,updated_at=?,request_key=NULL,request_hash=NULL,request_actor_id=NULL WHERE id IN (SELECT plan_id FROM ts_gantt_task WHERE project_id=? AND (subsystem_id=? OR "+where+"))", append([]any{r.actor(), now()}, args...)...)
	}
	if len(workIDs) > 0 {
		for _, column := range []string{"parent_id", "duplicate_of"} {
			q, args := idSet(column, workIDs)
			r.exec("UPDATE ts_work_item SET "+column+"=NULL,revision=revision+1,updated_at=CURRENT_TIMESTAMP WHERE "+q, args...)
		}
		for _, column := range []string{"predecessor_id", "successor_id"} {
			r.deleteRows("ts_work_dependency", column, workIDs)
		}
		for _, table := range []string{"ts_work_document", "ts_work_collaborator", "ts_work_notification", "ts_work_attachment", "ts_schedule_draft"} {
			r.deleteRows(table, "item_id", workIDs)
		}
		q, args := idSet("item_id", workIDs)
		r.exec("UPDATE ts_work_comment SET parent_id=NULL WHERE "+q, args...)
		r.deleteRows("ts_work_comment", "item_id", workIDs)
	}
	if len(docIDs) > 0 {
		q, args := idSet("document_id", docIDs)
		comments := rowIDs(r.query("SELECT id FROM ts_document_comment WHERE "+q, args...))
		if len(comments) > 0 {
			where, ids := idSet("parent_id", comments)
			r.exec("UPDATE ts_document_comment SET parent_id=NULL WHERE "+where, ids...)
		}
		for _, table := range []string{"ts_work_document", "ts_notification", "ts_todo", "ts_document_follow", "ts_document_attachment", "ts_document_comment"} {
			r.deleteRows(table, "document_id", docIDs)
		}
		where, ids := idSet("id", docIDs)
		r.exec("UPDATE ts_document SET current_version_id=NULL WHERE "+where, ids...)
		// V9 cascades remove the append-only versions; the runtime account
		// deliberately has no direct DELETE permission on those tables.
		r.deleteRows("ts_document", "id", docIDs)
	}
	r.deleteRows("ts_work_item", "id", workIDs)
	if scope.Kind == "PROJECT" {
		for _, table := range []string{"ts_schedule_notification", "ts_schedule_draft", "ts_schedule_plan", "ts_subsystem_member", "ts_subsystem", "ts_project_role", "ts_project_member"} {
			r.deleteRows(table, "project_id", projectIDs)
		}
		for index := len(projectIDs) - 1; index >= 0; index-- {
			r.exec("DELETE FROM ts_project WHERE id=?", projectIDs[index])
		}
	} else {
		r.exec("DELETE FROM ts_subsystem_member WHERE project_id=? AND subsystem_id=?", scope.Root["project_id"], scope.Root["id"])
		r.exec("DELETE FROM ts_subsystem WHERE project_id=? AND id=?", scope.Root["project_id"], scope.Root["id"])
		r.exec("UPDATE ts_schedule_plan SET draft_revision=draft_revision+1,updated_by=?,updated_at=? WHERE project_id=?", r.actor(), now(), scope.Root["project_id"])
	}
	r.removeDeletedFiles(scope.Attachments)
	// The project-local audit disappears with the project. Keep the actual actor
	// and deleted entity ID in the existing account audit, without a dangling FK.
	target := scope.Root.String("creator_id")
	if target == "" {
		target = r.actor()
	}
	r.accountAudit(target, scope.Kind+"_DELETED_"+scope.Root.String("id"))
	r.Status = 204
}

func (a *App) entityDeletionRoutes() {
	for _, subsystem := range []bool{false, true} {
		pattern := "/api/v1/projects/{projectId}"
		if subsystem {
			pattern += "/subsystems/{subsystemId}"
		}
		a.route("GET", pattern+"/deletion-preview", false, func(r *Request) any {
			return r.deletionPreview(r.deletionScope(r.Params["projectId"], r.Params["subsystemId"]))
		})
		a.route("DELETE", pattern, false, func(r *Request) any {
			r.one("SELECT id FROM ts_project WHERE id=? FOR UPDATE", r.Params["projectId"])
			r.deleteEntity(r.deletionScope(r.Params["projectId"], r.Params["subsystemId"]))
			return nil
		})
	}
}

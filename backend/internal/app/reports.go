package app

import (
	"fmt"
	"strings"
	"time"
)

var reportZone = time.FixedZone("Asia/Shanghai", 8*60*60)

func reportText(value string) string {
	value = strings.Join(strings.Fields(value), " ")
	runes := []rune(value)
	if len(runes) > 300 {
		value = string(runes[:300]) + "…"
	}
	return strings.NewReplacer("\\", "\\\\", "[", "\\[", "]", "\\]", "*", "\\*", "_", "\\_", "`", "\\`", "<", "\\<", ">", "\\>").Replace(value)
}
func reportStatus(value string) string {
	labels := map[string]string{"DRAFT": "草稿", "IN_REVIEW": "待评审", "CONFIRMED": "已确认", "TODO": "待处理", "IN_PROGRESS": "进行中", "IN_ACCEPTANCE": "待验收", "DONE": "已完成", "NEW": "未修复", "FIXING": "修复中", "VERIFYING": "待测试", "READY_TO_DEPLOY": "待部署", "CLOSED": "已关闭", "CANCELLED": "已取消", "WONT_FIX": "不处理"}
	if label := labels[value]; label != "" {
		return label
	}
	return reportText(value)
}
func (r *Request) reportOrigin() string {
	if r.App.Config.PublicURL != "" {
		return r.App.Config.PublicURL
	}
	return requestOrigin(r.HTTP)
}
func (r *Request) reportWork(w Object) Object {
	view := workSummary(w)
	for key, value := range selected(w, "block_reason", "created_at", "status_changed_at") {
		view[key] = value
	}
	view["sourceUrl"] = r.reportOrigin() + "/projects/" + w.String("project_id") + "/work-items/" + w.String("id")
	return view
}
func reportAction(action string) string {
	labels := map[string]string{"CREATED": "创建工作项", "UPDATED": "更新内容或指派", "STATUS_CHANGED": "变更状态", "BLOCKED": "标记阻塞", "UNBLOCKED": "解除阻塞", "COMMENTED": "新增反馈", "DOCUMENT_LINKED": "关联资料", "DEPENDENCY_ADDED": "添加前置依赖", "ATTACHMENT_ADDED": "添加附件", "DELIVERY_VERSION_ASSIGNED": "调整交付版本", "DELIVERY_VERSION_REMOVED": "移出交付版本"}
	if label := labels[action]; label != "" {
		return label
	}
	return reportText(action)
}
func reportLink(item Object) string {
	return "[" + reportText(item.String("itemKey")+" · "+item.String("title")) + "](" + item.String("sourceUrl") + ")"
}
func reportLimit(r *Request) int {
	value := r.HTTP.URL.Query().Get("limit")
	if value == "" {
		return 50
	}
	return int(Object{"limit": value}.Integer("limit", 1, 100))
}
func reportSlice(rows Rows, limit int) Rows {
	if len(rows) > limit {
		return rows[:limit]
	}
	return rows
}
func reportWeek(value string, observed time.Time) (time.Time, time.Time) {
	today := observed.In(reportZone)
	if value == "" {
		value = today.AddDate(0, 0, -(int(today.Weekday())+6)%7).Format(time.DateOnly)
	}
	start, err := time.ParseInLocation(time.DateOnly, value, reportZone)
	if err != nil || start.Weekday() != time.Monday {
		invalid("REPORT_WEEK_INVALID", "周报起始日期须为周一，格式 YYYY-MM-DD")
	}
	if start.After(today) {
		invalid("REPORT_WEEK_FUTURE", "该周尚未开始，请选择本周或过去的一周")
	}
	return start, start.AddDate(0, 0, 7)
}
func inReportPeriod(value string, start, end time.Time) bool {
	stamp, err := time.Parse(time.RFC3339Nano, value)
	return err == nil && !stamp.Before(start) && stamp.Before(end)
}

func (r *Request) weeklyReport() Object {
	observed := now()
	start, end := reportWeek(r.HTTP.URL.Query().Get("weekStart"), observed)
	cutoff := end
	if observed.Before(cutoff) {
		cutoff = observed
	}
	scope := r.HTTP.URL.Query().Get("scope")
	if scope == "" {
		scope = "mine"
	}
	if scope != "mine" && scope != "project" {
		invalid("REPORT_SCOPE_INVALID", "请选择个人或项目周报")
	}
	pid := r.HTTP.URL.Query().Get("projectId")
	if scope == "project" && pid == "" {
		invalid("REPORT_PROJECT_REQUIRED", "项目周报须指定项目")
	}
	projects := Rows{}
	if pid != "" {
		projects = append(projects, r.project(pid))
	} else {
		projects = r.query("SELECT p.* FROM ts_project p JOIN ts_project_member pm ON pm.project_id=p.id AND pm.user_id=? ORDER BY p.name,p.id", r.actor())
	}
	limit := reportLimit(r)
	progress, created, completed, pending, documents := Rows{}, Rows{}, Rows{}, Rows{}, Rows{}
	blocked, overdue := 0, 0
	for _, project := range projects {
		projectID := project.String("id")
		visible := r.visibleWork(projectID)
		events := map[string]Rows{}
		touched := map[string]bool{}
		for _, event := range r.query("SELECT e.*,u.display_name AS actor_name FROM ts_work_event e JOIN ts_work_item w ON w.id=e.item_id JOIN ts_user u ON u.id=e.actor_id WHERE w.project_id=? AND e.created_at>=? AND e.created_at<? ORDER BY e.created_at DESC,e.id DESC", projectID, start.UTC(), cutoff.UTC()) {
			wid := event.String("item_id")
			events[wid] = append(events[wid], event)
			if event.String("actor_id") == r.actor() {
				touched[wid] = true
			}
		}
		collaborating := map[string]bool{}
		for _, row := range r.query("SELECT c.item_id FROM ts_work_collaborator c JOIN ts_work_item w ON w.id=c.item_id WHERE w.project_id=? AND c.user_id=?", projectID, r.actor()) {
			collaborating[row.String("item_id")] = true
		}
		for _, w := range visible {
			wid := w.String("id")
			if scope == "mine" && w.String("owner_id") != r.actor() && w.String("reviewer_id") != r.actor() && w.String("reporter_id") != r.actor() && !collaborating[wid] && !touched[wid] {
				continue
			}
			item := r.reportWork(w)
			item["projectName"] = project["name"]
			if inReportPeriod(w.String("created_at"), start, cutoff) {
				created = append(created, item)
			}
			activity := events[wid]
			if len(activity) > 0 {
				view := Object{}
				for key, value := range item {
					view[key] = value
				}
				selectedEvents := Rows{}
				for _, event := range reportSlice(activity, 5) {
					selectedEvents = append(selectedEvents, selected(event, "id", "actor_id", "actor_name", "action", "from_status", "to_status", "note", "created_at"))
				}
				view["events"], view["eventTotal"] = selectedEvents, len(activity)
				progress = append(progress, view)
			}
			if contains([]string{"DONE", "CLOSED"}, w.String("status")) {
				for _, event := range activity {
					if event.String("action") == "STATUS_CHANGED" && contains([]string{"DONE", "CLOSED"}, event.String("to_status")) {
						view := Object{}
						for key, value := range item {
							view[key] = value
						}
						view["completedAt"], view["completionEventId"], view["completedBy"] = event["created_at"], event["id"], event["actor_name"]
						completed = append(completed, view)
						break
					}
				}
			}
			if !contains(terminal, w.String("status")) && project.String("status") != "ARCHIVED" {
				item["blockReason"] = w["block_reason"]
				item["overdue"] = w.String("target_date") != "" && w.String("target_date") < observed.In(reportZone).Format(time.DateOnly)
				if w.Bool("blocked") {
					blocked++
				}
				if item.Bool("overdue") {
					overdue++
				}
				pending = append(pending, item)
			}
		}
		query := `SELECT v.*,d.project_id,d.id AS document_id,p.project_key FROM ts_document_version v JOIN ts_document d ON d.id=v.document_id JOIN ts_project p ON p.id=d.project_id LEFT JOIN ts_subsystem s ON s.project_id=d.project_id AND s.id=d.subsystem_id LEFT JOIN ts_subsystem_member sm ON sm.project_id=d.project_id AND sm.subsystem_id=d.subsystem_id AND sm.user_id=? WHERE d.project_id=? AND (d.subsystem_id IS NULL OR s.restricted=FALSE OR sm.user_id IS NOT NULL) AND v.published_at>=? AND v.published_at<?`
		args := []any{r.actor(), projectID, start.UTC(), cutoff.UTC()}
		if scope == "mine" {
			query += ` AND (v.published_by=? OR EXISTS (SELECT 1 FROM ts_notification n WHERE n.version_id=v.id AND n.user_id=?) OR EXISTS (SELECT 1 FROM ts_todo t WHERE t.version_id=v.id AND t.user_id=?))`
			args = append(args, r.actor(), r.actor(), r.actor())
		}
		for _, v := range r.query(query+" ORDER BY v.published_at DESC,v.id DESC", args...) {
			view := selected(v, "id", "document_id", "project_id", "title", "version_label", "change_summary", "published_at")
			view["sourceUrl"] = r.reportOrigin() + "/projects/" + projectID + "/documents/" + v.String("document_id") + "/versions/" + v.String("id")
			documents = append(documents, view)
		}
	}
	truncated := len(progress) > limit || len(created) > limit || len(completed) > limit || len(pending) > limit || len(documents) > limit
	result := Object{"draft": true, "scope": scope, "projectId": nullable(pid), "author": selected(r.User, "id", "username", "display_name"), "period": Object{"startDate": start.Format(time.DateOnly), "endDate": end.AddDate(0, 0, -1).Format(time.DateOnly), "timeZone": "Asia/Shanghai"}, "observedAt": observed, "counts": Object{"created": len(created), "completed": len(completed), "withActivity": len(progress), "pendingNow": len(pending), "blockedNow": blocked, "overdueNow": overdue, "publishedDocuments": len(documents)}, "created": reportSlice(created, limit), "completed": reportSlice(completed, limit), "progress": reportSlice(progress, limit), "pendingNow": reportSlice(pending, limit), "documents": reportSlice(documents, limit), "truncated": truncated, "limit": limit, "notes": []string{"本周进展来自指定日期范围内的已登记记录；待跟进事项使用生成时的当前状态。", "取消和不处理不计入已完成；重新打开的工作不计作当前已交付。", "系统没有实际工时或真实代码测试结果，个人贡献、原因分析及下一步承诺需作者确认。"}}
	result["markdown"] = weeklyMarkdown(result)
	return result
}

func weeklyMarkdown(report Object) string {
	period := report["period"].(Object)
	var b strings.Builder
	fmt.Fprintf(&b, "# 周报草稿（%s — %s）\n\n", period.String("startDate"), period.String("endDate"))
	fmt.Fprintf(&b, "范围：%s；生成时间：%s。\n\n", map[string]string{"mine": "本人创建、负责、验收、参与或本周操作的可见工作", "project": "指定项目当前可见工作"}[report.String("scope")], report["observedAt"].(time.Time).In(reportZone).Format("2006-01-02 15:04"))
	for _, section := range []struct{ key, title string }{{"completed", "本周登记完成／关闭"}, {"created", "本周新增"}, {"progress", "本周工作记录"}, {"pendingNow", "当前待跟进"}} {
		fmt.Fprintf(&b, "## %s\n\n", section.title)
		rows := report[section.key].(Rows)
		if len(rows) == 0 {
			b.WriteString("暂无符合范围的已登记记录。\n\n")
			continue
		}
		for _, item := range rows {
			fmt.Fprintf(&b, "- %s：当前%s", reportLink(item), reportStatus(item.String("status")))
			if section.key == "completed" {
				fmt.Fprintf(&b, "；登记时间 %s，操作者 %s", item.String("completedAt"), reportText(item.String("completedBy")))
			}
			if item.Bool("blocked") {
				fmt.Fprintf(&b, "；阻塞：%s", reportText(item.String("blockReason")))
			}
			if item.String("targetDate") != "" {
				fmt.Fprintf(&b, "；目标 %s", item.String("targetDate"))
			}
			b.WriteByte('\n')
			if section.key == "progress" {
				for _, event := range item["events"].(Rows) {
					fmt.Fprintf(&b, "  - %s · %s · %s", event.String("createdAt"), reportText(event.String("actorName")), reportAction(event.String("action")))
					if event.String("toStatus") != "" {
						fmt.Fprintf(&b, " → %s", reportStatus(event.String("toStatus")))
					}
					if event.String("note") != "" {
						fmt.Fprintf(&b, "：%s", reportText(event.String("note")))
					}
					b.WriteByte('\n')
				}
				if item.Int("eventTotal") > 5 {
					b.WriteString("  - 仅展示最近 5 条记录，完整历史见工作项链接。\n")
				}
			}
		}
		b.WriteByte('\n')
	}
	b.WriteString("## 本周正式资料更新\n\n")
	documents := report["documents"].(Rows)
	if len(documents) == 0 {
		b.WriteString("暂无符合范围的正式发布记录。\n")
	}
	for _, doc := range documents {
		fmt.Fprintf(&b, "- [%s · %s](%s)：%s\n", reportText(doc.String("title")), reportText(doc.String("versionLabel")), doc.String("sourceUrl"), reportText(doc.String("changeSummary")))
	}
	b.WriteString("\n## 待作者补充\n\n- 实际贡献、原因分析、下一步计划及真实验证结果：待确认。\n- 生成草稿不会完成工作项、标记通知已读或发布资料。\n")
	if report.Bool("truncated") {
		b.WriteString("- 部分分类超过展示上限，本稿不覆盖全部记录；请增加 limit 或按项目拆分。\n")
	}
	return b.String()
}

func (r *Request) releaseDraft() Object {
	project, release := r.Params["projectId"], r.Params["releaseId"]
	detail := r.releaseDetail(r.releaseRow(project, release, false))
	row := detail["release"].(Object)
	items, docs := detail["workItems"].(Rows), detail["documents"].(Rows)
	checks := detail["checks"].(Rows)
	for _, item := range items {
		item["sourceUrl"] = r.reportOrigin() + "/projects/" + project + "/work-items/" + item.String("id")
	}
	for _, doc := range docs {
		doc["sourceUrl"] = r.reportOrigin() + "/projects/" + project + "/documents/" + doc.String("documentId") + "/versions/" + doc.String("versionId")
	}
	for _, check := range checks {
		check["sourceUrl"] = r.reportOrigin() + "/projects/" + project + "/work-items/" + check.String("itemId")
	}
	source := r.reportOrigin() + "/projects/" + project + "/releases/" + release
	var b strings.Builder
	fmt.Fprintf(&b, "# 交付说明草稿：%s · %s\n\n来源：[%s](%s)\n\n", reportText(row.String("versionLabel")), reportText(row.String("title")), reportText(row.String("versionLabel")), source)
	if row.String("status") == "RELEASED" {
		b.WriteString("依据：已发布时固定的交付清单，按当前权限展示。\n\n")
	} else {
		b.WriteString("依据：当前待交付清单；此草稿不代表版本已经发布。\n\n")
	}
	if row.String("description") != "" {
		fmt.Fprintf(&b, "交付范围登记：%s\n\n", reportText(row.String("description")))
	}
	b.WriteString("## 工作项与登记状态\n\n")
	if len(items) == 0 {
		b.WriteString("当前可见清单暂无工作项。\n")
	}
	for _, item := range items {
		fmt.Fprintf(&b, "- %s：%s", reportLink(item), reportStatus(item.String("status")))
		if item.String("fixVersion") != "" {
			fmt.Fprintf(&b, "；修复版本 %s", reportText(item.String("fixVersion")))
		}
		if item.String("fixSummary") != "" {
			fmt.Fprintf(&b, "；登记修复说明：%s", reportText(item.String("fixSummary")))
		}
		if item.String("verificationNote") != "" {
			fmt.Fprintf(&b, "；成员填写的回归记录：%s", reportText(item.String("verificationNote")))
		}
		b.WriteByte('\n')
	}
	b.WriteString("\n## 待处理检查\n\n")
	failed := 0
	for _, check := range checks {
		if !check.Bool("passed") {
			failed++
			fmt.Fprintf(&b, "- %s：%s\n", reportLink(check), reportText(check.String("message")))
		}
	}
	if failed == 0 {
		b.WriteString("当前可见清单未发现未通过项；这仅表示登记状态检查，不是新的代码测试结果。\n")
	}
	b.WriteString("\n## 固定资料版本\n\n")
	if len(docs) == 0 {
		b.WriteString("当前可见清单尚未关联固定资料。\n")
	}
	for _, doc := range docs {
		fmt.Fprintf(&b, "- [%s · %s](%s)\n", reportText(doc.String("title")), reportText(doc.String("versionLabel")), doc.String("sourceUrl"))
	}
	b.WriteString("\n## 待负责人确认\n\n- 部署步骤、回滚步骤、环境与真实验证结果：待确认。\n- 发布或保存此稿须由负责人另行确认，生成操作只读。\n")
	if detail.Bool("partialAccess") {
		b.WriteString("- 部分清单不在当前可见范围，本稿不代表完整交付范围。\n")
	}
	return Object{"draft": true, "release": row, "workItems": items, "documents": docs, "checks": detail["checks"], "partialAccess": detail["partialAccess"], "publication": detail["publication"], "sourceUrl": source, "observedAt": now(), "markdown": b.String()}
}

func (a *App) reportRoutes() {
	a.route("GET", "/api/v1/reports/weekly", false, func(r *Request) any { return r.weeklyReport() })
	a.route("GET", "/api/v1/projects/{projectId}/releases/{releaseId}/draft-notes", false, func(r *Request) any { return r.releaseDraft() })
}

func reportQuery(input Object) string {
	return aiQuery(input, "scope", "projectId", "weekStart", "limit")
}

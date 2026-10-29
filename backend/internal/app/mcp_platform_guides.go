package app

// Keep business parameter help next to the gateway. Execution still goes
// through the registered handler; this documentation is never authorization.
var platformRequestGuides = func() map[string]string {
	m := map[string]string{}
	add := func(method, path, guide string) { m[method+" "+path] = guide }
	p := "/api/v1/projects/{projectId}"
	w, d, g, re := p+"/work-items", p+"/documents", p+"/gantt/plans", p+"/releases"
	add("POST", "/api/v1/ai/tokens", "body 必填 name（1 至 80 字）、accessMode（read/read-write）、expiresInDays（1 至 365）。仅管理本人令牌，沿用当前角色；到期时间不超过当前令牌。secret 仅首次响应返回，重试仅返回 resultId。")
	add("DELETE", "/api/v1/ai/tokens/{tokenId}", "无 body。只能撤销本人令牌；撤销当前令牌后连接失效。")
	add("POST", "/api/v1/auth/change-password", "body 必填 currentPassword、newPassword。修改后当前及其他旧令牌立即失效，需要重新建立连接。")
	add("POST", "/api/v1/users", "管理员创建账号，body 必填 username（3 至 64 位小写字母或数字）、displayName、password。")
	for field, guide := range map[string]string{"name": "displayName", "enabled": "enabled 布尔值", "platform-admin": "platformAdmin 布尔值", "reset-password": "password"} {
		method := "PUT"
		if field == "reset-password" {
			method = "POST"
		}
		add(method, "/api/v1/users/{id}/"+field, "仅管理员；body 必填 "+guide+"。账号停用、密码和权限保护规则与网页一致。")
	}
	add("POST", "/api/v1/projects", "body 必填 name；可选 parentId、description、priority（0 至 3）。根项目限平台管理员；子项目限父项目经理。")
	add("PUT", p, "body 包含 revision、name、description、priority（0 至 3）、status（PLANNING/ACTIVE/PAUSED/COMPLETED）、ownerId（可为 null）。整体更新，先读详情保留其他字段。")
	for _, action := range []string{"archive", "restore"} {
		add("POST", p+"/"+action, "body 必填 revision。项目经理操作，遵循父子项目和归档状态约束。")
	}
	add("GET", p+"/candidate-users", "query.query 为至少 2 字符的姓名或账号；仅项目经理查询可加入成员。")
	add("POST", p+"/members", "body 必填 userId、roles 数组，角色为 PRODUCT/DESIGN/DEVELOPMENT/TEST/MANAGER。")
	add("PUT", p+"/members/{memberId}/roles", "body.roles 为替换后的完整角色数组。使用成员 assignedRoles，不能将管理员展示角色误写为分配角色。")
	add("DELETE", p+"/members/{memberId}", "无 body。移出成员，不能移出项目负责人或最后一名可用经理。")
	for _, method := range []string{"POST", "PUT"} {
		path := p + "/subsystems"
		if method == "PUT" {
			path += "/{subsystemId}"
		}
		add(method, path, "body 包含 name、description、ownerId（可为 null）、restricted 布尔值、memberIds 完整数组。受限子系统至少授权一人，负责人也须在名单中。")
	}
	add("POST", p+"/join-link", "body 必填 revision，可选 validDays（1 至 30，默认 7）；先读取 join-link。仅项目经理创建/轮换，path 中的邀请密钥只首次返回。")
	add("DELETE", p+"/join-link", "body 必填 revision，停用项目加入链接。")
	add("POST", "/api/v1/project-join/requests", "body 必填 code（邀请链接中的码）、message（申请说明）、requestedRoles 数组；提交本人加入申请。")
	add("POST", "/api/v1/project-join/requests/{requestId}/cancel", "body 必填 revision，取消本人尚未处理的申请。")
	add("POST", p+"/join-requests/{requestId}/decision", "body 必填 revision、approve 布尔值；批准时填 roles 数组，拒绝时填 reason。先读申请列表和可用角色。")
	workFields := "工作项字段 type（REQUIREMENT/TASK/BUG）、title、description、priority（0 至 3）、ownerId、reviewerId、collaboratorIds、targetDate、targetVersion、estimatedHours、subsystemId、parentId。BUG 还需 severity、environment、stepsToReproduce、expectedResult、actualResult。"
	add("POST", w, workFields+"可选 skillVersionId，项目必需规范仍校验。也可使用 create_work_item。")
	add("PUT", w+"/{itemId}", "body 必须包含 revision；可编辑字段同 create_work_item，未提供字段保留。不能直接变更状态、类型或所属范围。")
	add("POST", w+"/{itemId}/transition", "body 必填 revision、toStatus（来自 allowedTransitions）；按目标状态填写 note、fixSummary、fixVersion、verificationNote、dispositionReason、dispositionType、duplicateOf。需求验收使用 acceptanceToken，可选 acceptanceExceptionReason。")
	add("POST", w+"/{itemId}/claim", "body 必填 revision。领取未指派的工作项，遵循详情 delegation 的可领取权限。")
	add("PUT", w+"/{itemId}/bug-evidence", "body 必填 revision、evidenceSource（补录依据），按当前状态补齐 fixSummary、fixVersion、verificationNote；不能覆盖已有证据。")
	add("PUT", w+"/{itemId}/blocked", "body 必填 revision、blocked；blocked=true 时需要 reason。")
	add("POST", w+"/{itemId}/comments", "body 必填 body、requestKey；可选 parentId、mentionUserIds、codeReferences、manualCodeReferences。正文和代码来源按真实情况填写。")
	add("POST", w+"/{itemId}/document-links", "body 必填 documentId、versionId（必须为固定正式版本）。")
	add("POST", w+"/{itemId}/dependencies", "body 必填 predecessorId，添加一条前置依赖；不能产生循环或跨范围依赖。")
	for _, action := range []string{"batch-preview", "batch"} {
		add("POST", w+"/"+action, "body 包含 items 数组 [{id, revision}]（1 至 100 项）、changes 对象（仅 ownerId/targetDate/targetVersion）。先 batch-preview 核对，再用 batch 提交同样字段；不需要 previewToken。")
	}
	for _, action := range []string{"validate", "preview", "apply"} {
		add("POST", w+"/"+action, "body 使用候选工作项 items、subsystemId、skillVersionId；apply 还需 previewHash、requestKey。可直接使用 validate_work_items、preview_work_items、apply_work_items 获取完整 schema。")
	}
	docFields := "body 字段 title、summary、body（Markdown）、linkUrl、linkKind（FIXED/LIVE/null）、openApiSource（API 资料的 JSON/YAML）。"
	add("POST", d, docFields+"必填 type（MARKDOWN/API/PROTOTYPE/UI）、title，可选 subsystemId。仅创建草稿。")
	add("PUT", d+"/{documentId}/draft", docFields+"必填 revision、title。整体保存，未提供正文、摘要、链接会清空。")
	add("POST", d+"/{documentId}/publish", "body 必填 revision、versionLabel、changeSummary；可选 notifyUserIds、confirmUserIds。生成固定正式版本并按要求通知。")
	add("POST", d+"/{documentId}/attachments/reuse", "body 必填 revision、versionId，将该固定版本附件复用到草稿。")
	add("DELETE", d+"/{documentId}/attachments/{attachmentId}", "query.revision 必填；无 body。只能删除草稿附件，正式版本附件不可删除。")
	add("POST", d+"/{documentId}/comments", "body 必填 versionId、body、requestKey；可选 parentId、anchorLine、mentionUserIds。评论绑定固定版本。")
	add("POST", d+"/{documentId}/comments/{commentId}/resolve", "body 必填 resolved 布尔值。")
	for _, method := range []string{"POST", "DELETE"} {
		add(method, d+"/{documentId}/follow", "无 body，关注或取消关注资料。")
	}
	add("PUT", p+"/schedule/draft", "body 必填 revision（get_schedule 返回的 draftRevision）、itemId（TASK/BUG）、userId、workDate（YYYY-MM-DD）、hours（0 至 24，最多两位小数）。0 清除分配；这是计划工时草稿。")
	add("POST", p+"/schedule/publish", "先 GET publish-preview。body 必填 revision、previewToken、reason；有可覆盖冲突时填 conflictReason。仅项目经理发布。")
	add("PUT", p+"/schedule/capacity/{memberId}/{date}", "body 必填 revision（首次为 null）、baseHours（null 恢复默认）、leaveHours、reservedHours，各小时数 0 至 24，最多两位小数。仅项目经理。")
	add("PUT", "/api/v1/planning/settings", "body 必填 revision、weekdayHours、weekendHours（0 至 24，最多两位小数），仅平台管理员。")
	gantt := "body 使用 revision、requestKey、tasks 和 dependencies 完整数组。tasks 包括 id、parentId、title、subsystemId、sourceWorkId、ownerId、startDate、endDate、actualStartDate、actualEndDate、progress、status、priority、notes、milestone、sortOrder；dependencies 为 [{predecessorId, successorId, lagDays}]；先读取计划保留完整图结构。甘特计划不填写人员工时。"
	add("PUT", p+"/gantt", gantt)
	add("PUT", g+"/{planId}", gantt)
	add("POST", g, "body 必填 id（客户端新 UUID）、name；复制时需 sourcePlanId 和 sourceRevision。")
	add("PUT", g+"/{planId}/name", "body 必填 name、revision。")
	add("POST", g+"/{planId}/activate", "body 必填 revision、expectedActivePlanId（无当前计划时为 null）。切换当前工作计划。")
	add("POST", re, "body 必填 versionLabel；可选 title、ownerId、targetDate、description、releaseNotes、status（PLANNED/READY）。")
	add("PUT", re+"/{releaseId}", "body 必填 revision、versionLabel；其他字段 title、ownerId、targetDate、description、releaseNotes、status（PLANNED/READY）。版本号不可修改，先读详情保留字段。")
	add("POST", re+"/{releaseId}/work-items", "body 必填 revision（交付版本）、itemId、itemRevision（工作项），将工作项安排到交付版本。")
	add("POST", re+"/{releaseId}/work-items/batch", "body 必填 revision、items 数组 [{id, revision}]（1 至 100 项）。")
	add("DELETE", re+"/{releaseId}/work-items/{itemId}", "body 必填 revision、itemRevision，解除工作项与该交付版本的关联。")
	add("POST", re+"/{releaseId}/documents", "body 必填 revision、documentId、versionId（固定资料版本）。")
	add("DELETE", re+"/{releaseId}/documents/{documentId}", "body 必填 revision，解除资料引用。")
	add("POST", re+"/{releaseId}/publish", "body 必填 revision、releaseNotes；有未通过检查项时需 exceptionReason。requestKey 自动使用工具顶层 UUID，按当前交付详情检查后发布，不得编造验证证据。")
	for _, kind := range []string{"notifications", "work-notifications", "schedule-notifications", "project-notifications"} {
		add("POST", "/api/v1/inbox/"+kind+"/{id}/read", "无 body，仅将本人的该条通知标为已读。")
		add("POST", "/api/v1/inbox/"+kind+"/read-batch", "body.ids 为要标记已读的通知 ID 数组；遵循当前可见范围。")
	}
	add("POST", "/api/v1/inbox/todos/{id}/complete", "无 body，仅完成本人的资料待办。")
	add("POST", "/api/v1/skill-packages/inspect", "只读校验，body.files 为路径到内容的对象，或 archive 为 ZIP 的 Base64。")
	for _, method := range []string{"POST", "PUT"} {
		path := "/api/v1/skills"
		if method == "PUT" {
			path += "/{skillId}"
		}
		add(method, path, "body 必填 slug（与 SKILL.md name 一致）、title、workType（REQUIREMENT/TASK/BUG）、visibility（PRIVATE/PROJECT/INSTANCE）、files；PROJECT 共享需 projectId，编辑需 revision；可选 sourceVersionId。")
	}
	add("POST", "/api/v1/skills/{skillId}/versions", "body 必填 revision、versionLabel（语义版本，例如 1.0.0）；可选 releaseNotes，将草稿发布为固定版本。")
	add("POST", "/api/v1/skill-versions/{versionId}/adopt", "无 body，采纳固定 Skill 版本。")
	add("POST", "/api/v1/skill-versions/{versionId}/withdraw", "无 body，撤回自己的固定 Skill 版本；被项目引用的版本需先解除引用。")
	add("PUT", p+"/skills/{workType}", "workType 为 REQUIREMENT/TASK/BUG；body 必填 revision、versionId（解除时为 null）、required 布尔值。")
	for _, method := range []string{"POST", "PUT"} {
		path := "/api/v1/code/repositories"
		if method == "PUT" {
			path += "/{repositoryId}"
		}
		add(method, path, "body 必填 projectId、remoteUrl（Git 仓库地址）；可选 name、baseUrl、accessToken。也可 baseUrl + gitlabProjectId + accessToken；编辑提供 revision、enabled。仅代码管理员，令牌字段不要回显。新 webhookSecret 仅首次响应返回。")
	}
	add("POST", "/api/v1/code/repositories/{repositoryId}/rotate-webhook", "无 body，仅代码管理员轮换 Webhook 密钥，webhookSecret 只在首次响应返回。")
	for _, method := range []string{"POST", "PUT"} {
		path := p + "/code-bindings"
		if method == "PUT" {
			path += "/{bindingId}"
		}
		add(method, path, "body 包含 repositoryId、subsystemId、name、branchPattern、directories、enabled；更新需 revision，不能修改已有绑定的仓库或范围。")
	}
	add("PUT", p+"/code-repositories/{repositoryId}/access", "body.enabled 布尔值，管理员为项目设置仓库访问。")
	add("POST", p+"/code/resolve", "body 必填 bindingId、kind（COMMIT/MR）、reference（提交 SHA、合并请求编号或地址）；可选 branch。也可使用 resolve_code_reference 的 schema。")
	add("POST", w+"/{itemId}/code-references", "body 可选 commentId，使用 codeReferences 和/或 manualCodeReferences 数组，合计不超过 10 条。")
	add("POST", w+"/{itemId}/code-references/{referenceId}/unlink", "body.reason 填写解除原因。")
	add("POST", p+"/code-jobs/{jobId}/retry", "无 body，项目经理重新排队 FAILED/RETRY/IGNORED 的可见同步任务。")
	return m
}()

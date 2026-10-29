package app

type mcpToolDefinition struct {
	Name, Description  string
	Schema             Object
	Write, Destructive bool
}

func aiSchema(properties Object, required ...string) Object {
	if required == nil {
		required = []string{}
	}
	return Object{"type": "object", "properties": properties, "required": required, "additionalProperties": false}
}
func aiString(description string, max int) Object {
	return Object{"type": "string", "description": description, "maxLength": max}
}
func aiEnum(description string, values ...string) Object {
	return Object{"type": "string", "description": description, "enum": values}
}
func aiNumber(description string, min, max int) Object {
	return Object{"type": "integer", "description": description, "minimum": min, "maximum": max}
}
func aiUUID(description string) Object {
	return Object{"type": "string", "description": description, "minLength": 36, "maxLength": 36, "pattern": `^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`}
}
func aiOptionalUUID(description string) Object {
	return Object{"anyOf": []any{aiUUID(description), Object{"type": "null"}}, "description": description}
}
func aiPageSchema() Object {
	return Object{"page": aiNumber("页码，从 1 开始；根据 total 继续翻页", 1, 100000), "size": aiNumber("每页数量，默认 20", 1, 100)}
}
func aiProjectSchema() Object {
	return Object{"projectId": aiUUID("项目 ID；由 list_projects 或链接取得"), "subsystemId": aiOptionalUUID("子系统 ID；null 表示项目公共范围，列表中不传表示所有可见范围")}
}
func aiWorkSchema() Object {
	return Object{"projectId": aiUUID("项目 ID"), "itemId": aiUUID("工作项 ID；使用 get_work_item 读取详情和 revision")}
}
func aiWorkFilters(properties Object) Object {
	properties["q"] = aiString("按编号、标题或说明搜索", 120)
	properties["type"] = aiEnum("工作项类型", "REQUIREMENT", "TASK", "BUG")
	properties["status"] = aiString("系统状态值；从工作项返回结果获取", 30)
	properties["state"] = aiEnum("完成情况", "active", "finished", "all")
	properties["risk"] = aiEnum("只看阻塞或逾期工作", "blocked", "overdue")
	properties["ownerId"] = aiUUID("负责人 ID")
	properties["targetVersion"] = aiString("目标版本", 64)
	for key, value := range aiPageSchema() {
		properties[key] = value
	}
	return properties
}
func aiWriteSchema(properties Object) Object {
	properties["requestKey"] = Object{"type": "string", "description": "本次操作的唯一标识，建议 UUID；仅重试相同参数时复用，新操作必须换新标识", "minLength": 8, "maxLength": 64, "pattern": `^[A-Za-z0-9._:-]+$`}
	return properties
}
func aiEditableFields() Object {
	return Object{
		"title":              aiString("工作项标题", 200),
		"description":        aiString("需求或任务说明，支持 Markdown；需求和任务必填", 20000),
		"acceptanceCriteria": aiString("补充验收标准，可选", 10000),
		"priority":           aiNumber("优先级：0 为 P0，3 为 P3；创建时默认 P2", 0, 3),
		"ownerId":            aiOptionalUUID("负责人 ID，须来自当前范围成员；任务和需求创建时省略则使用本人"),
		"reviewerId":         aiOptionalUUID("验收或回归验证人 ID；BUG 创建时省略则使用本人"),
		"collaboratorIds":    Object{"type": "array", "items": aiUUID("协作者 ID"), "maxItems": 100, "uniqueItems": true},
		"targetDate":         Object{"type": []string{"string", "null"}, "description": "目标日期 YYYY-MM-DD，null 清除", "maxLength": 10},
		"targetVersion":      Object{"type": []string{"string", "null"}, "description": "目标版本，null 清除", "maxLength": 64},
		"estimatedHours":     Object{"type": []string{"number", "null"}, "description": "预估小时数，最多两位小数", "minimum": 0, "maximum": 999999.99},
		"severity":           aiEnum("BUG 严重程度，BUG 必填", "BLOCKER", "CRITICAL", "MAJOR", "MINOR"),
		"environment":        aiString("BUG 发生环境，BUG 必填；未知时明确写未知", 200),
		"stepsToReproduce":   aiString("BUG 复现步骤，BUG 必填", 10000),
		"expectedResult":     aiString("BUG 预期结果，BUG 必填", 10000),
		"actualResult":       aiString("BUG 实际结果，BUG 必填", 10000),
		"detectedVersion":    aiString("发现 BUG 的版本", 64),
		"frequency":          aiString("复现频率", 24),
	}
}

func mcpToolDefinitions() []mcpToolDefinition {
	projectList := aiPageSchema()
	myWork := aiWorkFilters(Object{"projectId": aiUUID("可选，仅看此项目"), "mode": aiEnum("all 包含本人负责和待本人处理；created 为本人创建", "all", "owned", "review", "created", "delegated", "unassigned"), "todoPage": aiNumber("资料待办的独立页码，默认 1", 1, 100000)})
	search := aiPageSchema()
	search["q"], search["kind"], search["projectId"], search["subsystemId"] = aiString("搜索关键词，必填", 120), aiEnum("搜索对象类型", "ALL", "PROJECT", "WORK", "DOCUMENT", "RELEASE"), aiUUID("可选项目 ID"), aiOptionalUUID("可选子系统，使用时需 projectId")
	work := aiWorkSchema()
	work["commentPage"] = aiNumber("评论页码，默认 1", 1, 100000)
	work["commentId"] = aiUUID("可选，读取包含此评论的一页")
	documents := aiProjectSchema()
	for key, value := range aiPageSchema() {
		documents[key] = value
	}
	documents["q"], documents["type"] = aiString("资料标题或正文关键词", 120), aiEnum("资料类型", "MARKDOWN", "PROTOTYPE", "UI", "API")
	document := Object{"projectId": aiUUID("项目 ID"), "documentId": aiUUID("资料 ID"), "versionId": aiUUID("固定版本 ID；不传则读取当前正式版本"), "includeDraft": Object{"type": "boolean", "description": "显式读取有权查看的草稿；默认 false，不能与 versionId 同时使用"}}
	create := aiEditableFields()
	for key, value := range aiProjectSchema() {
		create[key] = value
	}
	create["type"], create["parentId"] = aiEnum("新建的工作项类型", "TASK", "REQUIREMENT", "BUG"), aiOptionalUUID("任务的父需求或父任务 ID，须属于同项目同子系统")
	create["priority"].(Object)["default"] = 2
	create["status"] = aiEnum("BUG 初始状态；历史阶段须提供真实修复及回归证据", bugStatuses...)
	create["fixSummary"], create["fixVersion"], create["verificationNote"] = aiString("历史修复说明", 10000), aiString("历史修复版本", 64), aiString("历史回归记录", 10000)
	create["skillVersionId"] = aiUUID("可选固定 Skill 版本；项目必需规范同时强制校验")
	update := aiWorkSchema()
	changes := aiSchema(aiEditableFields())
	changes["minProperties"] = 1
	update["changes"], update["revision"] = changes, aiNumber("最近读取到的 revision；冲突时不得自动覆盖", 0, 2147483647)
	update["skillVersionId"] = aiUUID("可选固定 Skill 版本；不能绕过项目必需规范")
	transition := aiWorkSchema()
	transition["revision"], transition["toStatus"] = aiNumber("最近读取的 revision", 0, 2147483647), aiString("必须来自详情的 allowedTransitions", 30)
	for _, field := range []string{"note", "fixSummary", "verificationNote", "dispositionReason"} {
		transition[field] = aiString("真实的流转、修复或验证说明，不得编造已执行的测试", 10000)
	}
	transition["acceptanceToken"] = aiString("需求验收前从详情 acceptancePreview.previewToken 读取", 64)
	transition["acceptanceExceptionReason"] = aiString("仍有未完成子项时的例外验收原因", 2000)
	transition["fixVersion"], transition["dispositionType"], transition["duplicateOf"] = aiString("可验证的修复版本", 100), aiString("处置类型", 30), aiOptionalUUID("重复 BUG 指向的工作项 ID")
	comment := aiWorkSchema()
	comment["body"], comment["parentId"] = aiString("评论正文，支持 Markdown，不能为空", 10000), aiOptionalUUID("回复的首层评论 ID")
	comment["mentionUserIds"] = Object{"type": "array", "items": aiUUID("同范围内被提及的成员 ID"), "maxItems": 100, "uniqueItems": true}
	comment["codeReferences"] = codeReferencesSchema()
	comment["manualCodeReferences"] = manualCodeReferencesSchema()
	blocked := aiWorkSchema()
	blocked["revision"], blocked["blocked"], blocked["reason"] = aiNumber("最近读取的 revision", 0, 2147483647), Object{"type": "boolean", "description": "是否阻塞"}, aiString("阻塞原因；标记阻塞时必填", 1000)
	tree := aiWorkFilters(aiProjectSchema())
	tree["size"] = aiNumber("每页顶层分组数，默认 20；子项不拆到其他页", 1, 100)
	weekly := Object{"scope": aiEnum("默认 mine 为个人工作周报；project 为指定项目全部可见工作，须提供 projectId", "mine", "project"), "projectId": aiUUID("可选项目；个人周报可限定项目，项目周报必须指定"), "weekStart": aiString("周一日期 YYYY-MM-DD；省略为 Asia/Shanghai 当前周。历史进展与当前待跟进分别列出", 10), "limit": aiNumber("每个分类展示上限，默认 50；截断会明确标记", 1, 100)}
	definitions := []mcpToolDefinition{
		{Name: "get_work_tree", Description: "按现有父子关系读取需求、任务、BUG 树；筛选保留可见祖先作上下文。分页按顶层分组，不拆子项；上下文不等于匹配项。", Schema: aiSchema(tree, "projectId")},
		{Name: "draft_weekly_report", Description: "只读生成带真实编号和来源链接的周报草稿及结构化依据；使用已登记活动，取消不算完成。历史进展与生成时待跟进分开；缺少真实测试、实际工时和下一步承诺时标为待确认，截断时不能宣称覆盖全部。不会写入或发布。", Schema: aiSchema(weekly)},
		{Name: "draft_release_notes", Description: "只读生成交付说明草稿，带工作编号、状态、登记修复/回归记录和固定资料链接。已发布版本使用发布时清单并按当前权限过滤；未发布或部分可见时明确标记。部署、回滚和缺少的验证结果待负责人确认，不发布。", Schema: aiSchema(Object{"projectId": aiUUID("项目 ID"), "releaseId": aiUUID("交付版本 ID；可由 read_url 读取交付列表取得")}, "projectId", "releaseId")},
		{Name: "get_current_user", Description: "确认当前合拍账号、项目角色视图及连接的读写能力。", Schema: aiSchema(Object{})},
		{Name: "list_projects", Description: "分页列出当前用户可访问的项目，返回项目 ID 与链接；不猜测项目。", Schema: aiSchema(projectList)},
		{Name: "get_my_work", Description: "查询我需要完成的工作：本人负责、待评审/验收/回归的工作项及资料确认/提及待办；通知计数单独返回，不等同待办。两组各自分页。", Schema: aiSchema(myWork)},
		{Name: "search", Description: "按关键词搜索有权访问的项目、工作项、资料和交付版本，返回编号、摘要与链接。", Schema: aiSchema(search, "q")},
		{Name: "get_project_context", Description: "获取项目详情、可见子系统与成员角色。创建或指派工作前用此工具确认真实 ID；指定 subsystemId 后成员限于该范围。", Schema: aiSchema(aiProjectSchema(), "projectId")},
		{Name: "list_work_items", Description: "分页查询项目工作项，可按类型、状态、负责人、子系统、阻塞、逾期和关键词筛选。", Schema: aiSchema(aiWorkFilters(aiProjectSchema()), "projectId")},
		{Name: "get_work_item", Description: "读取需求、任务或 BUG 的详情、真实 revision、允许流转、父子关系、固定资料引用、附件及一页评论。", Schema: aiSchema(work, "projectId", "itemId")},
		{Name: "list_documents", Description: "分页列出当前项目可见的需求资料、接口资料、原型或 UI 资料。", Schema: aiSchema(documents, "projectId")},
		{Name: "get_document", Description: "读取资料的正式版本及正文，保留固定版本 ID。只有 includeDraft=true 且用户有权限时才返回草稿，外部链接仅作引用，不抓取。", Schema: aiSchema(document, "projectId", "documentId")},
		{Name: "read_url", Description: "读取用户粘贴的合拍链接：项目、工作项、资料及固定版本、子系统、计划、交付版本或我的工作。只解析当前实例的链接，不访问其他网站。", Schema: aiSchema(Object{"url": aiString("合拍页面的完整 URL，或以 / 开头的相对路径", 2048)}, "url")},
		{Name: "create_work_item", Description: "按用户要求创建任务、需求或 BUG。需求限产品/经理；任务和需求必填 description，BUG 必填严重程度、环境、复现步骤、预期及实际结果。默认 P2、默认初始状态，返回真实编号与链接。", Schema: aiSchema(aiWriteSchema(create), "projectId", "type", "title", "requestKey"), Write: true},
		{Name: "update_work_item", Description: "按用户要求局部更新已有工作项，保留未提供字段；必须携带最近读取的 revision。不能改变类型、所属范围、父关系或直接改状态。", Schema: aiSchema(aiWriteSchema(update), "projectId", "itemId", "revision", "changes", "requestKey"), Write: true, Destructive: true},
		{Name: "transition_work_item", Description: "按既有业务流程推进或退回工作项；只能使用 allowedTransitions，需 revision 及业务要求的真实修复、回归或取消说明。", Schema: aiSchema(aiWriteSchema(transition), "projectId", "itemId", "revision", "toStatus", "requestKey"), Write: true, Destructive: true},
		{Name: "add_work_comment", Description: "将用户要求的分析、处理进展或验证结果作为评论回填到工作项，可回复和 @ 当前范围成员。", Schema: aiSchema(aiWriteSchema(comment), "projectId", "itemId", "body", "requestKey"), Write: true},
		{Name: "set_work_blocked", Description: "标记或解除工作项阻塞；需当前 revision，阻塞时提供具体原因。", Schema: aiSchema(aiWriteSchema(blocked), "projectId", "itemId", "revision", "blocked", "requestKey"), Write: true, Destructive: true},
		{Name: "complete_todo", Description: "仅在用户明确表示已处理或已确认资料时，完成本人的资料待办；不会改变工作项状态。", Schema: aiSchema(aiWriteSchema(Object{"todoId": aiUUID("get_my_work 返回的资料待办 ID")}), "todoId", "requestKey"), Write: true},
	}
	return append(append(append(definitions, skillMCPDefinitions()...), codeMCPDefinitions()...), platformMCPDefinitions()...)
}

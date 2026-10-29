# MCP连接

用户在本机 Codex、Claude Code 等支持 MCP 的客户端中，可以按本人权限操作项目、成员、需求／任务／BUG、资料与附件、计划工时、甘特计划、交付版本、通知、Skill、代码仓库、账号与连接令牌。日常操作无需额外安装 Skill。

## 建立连接

1. 登录合拍，打开右上角「账号设置 → MCP连接」。同一菜单也提供「Skill 库」入口。
2. 创建连接令牌，填写设备或工具名称，选择「只读」或「查询与写入」及有效期。默认只读、30 天；允许 1—365 天，每人最多 10 个有效令牌。
3. 保存仅显示一次的完整令牌。令牌绑定创建者，不要放进聊天、URL、仓库或共享配置；列表只显示前缀。
4. 将令牌保存为本机 `TEAMSYNC_AI_TOKEN` 环境变量，并确保启动 AI 客户端的进程能读取它。CLI 从同一终端启动；桌面客户端需在其启动环境中配置该变量。
5. 从页面复制当前实例的 MCP 地址和客户端配置，按客户端要求重新加载连接。

MCP 地址为当前站点的 `/mcp`，开发模式的 Vite 也代理该路径。正式部署若经反向代理访问，配置 `TEAMSYNC_PUBLIC_URL` 为规范站点地址，例如 `https://teamsync.example.internal`，不含路径或查询参数；此地址也用于识别用户粘贴的链接。客户端电脑必须能够访问该地址。

以下均为示例，不包含真实令牌。合并配置时保留已有服务器。

### Codex

合并到 Codex 的 `config.toml`：

```toml
[mcp_servers.teamsync]
url = "https://teamsync.example.internal/mcp"
bearer_token_env_var = "TEAMSYNC_AI_TOKEN"
```

也可通过 CLI 注册：

```bash
codex mcp add teamsync --url https://teamsync.example.internal/mcp --bearer-token-env-var TEAMSYNC_AI_TOKEN
```

在客户端 MCP 列表确认工具加载后，先询问「确认当前合拍账号，再查询我的待办」。配置存在不等同于连接已经成功。

桌面端可在设置中的 MCP servers 添加 Streamable HTTP 服务器；桌面端、CLI 与 IDE 使用同一 Codex 主机的 MCP 配置。页面分别提供桌面与命令行步骤，以及让桌面进程读取环境变量的说明。配置字段与入口已按 [OpenAI 官方 MCP 文档](https://learn.chatgpt.com/docs/extend/mcp) 核对；完全退出后重新打开客户端与仅刷新合拍网页的作用不同。

### Claude Code

合并到 `.mcp.json`：

```json
{
  "mcpServers": {
    "teamsync": {
      "type": "http",
      "url": "https://teamsync.example.internal/mcp",
      "headers": {
        "Authorization": "Bearer ${TEAMSYNC_AI_TOKEN}"
      }
    }
  }
}
```

在 Claude Code 中使用 `/mcp` 检查连接。项目级配置如需提交，只提交环境变量引用，不包含令牌值。

### 页面连接自检

创建令牌前展示绑定账号、角色、只读／读写范围和有效期。管理员令牌固定创建时的角色，之后切换网页角色不会改变已经创建的令牌；普通成员按项目角色授权。

页面可使用刚生成的令牌，或粘贴完整令牌自检。检测只向当前站点的 `/mcp` 发请求，依次握手、发现工具并调用 `get_current_user`，显示实际账号、角色、权限、到期时间及工具数量。检测不携带浏览器 Cookie，不跟随重定向，不写入业务工作；粘贴字段在开始时清空，令牌不写入本地存储或 URL，离开页面会中止检测。

浏览器检测通过只证明当前实例与令牌可用，客户端还需使用页面公布的 MCP 地址执行一次真实读取。403 的本机 Host 校验失败与 401 的令牌失效分别提示；开发实例应从 `localhost` 或 `127.0.0.1` 访问。自定义本机域名可能被 MCP SDK 的 DNS 重绑定保护拒绝，页面不会为通过检测而关闭这项保护。代理部署需正确配置转发主机与对外地址。

## 专用工具与平台操作目录

基础只读工具如下；连同 Skill、代码关联与平台操作工具，当前只读连接共 31 个工具。

| 工具                  | 用途                                                                       |
| --------------------- | -------------------------------------------------------------------------- |
| `get_current_user`    | 当前真实账号、角色视图、令牌能力与到期时间                                 |
| `list_projects`       | 当前可访问项目，分页返回                                                   |
| `get_my_work`         | 本人负责、待评审／验收／回归的工作项，以及独立分页的资料待办；通知计数单列 |
| `search`              | 搜索可见项目、工作项、资料和交付版本                                       |
| `get_project_context` | 项目、可见子系统、成员角色；指定子系统后成员限于该范围                     |
| `list_work_items`     | 按项目、子系统、类型、状态、负责人、关键词、阻塞或逾期筛选                 |
| `get_work_tree`       | 读取需求—任务—BUG 树，按顶层分组分页，筛选保留可见祖先，并逐项提供来源链接 |
| `draft_weekly_report` | 生成带真实工作编号、记录和固定资料来源的周报草稿，区分历史进展与当前待跟进 |
| `draft_release_notes` | 依据交付清单生成说明草稿；已发布版本使用发布时的固定清单，遵循当前可见权限 |
| `get_work_item`       | 详情、修订号、允许流转、父子关系、固定资料引用、附件及一页评论             |
| `list_documents`      | 分页查询项目资料                                                           |
| `get_document`        | 当前正式版本或指定固定版本；草稿需显式请求且通过已有权限检查               |
| `read_url`            | 将当前实例页面链接解析为读取操作                                           |

基础写入工具如下；连同 Skill、代码关联与平台操作工具，当前读写连接共 51 个工具。

| 工具                   | 用途与要求                                                               |
| ---------------------- | ------------------------------------------------------------------------ |
| `create_work_item`     | 创建 `TASK`、`REQUIREMENT` 或 `BUG`；默认 P2 和业务默认初始状态          |
| `update_work_item`     | 仅更新 `changes` 中的字段，保留未提供字段；要求真实 `revision`           |
| `transition_work_item` | 使用详情 `allowedTransitions` 中的状态，提交 `revision` 和业务要求的说明 |
| `add_work_comment`     | 评论、回复及 @ 当前范围成员                                              |
| `set_work_blocked`     | 标记或解除阻塞，要求 `revision`；阻塞时填写原因                          |
| `complete_todo`        | 用户明确确认后完成本人的资料待办，不改变工作项状态                       |

所有写工具要求 `requestKey`，建议使用新 UUID。仅重试完全相同的操作时复用，新操作必须换新值。同一用户并发重试只产生一次业务变更；成功回执和业务更新同事务保存。原有工具保留原响应格式，扩展平台操作的重试返回 `platformReceipt/applied/resultId` 和外层 `replayed=true`，详情需重新读取。令牌密钥、Webhook 密钥、邀请链接和资料草稿等业务快照不写入扩展回执，也不会在重试时再次返回。相同标识用于不同操作返回 `AI_REQUEST_KEY_REUSED`。回放仍检查当前令牌与对象访问权；对象删除时级联清理相关回执。

局部更新不能改变类型、所属项目／子系统、父关系或状态。修订号过期返回冲突，不会自动选择新的修订号覆盖他人修改。创建需求仍限产品或项目经理；需求和任务需要说明；BUG 需要严重程度、环境、复现步骤、预期及实际结果。角色、责任人、归档只读和状态流转规则与网页一致。

## 平台操作与新增直接工具

当前目录覆盖 166 个业务接口，与服务的路由注册保持一致。新增接口必须通过目录参数说明覆盖检查，避免只添加网页功能而遗漏 MCP。所有操作仍以调用者的真实权限为准，目录中的 `availableWithToken` 仅表示读写令牌范围，不能视为目标对象的授权。

| 工具                                                           | 用途                                                                           |
| -------------------------------------------------------------- | ------------------------------------------------------------------------------ |
| `list_platform_operations`                                     | 按中文分类或接口路径搜索、分页列出业务操作                                     |
| `get_platform_operation`                                       | 读取真实路径参数、请求说明、传输格式和权限边界                                 |
| `read_platform`                                                | 执行只读 GET 或只读 POST 校验，支持附件分片下载                                |
| `write_platform`                                               | 执行平台写操作，包括项目、成员、账号、资料、甘特、交付、通知、Skill 和代码配置 |
| `list_tokens` / `create_token` / `revoke_token`                | 查询、创建和撤销本人连接令牌                                                   |
| `create_document` / `save_document_draft` / `publish_document` | 创建草稿、整体保存草稿、发布固定版本                                           |
| `upload_document_attachment` / `upload_work_attachment`        | 将客户端文件上传到资料草稿或工作项                                             |
| `download_document_attachment` / `download_work_attachment`    | 按当前权限下载附件分片                                                         |
| `get_schedule` / `set_schedule_hours`                          | 读取周计划、填写或清除某日计划工时草稿                                         |
| `preview_schedule_publish` / `publish_schedule`                | 预览变化和冲突，按经理权限发布正式工时分配                                     |
| `get_capacity`                                                 | 项目经理读取人员容量与负荷                                                     |

通用调用先搜索操作，再查看说明，最后调用对应读写工具。`operationId` 必须原样使用目录返回的 `METHOD /api/v1/.../{id}`，真实编号填到 `pathParams`，筛选填到 `query`，业务字段填到 `body`。不接受任意网址、请求头或服务器文件路径。路径参数不能改变实际命中的业务路由。

例如填写计划工时，可先使用 `get_schedule(projectId, weekStart)` 取得 `draftRevision`，再提交 `set_schedule_hours(projectId, revision, itemId, userId, workDate, hours, requestKey)`。小时数为 0 至 24，最多两位小数，0 清除该日分配；成员可编辑草稿，正式发布仍需项目经理。当前平台记录的是计划工时，不是实际工时填报。

上传时先读取资料草稿或工作项的 `revision`，由客户端读取本地文件并传入标准 Base64。资料支持 PNG、JPEG、WebP、PDF，工作项另支持 MP4、TXT、LOG。单次附件总大小最多 20 MiB，MCP 请求上限包含 Base64 编码开销；后端继续核验文件内容、权限和版本。同一 `requestKey` 重试不会重复上传，即使直接 Bearer multipart 请求使用了不同的 boundary。失败会回滚数据库和临时文件。既有文件格式限制与网页一致。

通用 multipart 操作使用 `files` 数组和可选 `fields` 字符串对象，不能同时传 `body`。组合创建/编辑工作项附件使用 `fields.payload` 和 `field=files`；具体格式由操作说明返回。普通写操作的业务 `requestKey` 自动沿用工具顶层值，显式提供不同值会报错。

下载返回 `fileName/mimeType/byteSize/sha256/contentBase64/offset/complete`。每次最多 256 KiB，未完成时用 `nextOffset` 继续；每次分片都重新鉴权，客户端合并后检查完整文件 SHA-256。固定资料 Markdown、OpenAPI 契约和 Skill ZIP 下载也可经 `read_platform` 读取。

删除项目和子系统仍须先读取 `deletion-preview`，确认影响范围后提供 `confirmName/confirmationToken`。MCP 删除预览绑定当前个人令牌及对象快照，不能借用其他连接或浏览器会话的确认令牌。

此次扩展复用现有表结构，无新增数据库迁移。客户端如缓存旧工具列表，需要重新连接 MCP 才能发现新增工具。

部署时同时更新 `/mcp` 的反向代理请求上限。仓库 Nginx 配置已由 1 MiB 调整为 28 MiB，用于容纳 20 MiB 文件的 Base64 和 JSON 开销；仅更新后端仍会被旧代理配置拦截。

## 链接和数据

支持项目、工作项列表／详情、资料列表／详情／固定版本、子系统、交付版本、任务时间线、人员负荷、统一搜索和「我的工作」链接。完整 URL 必须属于当前 MCP 请求站点或 `TEAMSYNC_PUBLIC_URL`；也可使用 `/projects/...` 相对路径。

`read_url` 仅解析已知路由，在进程内调用业务 API，不抓取任意网址，不向其他网站转发凭据。资料中的外部原型链接只作引用。固定资料链接保留其版本，普通资料链接默认返回正式版本，显式 `get_document(includeDraft=true)` 才读取有权查看的草稿。

结果包含结构化业务数据、`sourceUrl`，以及适用时的修订号、分页总数和请求 ID。`get_my_work` 的工作项与资料待办各自分页；项目筛选同时作用于两组，其他工作项筛选不改变资料待办。未读通知不自动标记已读，也不算作待办。

内网普通链接不能让未连接、未授权的云端聊天工具自动读取。MCP 由本地客户端发起网络调用，但使用云模型时，返回的业务内容仍会交给所选模型处理。

## 认证、重试和审计

- 当前采用个人访问令牌（PAT）和 Bearer 请求头，尚未实现 OAuth。`/mcp` 不接受浏览器 Cookie 认证；令牌管理页面仍使用会话和 CSRF；MCP 和 Bearer API 可查询本人令牌，读写令牌还可创建和撤销。
- 密钥由加密安全随机源产生，数据库仅保存 SHA-256 摘要与前缀。认证失败不会退回 Cookie 身份。
- 每次请求核对账号状态、密码版本、到期及撤销状态。成员／子系统撤权实时生效。管理员令牌保留创建时的角色视图，不能通过 MCP 切换角色。
- 平台操作目录复用服务实际注册的业务路由。账号管理、项目删除、资料正式发布和排期发布均执行与网页相同的业务权限及确认要求。网页登录、注册、登出、CSRF 和会话角色切换保留专用入口；GitLab Webhook 保留自身认证方式。
- 令牌只能管理本人连接。新令牌继承当前固定角色，到期时间不超过调用令牌。只读令牌不能创建或撤销连接。完整密钥只在创建的首次响应中返回，数据库和幂等回执不保存明文。
- 只读限制在后端执行，工具 annotations 和模型提示不作为授权依据。Cookie 写入保留 CSRF，通过范围和业务权限检查的 Bearer 写入使用令牌认证。
- 每令牌平均每秒 2 次外部请求，突发 30 次；超限返回 HTTP 429 与 `Retry-After`。单次 MCP 调用内部组合的 API 不重复计数，限流状态按应用进程维护。
- 业务审计保留真实操作者。AI 审计另外记录令牌 ID、请求 ID、客户端声明名称、操作、路径和状态，不保存密钥、工具参数或响应正文。客户端声明名称只用于追踪，不是可信身份。

正式远程入口建议使用 HTTPS；本改动不自动建立 TLS、开放公网端口或修改网络配置。

## 周报与交付说明草稿（2026-10-05）

现有连接可发现三个新增只读工具；若客户端缓存了工具列表，重新连接或刷新发现即可。只读令牌足以生成草稿，无需创建读写令牌或配置服务端模型密钥。工具返回结构化依据和可改写的 Markdown 起稿，用户自己的 AI 客户端可进一步整理措辞。

- “生成我本周的周报草稿，逐项保留合拍编号和来源链接，缺少的实际贡献、测试结果和下周计划标为待确认。”调用 `draft_weekly_report`，默认 `scope=mine` 和上海时区当前周。个人范围包含本人创建、负责、验收、协作或该周实际操作的当前可见工作，可用 `projectId` 限定项目。项目周报需 `scope=project` 并提供 `projectId`，且仅覆盖当前可见项目内容。
- 指定过去一周时提供周一日期 `weekStart=YYYY-MM-DD`，范围至周日。新增和进展来自该周的记录；“当前待跟进”明确采用生成时状态，不声称是当时快照。完成／关闭必须同时有该周状态流转记录与当前 `DONE/CLOSED` 状态；取消、不处理和已经重新打开的工作不计作当前已交付，直接以初始关闭状态导入的 BUG 也不凭状态推断完成。
- 每项活动返回真实事件编号、操作者和时间，最多展示最近 5 条，完整历史由工作项链接回查。每个分类默认展示 50 项，可设置 `limit=1..100`；返回完整可见计数和 `truncated`，超过上限会提醒按项目拆分或提高限额，不能将截断草稿当作全部工作。
- “为这份合拍交付版本生成交付说明草稿，保留编号、固定资料版本和来源；部署、回滚及没有证据的验证结果标为待确认。”先用 `read_url` 读取版本链接获得真实 `projectId/releaseId`，再调用 `draft_release_notes`。未发布版本明确标为当前清单；已发布版本使用发布时快照，后续 BUG 重开、目标版本变更和资料新版不改写旧稿依据。受限范围按当前权限过滤，部分可见会明确提示。

草稿中的修复说明、回归记录属于成员已经填写的业务记录，不能声称 AI 刚执行了代码测试。正式资料始终链接到已发布的固定版本。未知的实际工时、个人贡献、下一步承诺、部署和回滚事实保留“待确认”。生成过程只读取业务数据，不保存周报、不发布版本、不变更工作状态、不标记通知已读或完成资料待办；如需保存或发送，由用户另行指定。

网页会话和现有 AI 只读令牌均可调用以下新增读取接口：

| 方法 | 路径                                                            | 返回                                                             |
| ---- | --------------------------------------------------------------- | ---------------------------------------------------------------- |
| GET  | `/api/v1/projects/{projectId}/work-items/tree`                  | 当前可见层级、匹配标记、分组分页与匹配总数                       |
| GET  | `/api/v1/reports/weekly`                                        | 周报 Markdown 草稿、活动依据、期间、当前快照时间、来源与展示上限 |
| GET  | `/api/v1/projects/{projectId}/releases/{releaseId}/draft-notes` | 交付说明 Markdown 草稿、固定清单、检查项与可见范围提示           |

## 程序 API

| 方法   | 路径                          | 说明                                                                               |
| ------ | ----------------------------- | ---------------------------------------------------------------------------------- |
| GET    | `/api/v1/ai/tokens`           | 本人令牌的安全元数据、MCP 路径和规范站点；有效连接优先，最多 100 条                |
| POST   | `/api/v1/ai/tokens`           | 网页会话或读写令牌创建，参数为 `name/accessMode/expiresInDays`；密钥仅在此响应返回 |
| DELETE | `/api/v1/ai/tokens/{tokenId}` | 撤销本人的令牌，不物理删除历史                                                     |
| POST   | `/mcp`                        | 官方 Go SDK 提供的无会话 Streamable HTTP 入口                                      |

平台操作目录中的业务 API 也接受个人令牌。程序写请求必须提供 `Idempotency-Key` 请求头；普通网页行为保持不变。固定版本 `/api/v1/projects/{p}/documents/{d}/versions/{v}/content` 继续输出鉴权后的 Markdown，`/openapi` 输出已保存的 JSON 契约。

## 迁移与验证

V13 在两种数据库各新增 `ts_ai_token`、`ts_ai_mutation`、`ts_ai_audit_event`。上线前按既有流程备份、验证迁移并补充运行账号权限。令牌表需要 SELECT/INSERT/UPDATE；回执和 AI 审计表仅需 SELECT/INSERT，关联对象删除由外键级联处理。普通服务启动不迁移数据库。

```bash
npm run verify:web
npm run verify:api
python3 scripts/verify-local-databases.py --database all --recovery
```

隔离测试覆盖官方 SDK 的真实 HTTP 连接、旧协议握手、工具发现、角色及项目隔离、固定版本与草稿、待办汇总、重复／并发写入、陈旧修订号、撤销／过期／改密失效。未设置测试库时，数据库业务套件会跳过，不能视为通过。真实 Codex／Claude Code 客户端连接与目标服务器部署结果另行记录。

参考：[MCP Go SDK](https://go.sdk.modelcontextprotocol.io/)、[Codex MCP 配置](https://learn.chatgpt.com/docs/extend/mcp?surface=cli)、[Claude Code MCP 配置](https://code.claude.com/docs/en/mcp)。

## Skill 库与候选工作项

新增 5 个读取工具和 1 个批量写入工具。代码关联功能加入后，只读连接共 31 个工具，读写连接共 51 个。`get_project_context` 包含项目固定 Skill 配置；`get_skill` 按真实版本 ID 返回步骤、模板及 Schema。`preview_work_items` 只读校验，用户确认后用 `apply_work_items` 原子提交，沿用当前角色、成员权限及幂等保护。既有单条创建和修改同时执行项目必需规范，不能通过其他写入路径绕过。首期文件格式、使用边界、CLI 和 V14 迁移见 [Skill 库](skills.md)。

## 可选代码关联

新增 `get_project_code`、`get_work_code`、`get_work_comment`、`find_work_by_commit` 四个只读工具，读写令牌增加 `resolve_code_reference`、`link_work_code`、`unlink_work_code`。可用 `manualCodeReferences` 直接填写用户提供的链接、SHA 或说明，无需接入仓库，结果标记未核验；需要 GitLab 核验时，再把核验返回的 `reference.id` 放入 `codeReferences`。两类每次合计最多 10 条。普通评论省略、null 或空数组均合法；GitLab 不可用时仍能提交。已有评论通过明确 `commentId` 后补，代码来源不冒用成员身份，解除保留原因。`get_work_item` 包含代码记录，`read_url` 支持 `/tasks/<工单号>?commentId=<评论UUID>`，并读取所在分页。接入、重试、CLI 与边界见 [GitLab 代码关联](git-code-links.md)。

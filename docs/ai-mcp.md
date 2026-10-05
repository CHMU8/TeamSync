# AI 连接与 MCP

用户在本机 Codex、Claude Code 等支持 MCP 的客户端中，可以查询本人待办、读取任务和资料、粘贴合拍页面链接，以及按本人权限创建需求／任务／BUG、发表评论和推进状态。日常操作无需额外安装 Skill。

## 建立连接

1. 登录合拍，打开右上角「账号设置 → AI 连接」。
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

## 一期工具

只读令牌发现以下 10 个工具：

| 工具                  | 用途                                                                       |
| --------------------- | -------------------------------------------------------------------------- |
| `get_current_user`    | 当前真实账号、角色视图、令牌能力与到期时间                                 |
| `list_projects`       | 当前可访问项目，分页返回                                                   |
| `get_my_work`         | 本人负责、待评审／验收／回归的工作项，以及独立分页的资料待办；通知计数单列 |
| `search`              | 搜索可见项目、工作项、资料和交付版本                                       |
| `get_project_context` | 项目、可见子系统、成员角色；指定子系统后成员限于该范围                     |
| `list_work_items`     | 按项目、子系统、类型、状态、负责人、关键词、阻塞或逾期筛选                 |
| `get_work_item`       | 详情、修订号、允许流转、父子关系、固定资料引用、附件及一页评论             |
| `list_documents`      | 分页查询项目资料                                                           |
| `get_document`        | 当前正式版本或指定固定版本；草稿需显式请求且通过已有权限检查               |
| `read_url`            | 将当前实例页面链接解析为读取操作                                           |

读写令牌额外发现 6 个工具：

| 工具                   | 用途与要求                                                               |
| ---------------------- | ------------------------------------------------------------------------ |
| `create_work_item`     | 创建 `TASK`、`REQUIREMENT` 或 `BUG`；默认 P2 和业务默认初始状态          |
| `update_work_item`     | 仅更新 `changes` 中的字段，保留未提供字段；要求真实 `revision`           |
| `transition_work_item` | 使用详情 `allowedTransitions` 中的状态，提交 `revision` 和业务要求的说明 |
| `add_work_comment`     | 评论、回复及 @ 当前范围成员                                              |
| `set_work_blocked`     | 标记或解除阻塞，要求 `revision`；阻塞时填写原因                          |
| `complete_todo`        | 用户明确确认后完成本人的资料待办，不改变工作项状态                       |

所有写工具要求 `requestKey`，建议使用新 UUID。仅重试完全相同的操作时复用，新操作必须换新值。同一用户并发重试只产生一次业务变更；成功回执和业务更新同事务保存。相同标识用于不同操作返回 `AI_REQUEST_KEY_REUSED`。回放仍检查当前令牌与对象访问权；对象删除时级联清理相关回执。

局部更新不能改变类型、所属项目／子系统、父关系或状态。修订号过期返回冲突，不会自动选择新的修订号覆盖他人修改。创建需求仍限产品或项目经理；需求和任务需要说明；BUG 需要严重程度、环境、复现步骤、预期及实际结果。角色、责任人、归档只读和状态流转规则与网页一致。

## 链接和数据

支持项目、工作项列表／详情、资料列表／详情／固定版本、子系统、交付版本、任务时间线、人员负荷、统一搜索和「我的工作」链接。完整 URL 必须属于当前 MCP 请求站点或 `TEAMSYNC_PUBLIC_URL`；也可使用 `/projects/...` 相对路径。

`read_url` 仅解析已知路由，在进程内调用业务 API，不抓取任意网址，不向其他网站转发凭据。资料中的外部原型链接只作引用。固定资料链接保留其版本，普通资料链接默认返回正式版本，显式 `get_document(includeDraft=true)` 才读取有权查看的草稿。

结果包含结构化业务数据、`sourceUrl`，以及适用时的修订号、分页总数和请求 ID。`get_my_work` 的工作项与资料待办各自分页；项目筛选同时作用于两组，其他工作项筛选不改变资料待办。未读通知不自动标记已读，也不算作待办。

内网普通链接不能让未连接、未授权的云端聊天工具自动读取。MCP 由本地客户端发起网络调用，但使用云模型时，返回的业务内容仍会交给所选模型处理。

## 认证、重试和审计

- 当前采用个人访问令牌（PAT）和 Bearer 请求头，尚未实现 OAuth。`/mcp` 不接受浏览器 Cookie 认证；令牌管理页面仍使用会话和 CSRF。
- 密钥由加密安全随机源产生，数据库仅保存 SHA-256 摘要与前缀。认证失败不会退回 Cookie 身份。
- 每次请求核对账号状态、密码版本、到期及撤销状态。成员／子系统撤权实时生效。管理员令牌保留创建时的角色视图，不能通过 MCP 切换角色。
- 程序访问使用显式业务路由白名单，不开放账号管理、创建更多令牌、项目删除、资料正式发布或排期发布。
- 只读限制在后端执行，工具 annotations 和模型提示不作为授权依据。Cookie 写入保留 CSRF，验证通过且命中白名单的 Bearer 写入使用令牌认证。
- 每令牌平均每秒 2 次外部请求，突发 30 次；超限返回 HTTP 429 与 `Retry-After`。单次 MCP 调用内部组合的 API 不重复计数，限流状态按应用进程维护。
- 业务审计保留真实操作者。AI 审计另外记录令牌 ID、请求 ID、客户端声明名称、操作、路径和状态，不保存密钥、工具参数或响应正文。客户端声明名称只用于追踪，不是可信身份。

正式远程入口建议使用 HTTPS；本改动不自动建立 TLS、开放公网端口或修改网络配置。

## 程序 API

| 方法   | 路径                          | 说明                                                                     |
| ------ | ----------------------------- | ------------------------------------------------------------------------ |
| GET    | `/api/v1/ai/tokens`           | 本人令牌的安全元数据、MCP 路径和规范站点；有效连接优先，最多 100 条      |
| POST   | `/api/v1/ai/tokens`           | 网页会话创建，参数为 `name/accessMode/expiresInDays`；密钥仅在此响应返回 |
| DELETE | `/api/v1/ai/tokens/{tokenId}` | 撤销本人的令牌，不物理删除历史                                           |
| POST   | `/mcp`                        | 官方 Go SDK 提供的无会话 Streamable HTTP 入口                            |

白名单中的既有业务 API 也接受个人令牌。程序写请求必须提供 `Idempotency-Key` 请求头；普通网页行为保持不变。固定版本 `/api/v1/projects/{p}/documents/{d}/versions/{v}/content` 继续输出鉴权后的 Markdown，`/openapi` 输出已保存的 JSON 契约。

## 迁移与验证

V13 在两种数据库各新增 `ts_ai_token`、`ts_ai_mutation`、`ts_ai_audit_event`。上线前按既有流程备份、验证迁移并补充运行账号权限。令牌表需要 SELECT/INSERT/UPDATE；回执和 AI 审计表仅需 SELECT/INSERT，关联对象删除由外键级联处理。普通服务启动不迁移数据库。

```bash
npm run verify:web
npm run verify:api
python3 scripts/verify-local-databases.py --database all --recovery
```

隔离测试覆盖官方 SDK 的真实 HTTP 连接、旧协议握手、工具发现、角色及项目隔离、固定版本与草稿、待办汇总、重复／并发写入、陈旧修订号、撤销／过期／改密失效。未设置测试库时，数据库业务套件会跳过，不能视为通过。真实 Codex／Claude Code 客户端连接与目标服务器部署结果另行记录。

参考：[MCP Go SDK](https://go.sdk.modelcontextprotocol.io/)、[Codex MCP 配置](https://learn.chatgpt.com/docs/extend/mcp?surface=cli)、[Claude Code MCP 配置](https://code.claude.com/docs/en/mcp)。

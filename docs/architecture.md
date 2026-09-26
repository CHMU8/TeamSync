# TeamSync 工程架构

## 范围

面向不超过 100 人的研发团队，采用 Vue 单页前端和 Java 模块化单体后端。同一套代码支持 PostgreSQL 与 MySQL 部署，单个实例选择一种数据库。

前四阶段已在本地实现账号/项目权限、资料发布与协作、需求/任务/缺陷工作流、正式排期和看板。当前仍未部署到服务器或完成团队试用。

第五阶段加入发布包与 `standalone` 运行模式，使用外部构建后的前端目录提供同源页面和 API；健康检查覆盖数据库、附件目录及前端资源。运行包还提供 Compose 配方和仅面向已确认开发环境的 systemd 部署工具。运维工具经过本机双库恢复验证，实际服务器部署仍待执行。

## 目录与依赖

```text
frontend/src/
  features/auth/          登录和当前用户
  features/accounts/      账号管理与本人改密
  features/projects/      项目空间
  features/documents/     资料创建、编辑、版本与讨论
  features/workitems/     需求、任务、BUG 列表与详情
  features/planning/      人员排期、项目与任务看板
  features/inbox/         站内通知与个人待办
  shared/                 HTTP、CSRF 与通用错误
  layouts/                应用框架
  router/                 页面路由与登录守卫
backend/src/main/java/com/teamsync/
  identity/               账号、会话、初始管理员
  project/                项目、成员访问、项目角色
  document/               资料版本、附件与讨论
  workitem/               需求/任务/缺陷流程、证据与讨论
  collaboration/          站内通知与个人待办
  planning/               容量、排期发布与看板
  shared/                 API 契约、用户主体、请求追踪
  config/                 框架与安全配置
```

业务模块内部采用 `api → application → persistence`。API 层不直接访问 Mapper；共享层不能依赖业务模块；模块之间不得形成环形依赖。ArchUnit 测试验证这些规则。

```mermaid
flowchart LR
  Browser[Vue 前端] --> API[Spring MVC API]
  API --> Session[Spring Security / JDBC Session]
  API --> Identity[账号模块]
  API --> Project[项目模块]
  Project --> Identity
  Identity --> DB[(PostgreSQL 或 MySQL)]
  Project --> DB
  Session --> DB
  Migrate[显式迁移命令] --> DB
```

## 安全与数据边界

- 使用服务端会话和 HttpOnly Cookie，不向浏览器发放数据库凭据；生产 HTTPS 环境设置 `TEAMSYNC_SECURE_COOKIE=true`。
- 所有写请求保留 CSRF 校验。登录成功或退出后，前端重新获取 CSRF 令牌；网络失败不自动重放写请求。
- 每次受保护请求核对账号状态与凭据版本；账号停用、改密或重置密码后旧会话立即失效。
- 项目读取必须同时具备项目 ID 和当前登录用户范围。平台管理员可以创建项目，但不因管理员身份直接读取所有项目。
- 新项目的项目记录、创建者成员关系、MANAGER 角色和审计事件在同一事务中写入。
- 一个项目成员可有多个业务角色，角色值为 PRODUCT、DESIGN、DEVELOPMENT、TEST、MANAGER。
- 显式开发初始化在 development 模块中完成，为六个开发账号创建 TSDEV 项目与成员角色，不增加全局业务角色，也不放宽项目隔离。普通启动不执行该初始化。
- 子系统及授权表使用组合外键保证项目与子系统归属一致。普通子系统继承项目成员访问；受限子系统需显式授权，项目经理也不因角色自动获得读取权限，但可管理授权。
- 只有项目经理能编辑、归档和恢复项目，维护成员与子系统；归档项目保留可读，禁止业务修改。项目负责人和至少一名可用经理必须留在项目中。
- 资料读取在每次请求时检查项目成员和受限子系统授权；未发布草稿只供作者和获范围权限的项目经理查看。正式版本不可覆盖，草稿保存不通知。
- 资料正式发布、收件人通知和版本确认待办在同一数据库事务中写入；评论使用幂等键，@ 待办与通知已读分别处理。通知列表、待办和附件下载均重新检查当前范围权限。
- 附件只接受 PNG/JPEG/WebP/PDF，依据文件头识别类型，存入私有目录；图片预览和原件下载都经后端鉴权。外部链接只保存，不由服务端抓取或执行。
- 工作项每次读取检查项目及受限子系统范围；创建、指派、编辑和状态流转按项目角色与责任人检查。固定资料引用锁定已发布版本；依赖限制在同项目、同子系统并拒绝环路。工作项通知和证据附件下载也重新检查当前访问权。复现证据另支持 MP4 及 UTF-8 文本/日志，单件最多 20 MiB。
- 活动工作项的负责人或验证人不能直接移出项目或停用；受限子系统撤权也会拒绝，从而避免无人可处理的工作项。先转派或结束工作项再调整成员。
- 只有项目经理可编制与发布排期。正式版本与草案分开保存，跨项目容量只返回成员的汇总工时，不暴露无权访问的项目或工作项详情。项目/任务看板的统计遵循当前可见范围；卡片流转仍调用工作项状态接口并受角色规则约束。
- 账号密码使用 BCrypt；会话主体序列化不保存密码或密码哈希。
- 首次管理员只通过显式维护命令创建；仓库和迁移脚本没有默认账号密码。

## 数据库设计

V1 基础迁移包括账号、初始化锁、项目、项目成员、项目角色、子系统、子系统成员、审计以及 Spring Session 表。V2 追加账号和项目设置。V3 追加资料与协作。V4 追加工作项、依赖和反馈。V5 追加工作日历、每日容量、排期草案、不可变发布版本及通知。V6 追加项目目标日期与工作项目标版本。应用生成字符串 UUID，避免依赖数据库自增语法或前端大整数精度。

PostgreSQL 将业务表放在 `teamsync` schema，将 Flyway 历史表放在 `teamsync_meta` schema。MySQL 使用一个业务 database，运行账号仅按业务表授权，不能写 `flyway_schema_history`。

数据库差异集中在 profile、JDBC 驱动和两套 Flyway 脚本中。账号和项目流程使用相同服务层、参数化 SQL 和集成测试。业务逻辑不依赖 PostgreSQL RLS、TimescaleDB 或数据库专有 JSON 查询。

默认应用启动不执行数据库迁移。`npm run db:migrate` 要求显式目标、迁移凭据与 `TEAMSYNC_ALLOW_MIGRATIONS=yes`，执行结束后退出，不启动 Web 服务。已发布迁移文件不可修改，新增变化必须添加更高版本迁移。

## 技术版本

前端锁定 Vue 3.5.43、Vite 8.3.1、TypeScript 5.9.3、Element Plus 2.14.6、Vue Router 5.3.1、Pinia 4.0.3。后端使用 Java 21、Spring Boot 4.1.1、MyBatis-Plus 3.5.17；Maven Wrapper 锁定 3.9.16。以 `package-lock.json` 和 Maven 依赖管理为实际构建依据。

数据库测试样例不构成产品唯一版本限制。本机已运行 PostgreSQL 16.15、MySQL 9.6.0 集成测试；CI 配置还覆盖 PostgreSQL 15.13、16.15 和 MySQL 8.4。尚未实际运行的版本不能标记为已验证。

## 后续工作

本机双库的带数据升级、数据库与附件恢复、运行账号限制、五角色权限及短时并发读取基线已完成。接下来在可登录的开发服务器执行部署，核对真实权限和持久目录、独立备份存储、目标机器性能及团队试用。原型 HTML/ZIP 静态托管、完整 OpenAPI 规范语义校验、个人程序凭证与限流仍待后续按实际工具形态落实。

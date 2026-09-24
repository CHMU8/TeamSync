# TeamSync 工程架构

## 范围

面向不超过 100 人的研发团队，采用 Vue 单页前端和 Java 模块化单体后端。同一套代码支持 PostgreSQL 与 MySQL 部署，单个实例选择一种数据库。

本阶段完成工程基础与最小业务链：账号初始化、登录/退出、数据库会话、项目创建、按成员范围读取项目。资料版本、任务/缺陷、通知/@、排期与完整权限管理属于后续业务迭代；当前没有用空接口或演示数据模拟它们已完成。

## 目录与依赖

```text
frontend/src/
  features/auth/          登录和当前用户
  features/projects/      项目空间
  shared/                 HTTP、CSRF 与通用错误
  layouts/                应用框架
  router/                 页面路由与登录守卫
backend/src/main/java/com/teamsync/
  identity/               账号、会话、初始管理员
  project/                项目、成员访问、项目角色
  document/               资料版本模块边界
  workitem/               需求/任务/缺陷模块边界
  collaboration/          评论/通知/待办模块边界
  planning/               排期模块边界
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
- 每次受保护请求核对账号仍有效；账号被停用时清除其当前会话。
- 项目读取必须同时具备项目 ID 和当前登录用户范围。平台管理员可以创建项目，但不因管理员身份直接读取所有项目。
- 新项目的项目记录、创建者成员关系、MANAGER 角色和审计事件在同一事务中写入。
- 一个项目成员可有多个业务角色，角色值为 PRODUCT、DESIGN、DEVELOPMENT、TEST、MANAGER。
- 显式开发初始化在 development 模块中完成，为六个开发账号创建 TSDEV 项目与成员角色，不增加全局业务角色，也不放宽项目隔离。普通启动不执行该初始化。
- 子系统及授权表使用组合外键保证项目与子系统归属一致。子系统管理 API 和 UI 尚未实现。
- 账号密码使用 BCrypt；会话主体序列化不保存密码或密码哈希。
- 首次管理员只通过显式维护命令创建；仓库和迁移脚本没有默认账号密码。

## 数据库设计

基础迁移包括账号、初始化锁、项目、项目成员、项目角色、子系统、子系统成员、审计以及 Spring Session 表。应用生成字符串 UUID，避免依赖数据库自增语法或前端大整数精度。

PostgreSQL 将业务表放在 `teamsync` schema，将 Flyway 历史表放在 `teamsync_meta` schema。MySQL 使用一个业务 database，运行账号仅按业务表授权，不能写 `flyway_schema_history`。

数据库差异集中在 profile、JDBC 驱动和两套 Flyway 脚本中。账号和项目流程使用相同服务层、参数化 SQL 和集成测试。业务逻辑不依赖 PostgreSQL RLS、TimescaleDB 或数据库专有 JSON 查询。

默认应用启动不执行数据库迁移。`npm run db:migrate` 要求显式目标、迁移凭据与 `TEAMSYNC_ALLOW_MIGRATIONS=yes`，执行结束后退出，不启动 Web 服务。已发布迁移文件不可修改，新增变化以 V2、V3 等版本追加。

## 技术版本

前端锁定 Vue 3.5.43、Vite 8.3.1、TypeScript 5.9.3、Element Plus 2.14.6、Vue Router 5.3.1、Pinia 4.0.3。后端使用 Java 21、Spring Boot 4.1.1、MyBatis-Plus 3.5.17；Maven Wrapper 锁定 3.9.16。以 `package-lock.json` 和 Maven 依赖管理为实际构建依据。

数据库测试样例不构成产品唯一版本限制。本机已运行 PostgreSQL 16.15、MySQL 9.6.0 集成测试；CI 配置还覆盖 PostgreSQL 15.13、16.15 和 MySQL 8.4。尚未实际运行的版本不能标记为已验证。

## 后续工作

按需求顺序补齐成员与子系统管理、资料发布/版本、工作项/缺陷流转、通知与个人待办、排期和看板。文件存储、限流、密码重置和运维备份需要随相应业务阶段落实；本基础工程不代表生产上线验收已完成。

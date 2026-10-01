# TeamSync

合拍（TeamSync）是一款面向中小型研发团队的项目协作平台，连接产品、设计、研发与测试，围绕项目统一组织需求、原型、接口文档、任务、缺陷和排期，让信息同步、责任清晰、交付有序，让团队更合拍。让团队更合拍，让协作更顺畅。

## 一键运行

已经配置好本机 `.env` 并安装依赖后，在仓库根目录运行：

```bash
npm run dev
```

这一个命令会依次连接开发数据库、构建 Go 后端、执行增量迁移、初始化开发账号，然后启动后端和前端。看到“合拍已启动”后，打开 [http://127.0.0.1:5173](http://127.0.0.1:5173)；后端地址是 [http://127.0.0.1:8080](http://127.0.0.1:8080)。保持终端打开，按 **Ctrl+C** 会一起停止本次启动的前后端与 SSH 隧道。

首次使用新电脑时，需要 Node.js 24（24.15+）、Go 1.26+，然后完成一次配置：

```bash
npm ci
npm run dev:configure -- root@你的开发服务器
npm run dev
```

把主机替换为实际开发服务器，也可使用本机 SSH 别名，例如 `npm run dev:configure -- dev-server`。已配置密钥时会直接使用，无需输入服务器密码；如需认证，在自己的终端完成即可。配置工具读取此前建立的开发库配置；已有 `.env` 无需再次导入，只需将 `TEAMSYNC_DEV_SSH` 改为相应别名。手动使用 PostgreSQL / MySQL 的方法、端口调整与故障处理见 [详细启动指南](docs/running.md)。一键脚本支持 macOS / Linux，Windows 可使用 WSL。

## 开发账号

| 身份     | 用户名    | 密码     |
| -------- | --------- | -------- |
| 管理员   | `admin`   | `123456` |
| 开发     | `kaifa`   | `123456` |
| 测试     | `ceshi`   | `123456` |
| 产品     | `chanpin` | `123456` |
| UI       | `ui`      | `123456` |
| 项目经理 | `xiangmu` | `123456` |

首次一键运行会创建“TeamSync 开发项目”，将六个账号加入该项目并分配相应角色；只有 `admin` 是平台管理员。项目详情可看到当前账号的项目角色，其他项目仍按成员范围隔离。

登录页另有“立即注册”入口。新用户名仅支持 3—64 位字母或数字，密码至少 6 位，纯数字可用。自助注册的是普通账号；注册后需要项目经理或管理员加入项目，才能看到团队内容。

如果库里已有这些用户名，首次初始化会保留账号 ID，将这六个账号调整为上表配置；其他用户与既有项目数据保持不变。后续启动不会重置密码、重新启用账号或恢复已撤销的项目成员关系。

需要将这六个账号的密码重新设置为 `123456` 时，先停止一键服务，再运行：

```bash
npm run dev:reset-accounts
npm run dev
```

这些是开发环境账号。普通启动和正式部署不会自动创建它们；正式环境的初始管理员仍使用单独的 `account:bootstrap` 流程。

## 当前工程

前后端单仓：Vue 3 + TypeScript + Vite + Element Plus；Go + net/http + database/sql；PostgreSQL / MySQL 双数据库；兼容原 Flyway 历史的增量迁移；服务端数据库会话与 CSRF。

前四阶段已实现：账号、项目与权限；资料草稿及正式版本、讨论与通知；需求、任务和 BUG 工作流；人员每日容量、排期草案与正式发布、跨项目超载提示、项目优先级看板和任务状态看板。排期页面提供四周工时甘特图，可点击投入色块带入草案编辑。资料、项目说明和协作长文本已接入富文本；页面读取后端真实数据。

当前项目空间在左侧常驻多级项目树。平台管理员可从树标题创建顶层项目，项目经理可在具体节点旁创建子项目；弹窗会显示完整父级路径。创建时只需名称，编号按名称首字母自动生成。任务详情直接展示评论，主要项目和工作项状态使用颜色区分。

后端已迁移为 Go，现有 89 个 API。V8 在既有 V1—V7 基础上记录独立创建者，并归并旧 BUG 状态；账号和原有内容保留。原有 Java 业务场景已在隔离 PostgreSQL / MySQL 上对 Go 接口回归。当前构建、运行、备份恢复和增量升级入口均使用 Go；迁移验证与本机切换记录见 [Go 后端迁移](docs/go-backend-migration.md)。真实团队试用、异机备份和目标服务器持续负载测试仍需按实际环境验收。

管理员可在右上角切换产品、UI 设计、研发、测试、研发经理，或恢复“管理员 · 全部角色”。切换仅影响当前会话；显示别名为 `admin_product/admin_ui/admin_dev/admin_test/admin_manager`，继续使用原管理员账号登录。项目和受限子系统仍按已有授权访问。

项目、子项目和子系统显示创建者；创建者和平台管理员可在查看影响范围、输入对象名称后级联删除。子系统可进入独立工作空间，新建需求、任务与 BUG 自动归属当前子系统。新增需求无需验收标准；BUG 表单按标题、复现步骤、预期结果、实际结果排列，回归验证人默认本人，提供未修复、修复中、待测试、待部署、已关闭五种状态。

## 验证

```bash
npm run test:scripts
npm run verify:web
npm run verify:api
```

真实数据库集成验证、临时库工具和 CI 使用方式见 [开发文档](docs/development.md)。

## 文档

- [产品需求与目标架构](docs/product-requirements.md)
- [产品业务与操作体验梳理](docs/product-experience-review.md)
- [工程架构与模块边界](docs/architecture.md)
- [Go 后端迁移与验证](docs/go-backend-migration.md)
- [基础 API 契约](docs/api.md)
- [资料发布与研发协作 API](docs/document-collaboration.md)
- [需求、任务与 BUG](docs/work-items.md)
- [人员排期与容量](docs/scheduling.md)
- [项目与工作项看板](docs/boards.md)
- [部署与发布包](docs/deployment.md)
- [数据库与附件备份恢复](docs/backup-restore.md)
- [本机并发读取基线](docs/performance.md)
- [团队试用验收单](docs/team-trial.md)
- [数据库与权限](docs/database.md)
- [启动页面与服务](docs/running.md)
- [开发与验证](docs/development.md)
- [验证记录](docs/verification.md)

仓库不保存实际部署服务器地址、真实数据库密码、私钥或环境运维记录。开发账号的固定密码仅由显式开发初始化命令使用；一键运行要求 `.env` 中标记 `TEAMSYNC_ENVIRONMENT=development`，并通过本机地址或 SSH 隧道访问开发库。

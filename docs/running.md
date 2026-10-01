# 启动页面与后端服务

日常使用只需在 TeamSync 仓库根目录执行 `npm run dev`。应用在开发电脑运行，可通过 SSH 隧道访问开发数据库。

## 首次配置

需要 Node.js 24（24.15+）和 Go 1.26+。脚本支持 macOS / Linux；Windows 可使用 WSL。先安装依赖：

```bash
npm ci
```

### 使用此前建立的 PostgreSQL 开发库

```bash
npm run dev:configure -- root@你的开发服务器
```

工具通过 SCP 读取开发服务器 `/root/.config/teamsync/dev-database.env`，生成权限为 600 的本机 `.env`，并标记 `TEAMSYNC_ENVIRONMENT=development`。数据库密码不会打印，也不会进入 Git；临时下载文件会自动删除。

支持复用 `~/.ssh/config` 中的 Host 别名、用户名、端口和密钥，例如 `npm run dev:configure -- dev-server`。已配置密钥时直接登录；需要交互认证时在当前终端完成。已有 `.env` 时无需再运行配置命令；工具会保留已有文件。如果使用旧版生成的开发配置，只需补充一行 `TEAMSYNC_ENVIRONMENT=development`。

例如，本机已有 `ssh txy` 可直接登录开发服务器时，将 `.env` 中的连接目标设置为：

```dotenv
TEAMSYNC_DEV_SSH=txy
```

随后直接运行 `npm run dev`，配置导入和数据库隧道都会交给 OpenSSH 读取现有密钥配置，无需把私钥复制进项目，也不用重新填写数据库密码。换用其他电脑时，使用该电脑已配置的 SSH 别名即可。

### 使用其他本地或开发数据库

复制 `.env.example` 为 `.env`，填写开发库的运行账号和迁移账号。数据库和权限需先按 [数据库说明](./database.md) 准备好；一键脚本负责建表，不负责安装数据库服务或创建 database。

- PostgreSQL：`SPRING_PROFILES_ACTIVE=postgresql`，兼容旧配置的数据库 URL 使用 `jdbc:postgresql://127.0.0.1:端口/库名?currentSchema=teamsync`。
- MySQL：`SPRING_PROFILES_ACTIVE=mysql`，兼容旧配置的数据库 URL 示例见 `.env.example`。
- 直接连接本机数据库：将 `TEAMSYNC_DEV_SSH` 留空。
- 通过脚本建立隧道：填写 `TEAMSYNC_DEV_SSH`、本地转发端口、服务器数据库端口；兼容旧配置的数据库 URL 中的端口必须与本地转发端口一致。

一键开发命令只接受 `TEAMSYNC_ENVIRONMENT=development`，数据库连接地址须为 `127.0.0.1` 或 `localhost`。普通应用启动不要求这个开发标记。

## 一键启动与停止

```bash
npm run dev
```

脚本会检查端口，再依次完成：SSH 连接（有配置时）→ Go 构建 → 增量迁移与历史校验 → 开发账号初始化 → Go 后端启动及健康检查 → 前端启动。已有迁移不会重复执行。

看到“合拍已启动”后访问：

- 页面：[http://127.0.0.1:5173](http://127.0.0.1:5173)
- 后端：[http://127.0.0.1:8080](http://127.0.0.1:8080)
- 健康检查：[http://127.0.0.1:8080/actuator/health](http://127.0.0.1:8080/actuator/health)

当前终端保持打开。按 **Ctrl+C** 一起停止本次启动的前端、后端、隧道；任一服务失败也会清理本次启动的其他进程。脚本不会结束已存在的服务或数据库实例。

## 登录账号与角色

六个用户名为 `admin`、`kaifa`、`ceshi`、`chanpin`、`ui`、`xiangmu`，初始密码均为 `123456`；完整对应关系见 [README](../README.md#开发账号)。不用到 `.env` 中查找网页登录密码。

首次初始化会创建真实的“TeamSync 开发项目”（标识 `TSDEV`）以及对应成员角色。已有同名账号会保留 ID，调整密码、显示名、启用状态和平台管理员标记；只修改这六个指定账号。`admin` 是平台管理员和此项目的经理，`xiangmu` 是此项目的经理，其余账号各有对应项目角色。普通成员目前可以查看此项目；创建其他项目仅对平台管理员开放。

初始化与初始项目创建在同一个事务内完成。如果已有其他项目占用 `TSDEV` 标识，命令会报错并回滚，保留原数据。固定初始项目是开发初始化完成的标记，请保留它；后续启动不会覆盖账号或成员设置。

需要恢复六个开发账号的密码时，停止一键服务后运行：

```bash
npm run dev:reset-accounts
```

该命令完成后自动退出。已经初始化时，仅重置这六个账号的密码，保留 ID、角色和启用状态；首次使用则完成开发初始化。其他账号不会被修改。只想准备账号而不启动页面时，也可使用 `npm run dev:accounts`。

开发初始化通过 `TEAMSYNC_ENVIRONMENT=development` 标记与独立的 `dev-accounts` 维护命令执行。正式部署不执行这些开发命令；原 `account:bootstrap` 的独立管理员初始化规则保留，详见 [开发文档](./development.md)。

## 端口与手动启动

在 `.env` 中修改 `TEAMSYNC_PORT`（后端，默认 8080）和 `TEAMSYNC_WEB_PORT`（前端，默认 5173）。一键启动会自动对齐前端代理，不必再改前端文件。

数据库隧道已由自己单独建立时，可执行：

```bash
npm run dev -- --no-tunnel
```

此时脚本使用 兼容旧配置的数据库 URL 指定的本机连接，退出时保留外部隧道。没有该参数时，遇到已有隧道端口占用会停止，避免连接到不确定的转发目标。

也保留三个独立命令，方便排查或分别调试；这三条不会自动迁移或初始化开发账号：

```bash
npm run dev:tunnel
npm run dev:api
npm run dev:web
```

分别运行在不同终端。手动启动前端时，若后端端口不是 8080，可在 `frontend/.env.local` 设置 `TEAMSYNC_API_PROXY=http://127.0.0.1:实际端口`。

## 常见情况

- `.env 已存在`：已有配置直接使用，无需反复导入。
- 环境标记缺失：确认文件指向开发库后，在 `.env` 中补上 `TEAMSYNC_ENVIRONMENT=development`。
- SSH 认证失败：先在自己的终端执行 `ssh 别名` 验证连接；脚本复用相同的 SSH 配置和密钥，检查别名、用户名及密钥是否可用。
- 端口占用：先关闭自己此前启动的服务，或者修改端口；脚本不会替你结束不明进程。
- 迁移失败：检查开发库连接、迁移账号和 schema 权限；失败时不会继续启动页面。
- 开发账号密码不符：后续启动会保留已有修改；按上文运行 `dev:reset-accounts`。
- 未安装依赖：在仓库根目录执行 `npm ci`。
- Go 未就绪：`scripts/go.sh` 优先使用项目 `.tools/go/bin/go`，否则使用 PATH 中的 Go 1.26+。构建缓存默认写入项目 `.tools`，不修改全局 SDK。

当前本地代码可使用账号与项目管理、资料协作、需求/任务/BUG、人员排期及项目/任务看板。一键开发命令会按实际版本显式执行到 V7 的增量迁移；不要用开发启动命令操作生产库。附件默认落在仓库工作目录的 `.runtime/attachments`；持久运行时设置 `TEAMSYNC_FILE_DIR` 为私有绝对路径并核对写权限。服务器使用[发布部署流程](./deployment.md)，不使用 Vite 开发服务。

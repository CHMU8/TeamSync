# 开发与验证

## 环境

需要 Node.js 24（24.15+）和 Go 1.26+。本机 Go SDK 为 1.27.1；`scripts/go.sh` 优先使用项目 `.tools/go/bin/go`，否则使用 PATH 中的 Go。依赖由 `backend/go.mod` 和 `backend/go.sum` 固定。后端构建与运行不需要 Java、Maven 或 JRE。

`.tools`、`.runtime`、node_modules、构建产物及 `.env` 均不进入 Git。Go 构建缓存默认写入项目 `.tools`；实际服务器地址和凭据不进入仓库。

## 安装与运行

```bash
npm ci
cp .env.example .env
npm run dev
```

填写 `.env` 后，日常开发使用 `npm run dev`，自动处理可选 SSH 隧道、Go 构建、增量迁移、开发账号和前后端启动。已有本机数据库可将 `TEAMSYNC_DEV_SSH` 留空。运行说明见 [启动指南](./running.md)。

独立启动命令 `npm run dev:api` 构建并运行 Go 服务，`npm run dev:web` 启动 Vite。独立启动不会自动迁移或初始化开发账号。初始化真实管理员时，填写 `TEAMSYNC_BOOTSTRAP_*` 后显式执行 `npm run account:bootstrap`；非空账号库保持原样。

浏览器兼容性验收需覆盖内网 HTTP，不能只验证 localhost。任务与请求编号统一使用 `shared/uuid.ts`：优先调用原生 `crypto.randomUUID()`，不可用时用 `crypto.getRandomValues()` 生成 UUID v4。不要在页面初始化、反馈或计划保存中直接调用仅安全上下文提供的 `randomUUID()`，也不要使用弱随机数替代。回归检查包括 HTTP 环境下打开详情、切换任务后反馈编号更新，以及计划保存失败时沿用原编号重试。

保留 `SPRING_PROFILES_ACTIVE=postgresql/mysql` 和 JDBC 形式 URL 是为了兼容既有 `.env`。Go 会转换为对应驱动 DSN，运行时不依赖 Spring。`TEAMSYNC_WEB_DIR` 非空时，同一个 Go 进程提供构建后的 Vue 页面和 API。

## 日常验证

```bash
npm run test:scripts
npm run verify:web
npm run verify:api
npm run test:ops
```

`verify:api` 执行 Go vet、启用 race detector 的测试和原生构建。没有设置隔离测试数据库时，真实数据库业务套件会明确跳过，不能据此宣称数据库回归已经通过。

## PostgreSQL 与 MySQL 业务测试

只能使用回环地址的 `teamsync_test_*` 空数据库。设置以下环境变量后运行 Go 测试：

```bash
TEAMSYNC_TEST_DATABASE=postgresql \
TEAMSYNC_TEST_DB_URL='jdbc:postgresql://127.0.0.1:端口/teamsync_test_local?currentSchema=teamsync' \
TEAMSYNC_TEST_DB_USERNAME=临时测试账号 \
TEAMSYNC_TEST_DB_PASSWORD=临时测试密码 \
./scripts/go.sh test -race -count=1 ./...
```

不得将真实开发或生产业务数据库用于测试。测试会先执行 V1—V7 迁移，验证普通启动没有创建账号，再在隔离库中测试登录、CSRF、账号、项目树、五种角色、子系统权限、资料版本与评论、附件、需求/任务/Bug、依赖、通知、容量、排期和看板。

本机已有数据库二进制时，使用自动创建与清理临时实例的工具：

```bash
python3 scripts/verify-local-databases.py --database all \
  --postgres-bin /path/to/postgresql/bin \
  --postgres-client-bin /path/to/postgresql-client/bin \
  --mysql-bin /path/to/mysql/bin
```

工具使用随机本地端口、独立临时目录和 Go 原生测试；仅停止自己创建的测试服务器。`--keep-until-enter` 可保留临时库用于界面检查。

加 `--recovery` 会验证数据库及附件备份恢复、受限运行账号、同源页面、固定资料版本、评论和附件下载，并执行 Go 的 V4→V7 带数据升级。`--performance` 追加短时读取负载检查；必须与 `--recovery` 同用。

## 构建产物与运行边界

```bash
npm run build:api
.runtime/go/teamsync version
.runtime/go/teamsync health
```

后端 CLI 提供 `serve`、`migrate`、`bootstrap`、`dev-accounts`、`health`、`version`。迁移命令要求显式设置 `TEAMSYNC_ALLOW_MIGRATIONS=yes`；普通服务启动默认不迁移、不创建账号。历史迁移校验和不一致时会停止，不自动覆盖或修复记录。

构建发布包使用 `npm run release:package`，默认生成 Linux amd64 原生程序。其他架构通过 `--target-os` 和 `--target-arch` 明确选择。容器构建、目标服务器部署与团队试用各自需要实际环境验证，不能由本机测试代替。

## Skill 与用户 CLI

`teamsync skill` / `teamsync work` 在加载数据库配置前路由至 HTTP 客户端，使用 `TEAMSYNC_URL` 和 `TEAMSYNC_AI_TOKEN`。调试与验证仅使用隔离实例和临时目录，不把共享 Skill、候选业务输入或测试令牌写入生产。V14 后端需要与对应前端一起部署；远端服务切换仍需批准。命令、结构及限制见 [Skill 库](skills.md)。

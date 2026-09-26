# 开发与验证

## 环境

需要 Node.js 24（24.15+）（本仓库 .nvmrc 为 24.18.1）和 Java 21+。Maven Wrapper 已包含在仓库。`scripts/maven.sh` 优先使用本项目 `.tools/jdk-21` 中的独立 JDK，否则使用 JAVA_HOME 或 macOS 已注册的 Java 21；不会修改全局 Java。

`.tools`、`.runtime`、node_modules、构建产物及 `.env` 均不进入 Git。服务器地址、真实密码和运维记录留在仓库外。

## 安装与运行

日常开发推荐 `npm run dev`，自动处理隧道、增量迁移、六个开发账号与前后端启动，详见 [启动页面与服务](./running.md)。开发账号的初始密码均为 `123456`。下面保留不使用开发账号的通用手动配置方式。

```bash
npm ci
cp .env.example .env
```

填写 `.env` 后，按 `database.md` 显式执行迁移。配置是数据文件，由 Node 自带的 env 文件加载器读取，不作为 shell 脚本执行。

通用管理员初始化（独立于六个开发账号）：填写 TEAMSYNC_BOOTSTRAP_USERNAME、TEAMSYNC_BOOTSTRAP_PASSWORD、TEAMSYNC_BOOTSTRAP_DISPLAY_NAME 后执行：

```bash
npm run account:bootstrap
```

用户名为 3—64 位小写字母、数字、点、下划线或短横线（首位字母或数字）；密码至少 12 个字符且 UTF-8 编码不超过 72 字节。只在用户表为空时创建首个管理员，不覆盖既有账号。完成后从本地配置移除初始化密码。

分别启动后端与前端：

```bash
npm run dev:api
npm run dev:web
```

后端默认 127.0.0.1:8080，前端默认 127.0.0.1:5173。前端通过开发代理访问后端，默认不跨域，也没有硬编码服务器地址。数据库不可用时不会回退到演示数据。

## 验证命令

```bash
npm run test:scripts
python3 -m unittest discover -s scripts -p 'test_ops.py' -v
npm run verify:web
./scripts/maven.sh -B verify
```

真实双库测试可使用 Docker/CI 服务，或本机独立数据库二进制。分别提供 TEAMSYNC_TEST_DATABASE、TEAMSYNC_TEST_DB_URL、TEAMSYNC_TEST_DB_USERNAME、TEAMSYNC_TEST_DB_PASSWORD 后执行：

```bash
./scripts/maven.sh -B -Pintegration test-compile failsafe:integration-test failsafe:verify
```

必须使用本机 teamsync_test_* 空库。不得把开发/生产业务数据库用于集成测试。

本机已有 PostgreSQL 与 MySQL 二进制时，也可以运行自动建立、测试、清理临时实例的工具：

```bash
python3 scripts/verify-local-databases.py --postgres-bin /path/to/postgresql/bin --mysql-bin /path/to/mysql/bin
```

该工具使用随机本地端口与独立临时目录，只结束自己创建的数据库进程。`--keep-until-enter` 可在测试后保留临时库用于界面检查，按 Enter 后清理。

加 `--recovery --performance` 会保存隔离测试附件、备份数据库及文件、恢复到另一个空库，以受限运行账号启动发布模式并执行 HTTP 和性能检查，同时验证 V4 带数据升级到 V6。需要 `psql/pg_dump/pg_restore` 或 MySQL 对应工具；可用 `--postgres-client-bin` 指定客户端目录。不要将这些参数用于真实业务库。详细流程见 [备份恢复](./backup-restore.md) 和 [性能基线](./performance.md)。

## 基础工程边界

当前可验证登录、账号与项目权限、资料发布和讨论、需求/任务/BUG 流转、固定资料引用、证据附件、通知、人员容量、正式排期与看板。附件存储需设置私有持久目录；测试使用独立临时目录。部署、备份恢复及团队试用还需在实际目标环境执行。

原生 `standalone` 发布运行模式已在两库恢复演练中启动验证。容器配方已补齐持久化、非 root 用户、资源限制和健康检查，但本机未安装 Docker，镜像构建和容器启动仍待有 Docker 的环境验证。容器内的 localhost 与宿主机不同，部署前需要按目标环境配置数据库连接与 HTTPS。

Windows 开发者可在 backend 目录使用 `mvnw.cmd` 执行同样的 Maven 目标，并通过系统或 IDE 配置环境变量；当前 `scripts/*.sh` 面向 macOS/Linux。

# 开发环境部署与发布包

第五阶段新增独立发布包、运行健康检查、附件持久化和服务器部署流程。当前可在本机使用真实数据库验证 同源发布运行模式；开发服务器部署必须另有实际成功记录，不能用本地构建通过代替。

## 构建与检查发布包

在 Git 工作区干净且 Node.js 24、Go 1.26+ 就绪时执行：

```bash
npm run release:package
```

工具会运行前端检查/测试/构建及 Go 检查/测试/构建，将 Go 可执行文件、Vue 静态文件、原生健康检查、部署配置与运维工具复制到 `.runtime/releases/teamsync-提交号/`，同时生成压缩包、SHA-256 和 `release.json`。发布包不包含本机 `.env`、密钥、真实凭据、附件或数据库内容。`--allow-dirty` 只用于本地检查，部署工具会拒绝这种包。

解压自己的发布包后核验：

```bash
python3 scripts/verify-release.py /srv/teamsync/incoming/teamsync-提交号
```

校验会拒绝修改过的文件、额外文件、符号链接和不匹配的发布标签。发布目录保持不可变，日志、配置、备份和附件存放在目录外。

## 原生开发服务器部署

此路径适用于已准备独立 PostgreSQL 实例的 Linux 开发服务器。使用一个 Go 原生进程同时提供 API 和构建后的前端，不需要服务器安装 Node.js，也不使用 Vite 开发服务。默认只监听 `127.0.0.1:18088`，通过 SSH 隧道进行首轮验收。

1. 准备专用目录 `/srv/teamsync` 和 root 专有配置目录 `/etc/teamsync`。
2. 参照 `infra/server-deploy.example.json` 和 `infra/ops.example.json` 创建真实配置，文件权限为 `0600`。从服务器已有受限数据库配置复制凭据，不把密码写入命令参数或聊天。
3. 部署配置的运行账号与迁移账号分别填写；备份配置须指向同一个库及 `/srv/teamsync/shared/files`。构建目标须匹配服务器架构；默认发布包为 Linux amd64，可用 `--target-arch arm64` 构建 ARM 服务器包。服务器无需安装 Java 或 Go SDK。
4. 检查后执行部署：

```bash
python3 scripts/deploy-release.py check \
  --config /etc/teamsync/deploy.json \
  --release /srv/teamsync/incoming/teamsync-提交号

python3 scripts/deploy-release.py activate \
  --config /etc/teamsync/deploy.json \
  --release /srv/teamsync/incoming/teamsync-提交号
```

`check` 会在停止服务前拒绝缺失迁移凭据、迁移与运行账号相同、或初始化语句不合法的配置。`activate` 仅接受明确标记 `development` 的配置。它创建或复用专属系统用户，停止本应用、保存迁移前数据库与附件备份、执行增量迁移、配置运行账号权限、切换 `current` 链接，再启动 systemd 服务并检查就绪状态。它不会自动初始化六个短密码开发账号。迁移凭据不会放进长期运行服务的环境。

如果目标库尚无账号，在部署配置中补充 `bootstrap` 对象的 `TEAMSYNC_BOOTSTRAP_USERNAME`、`TEAMSYNC_BOOTSTRAP_PASSWORD`、`TEAMSYNC_BOOTSTRAP_DISPLAY_NAME`，再显式执行 `deploy-release.py bootstrap`，参数与上例一致。密码须满足现有强密码规则；已有账号库会拒绝重复初始化。完成后移除配置中的初始化密码。

从开发电脑访问：

```bash
ssh -N -L 127.0.0.1:18088:127.0.0.1:18088 dev-server
```

浏览器打开 `http://127.0.0.1:18088`。团队共享的内网或 HTTPS 入口需要使用实际确认的域名/网关配置；在入口确定前保持回环监听。

如需直接用公网 IP 试用，仍保持应用只监听回环地址，并在 Nginx 为该 IP 配置 HTTPS 反向代理及 HTTP 到 HTTPS 的跳转。证书须包含 IP 地址并配置自动续期；IP 证书可能只有约 6 天有效期，见 [Let's Encrypt 的 IP 证书说明](https://letsencrypt.org/2026/03/11/shorter-certs-certbot/)。代理需要为 `TEAMSYNC_SESSION` 设置 `Secure`、`HttpOnly` 和 `SameSite=Lax`；不要把应用的明文 HTTP 端口直接开放到公网。入口配置完成后，用浏览器和实际账号验收登录、资料发布、附件及权限隔离。

## 容器部署配方

发布包中的 `compose.yml` 使用已构建的 Go 可执行文件和静态文件，只构建运行镜像；源码仓库的同名文件则会在镜像内构建源码。两者都要求显式配置数据库和已存在的附件目录。示例配置在 `infra/deploy.env.example`。

前端 Nginx 已将 `/mcp` 转发到后端，并关闭该入口的代理缓冲。MCP 请求上限为 28 MiB，以容纳 20 MiB 附件的 Base64 和 JSON 开销；升级时同步更新旧网关的 1 MiB 限制。经独立 HTTPS 网关访问时，在运行配置中设置 `TEAMSYNC_PUBLIC_URL` 为用户看到的站点根地址；Compose 和原生部署配置都支持此字段。该字段不会自动配置网关、证书或公网监听。MCP 令牌及客户端接入见 [AI 连接与 MCP](ai-mcp.md)。

```bash
install -d -m 0700 -o 10001 -g 10001 /srv/teamsync/shared/files
docker compose --env-file /etc/teamsync/compose.env config --quiet
docker compose --env-file /etc/teamsync/compose.env build
docker compose --env-file /etc/teamsync/compose.env --profile maintenance run --rm migrate
docker compose --env-file /etc/teamsync/compose.env up -d --wait --wait-timeout 120
```

运行容器没有迁移凭据，前后端使用非 root 用户、只读根文件系统、资源限制、日志滚动和健康检查。附件挂载使用 `create_host_path: false`，目录缺失或权限错误时启动失败。后端就绪检查同时检查数据库和附件目录；前端只公开站点、API 和简要就绪结果。

容器的 `127.0.0.1` 是容器自身。数据库只监听宿主机回环地址时，应使用上述原生部署流程，或在明确确认的网络方案中调整连接；不能为了套用配方直接开放数据库公网监听。MySQL 的 Compose 部署沿用两库配置，运行账号按 `docs/database.md` 对业务表逐表授权。

## 运行检查与失败处理

```bash
systemctl status teamsync --no-pager
curl --fail http://127.0.0.1:18088/actuator/health/readiness
journalctl -u teamsync -n 100 --no-pager
```

原生部署的附件位于 `shared/files`，历史发布位于 `releases`，操作日志和迁移前备份分别位于 `logs`、`backups`。备份应再复制到独立存储；同机备份不覆盖整机损坏。

部署失败会停止应用并保留备份和私有日志；已有 `current` 链接恢复到前一版本，但数据库不会自动降级。按照[备份恢复流程](./backup-restore.md)恢复到独立空库，核验后切换连接并启动对应的应用版本。不要直接覆盖现有数据库或把旧应用启动成功当成数据库回退完成。

## GitLab 可选运行配置

V16 新增代码关联与持久化同步任务，V17 支持直接填写 Git 远程地址和稍后启用同步。迁移后授予 `ts_code_link_event` SELECT/INSERT 只追加权限。管理员可直接在项目页面添加 HTTPS／SSH 仓库地址；填写访问令牌时自动识别 GitLab 数字 ID，并在 `TEAMSYNC_FILE_DIR/.keys/gitlab-token.key` 生成私有持久密钥。此目录必须可写、持久挂载，并纳入备份。

`TEAMSYNC_GITLAB_BASE_URLS` 可选，用于进一步限制允许的实例；`TEAMSYNC_GITLAB_TOKEN_KEY` 可选，用于沿用已有的 32 字节 Base64 密钥。两项为空不再阻止页面配置。已有密钥不能随意替换；管理员的读写 MCP 连接可按网页相同权限管理仓库配置，新 Webhook 密钥仅在首次响应返回。部署包包含 [接入说明](git-code-links.md)。

# 数据库与附件备份恢复

`scripts/ops.py` 将数据库、附件归档、数据库内容指纹、附件大小和 SHA-256 保存为同一份备份。备份只适用于同类数据库恢复；PostgreSQL 与 MySQL 之间的数据迁移不在此命令范围。

GitLab 默认生成的凭据密钥位于持久文件目录 `.keys/gitlab-token.key`，会随完整目录归档并按 0600 权限恢复；不能只恢复数据库或只复制可见附件。若设置了 `TEAMSYNC_GITLAB_TOKEN_KEY`，还需恢复相同的私有环境配置，不能生成新值代替旧密钥。

## 准备

需要 Python 3.10+ 和对应数据库客户端：PostgreSQL 的 `psql/pg_dump/pg_restore`，或 MySQL 的 `mysql/mysqldump`。PostgreSQL 客户端版本不能低于服务端主版本。工具使用临时 `0600` 认证文件，不把数据库口令放进进程参数或输出。

将 `infra/ops.example.json` 复制到服务器专有目录，填入实际的独立数据库、迁移/备份账号和附件目录，并执行 `chmod 600 配置文件`。PostgreSQL 可用 `role` 切换至数据库所有者。MySQL 不使用该字段，`binDirectory` 指向 MySQL 工具目录。恢复配置必须改为已经准备好的另一个空库和新的空附件目录，不能直接使用源配置。

## 备份

先停止所有连接该库的 TeamSync 实例，包括本地开发电脑通过隧道运行的服务。`--offline` 表示操作者已完成停写；工具还会检查当前可见连接，并比较备份前后的数据库与附件指纹。MySQL 连接检查受账号 PROCESS 权限限制，所以不能只依赖这个检查代替停写。

```bash
systemctl stop teamsync
python3 scripts/ops.py backup \
  --config /etc/teamsync/ops.json \
  --destination /var/backups/teamsync/20260926-第一次发布 \
  --offline
python3 scripts/ops.py verify --backup /var/backups/teamsync/20260926-第一次发布
systemctl start teamsync
```

使用 Compose 时，以对应环境文件执行 `docker compose stop backend` 和 `docker compose start backend`。备份目录不可复用或覆盖；失败目录带 `.partial-*` 和 `FAILED` 标记，恢复工具拒绝使用。请将通过校验的备份复制至已确认的独立存储，并在复制后重新运行 `verify`。

## 恢复

先由数据库管理员建立独立空库及所有者/运行账号权限，准备另一个空附件目录，并在 `restore.json` 中填写目标。工具会拒绝源库、任何已有业务表的目标库、非空附件目录、路径穿越、符号链接或哈希不符的归档。

```bash
python3 scripts/ops.py restore \
  --config /etc/teamsync/restore.json \
  --backup /var/backups/teamsync/20260926-第一次发布 \
  --offline
python3 scripts/ops.py inspect --config /etc/teamsync/restore.json
```

恢复后会核对所有业务表的行数和内容指纹，以及每个附件绑定的实际文件大小和 SHA-256。旧登录会话会被清除，成员需重新登录。PostgreSQL dump 不携带角色和授权，恢复目标应按部署文档重新配置运行账号；MySQL 同样使用事先建立的数据库用户授权。

恢复到空库期间如果失败，保留目标库、目录和备份供检查，改用新的空目标重试；工具不会删除失败目标。通过校验后再将运行服务指向恢复库和恢复附件目录，启动与数据库迁移版本匹配的应用，并逐项确认：登录、正式资料版本、评论、附件下载、工作项、排期和权限隔离。

## 自动演练

```bash
python3 scripts/verify-local-databases.py --database all --recovery --performance
```

脚本只接受本机 `teamsync_test_*` 隔离实例，完成业务回归、数据库与附件备份、恢复到另一个空库、限制运行账号权限、启动恢复后的正式运行模式、核对 HTTP 业务流，再执行 V4 带数据升级演练。可加 `--postgres-client-bin /path/to/bin` 指定 PostgreSQL 客户端。报告保存在被 Git 忽略的 `.runtime/verification/{postgresql,mysql}/`。

本地演练证明工具和该组数据的恢复链路；服务器上的实际恢复时长、跨机备份、保留期限、RPO/RTO 和值班责任仍须结合目标环境确认。

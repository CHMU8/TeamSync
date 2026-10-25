#!/usr/bin/env python3
"""Install a verified standalone TeamSync release on an explicitly marked development server."""
import argparse
from datetime import datetime, timezone
import importlib.util
import json
import os
from pathlib import Path
import platform
import pwd
import re
import shutil
import socket
import stat
import subprocess
import sys
import time
import urllib.request
import urllib.parse
import uuid

sys.dont_write_bytecode = True
import ops

spec = importlib.util.spec_from_file_location('verify_release', Path(__file__).with_name('verify-release.py'))
release_module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(release_module)
RUNTIME_KEYS = {'SPRING_PROFILES_ACTIVE', 'TEAMSYNC_DB_URL', 'TEAMSYNC_DB_USERNAME',
                'TEAMSYNC_DB_PASSWORD', 'TEAMSYNC_DB_POOL_SIZE', 'TEAMSYNC_SECURE_COOKIE',
                'TEAMSYNC_PUBLIC_URL', 'TEAMSYNC_GITLAB_BASE_URLS', 'TEAMSYNC_GITLAB_TOKEN_KEY'}


def load_config(path):
    file = Path(path)
    if file.is_symlink() or stat.S_IMODE(file.stat().st_mode) & 0o077:
        raise ValueError('部署配置须为 0600 普通文件')
    config = json.loads(file.read_text())
    if config.get('environment') != 'development':
        raise ValueError('此部署命令仅接受显式 development 目标')
    if not re.fullmatch(r'teamsync(?:-[a-z0-9-]+)?', config.get('serviceName', '')):
        raise ValueError('服务名须为 teamsync 或 teamsync-*')
    if not re.fullmatch(r'teamsync(?:-[a-z0-9-]+)?', config.get('serviceUser', '')):
        raise ValueError('必须使用 TeamSync 专属系统用户')
    root = Path(config.get('rootDirectory', ''))
    if not root.is_absolute() or len(root.parts) < 3 or not re.fullmatch(r'/[A-Za-z0-9/_-]+', str(root)) or root.is_symlink():
        raise ValueError('部署目录须为专用绝对路径，例如 /srv/teamsync')
    runtime = config.get('runtime', {})
    if set(runtime) - RUNTIME_KEYS or runtime.get('SPRING_PROFILES_ACTIVE') != 'postgresql':
        raise ValueError('此原生开发服务器部署入口仅使用 PostgreSQL；MySQL 部署使用 Compose 配方')
    for key in ('TEAMSYNC_DB_URL', 'TEAMSYNC_DB_USERNAME', 'TEAMSYNC_DB_PASSWORD'):
        if not runtime.get(key):
            raise ValueError('缺少运行配置: ' + key)
    migration = config.get('migration', {})
    if set(migration) - {'TEAMSYNC_MIGRATION_USERNAME', 'TEAMSYNC_MIGRATION_PASSWORD', 'TEAMSYNC_MIGRATION_INIT_SQL'}:
        raise ValueError('迁移配置只接受独立迁移凭据及初始化语句')
    if not migration.get('TEAMSYNC_MIGRATION_USERNAME') or not migration.get('TEAMSYNC_MIGRATION_PASSWORD'):
        raise ValueError('部署检查要求完整的独立迁移凭据')
    if migration['TEAMSYNC_MIGRATION_USERNAME'] == runtime['TEAMSYNC_DB_USERNAME']:
        raise ValueError('迁移账号必须与运行账号不同')
    init_sql = migration.get('TEAMSYNC_MIGRATION_INIT_SQL', 'SET ROLE teamsync_owner')
    if not re.fullmatch(r'(?:SELECT 1|SET ROLE [A-Za-z_][A-Za-z0-9_]*)', init_sql, flags=re.IGNORECASE):
        raise ValueError('迁移初始化语句只能是单条 SET ROLE 或 SELECT 1')
    if set(config.get('bootstrap', {})) - {'TEAMSYNC_BOOTSTRAP_USERNAME', 'TEAMSYNC_BOOTSTRAP_PASSWORD', 'TEAMSYNC_BOOTSTRAP_DISPLAY_NAME'}:
        raise ValueError('bootstrap 配置字段不正确')
    for value in list(runtime.values()) + list(config.get('migration', {}).values()) + list(config.get('bootstrap', {}).values()):
        if not isinstance(value, str) or any(c in value for c in '\r\n\0'):
            raise ValueError('环境配置只接受单行字符串')
    if runtime.get('TEAMSYNC_PUBLIC_URL'):
        try:
            public = urllib.parse.urlsplit(runtime['TEAMSYNC_PUBLIC_URL'].rstrip('/'))
            valid = (not any(character.isspace() for character in runtime['TEAMSYNC_PUBLIC_URL'])
                     and public.scheme in ('http', 'https') and public.hostname and public.username is None
                     and not public.path and not public.query and not public.fragment)
            public.port  # Validate a supplied port before stopping a running service.
        except ValueError:
            valid = False
        if not valid:
            raise ValueError('TEAMSYNC_PUBLIC_URL 必须是不含路径、凭据和查询参数的 HTTP/HTTPS 站点地址')
    if runtime.get('TEAMSYNC_SECURE_COOKIE', 'false') != 'false':
        raise ValueError('本开发部署入口固定使用回环 HTTP，Secure Cookie 应为 false；HTTPS 入口需独立配置')
    if not isinstance(config.get('port'), int) or not 1024 <= config['port'] <= 65535:
        raise ValueError('应用端口不正确')
    backup_config = ops.read_config(config['backupConfigFile'])
    if not runtime['TEAMSYNC_DB_URL'].startswith('jdbc:'):
        raise ValueError('运行数据库须使用明确 JDBC 地址')
    database_url = urllib.parse.urlparse(runtime['TEAMSYNC_DB_URL'][5:])
    if (database_url.scheme != backup_config['vendor'] or database_url.hostname not in ('127.0.0.1', 'localhost')
            or backup_config['host'] not in ('127.0.0.1', 'localhost')
            or database_url.port != backup_config['port'] or database_url.path[1:] != backup_config['database']):
        raise ValueError('原生开发部署要求运行连接与备份指向同一个回环数据库')
    if backup_config['filesDirectory'] != str((root / 'shared/files').resolve()):
        raise ValueError('备份和部署必须使用同一附件目录')
    return config, backup_config


def run(command, **options):
    result = subprocess.run(command, check=False, **options)
    if result.returncode:
        raise RuntimeError(Path(command[0]).name + ' 失败，退出码 ' + str(result.returncode))
    return result


def runtime_env(config):
    root = Path(config['rootDirectory'])
    return dict(config['runtime'], TEAMSYNC_BIND_ADDRESS='127.0.0.1', TEAMSYNC_PORT=str(config['port']),
                TEAMSYNC_FILE_DIR=str(root / 'shared/files'), TEAMSYNC_WEB_DIR=str(root / 'current/frontend'),
                TEAMSYNC_MIGRATE='false', TEAMSYNC_BOOTSTRAP_ENABLED='false')


def grants(config, backup_config):
    user = config['runtime']['TEAMSYNC_DB_USERNAME']
    vendor = backup_config['vendor']
    immutable = {'ts_document_version', 'ts_schedule_version', 'ts_schedule_allocation',
                 'ts_audit_event', 'ts_account_audit', 'ts_work_event', 'ts_release_publication',
                 'ts_ai_mutation', 'ts_ai_audit_event', 'ts_skill_work_receipt', 'ts_code_link_event',
                 'ts_project_join_event'}
    with ops.Database(backup_config) as database:
        if vendor == 'postgresql':
            role = ops.identifier(user, vendor)
            sql = f'GRANT USAGE ON SCHEMA teamsync TO {role}; GRANT SELECT,INSERT,UPDATE,DELETE ON ALL TABLES IN SCHEMA teamsync TO {role}; '
            for table in immutable:
                sql += f'REVOKE UPDATE,DELETE ON teamsync.{table} FROM {role}; '
            sql += f'REVOKE INSERT,DELETE ON teamsync.ts_work_number_counter FROM {role}; '
            sql += f'REVOKE UPDATE,DELETE ON teamsync.ts_skill_version FROM {role}; GRANT UPDATE(withdrawn) ON teamsync.ts_skill_version TO {role}; '
            sql += f'REVOKE ALL ON SCHEMA teamsync_meta FROM {role}; REVOKE ALL ON ALL TABLES IN SCHEMA teamsync_meta FROM {role}'
            database.query(sql)
        else:
            # MySQL grants depend on the account's host pattern; require preconfigured privileges.
            raise ValueError('MySQL 请先按部署文档配置运行账号授权；此自动部署路径当前用于 PostgreSQL 开发服务器')


def maintenance(config, release, mode, log):
    env = dict(os.environ)
    for key in list(env):
        if key.startswith(('TEAMSYNC_', 'SPRING_')):
            env.pop(key)
    env.update(runtime_env(config))
    env['TEAMSYNC_WEB_DIR'] = str(release / 'frontend')
    env.update(config.get('migration', {}) if mode == 'migrate' else config.get('bootstrap', {}))
    if mode == 'migrate':
        if not env.get('TEAMSYNC_MIGRATION_USERNAME') or not env.get('TEAMSYNC_MIGRATION_PASSWORD'):
            raise ValueError('缺少独立迁移凭据')
        env['TEAMSYNC_ALLOW_MIGRATIONS'] = 'yes'
        arguments = ['migrate']
    else:
        if not env.get('TEAMSYNC_BOOTSTRAP_USERNAME') or not env.get('TEAMSYNC_BOOTSTRAP_PASSWORD'):
            raise ValueError('bootstrap 配置须提供真实管理员账号及强密码')
        arguments = ['bootstrap']
    with log.open('ab') as output:
        run(['runuser', '-u', config['serviceUser'], '--', str(release / 'backend/teamsync'), *arguments], env=env, cwd=release,
            stdout=output, stderr=subprocess.STDOUT)


def activate(config, backup_config, source, manifest):
    if platform.system() != 'Linux' or os.geteuid() != 0:
        raise ValueError('应用部署需要在目标 Linux 开发服务器以 root 执行')
    architecture = {'x86_64': 'amd64', 'aarch64': 'arm64'}.get(platform.machine())
    if manifest.get('backendRuntime') != 'go' or manifest.get('targetOS') != 'linux' or manifest.get('targetArch') != architecture:
        raise ValueError('Go 发布包的操作系统或处理器架构与服务器不匹配')
    service = config['serviceName'] + '.service'
    root = Path(config['rootDirectory'])
    current = root / 'current'
    if current.exists() and not current.is_symlink():
        raise ValueError('current 已存在且不是受管理的发布链接')
    previous = current.resolve() if current.is_symlink() else None
    if previous and previous.parent != root / 'releases':
        raise ValueError('current 指向部署目录之外')
    unit = Path('/etc/systemd/system') / service
    if unit.exists() and f'WorkingDirectory={root}/current' not in unit.read_text():
        raise ValueError('拒绝覆盖不属于本部署目录的 systemd 服务')
    already_active = subprocess.run(['systemctl', 'is-active', '--quiet', service]).returncode == 0
    if not already_active:
        with socket.socket() as sock:
            sock.bind(('127.0.0.1', config['port']))
    try:
        account = pwd.getpwnam(config['serviceUser'])
    except KeyError:
        run(['useradd', '--system', '--user-group', '--home-dir', str(root), '--shell', '/usr/sbin/nologin', config['serviceUser']])
        account = pwd.getpwnam(config['serviceUser'])
    for folder in ('releases', 'shared/files', 'logs', 'backups'):
        (root / folder).mkdir(parents=True, exist_ok=True)
    (root / 'shared/files').chmod(0o700)
    os.chown(root / 'shared/files', account.pw_uid, account.pw_gid)
    (root / 'logs').chmod(0o700)
    (root / 'backups').chmod(0o700)
    destination = root / 'releases' / manifest['tag']
    if destination.exists():
        release_module.verify_release(destination)
    else:
        shutil.copytree(source, destination)
        for file in destination.rglob('*'):
            file.chmod(0o755 if file.is_dir() else 0o644)
    (destination / 'backend/teamsync').chmod(0o755)
    log = root / 'logs' / ('deploy-' + manifest['tag'] + '.log')
    log.touch(mode=0o600, exist_ok=True)
    if already_active:
        run(['systemctl', 'stop', service])
    try:
        with ops.Database(backup_config) as database:
            has_tables = bool(database.table_names())
        if has_tables:
            backup_name = datetime.now(timezone.utc).strftime('%Y%m%dT%H%M%SZ') + '-' + uuid.uuid4().hex[:6]
            ops.backup(backup_config, root / 'backups' / backup_name, offline=True)
        maintenance(config, destination, 'migrate', log)
        grants(config, backup_config)
        env_dir = Path('/etc/teamsync')
        env_dir.mkdir(mode=0o700, exist_ok=True)
        env_file = env_dir / (config['serviceName'] + '.env')
        env_file.write_text('\n'.join(key + '=' + json.dumps(value, ensure_ascii=False)
                                      for key, value in runtime_env(config).items()) + '\n')
        env_file.chmod(0o600)
        template = (destination / 'infra/systemd/teamsync.service').read_text()
        template = template.replace('/srv/teamsync', str(root)).replace('/etc/teamsync/runtime.env', str(env_file))
        template = template.replace('User=teamsync', 'User=' + config['serviceUser']).replace('Group=teamsync', 'Group=' + config['serviceUser'])
        unit.write_text(template)
        unit.chmod(0o644)
        next_link = root / ('.current-' + uuid.uuid4().hex)
        next_link.symlink_to(destination)
        next_link.replace(current)
        run(['systemctl', 'daemon-reload'])
        run(['systemctl', 'start', service])
        deadline = time.monotonic() + 90
        while time.monotonic() < deadline:
            try:
                with urllib.request.urlopen(f'http://127.0.0.1:{config["port"]}/actuator/health/readiness', timeout=3) as response:
                    if response.status == 200:
                        run(['systemctl', 'enable', service])
                        return {'status': 'passed', 'gitCommit': manifest['gitCommit'], 'service': service}
            except OSError:
                pass
            time.sleep(1)
        raise RuntimeError('新版本未能通过数据库、附件和前端就绪检查')
    except BaseException:
        subprocess.run(['systemctl', 'stop', service], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        if previous:
            old_link = root / ('.previous-' + uuid.uuid4().hex)
            old_link.symlink_to(previous)
            old_link.replace(current)
        raise RuntimeError('部署失败，已保留迁移前备份和私有日志并停止服务；数据库迁移不自动回退，请按恢复文档切换到独立恢复库')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('action', choices=['check', 'activate', 'bootstrap'])
    parser.add_argument('--config', type=Path, required=True)
    parser.add_argument('--release', type=Path, required=True)
    args = parser.parse_args()
    source = args.release.resolve()
    manifest = release_module.verify_release(source)
    config, backup_config = load_config(args.config)
    if args.action == 'check':
        result = {'status': 'checked', 'gitCommit': manifest['gitCommit'], 'environment': config['environment'],
                  'service': config['serviceName'], 'port': config['port']}
    elif args.action == 'activate':
        result = activate(config, backup_config, source, manifest)
    else:
        if platform.system() != 'Linux' or os.geteuid() != 0:
            raise ValueError('管理员初始化需要在目标 Linux 开发服务器以 root 执行')
        log = Path(config['rootDirectory']) / 'logs/bootstrap.log'
        log.touch(mode=0o600, exist_ok=True)
        maintenance(config, source, 'bootstrap', log)
        result = {'status': 'bootstrapped'}
    print(json.dumps(result, ensure_ascii=False))


if __name__ == '__main__':
    try:
        main()
    except Exception as error:
        print('部署未完成: ' + str(error), file=sys.stderr)
        sys.exit(1)

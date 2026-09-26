#!/usr/bin/env python3
"""TeamSync offline database + attachment backup and restore (Python 3.10+)."""
import argparse
import hashlib
import json
import os
from pathlib import Path, PurePosixPath
import re
import shutil
import stat
import subprocess
import sys
import tarfile
import tempfile
from datetime import datetime, timezone
import uuid

IDENTIFIER = re.compile(r'^[A-Za-z_][A-Za-z0-9_]*$')
SESSION_TABLES = {'ts_session', 'ts_session_attributes'}
SCHEMAS = ('teamsync', 'teamsync_meta')


def digest_file(path):
    digest = hashlib.sha256()
    with Path(path).open('rb') as source:
        for block in iter(lambda: source.read(1024 * 1024), b''):
            digest.update(block)
    return digest.hexdigest()


def identifier(value, vendor):
    if not isinstance(value, str) or not IDENTIFIER.fullmatch(value):
        raise ValueError('数据库对象名称不符合安全格式')
    mark = '"' if vendor == 'postgresql' else '`'
    return mark + value + mark


def read_config(path):
    path = Path(path)
    if path.is_symlink() or not path.is_file():
        raise ValueError('运维配置必须是普通文件')
    if os.name == 'posix' and stat.S_IMODE(path.stat().st_mode) & 0o077:
        raise ValueError('运维配置包含凭据，文件权限须为 0600')
    value = json.loads(path.read_text())
    if value.get('vendor') not in ('postgresql', 'mysql'):
        raise ValueError('vendor 仅支持 postgresql/mysql')
    for key in ('database', 'username'):
        identifier(value.get(key), value['vendor'])
    if value.get('role'):
        identifier(value['role'], value['vendor'])
    if not isinstance(value.get('host'), str) or not value['host'] or any(c in value['host'] for c in '\r\n\0'):
        raise ValueError('必须明确数据库主机')
    if not isinstance(value.get('port'), int) or not 1 <= value['port'] <= 65535:
        raise ValueError('数据库端口不正确')
    if not isinstance(value.get('password'), str) or any(c in value['password'] for c in '\r\n\0'):
        raise ValueError('数据库口令缺失或包含不支持的换行')
    files = Path(value.get('filesDirectory', ''))
    if not files.is_absolute() or files == Path('/') or files.is_symlink():
        raise ValueError('附件目录须为明确的绝对路径，且不能是根目录或符号链接')
    value['filesDirectory'] = str(files.resolve())
    return value


def identity(config):
    fields = [str(config[key]) for key in ('vendor', 'host', 'port', 'database')]
    return hashlib.sha256('\0'.join(fields).encode()).hexdigest()


class Database:
    def __init__(self, config):
        self.config = config
        self.vendor = config['vendor']
        self.temporary = None
        self.env = dict(os.environ)
        for key in ('PGHOST', 'PGPORT', 'PGUSER', 'PGPASSWORD', 'PGSERVICE', 'PGSERVICEFILE',
                    'PGOPTIONS', 'MYSQL_PWD', 'MYSQL_HOME'):
            self.env.pop(key, None)

    def __enter__(self):
        self.temporary = tempfile.TemporaryDirectory(prefix='teamsync-ops-auth-')
        auth = Path(self.temporary.name) / 'credentials'
        if self.vendor == 'postgresql':
            def escape(value):
                return str(value).replace('\\', '\\\\').replace(':', '\\:')
            auth.write_text(':'.join(escape(self.config[k]) for k in ('host', 'port', 'database', 'username', 'password')) + '\n')
            self.env.update(PGPASSFILE=str(auth), PGCONNECT_TIMEOUT='10', PGOPTIONS='-c timezone=UTC -c datestyle=ISO')
        else:
            def escape(value):
                return str(value).replace('\\', '\\\\').replace('"', '\\"')
            auth.write_text('[client]\npassword="' + escape(self.config['password']) + '"\n')
        auth.chmod(0o600)
        self.auth = auth
        return self

    def __exit__(self, *_):
        self.temporary.cleanup()

    def binary(self, name):
        directory = self.config.get('binDirectory')
        candidate = str(Path(directory) / name) if directory else shutil.which(name)
        if not candidate or not Path(candidate).is_file():
            raise ValueError('缺少数据库工具: ' + name)
        return candidate

    def connection_args(self):
        c = self.config
        if self.vendor == 'postgresql':
            return ['--host', c['host'], '--port', str(c['port']), '--username', c['username'], '--no-password']
        return ['--defaults-extra-file=' + str(self.auth), '--no-login-paths', '--protocol=TCP',
                '--host=' + c['host'], '--port=' + str(c['port']), '--user=' + c['username']]

    def run(self, command, *, input=None, stdout=subprocess.PIPE):
        result = subprocess.run(command, env=self.env, input=input, stdout=stdout, stderr=subprocess.PIPE)
        if result.returncode:
            # Database diagnostics may include SQL content; never echo them with credentials or business data.
            raise RuntimeError(Path(command[0]).name + ' 执行失败，退出码 ' + str(result.returncode))
        return result.stdout or b''

    def query(self, sql):
        c = self.config
        if self.vendor == 'postgresql':
            if c.get('role'):
                sql = 'SET ROLE ' + identifier(c['role'], self.vendor) + '; ' + sql
            command = [self.binary('psql'), *self.connection_args(), '--dbname', c['database'],
                       '--no-psqlrc', '--quiet', '--tuples-only', '--no-align', '--field-separator=\t',
                       '--set=ON_ERROR_STOP=1', '--file=-']
        else:
            command = [self.binary('mysql'), *self.connection_args(), '--batch', '--skip-column-names',
                       '--binary-as-hex', c['database']]
        return self.run(command, input=sql.encode())

    def table_names(self, all_schemas=False):
        if self.vendor == 'postgresql':
            scope = "table_schema NOT IN ('pg_catalog','information_schema') AND table_schema NOT LIKE 'pg_toast%'" if all_schemas else "table_schema IN ('teamsync','teamsync_meta')"
            sql = "SELECT table_schema,table_name FROM information_schema.tables WHERE table_type='BASE TABLE' AND " + scope + ' ORDER BY table_schema,table_name'
        else:
            sql = "SELECT table_schema,table_name FROM information_schema.tables WHERE table_type='BASE TABLE' AND table_schema=DATABASE() ORDER BY table_name"
        return [tuple(line.split('\t')) for line in self.query(sql).decode().strip().splitlines() if line]

    def table_inventory(self):
        result = {}
        for schema, table in self.table_names():
            if table.lower() in SESSION_TABLES:
                continue
            qualified = identifier(schema, self.vendor) + '.' + identifier(table, self.vendor)
            rows = int(self.query('SELECT COUNT(*) FROM ' + qualified).strip())
            primary_sql = ("SELECT k.column_name FROM information_schema.table_constraints t JOIN information_schema.key_column_usage k "
                           "ON k.constraint_name=t.constraint_name AND k.table_schema=t.table_schema AND k.table_name=t.table_name "
                           "WHERE t.constraint_type='PRIMARY KEY' AND t.table_schema='" + schema + "' AND t.table_name='" + table + "' ORDER BY k.ordinal_position")
            keys = self.query(primary_sql).decode().strip().splitlines()
            if not keys:
                keys = self.query("SELECT column_name FROM information_schema.columns WHERE table_schema='" + schema + "' AND table_name='" + table + "' ORDER BY ordinal_position").decode().strip().splitlines()
            order = ','.join(identifier(key, self.vendor) for key in keys)
            select = 'SELECT * FROM ' + qualified + ' ORDER BY ' + order
            if self.vendor == 'postgresql':
                select = 'COPY (' + select + ') TO STDOUT WITH (FORMAT CSV, FORCE_QUOTE *)'
            content = self.query(select)
            # MySQL restores into another database; only the table name belongs in its comparison key.
            name = schema + '.' + table if self.vendor == 'postgresql' else table
            result[name] = {'rows': rows, 'sha256': hashlib.sha256(content).hexdigest()}
        return result

    def references(self):
        present = {table for _, table in self.table_names()}
        references = {}
        for table in ('ts_document_attachment', 'ts_work_attachment'):
            if table not in present:
                continue
            qualified = ('teamsync.' if self.vendor == 'postgresql' else '') + table
            for line in self.query('SELECT storage_key,sha256,byte_size FROM ' + qualified).decode().strip().splitlines():
                key, checksum, size = line.split('\t')
                if not re.fullmatch(r'[0-9a-f-]{36}', key):
                    raise ValueError('附件元数据含无效存储键')
                value = {'sha256': checksum, 'bytes': int(size)}
                if key in references and references[key] != value:
                    raise ValueError('附件元数据校验不一致')
                references[key] = value
        return references

    def assert_offline(self):
        if self.vendor == 'postgresql':
            sql = "SELECT COUNT(*) FROM pg_stat_activity WHERE datname=current_database() AND pid<>pg_backend_pid() AND backend_type='client backend'"
        else:
            sql = 'SELECT COUNT(*) FROM information_schema.processlist WHERE DB=DATABASE() AND ID<>CONNECTION_ID()'
        if int(self.query(sql).strip()) != 0:
            raise ValueError('目标数据库仍有其他连接，请先停止全部应用写入')

    def dump(self, destination):
        if self.vendor == 'postgresql':
            args = [self.binary('pg_dump'), *self.connection_args(), '--format=custom', '--no-owner', '--no-acl',
                    '--schema=teamsync', '--schema=teamsync_meta', '--file', str(destination), self.config['database']]
            if self.config.get('role'):
                args.insert(-1, '--role=' + self.config['role'])
            self.run(args)
        else:
            args = [self.binary('mysqldump'), *self.connection_args(), '--single-transaction', '--skip-lock-tables',
                    '--no-tablespaces', '--set-gtid-purged=OFF', '--skip-add-drop-table', '--skip-comments',
                    '--routines', '--triggers', '--events', '--hex-blob', self.config['database']]
            with destination.open('wb') as target:
                self.run(args, stdout=target)
        destination.chmod(0o600)

    def restore(self, source):
        if self.vendor == 'postgresql':
            args = [self.binary('pg_restore'), *self.connection_args(), '--exit-on-error', '--single-transaction',
                    '--no-owner', '--no-acl', '--dbname', self.config['database']]
            if self.config.get('role'):
                args.append('--role=' + self.config['role'])
            self.run([*args, str(source)])
        else:
            with source.open('rb') as content:
                command = [self.binary('mysql'), *self.connection_args(), self.config['database']]
                process = subprocess.run(command, env=self.env, stdin=content, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
                if process.returncode:
                    raise RuntimeError('mysql 恢复失败，目标库可能含部分数据，请保留检查并改用新的空库重试')
        present = self.table_names()
        for wanted in ('ts_session_attributes', 'ts_session'):
            for schema, table in present:
                if table.lower() == wanted:
                    self.query('DELETE FROM ' + identifier(schema, self.vendor) + '.' + identifier(table, self.vendor))


def file_inventory(directory):
    root = Path(directory)
    if root.is_symlink() or not root.is_dir():
        raise ValueError('附件目录不存在或是符号链接')
    result = {}
    for file in sorted(root.rglob('*')):
        if file.is_symlink() or (not file.is_file() and not file.is_dir()):
            raise ValueError('附件目录包含链接或特殊文件')
        if file.is_file():
            result[file.relative_to(root).as_posix()] = {'bytes': file.stat().st_size, 'sha256': digest_file(file)}
    return result


def validate_references(references, inventory):
    for name, metadata in references.items():
        if inventory.get(name) != metadata:
            raise ValueError('数据库引用的附件缺失或哈希不匹配: ' + name)


def write_manifest(directory, value):
    file = directory / 'manifest.json'
    file.write_text(json.dumps(value, ensure_ascii=False, indent=2) + '\n')
    file.chmod(0o600)


def backup(config, destination, offline=False):
    if not offline:
        raise ValueError('备份前须停止全部应用写入，并显式传入 --offline')
    destination = Path(destination).resolve()
    if destination.exists():
        raise ValueError('备份目录已存在，不能覆盖')
    root = Path(config['filesDirectory']).resolve()
    if destination == root or root in destination.parents:
        raise ValueError('备份不能存放在附件目录内')
    destination.parent.mkdir(parents=True, exist_ok=True)
    partial = destination.parent / ('.' + destination.name + '.partial-' + uuid.uuid4().hex)
    partial.mkdir(mode=0o700)
    try:
        with Database(config) as db:
            db.assert_offline()
            if db.vendor == 'postgresql' and set(db.table_names(all_schemas=True)) != set(db.table_names()):
                raise ValueError('数据库包含 TeamSync 范围外的业务表，拒绝生成不完整备份')
            tables = db.table_inventory()
            if not tables:
                raise ValueError('源库没有 TeamSync 表')
            attached = file_inventory(root)
            references = db.references()
            validate_references(references, attached)
            dump_name = 'database.dump' if db.vendor == 'postgresql' else 'database.sql'
            db.dump(partial / dump_name)
            with tarfile.open(partial / 'attachments.tar.gz', 'w:gz') as archive:
                for name in attached:
                    archive.add(root / name, arcname=name, recursive=False)
            (partial / 'attachments.tar.gz').chmod(0o600)
            if tables != db.table_inventory() or attached != file_inventory(root):
                raise ValueError('备份期间数据或附件发生变化，备份未完成')
            manifest = {
                'schemaVersion': 1, 'vendor': db.vendor,
                'createdAt': datetime.now(timezone.utc).isoformat(),
                'sourceIdentity': identity(config), 'database': dump_name,
                'checksums': {dump_name: digest_file(partial / dump_name),
                              'attachments.tar.gz': digest_file(partial / 'attachments.tar.gz')},
                'tables': tables, 'attachments': attached, 'references': references,
                'sessionDataRestored': False,
            }
            write_manifest(partial, manifest)
        partial.rename(destination)
        return manifest
    except BaseException:
        # Keep a clearly marked partial backup for diagnosis; it is not accepted by verify/restore.
        (partial / 'FAILED').write_text('备份未完成，不能用于恢复。\n')
        raise


def checked_members(archive, expected):
    seen = set()
    for member in archive.getmembers():
        name = PurePosixPath(member.name)
        if (not member.isfile() or name.is_absolute() or '..' in name.parts
                or '\\' in member.name or member.name in seen or member.name not in expected):
            raise ValueError('附件归档含危险或未登记的条目')
        if member.size != expected[member.name]['bytes']:
            raise ValueError('附件归档大小与清单不符')
        seen.add(member.name)
    if seen != set(expected):
        raise ValueError('附件归档条目与清单不符')
    return archive.getmembers()


def verify(directory):
    directory = Path(directory).resolve()
    if (directory / 'FAILED').exists() or '.partial-' in directory.name:
        raise ValueError('不能使用未完成的备份')
    manifest = json.loads((directory / 'manifest.json').read_text())
    if manifest.get('schemaVersion') != 1 or manifest.get('vendor') not in ('postgresql', 'mysql'):
        raise ValueError('备份清单格式不支持')
    dump_name = 'database.dump' if manifest['vendor'] == 'postgresql' else 'database.sql'
    if manifest.get('database') != dump_name or set(manifest.get('checksums', {})) != {dump_name, 'attachments.tar.gz'}:
        raise ValueError('备份文件清单无效')
    for name, expected in manifest['checksums'].items():
        file = directory / name
        if file.is_symlink() or not file.is_file() or digest_file(file) != expected:
            raise ValueError('备份文件哈希校验失败: ' + name)
    with tarfile.open(directory / 'attachments.tar.gz', 'r:gz') as archive:
        for member in checked_members(archive, manifest['attachments']):
            digest = hashlib.sha256()
            with archive.extractfile(member) as source:
                for block in iter(lambda: source.read(1024 * 1024), b''):
                    digest.update(block)
            if digest.hexdigest() != manifest['attachments'][member.name]['sha256']:
                raise ValueError('归档附件哈希不符')
    validate_references(manifest['references'], manifest['attachments'])
    return manifest


def restore(config, directory, offline=False):
    if not offline:
        raise ValueError('恢复前须停止目标应用，并显式传入 --offline')
    directory = Path(directory).resolve()
    manifest = verify(directory)
    if config['vendor'] != manifest['vendor']:
        raise ValueError('恢复仅支持同类数据库，不执行跨数据库迁移')
    if identity(config) == manifest['sourceIdentity']:
        raise ValueError('禁止恢复到原备份数据库；请准备独立空库')
    files = Path(config['filesDirectory'])
    if files.exists() and (not files.is_dir() or any(files.iterdir())):
        raise ValueError('恢复附件目录必须不存在或为空')
    with Database(config) as db:
        db.assert_offline()
        if db.table_names(all_schemas=True):
            raise ValueError('恢复目标数据库不是空库，已拒绝覆盖')
        db.restore(directory / manifest['database'])
        files.mkdir(parents=True, exist_ok=True, mode=0o700)
        with tarfile.open(directory / 'attachments.tar.gz', 'r:gz') as archive:
            for member in checked_members(archive, manifest['attachments']):
                target = files / member.name
                target.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
                with archive.extractfile(member) as source, target.open('xb') as output:
                    shutil.copyfileobj(source, output)
                target.chmod(0o600)
        actual = file_inventory(files)
        if db.table_inventory() != manifest['tables'] or actual != manifest['attachments']:
            raise ValueError('恢复后的数据库内容或附件清单不一致；请保留目标检查')
        validate_references(db.references(), actual)
    return {'tables': len(manifest['tables']), 'attachments': len(manifest['references']),
            'sessionDataRestored': False}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('action', choices=['backup', 'verify', 'restore', 'inspect'])
    parser.add_argument('--config', type=Path)
    parser.add_argument('--backup', type=Path)
    parser.add_argument('--destination', type=Path)
    parser.add_argument('--offline', action='store_true', help='All application writers have been stopped.')
    args = parser.parse_args()
    if args.action == 'verify':
        if not args.backup:
            parser.error('verify 要求 --backup')
        data = verify(args.backup)
    else:
        if not args.config:
            parser.error('此命令要求 --config')
        config = read_config(args.config)
        if args.action == 'backup':
            if not args.destination:
                parser.error('backup 要求 --destination')
            data = backup(config, args.destination, args.offline)
        elif args.action == 'restore':
            if not args.backup:
                parser.error('restore 要求 --backup')
            data = restore(config, args.backup, args.offline)
        else:
            with Database(config) as db:
                tables = db.table_inventory()
                files = file_inventory(config['filesDirectory'])
                refs = db.references()
                validate_references(refs, files)
                data = {'tables': tables, 'attachments': files, 'references': refs}
    print(json.dumps({'action': args.action, 'status': 'passed',
                      'tables': len(data['tables']) if isinstance(data.get('tables'), dict) else data.get('tables'),
                      'attachments': len(data['references']) if 'references' in data else data.get('attachments')},
                     ensure_ascii=False))


if __name__ == '__main__':
    try:
        main()
    except Exception as error:
        print('操作失败: ' + str(error), file=sys.stderr)
        sys.exit(1)

"""Real restore drill used only with verify-local-databases.py's disposable instances."""
import hashlib
import http.cookiejar
import json
import os
import re
from pathlib import Path
import socket
import subprocess
import time
import uuid
import urllib.error
import urllib.parse
import urllib.request
import ops


def available_port():
    with socket.socket() as sock:
        sock.bind(('127.0.0.1', 0))
        return sock.getsockname()[1]


class BrowserClient:
    def __init__(self, base):
        self.base = base
        self.opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))

    def request(self, path, data=None, headers=None):
        request = urllib.request.Request(self.base + path, data=data, headers=headers or {})
        try:
            with self.opener.open(request, timeout=15) as response:
                return response.status, response.read()
        except urllib.error.HTTPError as error:
            return error.code, error.read()

    def json(self, path):
        status, body = self.request(path)
        if status != 200:
            raise AssertionError('恢复后接口状态不正确: ' + path + ' => ' + str(status))
        return json.loads(body).get('data')

    def login(self, username='platform'):
        token = self.json('/api/v1/auth/csrf')
        status, _ = self.request('/api/v1/auth/login', urllib.parse.urlencode({
            'username': username, 'password': 'local-test&password=only',
        }).encode(), {'Content-Type': 'application/x-www-form-urlencoded', token['headerName']: token['token']})
        if status != 204:
            raise AssertionError('恢复后测试账号登录失败')


def recovery_check(root, work, vendor, connection, binaries, java_home, base_env, performance=False):
    uri = urllib.parse.urlparse(connection['url'][5:])
    name = uri.path[1:]
    if uri.hostname != '127.0.0.1' or not name.startswith('teamsync_test_'):
        raise ValueError('恢复演练仅接受脚本建立的临时库')
    config = {'vendor': vendor, 'host': uri.hostname, 'port': uri.port, 'database': name,
              'username': connection['username'], 'password': connection['password'],
              'binDirectory': str(binaries), 'filesDirectory': str(work / (vendor + '-files'))}
    destination = work / (vendor + '-backup')
    snapshot = ops.backup(config, destination, offline=True)
    ops.verify(destination)
    recovered_name = name + '_recovered'
    with ops.Database(config) as database:
        sql = 'CREATE DATABASE ' + ops.identifier(recovered_name, vendor)
        if vendor == 'mysql':
            sql += ' CHARACTER SET utf8mb4 COLLATE utf8mb4_bin'
        database.query(sql)
    recovered = dict(config, database=recovered_name, filesDirectory=str(work / (vendor + '-recovered-files')))
    started = time.monotonic()
    restored = ops.restore(recovered, destination, offline=True)
    elapsed = time.monotonic() - started
    prefix = 'teamsync.' if vendor == 'postgresql' else ''
    with ops.Database(recovered) as database:
        sessions_table = 'ts_session' if vendor == 'postgresql' else 'TS_SESSION'
        if int(database.query('SELECT COUNT(*) FROM ' + prefix + sessions_table).strip()) != 0:
            raise AssertionError('恢复不应保留旧会话')
        sample_sql = (f'SELECT d.project_id,d.id,a.id,a.sha256,a.version_id FROM {prefix}ts_document_attachment a '
                      f'JOIN {prefix}ts_document d ON d.id=a.document_id '
                      f'JOIN {prefix}ts_user u ON u.id=d.author_id '
                      f'WHERE u.username=\'platform\' AND a.version_id IS NOT NULL '
                      f'AND EXISTS(SELECT 1 FROM {prefix}ts_document_comment c WHERE c.version_id=a.version_id) '
                      'ORDER BY a.id LIMIT 1')
        values = database.query(sample_sql).decode().strip().split('\t')
        if len(values) != 5:
            raise AssertionError('恢复演练缺少带附件和评论的正式资料样本')
    project, document, attachment, checksum, version = values
    runtime_user = 'ts_runtime_' + uuid.uuid4().hex[:10]
    runtime_password = uuid.uuid4().hex
    immutable = {'ts_document_version', 'ts_schedule_version', 'ts_schedule_allocation',
                 'ts_audit_event', 'ts_account_audit', 'ts_work_event'}
    with ops.Database(recovered) as database:
        if vendor == 'postgresql':
            role = ops.identifier(runtime_user, vendor)
            database.query(f"CREATE ROLE {role} LOGIN PASSWORD '{runtime_password}'; "
                           f"GRANT USAGE ON SCHEMA teamsync TO {role}; "
                           f"GRANT SELECT,INSERT,UPDATE,DELETE ON ALL TABLES IN SCHEMA teamsync TO {role}")
            for table in immutable:
                database.query(f'REVOKE UPDATE,DELETE ON teamsync.{table} FROM {role}')
        else:
            database.query(f"CREATE USER '{runtime_user}'@'127.0.0.1' IDENTIFIED BY '{runtime_password}'")
            for schema, table in database.table_names():
                if table.lower() == 'flyway_schema_history':
                    continue
                rights = 'SELECT,INSERT' if table in immutable else 'SELECT,INSERT,UPDATE,DELETE'
                database.query(f'GRANT {rights} ON {ops.identifier(schema, vendor)}.{ops.identifier(table, vendor)} '
                               f"TO '{runtime_user}'@'127.0.0.1'")
    runtime = dict(recovered, username=runtime_user, password=runtime_password)
    with ops.Database(runtime) as restricted:
        protected_statements = [f"UPDATE {prefix}ts_document_version SET body=body WHERE id='{version}'",
                                ('SELECT COUNT(*) FROM teamsync_meta.flyway_schema_history' if vendor == 'postgresql'
                                 else 'SELECT COUNT(*) FROM flyway_schema_history')]
        for sql in protected_statements:
            try:
                restricted.query(sql)
            except RuntimeError:
                continue
            raise AssertionError('恢复后的运行账号拥有不应具备的版本或迁移表权限')
    port = available_port()
    env = dict(base_env)
    env.update(SPRING_PROFILES_ACTIVE=vendor + ',standalone',
               TEAMSYNC_DB_URL=connection['url'].replace('/' + name, '/' + recovered_name, 1),
               TEAMSYNC_DB_USERNAME=runtime_user, TEAMSYNC_DB_PASSWORD=runtime_password,
               TEAMSYNC_MIGRATE='false', TEAMSYNC_BOOTSTRAP_ENABLED='false', TEAMSYNC_SECURE_COOKIE='false',
               TEAMSYNC_BIND_ADDRESS='127.0.0.1', TEAMSYNC_PORT=str(port),
               TEAMSYNC_FILE_DIR=recovered['filesDirectory'], TEAMSYNC_WEB_DIR=str(root / 'frontend/dist'))
    log = work / (vendor + '-recovered-app.log')
    log_stream = log.open('w')
    process = subprocess.Popen([str(java_home / 'bin/java'), '-jar',
                                str(root / 'backend/target/teamsync-server-0.1.0-SNAPSHOT.jar')],
                               cwd=root, env=env, stdout=log_stream, stderr=subprocess.STDOUT)
    try:
        base = 'http://127.0.0.1:' + str(port)
        deadline = time.monotonic() + 40
        while time.monotonic() < deadline:
            if process.poll() is not None:
                raise RuntimeError('恢复后的应用未能启动，检查本次临时恢复日志')
            try:
                if BrowserClient(base).request('/actuator/health/readiness')[0] == 200:
                    break
            except (urllib.error.URLError, TimeoutError):
                pass
            time.sleep(0.2)
        else:
            raise RuntimeError('恢复后应用未就绪')
        client = BrowserClient(base)
        for ui_path in ('/login', '/projects/' + project + '/board'):
            status, html = client.request(ui_path)
            if status != 200 or b'id="app"' not in html:
                raise AssertionError('发布运行模式的前端入口不可用')
        html = html.decode()
        assets = re.findall(r'(?:src|href)="(/assets/[^\"]+)"', html)
        if not assets or any(client.request(asset)[0] != 200 for asset in assets):
            raise AssertionError('发布运行模式的静态资源不可用')
        client.login()
        path = '/api/v1/projects/' + project + '/documents/' + document
        fixed = client.json(path + '/versions/' + version)
        comments = client.json(path + '/comments?versionId=' + version)
        if fixed['id'] != version or comments['total'] < 1:
            raise AssertionError('恢复后的正式版本或评论不可读')
        download = path + '/attachments/' + attachment + '/download'
        status, content = client.request(download)
        if status != 200 or hashlib.sha256(content).hexdigest() != checksum:
            raise AssertionError('恢复后 HTTP 附件下载与原始哈希不一致')
        csrf = client.json('/api/v1/auth/csrf')
        write_status, _ = client.request('/api/v1/projects/' + project + '/work-items',
                                        json.dumps({'type': 'TASK', 'title': '恢复后写入验证',
                                                    'description': '验证受限运行账号仍能执行业务写入', 'priority': 2}).encode(),
                                        {'Content-Type': 'application/json', csrf['headerName']: csrf['token']})
        if write_status != 201:
            raise AssertionError('受限运行账号的恢复后业务写入失败')
        if BrowserClient(base).request(download)[0] != 401:
            raise AssertionError('恢复后的匿名附件访问未拒绝')
        outsider = BrowserClient(base)
        outsider.login('otheradmin')
        if outsider.request(download)[0] != 404:
            raise AssertionError('恢复后的项目隔离校验失败')
        result = {'vendor': vendor, 'status': 'passed', 'restoredTables': restored['tables'],
                  'referencedAttachments': restored['attachments'], 'restoreSeconds': round(elapsed, 3),
                  'databaseContentsMatch': True, 'allAttachmentHashesMatch': True,
                  'fixedVersionHttp': True, 'commentsHttp': True, 'attachmentDownloadHttp': True,
                  'anonymousDenied': True, 'outsiderDenied': True, 'oldSessionsCleared': True}
        result['restrictedRuntimeAccount'] = True
        result['runtimeWriteHttp'] = True
        result['standaloneWeb'] = True
        if performance:
            from performance_check import performance_check
            result['performance'] = performance_check(root, recovered, base)
        report = root / '.runtime/verification' / vendor / 'recovery.json'
        report.parent.mkdir(parents=True, exist_ok=True)
        report.write_text(json.dumps(result, ensure_ascii=False, indent=2) + '\n')
        print(json.dumps(result, ensure_ascii=False), flush=True)
        if performance and result['performance']['status'] != 'passed':
            raise AssertionError('本机性能验收未达目标，详见 .runtime/verification/' + vendor + '/performance.json')
        return result
    finally:
        process.terminate()
        try:
            process.wait(timeout=20)
        except subprocess.TimeoutExpired:
            process.kill()
            process.wait(timeout=5)
        log_stream.close()

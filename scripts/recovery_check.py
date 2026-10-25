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

    def request(self, path, data=None, headers=None, method=None):
        request = urllib.request.Request(self.base + path, data=data, headers=headers or {}, method=method)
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


def restricted_mcp_check(client):
    """Exercise the new V13 tables with the real least-privilege runtime role."""
    csrf = client.json('/api/v1/auth/csrf')
    headers = {'Content-Type': 'application/json', csrf['headerName']: csrf['token']}
    status, response = client.request('/api/v1/projects', json.dumps({'name': '受限运行账号 MCP 验证'}).encode(), headers, method='POST')
    if status != 201:
        raise AssertionError('MCP 恢复演练项目创建失败')
    project = json.loads(response)['data']['project']
    project_id = project['id']
    status, response = client.request('/api/v1/ai/tokens', json.dumps({
        'name': '恢复演练 MCP', 'accessMode': 'read-write', 'expiresInDays': 1,
    }).encode(), headers, method='POST')
    if status != 201:
        raise AssertionError('受限运行账号不能创建 AI 令牌: ' + str(status))
    created = json.loads(response)['data']
    bearer = {'Authorization': 'Bearer ' + created['secret'], 'Content-Type': 'application/json',
              'Accept': 'application/json, text/event-stream', 'MCP-Protocol-Version': '2025-11-25'}
    request_key = str(uuid.uuid4())
    payload = json.dumps({'jsonrpc': '2.0', 'id': 1, 'method': 'tools/call', 'params': {
        'name': 'create_work_item', 'arguments': {'projectId': project_id, 'type': 'TASK',
            'title': '恢复后 MCP 任务', 'description': '验证受限运行账号可原子写入业务、幂等回执与 AI 审计',
            'requestKey': request_key},
    }}).encode()
    ids = []
    for attempt in range(2):
        status, response = client.request('/mcp', payload, bearer, method='POST')
        rpc = json.loads(response)
        result = rpc.get('result', {})
        if status != 200 or result.get('isError') or 'structuredContent' not in result:
            raise AssertionError('受限运行账号 MCP 业务写入失败: ' + str(status))
        data = result['structuredContent']
        ids.append(data['data']['item']['id'])
        if attempt == 1 and not data.get('replayed'):
            raise AssertionError('恢复后的 MCP 重试没有复用回执')
    if ids[0] != ids[1]:
        raise AssertionError('恢复后的 MCP 重试重复创建任务')
    csrf = client.json('/api/v1/auth/csrf')
    status, _ = client.request('/api/v1/ai/tokens/' + created['token']['id'], b'{}',
                               {'Content-Type': 'application/json', csrf['headerName']: csrf['token']}, method='DELETE')
    if status != 204 or client.request('/mcp', payload, bearer, method='POST')[0] != 401:
        raise AssertionError('恢复后的 AI 令牌撤销没有立即生效')
    path = '/api/v1/projects/' + project_id
    preview = client.json(path + '/deletion-preview')
    if preview['workItemCount'] != 1:
        raise AssertionError('MCP 重试产生了多余工作项')
    csrf = client.json('/api/v1/auth/csrf')
    status, _ = client.request(path, json.dumps({'confirmName': project['name'], 'confirmationToken': preview['confirmationToken']}).encode(),
                               {'Content-Type': 'application/json', csrf['headerName']: csrf['token']}, method='DELETE')
    if status != 204 or client.request(path)[0] != 404:
        raise AssertionError('受限运行账号无法级联清理 AI 写入回执')
    return {'mcpRestrictedRuntimeWrite': True, 'mcpRetryIdempotent': True, 'mcpRevocationImmediate': True, 'mcpReceiptCascadeDelete': True}


def restricted_deletion_check(client, config, prefix):
    """Exercise deletion with the same append-only grants used by deployed apps."""
    def write(method, path, body=None, expected=200):
        csrf = client.json('/api/v1/auth/csrf')
        status, response = client.request(path, json.dumps(body or {}).encode(),
                                          {'Content-Type': 'application/json', csrf['headerName']: csrf['token']},
                                          method=method)
        if status != expected:
            raise AssertionError(f'受限账号删除演练失败: {method} {path} => {status}: {response.decode()}')
        return json.loads(response).get('data') if response else None

    def upload(path):
        csrf = client.json('/api/v1/auth/csrf')
        boundary = 'teamsync-delete-' + uuid.uuid4().hex
        image = b'\x89PNG\r\n\x1a\n\x00\x00\x00\x00'
        body = (f'--{boundary}\r\nContent-Disposition: form-data; name="file"; filename="proof.png"\r\n'
                'Content-Type: image/png\r\n\r\n').encode() + image + f'\r\n--{boundary}--\r\n'.encode()
        status, response = client.request(path + '/attachments?revision=0', body,
                                          {'Content-Type': 'multipart/form-data; boundary=' + boundary,
                                           csrf['headerName']: csrf['token']})
        if status != 201:
            raise AssertionError('受限账号附件样本创建失败: ' + str(status))
        return json.loads(response)['data']

    def delete(path, name, counts):
        preview = client.json(path + '/deletion-preview')
        for key, expected in counts.items():
            if preview[key] != expected:
                raise AssertionError('受限账号删除预览范围不正确: ' + key)
        write('DELETE', path, {'confirmName': name, 'confirmationToken': preview['confirmationToken']}, 204)
        if client.request(path)[0] != 404:
            raise AssertionError('受限账号删除后对象仍然存在')

    empty = write('POST', '/api/v1/projects', {'name': '受限运行账号空项目'}, 201)['project']
    delete('/api/v1/projects/' + empty['id'], empty['name'],
           {'childProjectCount': 0, 'subsystemCount': 0, 'workItemCount': 0, 'documentCount': 0, 'attachmentCount': 0})

    user = client.json('/api/v1/auth/me')['id']
    project = write('POST', '/api/v1/projects', {'name': '受限运行账号级联验证'}, 201)['project']
    base = '/api/v1/projects/' + project['id']
    child = write('POST', '/api/v1/projects', {'name': '级联子项目', 'parentId': project['id']}, 201)['project']
    grand = write('POST', '/api/v1/projects', {'name': '级联孙项目', 'parentId': child['id']}, 201)['project']
    subsystem = write('POST', base + '/subsystems', {'name': '局部删除范围', 'restricted': False}, 201)['subsystem']

    def graph(subsystem_id, label):
        item = write('POST', base + '/work-items', {'type': 'TASK', 'subsystemId': subsystem_id,
                     'title': label + '任务', 'description': '受限账号级联回归', 'ownerId': user, 'priority': 2}, 201)['item']
        item_path = base + '/work-items/' + item['id']
        work_file = upload(item_path)
        write('POST', item_path + '/comments', {'body': '任务评论', 'requestKey': str(uuid.uuid4())}, 201)
        document = write('POST', base + '/documents', {'type': 'MARKDOWN', 'subsystemId': subsystem_id,
                         'title': label + '资料', 'body': '保留固定版本保护'}, 201)['document']
        document_path = base + '/documents/' + document['id']
        doc_file = upload(document_path)
        version = write('POST', document_path + '/publish',
                        {'revision': 1, 'versionLabel': 'v1', 'changeSummary': '受限账号样本'})
        write('POST', document_path + '/comments', {'body': '资料评论', 'requestKey': str(uuid.uuid4())}, 201)
        write('POST', item_path + '/document-links', {'documentId': document['id'], 'versionId': version['id']})
        with ops.Database(config) as database:
            keys = database.query(f"SELECT storage_key FROM {prefix}ts_work_attachment WHERE id='{work_file['id']}' "
                                  f"UNION ALL SELECT storage_key FROM {prefix}ts_document_attachment WHERE id='{doc_file['id']}'").decode().splitlines()
        if len(keys) != 2:
            raise AssertionError('受限账号样本缺少附件')
        return {'item': item['id'], 'document': document['id'], 'version': version['id'], 'files': keys}

    inside = graph(subsystem['id'], '子系统内')
    outside = graph(None, '子系统外')
    for revision, sample in enumerate((inside, outside)):
        write('PUT', base + '/schedule/draft', {'revision': revision, 'itemId': sample['item'], 'userId': user,
                                               'workDate': '2026-11-02', 'hours': 1})
    write('POST', base + '/schedule/publish', {'revision': 2})

    delivery = write('POST', base + '/releases', {'versionLabel': 'runtime-1', 'title': '受限账号交付', 'ownerId': user}, 201)['release']
    delivery_path = base + '/releases/' + delivery['id']
    delivery = write('POST', delivery_path + '/documents', {'revision': 0, 'documentId': outside['document'], 'versionId': outside['version']})['release']
    delivery = write('POST', delivery_path + '/publish', {'revision': delivery['revision'], 'releaseNotes': '固定正式资料交付', 'requestKey': str(uuid.uuid4())})
    if delivery['publication'] is None or delivery['release']['status'] != 'RELEASED':
        raise AssertionError('受限运行账号无法登记固定交付记录')

    plan_tasks = [
        {'id': str(uuid.uuid4()), 'title': label + '独立计划', 'sourceWorkId': sample['item'],
         'startDate': '2026-11-02', 'endDate': '2026-11-04', 'progress': 25, 'priority': None,
         'actualStartDate': None, 'actualEndDate': None, 'status': 'IN_PROGRESS', 'sortOrder': index}
        for index, (sample, label) in enumerate(((inside, '范围内'), (outside, '范围外')))
    ]
    graph_body = {'revision': 0, 'requestKey': str(uuid.uuid4()), 'tasks': plan_tasks,
                  'dependencies': [{'predecessorId': plan_tasks[0]['id'],
                                    'successorId': plan_tasks[1]['id'], 'lagDays': 1}]}
    saved_plan = write('PUT', base + '/gantt', graph_body)
    if saved_plan['revision'] != 1 or len(saved_plan['tasks']) != 2 or saved_plan['tasks'][0]['subsystemId'] != subsystem['id']:
        raise AssertionError('受限运行账号甘特写入失败或关联范围未继承')
    if write('PUT', base + '/gantt', graph_body)['revision'] != 1:
        raise AssertionError('受限运行账号甘特保存重试不是幂等操作')

    delete(base + '/subsystems/' + subsystem['id'], subsystem['name'],
           {'workItemCount': 1, 'documentCount': 1, 'attachmentCount': 2, 'ganttTaskCount': 1})
    client.json(base + '/work-items/' + outside['item'])
    client.json(base + '/documents/' + outside['document'] + '/versions/' + outside['version'])
    remaining_plan = client.json(base + '/gantt')
    if (remaining_plan['revision'] != 2 or len(remaining_plan['tasks']) != 1
            or remaining_plan['tasks'][0]['id'] != plan_tasks[1]['id'] or remaining_plan['dependencies']):
        raise AssertionError('子系统删除改变了范围外甘特任务或未更新计划修订号')
    write('PUT', base + '/gantt', graph_body, 409)
    with ops.Database(config) as database:
        if int(database.query(f"SELECT COUNT(*) FROM {prefix}ts_schedule_allocation WHERE item_id='{inside['item']}'").strip()) != 0:
            raise AssertionError('子系统删除后仍保留已删除任务的排期快照')
        if int(database.query(f"SELECT COUNT(*) FROM {prefix}ts_schedule_allocation WHERE item_id='{outside['item']}'").strip()) != 1:
            raise AssertionError('子系统删除改变了范围外的排期快照')
    files = Path(config['filesDirectory'])
    if any((files / key).exists() for key in inside['files']) or not all((files / key).is_file() for key in outside['files']):
        raise AssertionError('子系统附件清理超出范围或未完成')

    delete(base, project['name'], {'childProjectCount': 2, 'workItemCount': 1, 'documentCount': 1, 'attachmentCount': 2,
                                  'ganttPlanCount': 1, 'ganttTaskCount': 1, 'releaseCount': 1})
    if any(client.request('/api/v1/projects/' + row['id'])[0] != 404 for row in (child, grand)):
        raise AssertionError('受限账号删除没有清理全部下级项目')
    if any((files / key).exists() for key in outside['files']):
        raise AssertionError('项目删除没有清理附件文件')
    with ops.Database(config) as database:
        for table in ('ts_audit_event', 'ts_schedule_version', 'ts_schedule_allocation', 'ts_project_member',
                      'ts_gantt_plan', 'ts_gantt_task', 'ts_gantt_dependency', 'ts_release'):
            if int(database.query(f"SELECT COUNT(*) FROM {prefix}{table} WHERE project_id='{project['id']}'").strip()) != 0:
                raise AssertionError('项目删除仍保留关联行: ' + table)
        for sample in (inside, outside):
            for table, column, value in (('ts_document_version', 'document_id', sample['document']),
                                         ('ts_work_event', 'item_id', sample['item'])):
                if int(database.query(f"SELECT COUNT(*) FROM {prefix}{table} WHERE {column}='{value}'").strip()) != 0:
                    raise AssertionError('实体删除仍保留追加记录: ' + table)
        for deleted in (empty, project):
            if int(database.query(f"SELECT COUNT(*) FROM {prefix}ts_account_audit WHERE actor_id='{user}' "
                                  f"AND action='PROJECT_DELETED_{deleted['id']}'").strip()) != 1:
                raise AssertionError('删除审计没有保留原始操作者')
    return {'runtimeDeleteEmptyProjectHttp': True, 'runtimeDeleteNestedProjectHttp': True,
            'runtimeDeleteSubsystemHttp': True, 'runtimeDeletionAuditPreserved': True,
            'runtimeGanttSaveAndRetryHttp': True, 'runtimeGanttDeletionScopePreserved': True}


def recovery_check(root, work, vendor, connection, binaries, backend_binary, base_env, performance=False):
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
                 'ts_audit_event', 'ts_account_audit', 'ts_work_event', 'ts_release_publication',
                 'ts_ai_mutation', 'ts_ai_audit_event', 'ts_skill_work_receipt', 'ts_code_link_event', 'ts_project_join_event'}
    with ops.Database(recovered) as database:
        if vendor == 'postgresql':
            role = ops.identifier(runtime_user, vendor)
            database.query(f"CREATE ROLE {role} LOGIN PASSWORD '{runtime_password}'; "
                           f"GRANT USAGE ON SCHEMA teamsync TO {role}; "
                           f"GRANT SELECT,INSERT,UPDATE,DELETE ON ALL TABLES IN SCHEMA teamsync TO {role}")
            for table in immutable:
                database.query(f'REVOKE UPDATE,DELETE ON teamsync.{table} FROM {role}')
            database.query(f'REVOKE INSERT,DELETE ON teamsync.ts_work_number_counter FROM {role}')
            database.query(f'REVOKE UPDATE,DELETE ON teamsync.ts_skill_version FROM {role}; GRANT UPDATE(withdrawn) ON teamsync.ts_skill_version TO {role}')
        else:
            database.query(f"CREATE USER '{runtime_user}'@'127.0.0.1' IDENTIFIED BY '{runtime_password}'")
            for schema, table in database.table_names():
                if table.lower() == 'flyway_schema_history':
                    continue
                rights = 'SELECT,INSERT' if table in immutable or table == 'ts_skill_version' else 'SELECT,INSERT,UPDATE,DELETE'
                if table == 'ts_work_number_counter':
                    rights = 'SELECT,UPDATE'
                database.query(f'GRANT {rights} ON {ops.identifier(schema, vendor)}.{ops.identifier(table, vendor)} '
                               f"TO '{runtime_user}'@'127.0.0.1'")
            database.query(f"GRANT UPDATE(withdrawn) ON {ops.identifier(recovered['database'],vendor)}.ts_skill_version TO '{runtime_user}'@'127.0.0.1'")
    runtime = dict(recovered, username=runtime_user, password=runtime_password)
    with ops.Database(runtime) as restricted:
        protected_statements = [('SELECT COUNT(*) FROM teamsync_meta.flyway_schema_history' if vendor == 'postgresql'
                                 else 'SELECT COUNT(*) FROM flyway_schema_history')]
        protected_statements.extend([f'DELETE FROM {prefix}ts_work_number_counter WHERE 1=0',
                                     f'INSERT INTO {prefix}ts_work_number_counter(id,last_number) SELECT 2,0 WHERE 1=0'])
        for table in sorted(immutable):
            column = 'project_id' if table in ('ts_schedule_version', 'ts_schedule_allocation') else 'release_id' if table == 'ts_release_publication' else 'id'
            protected_statements.extend([f'UPDATE {prefix}{table} SET {column}={column} WHERE 1=0',
                                         f'DELETE FROM {prefix}{table} WHERE 1=0'])
        protected_statements.extend([f'UPDATE {prefix}ts_skill_version SET files_json=files_json WHERE 1=0', f'DELETE FROM {prefix}ts_skill_version WHERE 1=0'])
        restricted.query(f'UPDATE {prefix}ts_skill_version SET withdrawn=withdrawn WHERE 1=0')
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
    process = subprocess.Popen([str(backend_binary), 'serve'],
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
        with ops.Database(recovered) as database:
            values = database.query(f'SELECT re.project_id,pub.release_id,pub.snapshot_json FROM {prefix}ts_release_publication pub JOIN {prefix}ts_release re ON re.id=pub.release_id ORDER BY re.created_at LIMIT 1').decode().strip().split('\t', 2)
        if len(values) != 3:
            raise AssertionError('恢复演练缺少已发布交付快照样本')
        release_project, release_id, snapshot_json = values
        snapshot = json.loads(snapshot_json)
        restored_release = client.json('/api/v1/projects/' + release_project + '/releases/' + release_id)
        if (restored_release['release'] != snapshot['release'] or restored_release['workItems'] != snapshot['workItems'] or restored_release['documents'] != snapshot['documents'] or restored_release['publication'] is None):
            raise AssertionError('恢复后的交付快照或固定资料引用发生变化')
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
        deletion = restricted_deletion_check(client, recovered, prefix)
        mcp_result = restricted_mcp_check(client)
        status, content = client.request(download)
        if status != 200 or hashlib.sha256(content).hexdigest() != checksum:
            raise AssertionError('级联删除演练改变了范围外既有资料')
        result = {'vendor': vendor, 'status': 'passed', 'restoredTables': restored['tables'],
                  'referencedAttachments': restored['attachments'], 'restoreSeconds': round(elapsed, 3),
                  'databaseContentsMatch': True, 'allAttachmentHashesMatch': True,
                  'fixedVersionHttp': True, 'commentsHttp': True, 'attachmentDownloadHttp': True,
                  'releasePublicationHttp': True, 'releaseSnapshotsMatch': True,
                  'anonymousDenied': True, 'outsiderDenied': True, 'oldSessionsCleared': True}
        result['restrictedRuntimeAccount'] = True
        result['runtimeWriteHttp'] = True
        result.update(deletion)
        result.update(mcp_result)
        result['directProtectedUpdateAndDeleteDenied'] = True
        result['untouchedProjectPreserved'] = True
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

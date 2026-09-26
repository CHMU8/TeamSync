"""Bounded, reproducible read workload on a disposable restored TeamSync database."""
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime, timezone
import json
import math
import platform
import time
import uuid
import ops
from recovery_check import BrowserClient


def performance_check(root, config, base):
    if config['host'] != '127.0.0.1' or not config['database'].startswith('teamsync_test_') or not config['database'].endswith('_recovered'):
        raise ValueError('压测只允许本机恢复演练库')
    vendor = config['vendor']
    prefix = 'teamsync.' if vendor == 'postgresql' else ''
    project_id = str(uuid.uuid4())
    user_ids = [str(uuid.uuid4()) for _ in range(100)]
    item_ids = [str(uuid.uuid4()) for _ in range(1000)]
    with ops.Database(config) as db:
        admin = db.query(f"SELECT id FROM {prefix}ts_user WHERE username='platform'").decode().strip()
        db.query(f"INSERT INTO {prefix}ts_project(id,project_key,name,description,priority,status,owner_id,created_at,revision) "
                 f"VALUES('{project_id}','PERFCASE','性能验收隔离项目','本机测试数据',2,'ACTIVE','{admin}',CURRENT_TIMESTAMP,0)")
        db.query(f"INSERT INTO {prefix}ts_project_member(project_id,user_id,joined_at) VALUES('{project_id}','{admin}',CURRENT_TIMESTAMP); "
                 f"INSERT INTO {prefix}ts_project_role(project_id,user_id,role_code) VALUES('{project_id}','{admin}','MANAGER')")
        for index, user_id in enumerate(user_ids):
            db.query(f"INSERT INTO {prefix}ts_user(id,username,display_name,password_hash,enabled,platform_admin,created_at) "
                     f"SELECT '{user_id}','bench{index:03d}','压测成员{index:03d}',password_hash,TRUE,FALSE,CURRENT_TIMESTAMP "
                     f"FROM {prefix}ts_user WHERE id='{admin}'; "
                     f"INSERT INTO {prefix}ts_project_member(project_id,user_id,joined_at) VALUES('{project_id}','{user_id}',CURRENT_TIMESTAMP); "
                     f"INSERT INTO {prefix}ts_project_role(project_id,user_id,role_code) VALUES('{project_id}','{user_id}','DEVELOPMENT')")
        for start in range(0, 1000, 50):
            values = []
            for index in range(start, min(start + 50, 1000)):
                values.append(f"('{item_ids[index]}','{project_id}',{index+1},'PERFCASE-{index+1}','TASK',"
                              f"'性能任务{index+1}','性能测试工作项说明','', 'TODO',2,'{user_ids[index % 100]}',"
                              f"'{admin}',FALSE,'',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)")
            db.query(f"INSERT INTO {prefix}ts_work_item(id,project_id,serial_no,item_key,type,title,description,acceptance_criteria,"
                     "status,priority,owner_id,reporter_id,blocked,block_reason,created_at,updated_at,status_changed_at) VALUES "
                     + ','.join(values))
        registered = int(db.query(f'SELECT COUNT(*) FROM {prefix}ts_user').strip())
    clients = []
    for index in range(30):
        client = BrowserClient(base)
        client.login(f'bench{index:03d}')
        clients.append(client)
    endpoints = [
        ('projects', '/api/v1/projects?page=1&size=20'),
        ('projectDetail', '/api/v1/projects/' + project_id),
        ('workList', '/api/v1/projects/' + project_id + '/work-items?page=1&size=20'),
        ('workDetail', '/api/v1/projects/' + project_id + '/work-items/' + item_ids[0]),
        ('taskBoard', '/api/v1/boards/projects/' + project_id + '/work-items?type=TASK'),
    ]
    for client in clients:
        client.json(endpoints[0][1])
    print('开始本机压测：100 个专用账号，30 个并发会话，1000 个任务，600 次完整读取。', flush=True)
    def workload(client):
        readings = []
        for _ in range(4):
            for name, path in endpoints:
                started = time.perf_counter()
                try:
                    status, _ = client.request(path)
                except Exception:
                    status = 0
                readings.append((name, (time.perf_counter() - started) * 1000, status))
        return readings
    started = time.perf_counter()
    with ThreadPoolExecutor(max_workers=30) as executor:
        readings = [entry for group in executor.map(workload, clients) for entry in group]
    elapsed = time.perf_counter() - started
    metrics = {}
    for name, _ in endpoints:
        samples = [entry for entry in readings if entry[0] == name]
        times = sorted(entry[1] for entry in samples)
        metrics[name] = {'requests': len(samples), 'errors': sum(entry[2] != 200 for entry in samples),
                         'p50Ms': round(times[math.ceil(len(times) * .5)-1], 2),
                         'p95Ms': round(times[math.ceil(len(times) * .95)-1], 2),
                         'maxMs': round(times[-1], 2)}
    result = {'status': 'passed' if all(item['errors'] == 0 and item['p95Ms'] <= 1000 for item in metrics.values()) else 'failed',
              'scope': 'local-disposable-database', 'vendor': vendor, 'createdAt': datetime.now(timezone.utc).isoformat(),
              'machine': platform.machine(), 'system': platform.system(), 'connectionPool': 4,
              'benchmarkAccounts': 100, 'totalFixtureAccounts': registered, 'concurrentSessions': 30,
              'benchmarkTasks': 1000, 'requests': len(readings), 'elapsedSeconds': round(elapsed, 3),
              'targetP95Ms': 1000, 'metrics': metrics}
    report = root / '.runtime/verification' / vendor / 'performance.json'
    report.parent.mkdir(parents=True, exist_ok=True)
    report.write_text(json.dumps(result, ensure_ascii=False, indent=2) + '\n')
    return result

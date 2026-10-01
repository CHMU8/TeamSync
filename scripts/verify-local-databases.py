#!/usr/bin/env python3
"""Verify against disposable native databases. Never connects to the configured dev server."""
import argparse
import json
import os
from pathlib import Path
import shutil
import socket
import subprocess
import tempfile
import time
import uuid

ROOT = Path(__file__).resolve().parents[1]
parser = argparse.ArgumentParser()
parser.add_argument('--postgres-bin', type=Path, default=ROOT / '.tools/postgres/bin')
parser.add_argument('--postgres-client-bin', type=Path, help='Directory containing psql, pg_dump and pg_restore.')
parser.add_argument('--mysql-bin', type=Path, default=Path('/opt/homebrew/opt/mysql/bin'))
parser.add_argument('--database', choices=['all', 'postgresql', 'mysql'], default='all')
parser.add_argument('--recovery', action='store_true', help='Back up, restore into another empty database, and check restored HTTP flows.')
parser.add_argument('--performance', action='store_true', help='Run a bounded 30-user workload on the restored disposable database.')
parser.add_argument('--keep-until-enter', action='store_true', help='Keep temporary databases available for browser QA until Enter is pressed.')
args = parser.parse_args()
if args.performance and not args.recovery:
    parser.error('--performance requires --recovery')
run_id = uuid.uuid4().hex[:10]
work = Path(tempfile.mkdtemp(prefix='teamsync-dbcheck-', dir='/private/tmp' if Path('/private/tmp').is_dir() else None))
pg_data = work / 'postgres'
mysql_data = work / 'mysql'
pg_started = False
mysql_process = None
servers = {}
logs = []
base_env = dict(os.environ)
for key in list(base_env):
    if key.startswith(('TEAMSYNC_', 'SPRING_', 'PG', 'MYSQL_')):
        base_env.pop(key, None)

def free_port():
    with socket.socket() as sock:
        sock.bind(('127.0.0.1', 0))
        return sock.getsockname()[1]

def run(command, **kwargs):
    return subprocess.run([str(x) for x in command], check=True, env=base_env, **kwargs)

def wait_tcp(port, process=None):
    deadline = time.monotonic() + 35
    while time.monotonic() < deadline:
        if process is not None and process.poll() is not None:
            raise RuntimeError('Temporary database process exited')
        try:
            with socket.create_connection(('127.0.0.1', port), timeout=0.3):
                return
        except OSError:
            time.sleep(0.15)
    raise RuntimeError('Temporary database did not become ready')

try:
    run([ROOT / 'scripts/go.sh', 'build', '-trimpath', '-o', ROOT / '.runtime/go/teamsync', './cmd/teamsync'], cwd=ROOT)
    if args.recovery:
        run(['npm', 'run', 'build:web'], cwd=ROOT)
    if args.database in ('all', 'postgresql'):
        for binary in ['initdb', 'pg_ctl', 'postgres']:
            if not (args.postgres_bin / binary).is_file():
                raise RuntimeError('Missing PostgreSQL binary: ' + binary)
        port = free_port()
        pg_log = work / 'postgres.log'
        logs.append(pg_log)
        with (work / 'initdb.log').open('w') as log:
            run([args.postgres_bin / 'initdb', '-D', pg_data, '-U', 'teamsync_test_admin', '-A', 'trust', '-E', 'UTF8', '--locale=C'], stdout=log, stderr=subprocess.STDOUT)
        options = f'-h 127.0.0.1 -p {port} -k {work} -c timezone=UTC -c max_connections=20 -c shared_buffers=32MB'
        run([args.postgres_bin / 'pg_ctl', '-D', pg_data, '-l', pg_log, '-o', options, '-w', 'start'], stdout=subprocess.DEVNULL)
        pg_started = True
        name = 'teamsync_test_' + run_id
        client_candidates = [args.postgres_client_bin, args.postgres_bin, Path('/opt/homebrew/opt/libpq@16/bin')]
        if shutil.which('createdb'):
            client_candidates.append(Path(shutil.which('createdb')).parent)
        client_bin = next((p for p in client_candidates if p and (p / 'createdb').is_file()), None)
        if client_bin is None:
            raise RuntimeError('Missing PostgreSQL createdb client; pass --postgres-client-bin')
        run([client_bin / 'createdb', '-h', '127.0.0.1', '-p', str(port), '-U', 'teamsync_test_admin', name])
        servers['postgresql'] = {'url': f'jdbc:postgresql://127.0.0.1:{port}/{name}?currentSchema=teamsync', 'username': 'teamsync_test_admin', 'password': '', 'port': port}
    if args.database in ('all', 'mysql'):
        for binary in ['mysqld', 'mysql']:
            if not (args.mysql_bin / binary).is_file():
                raise RuntimeError('Missing MySQL binary: ' + binary)
        port = free_port()
        mysql_data.mkdir()
        mysql_log = work / 'mysql.log'
        logs.append(mysql_log)
        with (work / 'mysql-init.log').open('w') as log:
            run([args.mysql_bin / 'mysqld', '--no-defaults', '--initialize-insecure', f'--basedir={args.mysql_bin.parent}', f'--datadir={mysql_data}'], stdout=log, stderr=subprocess.STDOUT)
        mysql_log_handle = mysql_log.open('w')
        mysql_process = subprocess.Popen([str(args.mysql_bin / 'mysqld'), '--no-defaults', f'--basedir={args.mysql_bin.parent}', f'--datadir={mysql_data}', '--bind-address=127.0.0.1', f'--port={port}', f'--socket={work / "mysql.sock"}', f'--pid-file={work / "mysql.pid"}', '--mysqlx=OFF', '--max-connections=20', '--innodb-buffer-pool-size=64M'], stdout=mysql_log_handle, stderr=subprocess.STDOUT, env=base_env)
        wait_tcp(port, mysql_process)
        name = 'teamsync_test_' + run_id
        run([args.mysql_bin / 'mysql', '--no-defaults', '--no-login-paths', '--protocol=TCP', '-h127.0.0.1', f'-P{port}', '-uroot', '-e', f'CREATE DATABASE {name} CHARACTER SET utf8mb4 COLLATE utf8mb4_bin'])
        servers['mysql'] = {'url': f'jdbc:mysql://127.0.0.1:{port}/{name}?connectionTimeZone=UTC&forceConnectionTimeZoneToSession=true&characterEncoding=UTF-8&sslMode=DISABLED&allowPublicKeyRetrieval=true', 'username': 'root', 'password': '', 'port': port}
    state_path = ROOT / '.runtime/native-test-state.json'
    state_path.parent.mkdir(exist_ok=True)
    state_path.write_text(json.dumps({'work': str(work), 'servers': servers}, indent=2))
    for vendor, connection in servers.items():
        print(f'Running real {vendor} integration tests on temporary port {connection["port"]}', flush=True)
        test_env = dict(base_env)
        test_env.update({'TEAMSYNC_TEST_DATABASE': vendor, 'TEAMSYNC_TEST_DB_URL': connection['url'], 'TEAMSYNC_TEST_DB_USERNAME': connection['username'], 'TEAMSYNC_TEST_DB_PASSWORD': connection['password']})
        test_env.update({'TEAMSYNC_TEST_FILE_DIR': str(work / (vendor + '-files')), 'TEAMSYNC_KEEP_TEST_FILES': 'true' if args.recovery or args.keep_until_enter else 'false'})
        archive = ROOT / '.runtime/verification' / vendor
        archive.mkdir(parents=True, exist_ok=True)
        report = archive / 'go-test.jsonl'
        with report.open('w') as output:
            result = subprocess.run([str(ROOT / 'scripts/go.sh'), 'test', '-race', '-count=1', '-json', './...'], cwd=ROOT, env=test_env, stdout=output, stderr=subprocess.STDOUT)
        if result.returncode:
            print('\n'.join(report.read_text(errors='replace').splitlines()[-35:]), flush=True)
            raise RuntimeError(f'{vendor} Go integration verification failed')
        events = []
        for line in report.read_text().splitlines():
            try: events.append(json.loads(line))
            except json.JSONDecodeError: pass
        passed = sum(e.get('Action') == 'pass' and bool(e.get('Test')) for e in events)
        print(f'{vendor}: {passed} Go test cases passed, including real HTTP business flows', flush=True)
        if args.recovery:
            from recovery_check import recovery_check
            client_bin = args.postgres_client_bin
            if vendor == 'postgresql' and client_bin is None:
                candidates = [args.postgres_bin, Path('/opt/homebrew/opt/libpq@16/bin')]
                if shutil.which('psql'):
                    candidates.append(Path(shutil.which('psql')).parent)
                client_bin = next((path for path in candidates if (path / 'psql').is_file()), args.postgres_bin)
            recovery_check(ROOT, work, vendor, connection,
                           client_bin if vendor == 'postgresql' else args.mysql_bin,
                           ROOT / '.runtime/go/teamsync', base_env, args.performance)
            from upgrade_check import upgrade_check
            upgrade_check(ROOT, work, vendor, connection,
                          client_bin if vendor == 'postgresql' else args.mysql_bin,
                          ROOT / '.runtime/go/teamsync', base_env)
    print('All selected real-database integration checks passed.', flush=True)
    if args.keep_until_enter:
        input('Temporary databases are available for local browser QA. Press Enter to stop and remove them.\n')
except BaseException:
    for path in logs + [work / 'initdb.log', work / 'mysql-init.log']:
        if path.exists():
            print(path.name + ':\n' + '\n'.join(path.read_text(errors='replace').splitlines()[-18:]), flush=True)
    raise
finally:
    safe_to_remove = True
    if pg_started or (pg_data / "postmaster.pid").exists():
        result = subprocess.run([str(args.postgres_bin / 'pg_ctl'), '-D', str(pg_data), '-m', 'fast', '-w', 'stop'], stdout=subprocess.DEVNULL, stderr=subprocess.PIPE, env=base_env)
        safe_to_remove = result.returncode == 0
    if mysql_process is not None:
        mysql_process.terminate()
        try:
            mysql_process.wait(timeout=15)
        except subprocess.TimeoutExpired:
            mysql_process.kill()
            mysql_process.wait(timeout=5)
        mysql_log_handle.close()
    if safe_to_remove:
        shutil.rmtree(work)
        state = ROOT / '.runtime/native-test-state.json'
        if state.exists() and json.loads(state.read_text()).get('work') == str(work):
            state.unlink()
    else:
        print('Temporary server cleanup needs attention: ' + str(work), flush=True)

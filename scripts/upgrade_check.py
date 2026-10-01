"""Verify V4 data survives incremental upgrades through V7 on an isolated database."""
import hashlib
import json
from pathlib import Path
import subprocess
import urllib.parse
import uuid
import ops


def upgrade_check(root, work, vendor, connection, binaries, backend_binary, base_env):
    uri = urllib.parse.urlparse(connection['url'][5:])
    source_name = uri.path[1:]
    if uri.hostname != '127.0.0.1' or not source_name.startswith('teamsync_test_'):
        raise ValueError('升级演练仅允许本机隔离临时库')
    target_name = source_name + '_upgrade'
    source_config = {'vendor': vendor, 'host': uri.hostname, 'port': uri.port, 'database': source_name,
                     'username': connection['username'], 'password': connection['password'],
                     'binDirectory': str(binaries), 'filesDirectory': str(work / (vendor + '-upgrade-files'))}
    prefix = 'teamsync.' if vendor == 'postgresql' else ''
    with ops.Database(source_config) as source:
        create = 'CREATE DATABASE ' + ops.identifier(target_name, vendor)
        if vendor == 'mysql':
            create += ' CHARACTER SET utf8mb4 COLLATE utf8mb4_bin'
        source.query(create)
        password_hash = source.query(f"SELECT password_hash FROM {prefix}ts_user WHERE username='platform'").decode().strip()
    config = dict(source_config, database=target_name)
    files = Path(config['filesDirectory'])
    files.mkdir(mode=0o700, exist_ok=True)
    env = dict(base_env)
    env.update(SPRING_PROFILES_ACTIVE=vendor,
               TEAMSYNC_DB_URL=connection['url'].replace('/' + source_name, '/' + target_name, 1),
               TEAMSYNC_DB_USERNAME=connection['username'], TEAMSYNC_DB_PASSWORD=connection['password'],
               TEAMSYNC_MIGRATION_USERNAME=connection['username'], TEAMSYNC_MIGRATION_PASSWORD=connection['password'],
               TEAMSYNC_MIGRATION_INIT_SQL='SELECT 1', TEAMSYNC_FILE_DIR=str(files),
               TEAMSYNC_BOOTSTRAP_ENABLED='false')
    log = work / (vendor + '-upgrade.log')
    def migrate(target=None):
        command = [str(backend_binary), 'migrate']
        migration_env = dict(env, TEAMSYNC_ALLOW_MIGRATIONS='yes')
        if target is not None:
            migration_env['TEAMSYNC_MIGRATION_TARGET'] = str(target)
        else:
            migration_env.pop('TEAMSYNC_MIGRATION_TARGET', None)
        with log.open('ab') as output:
            result = subprocess.run(command, cwd=root, env=migration_env, stdout=output, stderr=subprocess.STDOUT)
        if result.returncode:
            report = root / '.runtime/verification' / vendor / 'upgrade-failed.log'
            report.parent.mkdir(parents=True, exist_ok=True)
            report.write_bytes(log.read_bytes())
            raise RuntimeError('隔离库增量迁移演练失败，诊断已保存至 ' + str(report))
    migrate(4)
    user, project, document, version, attachment, comment, item, storage = [str(uuid.uuid4()) for _ in range(8)]
    body = b'%PDF-1.4\nTeamSync upgrade fixture\n'
    (files / storage).write_bytes(body)
    checksum = hashlib.sha256(body).hexdigest()
    sql = f"""
        INSERT INTO {prefix}ts_user(id,username,display_name,password_hash,enabled,platform_admin,created_at)
          VALUES('{user}','upgradeuser','升级测试成员','{password_hash}',TRUE,TRUE,CURRENT_TIMESTAMP);
        INSERT INTO {prefix}ts_project(id,project_key,name,description,priority,status,owner_id,created_at,revision)
          VALUES('{project}','UPGRADE','升级前项目','保留项目说明',1,'ACTIVE','{user}',CURRENT_TIMESTAMP,3);
        INSERT INTO {prefix}ts_project_member(project_id,user_id,joined_at) VALUES('{project}','{user}',CURRENT_TIMESTAMP);
        INSERT INTO {prefix}ts_project_role(project_id,user_id,role_code) VALUES('{project}','{user}','MANAGER');
        INSERT INTO {prefix}ts_document(id,project_id,type,title,summary,draft_body,author_id,revision,latest_version_number,draft_dirty,created_at,updated_at)
          VALUES('{document}','{project}','MARKDOWN','升级前资料','摘要','固定版本内容','{user}',1,1,FALSE,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
        INSERT INTO {prefix}ts_document_version(id,document_id,version_number,version_label,title,summary,body,change_summary,published_by,published_at)
          VALUES('{version}','{document}',1,'v1','升级前资料','摘要','固定版本内容','首次发布','{user}',CURRENT_TIMESTAMP);
        UPDATE {prefix}ts_document SET current_version_id='{version}' WHERE id='{document}';
        INSERT INTO {prefix}ts_document_attachment(id,document_id,version_id,file_name,mime_type,byte_size,sha256,storage_key,uploaded_by,created_at)
          VALUES('{attachment}','{document}','{version}','proof.pdf','application/pdf',{len(body)},'{checksum}','{storage}','{user}',CURRENT_TIMESTAMP);
        INSERT INTO {prefix}ts_document_comment(id,document_id,version_id,author_id,body,request_key,request_hash,resolved,created_at)
          VALUES('{comment}','{document}','{version}','{user}','升级前评论','upgrade-comment','{'a'*64}',FALSE,CURRENT_TIMESTAMP);
        INSERT INTO {prefix}ts_work_item(id,project_id,serial_no,item_key,type,title,description,acceptance_criteria,status,priority,owner_id,reporter_id,blocked,block_reason,created_at,updated_at,status_changed_at)
          VALUES('{item}','{project}',1,'UPGRADE-1','TASK','升级前任务','任务说明','','TODO',1,'{user}','{user}',FALSE,'',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
    """
    with ops.Database(config) as database:
        database.query(sql)
        before = database.table_inventory()
    migrate()
    with ops.Database(config) as database:
        after = database.table_inventory()
        for table, fingerprint in before.items():
            if table.split('.')[-1] in ('flyway_schema_history', 'ts_project', 'ts_work_item'):
                continue
            if after.get(table) != fingerprint:
                raise AssertionError('升级改变了既有表内容: ' + table)
        if database.query(f"SELECT name,description,revision FROM {prefix}ts_project WHERE id='{project}'").decode().strip() != '升级前项目\t保留项目说明\t3':
            raise AssertionError('项目内容在升级后发生变化')
        if int(database.query(f"SELECT COUNT(*) FROM {prefix}ts_project WHERE id='{project}' AND parent_id IS NULL").strip()) != 1:
            raise AssertionError('既有项目升级后必须仍为根项目')
        if int(database.query(f"SELECT COUNT(*) FROM {prefix}ts_work_item WHERE id='{item}' AND title='升级前任务' AND target_version IS NULL").strip()) != 1:
            raise AssertionError('既有任务或新增字段默认值不正确')
        if int(database.query(f'SELECT COUNT(*) FROM {prefix}ts_schedule_settings').strip()) != 1:
            raise AssertionError('排期默认设置未正确初始化')
        ops.validate_references(database.references(), ops.file_inventory(files))
    result = {'vendor': vendor, 'status': 'passed', 'fromVersion': 4, 'toVersion': 7,
              'existingDataUnchanged': True, 'fixedVersionAndCommentsPreserved': True,
              'attachmentBindingPreserved': True, 'newScheduleDefaults': True}
    report = root / '.runtime/verification' / vendor / 'upgrade.json'
    report.write_text(json.dumps(result, ensure_ascii=False, indent=2) + '\n')
    print(json.dumps(result, ensure_ascii=False), flush=True)
    return result

"""Verify legacy V4 data and V10 plans survive upgrades through the current schema."""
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
    latest = max(int(path.name.split('__')[0][1:]) for path in (root / 'backend/migrations' / vendor).glob('V*.sql'))
    history = 'teamsync_meta.flyway_schema_history' if vendor == 'postgresql' else 'flyway_schema_history'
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
    subsystem, unknown_project, project_event, subsystem_event = [str(uuid.uuid4()) for _ in range(4)]
    legacy_bugs = {status: str(uuid.uuid4()) for status in ('TRIAGE', 'REOPENED', 'WONT_FIX', 'CANCELLED')}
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
        INSERT INTO {prefix}ts_project(id,project_key,name,description,priority,status,owner_id,created_at,revision)
          VALUES('{unknown_project}','UNKNOWN','缺少创建事件的旧项目','不推断创建者',2,'ACTIVE','{user}',CURRENT_TIMESTAMP,0);
        INSERT INTO {prefix}ts_subsystem(id,project_id,name,description,owner_id,restricted)
          VALUES('{subsystem}','{project}','升级前子系统','保留子系统说明','{user}',FALSE);
        INSERT INTO {prefix}ts_audit_event(id,project_id,actor_id,action,target_id,created_at)
          VALUES('{project_event}','{project}','{user}','PROJECT_CREATED','{project}',CURRENT_TIMESTAMP);
        INSERT INTO {prefix}ts_audit_event(id,project_id,actor_id,action,target_id,created_at)
          VALUES('{subsystem_event}','{project}','{user}','SUBSYSTEM_CREATED','{subsystem}',CURRENT_TIMESTAMP);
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
    for serial, (status, bug) in enumerate(legacy_bugs.items(), 2):
        sql += f"""
        INSERT INTO {prefix}ts_work_item(id,project_id,subsystem_id,serial_no,item_key,type,title,description,acceptance_criteria,status,priority,owner_id,reviewer_id,reporter_id,blocked,block_reason,created_at,updated_at,status_changed_at)
          VALUES('{bug}','{project}','{subsystem}',{serial},'UPGRADE-{serial}','BUG','升级前缺陷 {status}','保留历史描述','','{status}',1,'{user}','{user}','{user}',FALSE,'',CURRENT_TIMESTAMP,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP);
        """
    with ops.Database(config) as database:
        database.query(sql)
        before = database.table_inventory()
    migrate(10)
    group, linked, milestone = [str(uuid.uuid4()) for _ in range(3)]
    gantt_sql = f"""
        INSERT INTO {prefix}ts_gantt_plan(project_id,revision,updated_by,updated_at)
          VALUES('{project}',2,'{user}',CURRENT_TIMESTAMP);
        INSERT INTO {prefix}ts_gantt_task(project_id,id,title,notes,progress,milestone,sort_order)
          VALUES('{project}','{group}','原有甘特阶段','原阶段备注',0,FALSE,0);
        INSERT INTO {prefix}ts_gantt_task(project_id,id,parent_id,source_work_id,title,notes,start_date,end_date,progress,milestone,sort_order)
          VALUES('{project}','{linked}','{group}','{item}','原有甘特任务','原任务备注','2026-10-02','2026-10-04',100,FALSE,1);
        INSERT INTO {prefix}ts_gantt_task(project_id,id,parent_id,title,notes,start_date,end_date,progress,milestone,sort_order)
          VALUES('{project}','{milestone}','{group}','原有甘特里程碑','原里程碑备注','2026-10-06','2026-10-06',40,TRUE,2);
        INSERT INTO {prefix}ts_gantt_dependency(project_id,predecessor_id,successor_id,lag_days)
          VALUES('{project}','{linked}','{milestone}',1);
    """
    old_gantt_columns = 'id,parent_id,source_work_id,title,notes,start_date,end_date,progress,milestone,sort_order'
    with ops.Database(config) as database:
        database.query(gantt_sql)
        original_gantt = database.query(f"SELECT {old_gantt_columns} FROM {prefix}ts_gantt_task WHERE project_id='{project}' ORDER BY id")
    migrate()
    with ops.Database(config) as database:
        after = database.table_inventory()
        for table, fingerprint in before.items():
            if table.split('.')[-1] in ('flyway_schema_history', 'ts_project', 'ts_subsystem', 'ts_work_item'):
                continue
            if after.get(table) != fingerprint:
                raise AssertionError('升级改变了既有表内容: ' + table)
        if database.query(f"SELECT name,description,revision FROM {prefix}ts_project WHERE id='{project}'").decode().strip() != '升级前项目\t保留项目说明\t3':
            raise AssertionError('项目内容在升级后发生变化')
        if int(database.query(f"SELECT COUNT(*) FROM {prefix}ts_project WHERE id='{project}' AND parent_id IS NULL").strip()) != 1:
            raise AssertionError('既有项目升级后必须仍为根项目')
        if int(database.query(f"SELECT COUNT(*) FROM {prefix}ts_work_item WHERE id='{item}' AND title='升级前任务' AND target_version IS NULL").strip()) != 1:
            raise AssertionError('既有任务或新增字段默认值不正确')
        if database.query(f"SELECT creator_id FROM {prefix}ts_project WHERE id='{project}'").decode().strip() != user:
            raise AssertionError('未从项目创建事件恢复真实创建者')
        if int(database.query(f"SELECT COUNT(*) FROM {prefix}ts_project WHERE id='{unknown_project}' AND creator_id IS NULL").strip()) != 1:
            raise AssertionError('不应将缺少创建事件的旧项目归属当前负责人')
        if int(database.query(f"SELECT COUNT(*) FROM {prefix}ts_subsystem WHERE id='{subsystem}' AND creator_id='{user}' AND created_at IS NOT NULL AND description='保留子系统说明'").strip()) != 1:
            raise AssertionError('子系统创建者恢复或原内容保留失败')
        for previous, bug in legacy_bugs.items():
            expected = 'NEW' if previous in ('TRIAGE', 'REOPENED') else 'CLOSED'
            if int(database.query(f"SELECT COUNT(*) FROM {prefix}ts_work_item WHERE id='{bug}' AND status='{expected}' AND revision=1 AND description='保留历史描述'").strip()) != 1:
                raise AssertionError('旧 BUG 状态归并改变了原内容或使用了错误状态')
        restored_gantt = database.query(f"SELECT {old_gantt_columns} FROM {prefix}ts_gantt_task WHERE project_id='{project}' ORDER BY id")
        if restored_gantt != original_gantt:
            raise AssertionError('V11 升级改变了原有甘特任务字段或层级')
        if int(database.query(f"SELECT COUNT(*) FROM {prefix}ts_gantt_plan WHERE project_id='{project}' AND revision=2").strip()) != 1:
            raise AssertionError('V11 升级改变了原有甘特计划修订号')
        if int(database.query(f"SELECT COUNT(*) FROM {prefix}ts_gantt_dependency WHERE project_id='{project}' AND predecessor_id='{linked}' AND successor_id='{milestone}' AND lag_days=1").strip()) != 1:
            raise AssertionError('V11 升级丢失了原有甘特依赖')
        for task_id, expected_status in ((group, 'NOT_STARTED'), (linked, 'DONE'), (milestone, 'IN_PROGRESS')):
            if int(database.query(f"SELECT COUNT(*) FROM {prefix}ts_gantt_task WHERE id='{task_id}' AND status='{expected_status}' AND priority IS NULL AND actual_start_date IS NULL AND actual_end_date IS NULL").strip()) != 1:
                raise AssertionError('V11 没有按旧进度回填状态，或虚构了实际日期和优先级')
        if int(database.query(f'SELECT COUNT(*) FROM {prefix}ts_schedule_settings').strip()) != 1:
            raise AssertionError('排期默认设置未正确初始化')
        actual_version = database.query(f'SELECT version FROM {history} WHERE success=TRUE AND version IS NOT NULL ORDER BY installed_rank DESC LIMIT 1').decode().strip()
        if actual_version != str(latest):
            raise AssertionError('增量迁移没有到达当前程序最新版本')
        for table in ('ts_release', 'ts_release_document', 'ts_release_publication'):
            if int(database.query(f'SELECT COUNT(*) FROM {prefix}{table}').strip()) != 0:
                raise AssertionError('升级不应为旧项目虚构交付记录: ' + table)
        ops.validate_references(database.references(), ops.file_inventory(files))
    result = {'vendor': vendor, 'status': 'passed', 'fromVersion': 4, 'toVersion': latest,
              'existingContentPreserved': True, 'fixedVersionAndCommentsPreserved': True,
              'attachmentBindingPreserved': True, 'newScheduleDefaults': True,
              'creatorsRecoveredFromAudit': True, 'unknownCreatorsNotGuessed': True,
              'legacyBugStatesNormalized': True, 'existingV10GanttPreserved': True,
              'ganttStatusBackfillVerified': True, 'deliveryTablesCreatedWithoutFakeRecords': True}
    report = root / '.runtime/verification' / vendor / 'upgrade.json'
    report.write_text(json.dumps(result, ensure_ascii=False, indent=2) + '\n')
    print(json.dumps(result, ensure_ascii=False), flush=True)
    return result

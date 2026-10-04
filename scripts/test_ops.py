import hashlib
import importlib.util
import io
import json
from pathlib import Path
import shutil
import subprocess
import sys
import tarfile
import tempfile
import unittest
from types import SimpleNamespace
from unittest.mock import patch
import ops

spec = importlib.util.spec_from_file_location('verify_release', Path(__file__).with_name('verify-release.py'))
release = importlib.util.module_from_spec(spec)
spec.loader.exec_module(release)
deploy_spec = importlib.util.spec_from_file_location('deploy_release', Path(__file__).with_name('deploy-release.py'))
deployment = importlib.util.module_from_spec(deploy_spec)
deploy_spec.loader.exec_module(deployment)


class OperationsSafetyTest(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory(prefix='teamsync-ops-test-')
        self.root = Path(self.temp.name)

    def tearDown(self):
        self.temp.cleanup()

    def backup_fixture(self, member='proof-file', body=b'attachment'):
        directory = self.root / 'backup'
        directory.mkdir()
        (directory / 'database.dump').write_bytes(b'opaque-database-backup')
        with tarfile.open(directory / 'attachments.tar.gz', 'w:gz') as archive:
            entry = tarfile.TarInfo(member)
            entry.size = len(body)
            archive.addfile(entry, io.BytesIO(body))
        data = {'schemaVersion': 1, 'vendor': 'postgresql', 'database': 'database.dump',
                'sourceIdentity': 'a-different-source', 'tables': {}, 'references': {},
                'attachments': {member: {'bytes': len(body), 'sha256': hashlib.sha256(body).hexdigest()}},
                'checksums': {name: ops.digest_file(directory / name)
                              for name in ('database.dump', 'attachments.tar.gz')}}
        ops.write_manifest(directory, data)
        return directory, data

    def test_backup_verification_detects_corrupted_database(self):
        directory, _ = self.backup_fixture()
        ops.verify(directory)
        (directory / 'database.dump').write_bytes(b'tampered')
        with self.assertRaisesRegex(ValueError, '哈希'):
            ops.verify(directory)

    def test_restore_rejects_path_traversal_even_with_matching_archive_checksum(self):
        directory, _ = self.backup_fixture('../escape')
        with self.assertRaisesRegex(ValueError, '危险'):
            ops.verify(directory)
        self.assertFalse((self.root / 'escape').exists())

    def test_attachment_metadata_must_match_file_content(self):
        with self.assertRaisesRegex(ValueError, '附件缺失'):
            ops.validate_references({'key': {'bytes': 9, 'sha256': 'a'}},
                                    {'key': {'bytes': 9, 'sha256': 'b'}})

    def test_restore_refuses_nonempty_target_database_before_running_restore(self):
        directory, _ = self.backup_fixture()
        config = {'vendor': 'postgresql', 'host': '127.0.0.1', 'port': 5432, 'database': 'recovery',
                  'username': 'owner', 'password': '', 'filesDirectory': str(self.root / 'files')}
        with patch('ops.Database', autospec=True) as constructor:
            db = constructor.return_value
            db.__enter__.return_value = db
            db.table_names.return_value = [('teamsync', 'ts_user')]
            with self.assertRaisesRegex(ValueError, '不是空库'):
                ops.restore(config, directory, offline=True)
            db.restore.assert_not_called()

    def test_restore_refuses_existing_attachment_directory(self):
        directory, _ = self.backup_fixture()
        files = self.root / 'files'
        files.mkdir()
        (files / 'keep').write_text('existing')
        config = {'vendor': 'postgresql', 'host': '127.0.0.1', 'port': 5432, 'database': 'recovery',
                  'username': 'owner', 'password': '', 'filesDirectory': str(files)}
        with self.assertRaisesRegex(ValueError, '必须不存在或为空'):
            ops.restore(config, directory, offline=True)
        self.assertEqual((files / 'keep').read_text(), 'existing')

    def test_backup_and_restore_require_explicit_offline_declaration(self):
        with self.assertRaisesRegex(ValueError, 'offline'):
            ops.backup({}, self.root / 'new')
        with self.assertRaisesRegex(ValueError, 'offline'):
            ops.restore({}, self.root / 'new')

    def test_credentials_require_private_permissions(self):
        file = self.root / 'config.json'
        file.write_text('{}')
        file.chmod(0o644)
        with self.assertRaisesRegex(ValueError, '0600'):
            ops.read_config(file)

    def test_release_rejects_tampering_dirty_builds_and_extra_files(self):
        directory = self.root / 'release'
        data = {}
        for name in ['backend/teamsync', 'frontend/index.html', 'compose.yml']:
            file = directory / name
            file.parent.mkdir(parents=True, exist_ok=True)
            file.write_text(name)
            data[name] = ops.digest_file(file)
        manifest = {'schemaVersion': 1, 'gitCommit': 'a' * 40, 'tag': 'a' * 12, 'dirty': False, 'files': data}
        (directory / 'release.json').write_text(json.dumps(manifest))
        release.verify_release(directory)
        (directory / 'unexpected').write_text('not-in-release')
        with self.assertRaisesRegex(ValueError, '清单以外'):
            release.verify_release(directory)
        (directory / 'unexpected').unlink()
        manifest['dirty'] = True
        manifest['tag'] += '-dirty'
        (directory / 'release.json').write_text(json.dumps(manifest))
        with self.assertRaisesRegex(ValueError, '未提交'):
            release.verify_release(directory)
        manifest['dirty'] = False
        manifest['tag'] = 'a' * 12
        (directory / 'release.json').write_text(json.dumps(manifest))
        (directory / 'backend/teamsync').write_text('changed')
        with self.assertRaisesRegex(ValueError, '校验失败'):
            release.verify_release(directory)

    def test_deployment_check_does_not_create_files_inside_release(self):
        directory = self.root / 'release'
        source = Path(__file__).parent
        checksums = {}
        for name in ['backend/teamsync', 'frontend/index.html', 'compose.yml']:
            file = directory / name
            file.parent.mkdir(parents=True, exist_ok=True)
            file.write_text(name)
            checksums[name] = ops.digest_file(file)
        for name in ['deploy-release.py', 'ops.py', 'verify-release.py']:
            file = directory / 'scripts' / name
            file.parent.mkdir(parents=True, exist_ok=True)
            shutil.copy2(source / name, file)
            checksums[f'scripts/{name}'] = ops.digest_file(file)
        manifest = {'schemaVersion': 1, 'gitCommit': 'a' * 40, 'tag': 'a' * 12,
                    'dirty': False, 'files': checksums}
        (directory / 'release.json').write_text(json.dumps(manifest))
        result = subprocess.run([sys.executable, str(directory / 'scripts/deploy-release.py'), 'check',
                                 '--config', str(self.root / 'missing-deploy.json'), '--release', str(directory)],
                                capture_output=True, text=True)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn('missing-deploy.json', result.stderr)
        release.verify_release(directory)

    def test_deployment_refuses_migration_target_override_and_backup_mismatch(self):
        root = self.root / 'service'
        backup_file = self.root / 'ops.json'
        backup_file.write_text(json.dumps({'vendor': 'postgresql', 'host': '127.0.0.1', 'port': 5433,
            'database': 'teamsync', 'username': 'migrator', 'password': 'test-only',
            'filesDirectory': str(root / 'shared/files')}))
        backup_file.chmod(0o600)
        config = {'environment': 'development', 'serviceName': 'teamsync', 'serviceUser': 'teamsync',
                  'rootDirectory': str(root),  'port': 18088,
                  'backupConfigFile': str(backup_file), 'runtime': {
                      'SPRING_PROFILES_ACTIVE': 'postgresql',
                      'TEAMSYNC_DB_URL': 'jdbc:postgresql://127.0.0.1:5433/teamsync',
                      'TEAMSYNC_DB_USERNAME': 'app', 'TEAMSYNC_DB_PASSWORD': 'test-only',
                      'TEAMSYNC_SECURE_COOKIE': 'false'},
                  'migration': {'TEAMSYNC_DB_URL': 'jdbc:postgresql://unexpected/production'}}
        config_file = self.root / 'deploy.json'
        config_file.write_text(json.dumps(config))
        config_file.chmod(0o600)
        with self.assertRaisesRegex(ValueError, '迁移配置'):
            deployment.load_config(config_file)
        config['migration'] = {'TEAMSYNC_MIGRATION_USERNAME': 'migrator',
                               'TEAMSYNC_MIGRATION_PASSWORD': 'test-only',
                               'TEAMSYNC_MIGRATION_INIT_SQL': 'SET ROLE teamsync_owner'}
        config['runtime']['TEAMSYNC_DB_URL'] = 'jdbc:postgresql://127.0.0.1:5433/another_database'
        config_file.write_text(json.dumps(config))
        with patch.object(deployment.subprocess, 'run', return_value=SimpleNamespace(
                returncode=0, stderr='openjdk version "21.0.1"', stdout='')):
            with self.assertRaisesRegex(ValueError, '同一个回环数据库'):
                deployment.load_config(config_file)

    def test_deployment_checks_migration_credentials_before_service_stop(self):
        config_file = self.root / 'deploy.json'
        backup_file = self.root / 'ops.json'
        config = {'environment': 'development', 'serviceName': 'teamsync', 'serviceUser': 'teamsync',
                  'rootDirectory': str(self.root / 'service'),
                  'port': 18088, 'backupConfigFile': str(backup_file),
                  'runtime': {'SPRING_PROFILES_ACTIVE': 'postgresql',
                              'TEAMSYNC_DB_URL': 'jdbc:postgresql://127.0.0.1:5433/teamsync',
                              'TEAMSYNC_DB_USERNAME': 'app', 'TEAMSYNC_DB_PASSWORD': 'test-only'}}
        config_file.write_text(json.dumps(config))
        config_file.chmod(0o600)
        with self.assertRaisesRegex(ValueError, '独立迁移凭据'):
            deployment.load_config(config_file)
        config['migration'] = {'TEAMSYNC_MIGRATION_USERNAME': 'app',
                               'TEAMSYNC_MIGRATION_PASSWORD': 'test-only'}
        config_file.write_text(json.dumps(config))
        with self.assertRaisesRegex(ValueError, '运行账号不同'):
            deployment.load_config(config_file)

    def test_public_origin_is_exported_and_invalid_origins_are_rejected_before_activation(self):
        root = self.root / 'service'
        backup_file = self.root / 'ops.json'
        backup_file.write_text(json.dumps({'vendor': 'postgresql', 'host': '127.0.0.1', 'port': 5433,
            'database': 'teamsync', 'username': 'migrator', 'password': 'test-only',
            'filesDirectory': str(root / 'shared/files')}))
        backup_file.chmod(0o600)
        config = {'environment': 'development', 'serviceName': 'teamsync', 'serviceUser': 'teamsync',
                  'rootDirectory': str(root), 'port': 18088, 'backupConfigFile': str(backup_file),
                  'runtime': {'SPRING_PROFILES_ACTIVE': 'postgresql',
                              'TEAMSYNC_DB_URL': 'jdbc:postgresql://127.0.0.1:5433/teamsync',
                              'TEAMSYNC_DB_USERNAME': 'app', 'TEAMSYNC_DB_PASSWORD': 'test-only',
                              'TEAMSYNC_PUBLIC_URL': 'https://teamsync.example.internal'},
                  'migration': {'TEAMSYNC_MIGRATION_USERNAME': 'migrator',
                                'TEAMSYNC_MIGRATION_PASSWORD': 'test-only'}}
        file = self.root / 'deploy.json'
        file.write_text(json.dumps(config))
        file.chmod(0o600)
        accepted, _ = deployment.load_config(file)
        self.assertEqual(deployment.runtime_env(accepted)['TEAMSYNC_PUBLIC_URL'], 'https://teamsync.example.internal')
        for origin in ['https://user:private@example.internal', 'https://example.internal/path',
                       'https://example.internal?token=private', 'https://example.internal:bad',
                       'https://invalid host', 'javascript:alert(1)']:
            config['runtime']['TEAMSYNC_PUBLIC_URL'] = origin
            file.write_text(json.dumps(config))
            with self.assertRaisesRegex(ValueError, 'TEAMSYNC_PUBLIC_URL') as caught:
                deployment.load_config(file)
            self.assertNotIn('private', str(caught.exception))


if __name__ == '__main__':
    unittest.main()

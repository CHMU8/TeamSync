ALTER TABLE teamsync.ts_code_repository
 ADD COLUMN remote_url VARCHAR(1024) NOT NULL DEFAULT '';
ALTER TABLE teamsync.ts_code_repository ALTER COLUMN gitlab_project_id DROP NOT NULL;
UPDATE teamsync.ts_code_repository SET remote_url=base_url || '/' || project_path || '.git';

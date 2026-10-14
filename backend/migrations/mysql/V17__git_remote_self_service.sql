ALTER TABLE ts_code_repository
 ADD COLUMN remote_url VARCHAR(1024) NOT NULL DEFAULT '',
 MODIFY COLUMN gitlab_project_id VARCHAR(32) NULL;
UPDATE ts_code_repository SET remote_url=CONCAT(base_url,'/',project_path,'.git');

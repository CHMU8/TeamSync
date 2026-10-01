ALTER TABLE teamsync.ts_project ADD COLUMN target_date DATE;
ALTER TABLE teamsync.ts_work_item ADD COLUMN target_version VARCHAR(64);
CREATE INDEX idx_work_project_target_version ON teamsync.ts_work_item(project_id,target_version);

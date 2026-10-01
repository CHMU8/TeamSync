ALTER TABLE ts_project ADD COLUMN target_date DATE NULL;
ALTER TABLE ts_work_item ADD COLUMN target_version VARCHAR(64) NULL;
CREATE INDEX idx_work_project_target_version ON ts_work_item(project_id,target_version);

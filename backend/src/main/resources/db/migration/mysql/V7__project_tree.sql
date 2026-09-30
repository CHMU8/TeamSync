ALTER TABLE ts_project
  ADD COLUMN parent_id VARCHAR(36) NULL,
  ADD CONSTRAINT fk_project_parent FOREIGN KEY (parent_id) REFERENCES ts_project(id);
CREATE INDEX idx_project_parent ON ts_project(parent_id);

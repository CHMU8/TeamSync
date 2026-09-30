ALTER TABLE teamsync.ts_project
  ADD COLUMN parent_id VARCHAR(36) REFERENCES teamsync.ts_project(id);
CREATE INDEX idx_project_parent ON teamsync.ts_project(parent_id);

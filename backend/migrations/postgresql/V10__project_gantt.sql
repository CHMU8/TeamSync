CREATE TABLE teamsync.ts_gantt_plan (
  project_id VARCHAR(36) PRIMARY KEY REFERENCES teamsync.ts_project(id) ON DELETE CASCADE,
  revision BIGINT NOT NULL DEFAULT 0,
  updated_by VARCHAR(36) NOT NULL REFERENCES teamsync.ts_user(id),
  updated_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
  request_key VARCHAR(36),
  request_hash VARCHAR(64),
  request_actor_id VARCHAR(36) REFERENCES teamsync.ts_user(id)
);

CREATE TABLE teamsync.ts_gantt_task (
  project_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_gantt_plan(project_id) ON DELETE CASCADE,
  id VARCHAR(36) NOT NULL,
  parent_id VARCHAR(36),
  subsystem_id VARCHAR(36),
  source_work_id VARCHAR(36) REFERENCES teamsync.ts_work_item(id) ON DELETE SET NULL,
  owner_id VARCHAR(36) REFERENCES teamsync.ts_user(id),
  title VARCHAR(200) NOT NULL,
  notes TEXT NOT NULL,
  start_date DATE,
  end_date DATE,
  progress INTEGER NOT NULL CHECK (progress BETWEEN 0 AND 100),
  milestone BOOLEAN NOT NULL DEFAULT FALSE,
  sort_order INTEGER NOT NULL CHECK (sort_order >= 0),
  PRIMARY KEY (project_id,id),
  FOREIGN KEY (project_id,parent_id) REFERENCES teamsync.ts_gantt_task(project_id,id) ON DELETE CASCADE,
  FOREIGN KEY (project_id,subsystem_id) REFERENCES teamsync.ts_subsystem(project_id,id) ON DELETE CASCADE,
  CHECK ((start_date IS NULL AND end_date IS NULL) OR (start_date IS NOT NULL AND end_date IS NOT NULL AND end_date >= start_date)),
  CHECK (milestone=FALSE OR start_date IS NULL OR start_date=end_date)
);
CREATE INDEX idx_gantt_task_order ON teamsync.ts_gantt_task(project_id,sort_order);
CREATE INDEX idx_gantt_task_source ON teamsync.ts_gantt_task(source_work_id);

CREATE TABLE teamsync.ts_gantt_dependency (
  project_id VARCHAR(36) NOT NULL,
  predecessor_id VARCHAR(36) NOT NULL,
  successor_id VARCHAR(36) NOT NULL,
  lag_days INTEGER NOT NULL DEFAULT 0 CHECK (lag_days BETWEEN 0 AND 365),
  PRIMARY KEY (project_id,predecessor_id,successor_id),
  FOREIGN KEY (project_id,predecessor_id) REFERENCES teamsync.ts_gantt_task(project_id,id) ON DELETE CASCADE,
  FOREIGN KEY (project_id,successor_id) REFERENCES teamsync.ts_gantt_task(project_id,id) ON DELETE CASCADE,
  CHECK (predecessor_id <> successor_id)
);

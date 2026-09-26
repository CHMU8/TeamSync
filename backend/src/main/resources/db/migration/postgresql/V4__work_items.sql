ALTER TABLE teamsync.ts_document ADD CONSTRAINT uq_document_project_id UNIQUE (project_id, id);

CREATE TABLE teamsync.ts_work_item (
  id VARCHAR(36) PRIMARY KEY,
  project_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_project(id),
  subsystem_id VARCHAR(36),
  serial_no INTEGER NOT NULL CHECK (serial_no > 0),
  item_key VARCHAR(32) NOT NULL,
  type VARCHAR(16) NOT NULL CHECK (type IN ('REQUIREMENT', 'TASK', 'BUG')),
  title VARCHAR(200) NOT NULL,
  description TEXT NOT NULL,
  acceptance_criteria TEXT NOT NULL,
  status VARCHAR(24) NOT NULL,
  priority SMALLINT NOT NULL CHECK (priority BETWEEN 0 AND 3),
  severity VARCHAR(16) CHECK (severity IN ('BLOCKER', 'CRITICAL', 'MAJOR', 'MINOR')),
  owner_id VARCHAR(36) REFERENCES teamsync.ts_user(id),
  reviewer_id VARCHAR(36) REFERENCES teamsync.ts_user(id),
  reporter_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_user(id),
  parent_id VARCHAR(36),
  duplicate_of VARCHAR(36),
  target_date DATE,
  estimated_hours DECIMAL(8,2) CHECK (estimated_hours >= 0),
  blocked BOOLEAN NOT NULL DEFAULT FALSE,
  block_reason TEXT NOT NULL,
  detected_version VARCHAR(64),
  environment VARCHAR(200),
  steps_to_reproduce TEXT,
  expected_result TEXT,
  actual_result TEXT,
  frequency VARCHAR(24),
  fix_summary TEXT,
  fix_version VARCHAR(64),
  verification_note TEXT,
  disposition_type VARCHAR(24) CHECK (disposition_type IN ('DUPLICATE', 'NOT_BUG', 'CANNOT_REPRODUCE', 'OTHER')),
  disposition_reason TEXT,
  revision BIGINT NOT NULL DEFAULT 0,
  created_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
  updated_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
  status_changed_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
  UNIQUE (project_id, serial_no),
  UNIQUE (project_id, id),
  FOREIGN KEY (project_id, subsystem_id) REFERENCES teamsync.ts_subsystem(project_id, id),
  FOREIGN KEY (project_id, parent_id) REFERENCES teamsync.ts_work_item(project_id, id),
  FOREIGN KEY (project_id, duplicate_of) REFERENCES teamsync.ts_work_item(project_id, id)
);
CREATE INDEX idx_work_item_project_status ON teamsync.ts_work_item(project_id, status, updated_at DESC);
CREATE INDEX idx_work_item_owner_status ON teamsync.ts_work_item(owner_id, status, updated_at DESC);

CREATE TABLE teamsync.ts_work_collaborator (
  item_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_work_item(id),
  user_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_user(id),
  PRIMARY KEY (item_id, user_id)
);

CREATE TABLE teamsync.ts_work_event (
  id VARCHAR(36) PRIMARY KEY,
  item_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_work_item(id),
  actor_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_user(id),
  action VARCHAR(64) NOT NULL,
  from_status VARCHAR(24),
  to_status VARCHAR(24),
  note TEXT NOT NULL,
  created_at TIMESTAMP(6) WITH TIME ZONE NOT NULL
);
CREATE INDEX idx_work_event_item_time ON teamsync.ts_work_event(item_id, created_at, id);

CREATE TABLE teamsync.ts_work_document (
  project_id VARCHAR(36) NOT NULL,
  item_id VARCHAR(36) NOT NULL,
  document_id VARCHAR(36) NOT NULL,
  version_id VARCHAR(36) NOT NULL,
  created_by VARCHAR(36) NOT NULL REFERENCES teamsync.ts_user(id),
  created_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
  PRIMARY KEY (item_id, version_id),
  FOREIGN KEY (project_id, item_id) REFERENCES teamsync.ts_work_item(project_id, id),
  FOREIGN KEY (project_id, document_id) REFERENCES teamsync.ts_document(project_id, id),
  FOREIGN KEY (document_id, version_id) REFERENCES teamsync.ts_document_version(document_id, id)
);

CREATE TABLE teamsync.ts_work_dependency (
  project_id VARCHAR(36) NOT NULL,
  predecessor_id VARCHAR(36) NOT NULL,
  successor_id VARCHAR(36) NOT NULL,
  created_by VARCHAR(36) NOT NULL REFERENCES teamsync.ts_user(id),
  created_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
  PRIMARY KEY (predecessor_id, successor_id),
  CHECK (predecessor_id <> successor_id),
  FOREIGN KEY (project_id, predecessor_id) REFERENCES teamsync.ts_work_item(project_id, id),
  FOREIGN KEY (project_id, successor_id) REFERENCES teamsync.ts_work_item(project_id, id)
);

CREATE TABLE teamsync.ts_work_attachment (
  id VARCHAR(36) PRIMARY KEY,
  project_id VARCHAR(36) NOT NULL,
  item_id VARCHAR(36) NOT NULL,
  file_name VARCHAR(200) NOT NULL,
  mime_type VARCHAR(100) NOT NULL,
  byte_size BIGINT NOT NULL CHECK (byte_size > 0 AND byte_size <= 20971520),
  sha256 CHAR(64) NOT NULL,
  storage_key VARCHAR(64) NOT NULL UNIQUE,
  uploaded_by VARCHAR(36) NOT NULL REFERENCES teamsync.ts_user(id),
  created_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
  FOREIGN KEY (project_id, item_id) REFERENCES teamsync.ts_work_item(project_id, id)
);
CREATE INDEX idx_work_attachment_item ON teamsync.ts_work_attachment(item_id, created_at);

CREATE TABLE teamsync.ts_work_comment (
  id VARCHAR(36) PRIMARY KEY,
  item_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_work_item(id),
  parent_id VARCHAR(36),
  author_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_user(id),
  body TEXT NOT NULL,
  request_key VARCHAR(64) NOT NULL,
  request_hash CHAR(64) NOT NULL,
  created_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
  UNIQUE (item_id, id),
  UNIQUE (item_id, author_id, request_key),
  FOREIGN KEY (item_id, parent_id) REFERENCES teamsync.ts_work_comment(item_id, id)
);
CREATE INDEX idx_work_comment_item_time ON teamsync.ts_work_comment(item_id, created_at, id);

CREATE TABLE teamsync.ts_work_notification (
  id VARCHAR(36) PRIMARY KEY,
  user_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_user(id),
  project_id VARCHAR(36) NOT NULL,
  item_id VARCHAR(36) NOT NULL,
  event_type VARCHAR(24) NOT NULL CHECK (event_type IN ('ASSIGNED', 'VERIFY', 'COMMENT', 'MENTION', 'STATUS')),
  source_id VARCHAR(36) NOT NULL,
  created_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
  read_at TIMESTAMP(6) WITH TIME ZONE,
  UNIQUE (user_id, event_type, source_id),
  FOREIGN KEY (project_id, item_id) REFERENCES teamsync.ts_work_item(project_id, id)
);
CREATE INDEX idx_work_notification_user_time ON teamsync.ts_work_notification(user_id, created_at DESC);

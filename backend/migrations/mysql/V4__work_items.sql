ALTER TABLE ts_document ADD CONSTRAINT uq_document_project_id UNIQUE (project_id, id);

CREATE TABLE ts_work_item (
  id VARCHAR(36) PRIMARY KEY,
  project_id VARCHAR(36) NOT NULL,
  subsystem_id VARCHAR(36) NULL,
  serial_no INTEGER NOT NULL CHECK (serial_no > 0),
  item_key VARCHAR(32) NOT NULL,
  type VARCHAR(16) NOT NULL CHECK (type IN ('REQUIREMENT', 'TASK', 'BUG')),
  title VARCHAR(200) NOT NULL,
  description TEXT NOT NULL,
  acceptance_criteria TEXT NOT NULL,
  status VARCHAR(24) NOT NULL,
  priority SMALLINT NOT NULL CHECK (priority BETWEEN 0 AND 3),
  severity VARCHAR(16) NULL CHECK (severity IN ('BLOCKER', 'CRITICAL', 'MAJOR', 'MINOR')),
  owner_id VARCHAR(36) NULL,
  reviewer_id VARCHAR(36) NULL,
  reporter_id VARCHAR(36) NOT NULL,
  parent_id VARCHAR(36) NULL,
  duplicate_of VARCHAR(36) NULL,
  target_date DATE NULL,
  estimated_hours DECIMAL(8,2) NULL CHECK (estimated_hours >= 0),
  blocked BOOLEAN NOT NULL DEFAULT FALSE,
  block_reason TEXT NOT NULL,
  detected_version VARCHAR(64) NULL,
  environment VARCHAR(200) NULL,
  steps_to_reproduce TEXT NULL,
  expected_result TEXT NULL,
  actual_result TEXT NULL,
  frequency VARCHAR(24) NULL,
  fix_summary TEXT NULL,
  fix_version VARCHAR(64) NULL,
  verification_note TEXT NULL,
  disposition_type VARCHAR(24) NULL CHECK (disposition_type IN ('DUPLICATE', 'NOT_BUG', 'CANNOT_REPRODUCE', 'OTHER')),
  disposition_reason TEXT NULL,
  revision BIGINT NOT NULL DEFAULT 0,
  created_at DATETIME(6) NOT NULL,
  updated_at DATETIME(6) NOT NULL,
  status_changed_at DATETIME(6) NOT NULL,
  UNIQUE (project_id, serial_no),
  UNIQUE (project_id, id),
  FOREIGN KEY (project_id) REFERENCES ts_project(id),
  FOREIGN KEY (project_id, subsystem_id) REFERENCES ts_subsystem(project_id, id),
  FOREIGN KEY (owner_id) REFERENCES ts_user(id),
  FOREIGN KEY (reviewer_id) REFERENCES ts_user(id),
  FOREIGN KEY (reporter_id) REFERENCES ts_user(id),
  FOREIGN KEY (project_id, parent_id) REFERENCES ts_work_item(project_id, id),
  FOREIGN KEY (project_id, duplicate_of) REFERENCES ts_work_item(project_id, id),
  INDEX idx_work_item_project_status(project_id, status, updated_at DESC),
  INDEX idx_work_item_owner_status(owner_id, status, updated_at DESC)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE ts_work_collaborator (
  item_id VARCHAR(36) NOT NULL,
  user_id VARCHAR(36) NOT NULL,
  PRIMARY KEY (item_id, user_id),
  FOREIGN KEY (item_id) REFERENCES ts_work_item(id),
  FOREIGN KEY (user_id) REFERENCES ts_user(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE ts_work_event (
  id VARCHAR(36) PRIMARY KEY,
  item_id VARCHAR(36) NOT NULL,
  actor_id VARCHAR(36) NOT NULL,
  action VARCHAR(64) NOT NULL,
  from_status VARCHAR(24) NULL,
  to_status VARCHAR(24) NULL,
  note TEXT NOT NULL,
  created_at DATETIME(6) NOT NULL,
  FOREIGN KEY (item_id) REFERENCES ts_work_item(id),
  FOREIGN KEY (actor_id) REFERENCES ts_user(id),
  INDEX idx_work_event_item_time(item_id, created_at, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE ts_work_document (
  project_id VARCHAR(36) NOT NULL,
  item_id VARCHAR(36) NOT NULL,
  document_id VARCHAR(36) NOT NULL,
  version_id VARCHAR(36) NOT NULL,
  created_by VARCHAR(36) NOT NULL,
  created_at DATETIME(6) NOT NULL,
  PRIMARY KEY (item_id, version_id),
  FOREIGN KEY (project_id, item_id) REFERENCES ts_work_item(project_id, id),
  FOREIGN KEY (project_id, document_id) REFERENCES ts_document(project_id, id),
  FOREIGN KEY (document_id, version_id) REFERENCES ts_document_version(document_id, id),
  FOREIGN KEY (created_by) REFERENCES ts_user(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE ts_work_dependency (
  project_id VARCHAR(36) NOT NULL,
  predecessor_id VARCHAR(36) NOT NULL,
  successor_id VARCHAR(36) NOT NULL,
  created_by VARCHAR(36) NOT NULL,
  created_at DATETIME(6) NOT NULL,
  PRIMARY KEY (predecessor_id, successor_id),
  CHECK (predecessor_id <> successor_id),
  FOREIGN KEY (project_id, predecessor_id) REFERENCES ts_work_item(project_id, id),
  FOREIGN KEY (project_id, successor_id) REFERENCES ts_work_item(project_id, id),
  FOREIGN KEY (created_by) REFERENCES ts_user(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE ts_work_attachment (
  id VARCHAR(36) PRIMARY KEY,
  project_id VARCHAR(36) NOT NULL,
  item_id VARCHAR(36) NOT NULL,
  file_name VARCHAR(200) NOT NULL,
  mime_type VARCHAR(100) NOT NULL,
  byte_size BIGINT NOT NULL CHECK (byte_size > 0 AND byte_size <= 20971520),
  sha256 CHAR(64) NOT NULL,
  storage_key VARCHAR(64) NOT NULL UNIQUE,
  uploaded_by VARCHAR(36) NOT NULL,
  created_at DATETIME(6) NOT NULL,
  FOREIGN KEY (project_id, item_id) REFERENCES ts_work_item(project_id, id),
  FOREIGN KEY (uploaded_by) REFERENCES ts_user(id),
  INDEX idx_work_attachment_item(item_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE ts_work_comment (
  id VARCHAR(36) PRIMARY KEY,
  item_id VARCHAR(36) NOT NULL,
  parent_id VARCHAR(36) NULL,
  author_id VARCHAR(36) NOT NULL,
  body TEXT NOT NULL,
  request_key VARCHAR(64) NOT NULL,
  request_hash CHAR(64) NOT NULL,
  created_at DATETIME(6) NOT NULL,
  UNIQUE (item_id, id),
  UNIQUE (item_id, author_id, request_key),
  FOREIGN KEY (item_id) REFERENCES ts_work_item(id),
  FOREIGN KEY (item_id, parent_id) REFERENCES ts_work_comment(item_id, id),
  FOREIGN KEY (author_id) REFERENCES ts_user(id),
  INDEX idx_work_comment_item_time(item_id, created_at, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE ts_work_notification (
  id VARCHAR(36) PRIMARY KEY,
  user_id VARCHAR(36) NOT NULL,
  project_id VARCHAR(36) NOT NULL,
  item_id VARCHAR(36) NOT NULL,
  event_type VARCHAR(24) NOT NULL CHECK (event_type IN ('ASSIGNED', 'VERIFY', 'COMMENT', 'MENTION', 'STATUS')),
  source_id VARCHAR(36) NOT NULL,
  created_at DATETIME(6) NOT NULL,
  read_at DATETIME(6) NULL,
  UNIQUE (user_id, event_type, source_id),
  FOREIGN KEY (user_id) REFERENCES ts_user(id),
  FOREIGN KEY (project_id, item_id) REFERENCES ts_work_item(project_id, id),
  INDEX idx_work_notification_user_time(user_id, created_at DESC)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

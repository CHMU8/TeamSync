CREATE TABLE ts_document (
  id VARCHAR(36) PRIMARY KEY,
  project_id VARCHAR(36) NOT NULL,
  subsystem_id VARCHAR(36) NULL,
  type VARCHAR(20) NOT NULL CHECK (type IN ('PROTOTYPE', 'UI', 'MARKDOWN', 'API')),
  title VARCHAR(200) NOT NULL,
  summary TEXT NOT NULL,
  draft_body LONGTEXT NOT NULL,
  draft_link_url TEXT NULL,
  draft_link_kind VARCHAR(16) NULL CHECK (draft_link_kind IN ('FIXED', 'LIVE')),
  draft_openapi_json LONGTEXT NULL,
  author_id VARCHAR(36) NOT NULL,
  revision BIGINT NOT NULL DEFAULT 0,
  latest_version_number INTEGER NOT NULL DEFAULT 0,
  current_version_id VARCHAR(36) NULL,
  draft_dirty BOOLEAN NOT NULL DEFAULT TRUE,
  created_at DATETIME(6) NOT NULL,
  updated_at DATETIME(6) NOT NULL,
  FOREIGN KEY (project_id) REFERENCES ts_project(id),
  FOREIGN KEY (project_id, subsystem_id) REFERENCES ts_subsystem(project_id, id),
  FOREIGN KEY (author_id) REFERENCES ts_user(id),
  INDEX idx_document_project_updated(project_id, updated_at DESC)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE ts_document_version (
  id VARCHAR(36) PRIMARY KEY,
  document_id VARCHAR(36) NOT NULL,
  version_number INTEGER NOT NULL CHECK (version_number > 0),
  version_label VARCHAR(64) NOT NULL,
  title VARCHAR(200) NOT NULL,
  summary TEXT NOT NULL,
  body LONGTEXT NOT NULL,
  link_url TEXT NULL,
  link_kind VARCHAR(16) NULL CHECK (link_kind IN ('FIXED', 'LIVE')),
  openapi_json LONGTEXT NULL,
  change_summary TEXT NOT NULL,
  published_by VARCHAR(36) NOT NULL,
  published_at DATETIME(6) NOT NULL,
  FOREIGN KEY (document_id) REFERENCES ts_document(id),
  FOREIGN KEY (published_by) REFERENCES ts_user(id),
  UNIQUE (document_id, version_number),
  UNIQUE (document_id, version_label),
  UNIQUE (document_id, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
ALTER TABLE ts_document ADD CONSTRAINT fk_document_current_version
  FOREIGN KEY (id, current_version_id) REFERENCES ts_document_version(document_id, id);

CREATE TABLE ts_document_attachment (
  id VARCHAR(36) PRIMARY KEY,
  document_id VARCHAR(36) NOT NULL,
  version_id VARCHAR(36) NULL,
  file_name VARCHAR(200) NOT NULL,
  mime_type VARCHAR(100) NOT NULL,
  byte_size BIGINT NOT NULL CHECK (byte_size > 0 AND byte_size <= 20971520),
  sha256 CHAR(64) NOT NULL,
  storage_key VARCHAR(64) NOT NULL UNIQUE,
  uploaded_by VARCHAR(36) NOT NULL,
  created_at DATETIME(6) NOT NULL,
  FOREIGN KEY (document_id) REFERENCES ts_document(id),
  FOREIGN KEY (document_id, version_id) REFERENCES ts_document_version(document_id, id),
  FOREIGN KEY (uploaded_by) REFERENCES ts_user(id),
  INDEX idx_document_attachment_scope(document_id, version_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE ts_document_follow (
  document_id VARCHAR(36) NOT NULL,
  user_id VARCHAR(36) NOT NULL,
  created_at DATETIME(6) NOT NULL,
  PRIMARY KEY (document_id, user_id),
  FOREIGN KEY (document_id) REFERENCES ts_document(id),
  FOREIGN KEY (user_id) REFERENCES ts_user(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE ts_document_comment (
  id VARCHAR(36) PRIMARY KEY,
  document_id VARCHAR(36) NOT NULL,
  version_id VARCHAR(36) NOT NULL,
  parent_id VARCHAR(36) NULL,
  anchor_line INTEGER NULL CHECK (anchor_line > 0),
  author_id VARCHAR(36) NOT NULL,
  body TEXT NOT NULL,
  request_key VARCHAR(64) NOT NULL,
  request_hash CHAR(64) NOT NULL,
  resolved BOOLEAN NOT NULL DEFAULT FALSE,
  created_at DATETIME(6) NOT NULL,
  FOREIGN KEY (document_id) REFERENCES ts_document(id),
  FOREIGN KEY (document_id, version_id) REFERENCES ts_document_version(document_id, id),
  FOREIGN KEY (parent_id) REFERENCES ts_document_comment(id),
  FOREIGN KEY (author_id) REFERENCES ts_user(id),
  UNIQUE (document_id, author_id, request_key),
  INDEX idx_document_comment_version(document_id, version_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE ts_notification (
  id VARCHAR(36) PRIMARY KEY,
  user_id VARCHAR(36) NOT NULL,
  project_id VARCHAR(36) NOT NULL,
  document_id VARCHAR(36) NOT NULL,
  version_id VARCHAR(36) NOT NULL,
  comment_id VARCHAR(36) NULL,
  event_type VARCHAR(24) NOT NULL CHECK (event_type IN ('PUBLISHED', 'MENTION', 'REPLY')),
  source_id VARCHAR(36) NOT NULL,
  created_at DATETIME(6) NOT NULL,
  read_at DATETIME(6) NULL,
  FOREIGN KEY (user_id) REFERENCES ts_user(id),
  FOREIGN KEY (project_id) REFERENCES ts_project(id),
  FOREIGN KEY (document_id) REFERENCES ts_document(id),
  FOREIGN KEY (version_id) REFERENCES ts_document_version(id),
  FOREIGN KEY (comment_id) REFERENCES ts_document_comment(id),
  UNIQUE (user_id, event_type, source_id),
  INDEX idx_notification_user_time(user_id, created_at DESC)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE ts_todo (
  id VARCHAR(36) PRIMARY KEY,
  user_id VARCHAR(36) NOT NULL,
  project_id VARCHAR(36) NOT NULL,
  document_id VARCHAR(36) NOT NULL,
  version_id VARCHAR(36) NOT NULL,
  comment_id VARCHAR(36) NULL,
  kind VARCHAR(24) NOT NULL CHECK (kind IN ('VERSION_CONFIRM', 'MENTION')),
  source_id VARCHAR(36) NOT NULL,
  status VARCHAR(12) NOT NULL CHECK (status IN ('OPEN', 'DONE', 'CANCELLED')),
  created_at DATETIME(6) NOT NULL,
  completed_at DATETIME(6) NULL,
  FOREIGN KEY (user_id) REFERENCES ts_user(id),
  FOREIGN KEY (project_id) REFERENCES ts_project(id),
  FOREIGN KEY (document_id) REFERENCES ts_document(id),
  FOREIGN KEY (version_id) REFERENCES ts_document_version(id),
  FOREIGN KEY (comment_id) REFERENCES ts_document_comment(id),
  UNIQUE (user_id, kind, source_id),
  INDEX idx_todo_user_status_time(user_id, status, created_at DESC)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

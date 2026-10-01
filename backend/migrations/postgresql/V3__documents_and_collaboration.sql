CREATE TABLE teamsync.ts_document (
  id VARCHAR(36) PRIMARY KEY,
  project_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_project(id),
  subsystem_id VARCHAR(36),
  type VARCHAR(20) NOT NULL CHECK (type IN ('PROTOTYPE', 'UI', 'MARKDOWN', 'API')),
  title VARCHAR(200) NOT NULL,
  summary TEXT NOT NULL,
  draft_body TEXT NOT NULL,
  draft_link_url TEXT,
  draft_link_kind VARCHAR(16) CHECK (draft_link_kind IN ('FIXED', 'LIVE')),
  draft_openapi_json TEXT,
  author_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_user(id),
  revision BIGINT NOT NULL DEFAULT 0,
  latest_version_number INTEGER NOT NULL DEFAULT 0,
  current_version_id VARCHAR(36),
  draft_dirty BOOLEAN NOT NULL DEFAULT TRUE,
  created_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
  updated_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
  FOREIGN KEY (project_id, subsystem_id) REFERENCES teamsync.ts_subsystem(project_id, id)
);
CREATE INDEX idx_document_project_updated ON teamsync.ts_document(project_id, updated_at DESC);

CREATE TABLE teamsync.ts_document_version (
  id VARCHAR(36) PRIMARY KEY,
  document_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_document(id),
  version_number INTEGER NOT NULL CHECK (version_number > 0),
  version_label VARCHAR(64) NOT NULL,
  title VARCHAR(200) NOT NULL,
  summary TEXT NOT NULL,
  body TEXT NOT NULL,
  link_url TEXT,
  link_kind VARCHAR(16) CHECK (link_kind IN ('FIXED', 'LIVE')),
  openapi_json TEXT,
  change_summary TEXT NOT NULL,
  published_by VARCHAR(36) NOT NULL REFERENCES teamsync.ts_user(id),
  published_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
  UNIQUE (document_id, version_number),
  UNIQUE (document_id, version_label),
  UNIQUE (document_id, id)
);
ALTER TABLE teamsync.ts_document ADD CONSTRAINT fk_document_current_version
  FOREIGN KEY (id, current_version_id) REFERENCES teamsync.ts_document_version(document_id, id);

CREATE TABLE teamsync.ts_document_attachment (
  id VARCHAR(36) PRIMARY KEY,
  document_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_document(id),
  version_id VARCHAR(36),
  file_name VARCHAR(200) NOT NULL,
  mime_type VARCHAR(100) NOT NULL,
  byte_size BIGINT NOT NULL CHECK (byte_size > 0 AND byte_size <= 20971520),
  sha256 CHAR(64) NOT NULL,
  storage_key VARCHAR(64) NOT NULL UNIQUE,
  uploaded_by VARCHAR(36) NOT NULL REFERENCES teamsync.ts_user(id),
  created_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
  FOREIGN KEY (document_id, version_id) REFERENCES teamsync.ts_document_version(document_id, id)
);
CREATE INDEX idx_document_attachment_scope ON teamsync.ts_document_attachment(document_id, version_id);

CREATE TABLE teamsync.ts_document_follow (
  document_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_document(id),
  user_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_user(id),
  created_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
  PRIMARY KEY (document_id, user_id)
);

CREATE TABLE teamsync.ts_document_comment (
  id VARCHAR(36) PRIMARY KEY,
  document_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_document(id),
  version_id VARCHAR(36) NOT NULL,
  parent_id VARCHAR(36) REFERENCES teamsync.ts_document_comment(id),
  anchor_line INTEGER CHECK (anchor_line > 0),
  author_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_user(id),
  body TEXT NOT NULL,
  request_key VARCHAR(64) NOT NULL,
  request_hash CHAR(64) NOT NULL,
  resolved BOOLEAN NOT NULL DEFAULT FALSE,
  created_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
  FOREIGN KEY (document_id, version_id) REFERENCES teamsync.ts_document_version(document_id, id),
  UNIQUE (document_id, author_id, request_key)
);
CREATE INDEX idx_document_comment_version ON teamsync.ts_document_comment(document_id, version_id, created_at);

CREATE TABLE teamsync.ts_notification (
  id VARCHAR(36) PRIMARY KEY,
  user_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_user(id),
  project_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_project(id),
  document_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_document(id),
  version_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_document_version(id),
  comment_id VARCHAR(36) REFERENCES teamsync.ts_document_comment(id),
  event_type VARCHAR(24) NOT NULL CHECK (event_type IN ('PUBLISHED', 'MENTION', 'REPLY')),
  source_id VARCHAR(36) NOT NULL,
  created_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
  read_at TIMESTAMP(6) WITH TIME ZONE,
  UNIQUE (user_id, event_type, source_id)
);
CREATE INDEX idx_notification_user_time ON teamsync.ts_notification(user_id, created_at DESC);

CREATE TABLE teamsync.ts_todo (
  id VARCHAR(36) PRIMARY KEY,
  user_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_user(id),
  project_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_project(id),
  document_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_document(id),
  version_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_document_version(id),
  comment_id VARCHAR(36) REFERENCES teamsync.ts_document_comment(id),
  kind VARCHAR(24) NOT NULL CHECK (kind IN ('VERSION_CONFIRM', 'MENTION')),
  source_id VARCHAR(36) NOT NULL,
  status VARCHAR(12) NOT NULL CHECK (status IN ('OPEN', 'DONE', 'CANCELLED')),
  created_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
  completed_at TIMESTAMP(6) WITH TIME ZONE,
  UNIQUE (user_id, kind, source_id)
);
CREATE INDEX idx_todo_user_status_time ON teamsync.ts_todo(user_id, status, created_at DESC);

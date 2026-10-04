CREATE TABLE ts_release (
  id VARCHAR(36) PRIMARY KEY,
  project_id VARCHAR(36) NOT NULL,
  version_label VARCHAR(64) NOT NULL,
  title VARCHAR(200) NOT NULL,
  owner_id VARCHAR(36) NOT NULL,
  target_date DATE NULL,
  description TEXT NOT NULL,
  release_notes TEXT NOT NULL,
  status VARCHAR(16) NOT NULL CHECK (status IN ('PLANNED','READY','RELEASED')),
  revision BIGINT NOT NULL DEFAULT 0,
  created_by VARCHAR(36) NOT NULL,
  created_at DATETIME(6) NOT NULL,
  updated_at DATETIME(6) NOT NULL,
  FOREIGN KEY (project_id) REFERENCES ts_project(id) ON DELETE CASCADE,
  FOREIGN KEY (owner_id) REFERENCES ts_user(id),
  FOREIGN KEY (created_by) REFERENCES ts_user(id),
  UNIQUE (project_id,version_label),
  UNIQUE (project_id,id),
  INDEX idx_release_project_updated(project_id,updated_at DESC)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE ts_release_document (
  project_id VARCHAR(36) NOT NULL,
  release_id VARCHAR(36) NOT NULL,
  document_id VARCHAR(36) NOT NULL,
  version_id VARCHAR(36) NOT NULL,
  added_by VARCHAR(36) NOT NULL,
  created_at DATETIME(6) NOT NULL,
  PRIMARY KEY (release_id,document_id),
  FOREIGN KEY (project_id,release_id) REFERENCES ts_release(project_id,id) ON DELETE CASCADE,
  FOREIGN KEY (project_id,document_id) REFERENCES ts_document(project_id,id) ON DELETE CASCADE,
  FOREIGN KEY (document_id,version_id) REFERENCES ts_document_version(document_id,id) ON DELETE CASCADE,
  FOREIGN KEY (added_by) REFERENCES ts_user(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE ts_release_publication (
  release_id VARCHAR(36) PRIMARY KEY,
  snapshot_json LONGTEXT NOT NULL,
  release_notes TEXT NOT NULL,
  exception_reason TEXT NOT NULL,
  published_by VARCHAR(36) NOT NULL,
  published_at DATETIME(6) NOT NULL,
  request_key VARCHAR(36) NOT NULL,
  request_hash CHAR(64) NOT NULL,
  FOREIGN KEY (release_id) REFERENCES ts_release(id) ON DELETE CASCADE,
  FOREIGN KEY (published_by) REFERENCES ts_user(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

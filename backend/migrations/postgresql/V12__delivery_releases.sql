CREATE TABLE teamsync.ts_release (
  id VARCHAR(36) PRIMARY KEY,
  project_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_project(id) ON DELETE CASCADE,
  version_label VARCHAR(64) NOT NULL,
  title VARCHAR(200) NOT NULL,
  owner_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_user(id),
  target_date DATE,
  description TEXT NOT NULL,
  release_notes TEXT NOT NULL,
  status VARCHAR(16) NOT NULL CHECK (status IN ('PLANNED','READY','RELEASED')),
  revision BIGINT NOT NULL DEFAULT 0,
  created_by VARCHAR(36) NOT NULL REFERENCES teamsync.ts_user(id),
  created_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
  updated_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
  UNIQUE (project_id,version_label),
  UNIQUE (project_id,id)
);
CREATE INDEX idx_release_project_updated ON teamsync.ts_release(project_id,updated_at DESC);

CREATE TABLE teamsync.ts_release_document (
  project_id VARCHAR(36) NOT NULL,
  release_id VARCHAR(36) NOT NULL,
  document_id VARCHAR(36) NOT NULL,
  version_id VARCHAR(36) NOT NULL,
  added_by VARCHAR(36) NOT NULL REFERENCES teamsync.ts_user(id),
  created_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
  PRIMARY KEY (release_id,document_id),
  FOREIGN KEY (project_id,release_id) REFERENCES teamsync.ts_release(project_id,id) ON DELETE CASCADE,
  FOREIGN KEY (project_id,document_id) REFERENCES teamsync.ts_document(project_id,id) ON DELETE CASCADE,
  FOREIGN KEY (document_id,version_id) REFERENCES teamsync.ts_document_version(document_id,id) ON DELETE CASCADE
);

-- Runtime grants for this table are SELECT/INSERT. The owning project may
-- cascade-delete the record; publishing cannot rewrite an earlier snapshot.
CREATE TABLE teamsync.ts_release_publication (
  release_id VARCHAR(36) PRIMARY KEY REFERENCES teamsync.ts_release(id) ON DELETE CASCADE,
  snapshot_json TEXT NOT NULL,
  release_notes TEXT NOT NULL,
  exception_reason TEXT NOT NULL,
  published_by VARCHAR(36) NOT NULL REFERENCES teamsync.ts_user(id),
  published_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
  request_key VARCHAR(36) NOT NULL,
  request_hash CHAR(64) NOT NULL
);

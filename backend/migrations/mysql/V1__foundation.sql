-- Foundation only. No default users, project fixtures, or business demo data.
CREATE TABLE ts_bootstrap_lock (id INTEGER PRIMARY KEY) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
INSERT INTO ts_bootstrap_lock (id) VALUES (1);
CREATE TABLE ts_user (
  id VARCHAR(36) PRIMARY KEY,
  username VARCHAR(64) NOT NULL UNIQUE,
  display_name VARCHAR(100) NOT NULL,
  password_hash VARCHAR(100) NOT NULL,
  enabled BOOLEAN NOT NULL DEFAULT TRUE,
  platform_admin BOOLEAN NOT NULL DEFAULT FALSE,
  created_at DATETIME(6) NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE ts_project (
  id VARCHAR(36) PRIMARY KEY,
  project_key VARCHAR(12) NOT NULL UNIQUE,
  name VARCHAR(100) NOT NULL,
  description TEXT NOT NULL,
  priority SMALLINT NOT NULL CHECK (priority BETWEEN 0 AND 3),
  status VARCHAR(24) NOT NULL,
  owner_id VARCHAR(36) NOT NULL,
  created_at DATETIME(6) NOT NULL,
  revision BIGINT NOT NULL DEFAULT 0,
  FOREIGN KEY (owner_id) REFERENCES ts_user(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE ts_project_member (
  project_id VARCHAR(36) NOT NULL,
  user_id VARCHAR(36) NOT NULL,
  joined_at DATETIME(6) NOT NULL,
  PRIMARY KEY (project_id, user_id),
  FOREIGN KEY (project_id) REFERENCES ts_project(id),
  FOREIGN KEY (user_id) REFERENCES ts_user(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE INDEX idx_project_member_user ON ts_project_member (user_id, project_id);
CREATE TABLE ts_project_role (
  project_id VARCHAR(36) NOT NULL,
  user_id VARCHAR(36) NOT NULL,
  role_code VARCHAR(24) NOT NULL CHECK (role_code IN ('PRODUCT', 'DESIGN', 'DEVELOPMENT', 'TEST', 'MANAGER')),
  PRIMARY KEY (project_id, user_id, role_code),
  FOREIGN KEY (project_id, user_id) REFERENCES ts_project_member(project_id, user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE ts_subsystem (
  id VARCHAR(36) PRIMARY KEY,
  project_id VARCHAR(36) NOT NULL,
  name VARCHAR(100) NOT NULL,
  restricted BOOLEAN NOT NULL DEFAULT FALSE,
  UNIQUE (project_id, id),
  UNIQUE (project_id, name),
  FOREIGN KEY (project_id) REFERENCES ts_project(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE ts_subsystem_member (
  project_id VARCHAR(36) NOT NULL,
  subsystem_id VARCHAR(36) NOT NULL,
  user_id VARCHAR(36) NOT NULL,
  PRIMARY KEY (project_id, subsystem_id, user_id),
  FOREIGN KEY (project_id, subsystem_id) REFERENCES ts_subsystem(project_id, id),
  FOREIGN KEY (project_id, user_id) REFERENCES ts_project_member(project_id, user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE ts_audit_event (
  id VARCHAR(36) PRIMARY KEY,
  project_id VARCHAR(36) NOT NULL,
  actor_id VARCHAR(36) NOT NULL,
  action VARCHAR(64) NOT NULL,
  target_id VARCHAR(36) NOT NULL,
  created_at DATETIME(6) NOT NULL,
  FOREIGN KEY (project_id) REFERENCES ts_project(id),
  FOREIGN KEY (actor_id) REFERENCES ts_user(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE INDEX idx_audit_project_time ON ts_audit_event (project_id, created_at);
CREATE TABLE TS_SESSION (
  PRIMARY_ID CHAR(36) NOT NULL PRIMARY KEY,
  SESSION_ID CHAR(36) NOT NULL,
  CREATION_TIME BIGINT NOT NULL,
  LAST_ACCESS_TIME BIGINT NOT NULL,
  MAX_INACTIVE_INTERVAL INTEGER NOT NULL,
  EXPIRY_TIME BIGINT NOT NULL,
  PRINCIPAL_NAME VARCHAR(100)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE UNIQUE INDEX TS_SESSION_IX1 ON TS_SESSION (SESSION_ID);
CREATE INDEX TS_SESSION_IX2 ON TS_SESSION (EXPIRY_TIME);
CREATE INDEX TS_SESSION_IX3 ON TS_SESSION (PRINCIPAL_NAME);
CREATE TABLE TS_SESSION_ATTRIBUTES (
  SESSION_PRIMARY_ID CHAR(36) NOT NULL,
  ATTRIBUTE_NAME VARCHAR(200) NOT NULL,
  ATTRIBUTE_BYTES LONGBLOB NOT NULL,
  PRIMARY KEY (SESSION_PRIMARY_ID, ATTRIBUTE_NAME),
  FOREIGN KEY (SESSION_PRIMARY_ID) REFERENCES TS_SESSION(PRIMARY_ID) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

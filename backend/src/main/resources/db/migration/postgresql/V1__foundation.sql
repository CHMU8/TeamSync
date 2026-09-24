-- Foundation only. No default users, project fixtures, or business demo data.
CREATE TABLE teamsync.ts_bootstrap_lock (id INTEGER PRIMARY KEY);
INSERT INTO teamsync.ts_bootstrap_lock (id) VALUES (1);
CREATE TABLE teamsync.ts_user (
  id VARCHAR(36) PRIMARY KEY,
  username VARCHAR(64) NOT NULL UNIQUE,
  display_name VARCHAR(100) NOT NULL,
  password_hash VARCHAR(100) NOT NULL,
  enabled BOOLEAN NOT NULL DEFAULT TRUE,
  platform_admin BOOLEAN NOT NULL DEFAULT FALSE,
  created_at TIMESTAMP(6) WITH TIME ZONE NOT NULL
);
CREATE TABLE teamsync.ts_project (
  id VARCHAR(36) PRIMARY KEY,
  project_key VARCHAR(12) NOT NULL UNIQUE,
  name VARCHAR(100) NOT NULL,
  description TEXT NOT NULL,
  priority SMALLINT NOT NULL CHECK (priority BETWEEN 0 AND 3),
  status VARCHAR(24) NOT NULL,
  owner_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_user(id),
  created_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
  revision BIGINT NOT NULL DEFAULT 0
);
CREATE TABLE teamsync.ts_project_member (
  project_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_project(id),
  user_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_user(id),
  joined_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
  PRIMARY KEY (project_id, user_id)
);
CREATE INDEX idx_project_member_user ON teamsync.ts_project_member (user_id, project_id);
CREATE TABLE teamsync.ts_project_role (
  project_id VARCHAR(36) NOT NULL,
  user_id VARCHAR(36) NOT NULL,
  role_code VARCHAR(24) NOT NULL CHECK (role_code IN ('PRODUCT', 'DESIGN', 'DEVELOPMENT', 'TEST', 'MANAGER')),
  PRIMARY KEY (project_id, user_id, role_code),
  FOREIGN KEY (project_id, user_id) REFERENCES teamsync.ts_project_member(project_id, user_id)
);
CREATE TABLE teamsync.ts_subsystem (
  id VARCHAR(36) PRIMARY KEY,
  project_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_project(id),
  name VARCHAR(100) NOT NULL,
  restricted BOOLEAN NOT NULL DEFAULT FALSE,
  UNIQUE (project_id, id),
  UNIQUE (project_id, name)
);
CREATE TABLE teamsync.ts_subsystem_member (
  project_id VARCHAR(36) NOT NULL,
  subsystem_id VARCHAR(36) NOT NULL,
  user_id VARCHAR(36) NOT NULL,
  PRIMARY KEY (project_id, subsystem_id, user_id),
  FOREIGN KEY (project_id, subsystem_id) REFERENCES teamsync.ts_subsystem(project_id, id),
  FOREIGN KEY (project_id, user_id) REFERENCES teamsync.ts_project_member(project_id, user_id)
);
CREATE TABLE teamsync.ts_audit_event (
  id VARCHAR(36) PRIMARY KEY,
  project_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_project(id),
  actor_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_user(id),
  action VARCHAR(64) NOT NULL,
  target_id VARCHAR(36) NOT NULL,
  created_at TIMESTAMP(6) WITH TIME ZONE NOT NULL
);
CREATE INDEX idx_audit_project_time ON teamsync.ts_audit_event (project_id, created_at);
CREATE TABLE teamsync.TS_SESSION (
  PRIMARY_ID CHAR(36) NOT NULL PRIMARY KEY,
  SESSION_ID CHAR(36) NOT NULL,
  CREATION_TIME BIGINT NOT NULL,
  LAST_ACCESS_TIME BIGINT NOT NULL,
  MAX_INACTIVE_INTERVAL INTEGER NOT NULL,
  EXPIRY_TIME BIGINT NOT NULL,
  PRINCIPAL_NAME VARCHAR(100)
);
CREATE UNIQUE INDEX TS_SESSION_IX1 ON teamsync.TS_SESSION (SESSION_ID);
CREATE INDEX TS_SESSION_IX2 ON teamsync.TS_SESSION (EXPIRY_TIME);
CREATE INDEX TS_SESSION_IX3 ON teamsync.TS_SESSION (PRINCIPAL_NAME);
CREATE TABLE teamsync.TS_SESSION_ATTRIBUTES (
  SESSION_PRIMARY_ID CHAR(36) NOT NULL,
  ATTRIBUTE_NAME VARCHAR(200) NOT NULL,
  ATTRIBUTE_BYTES BYTEA NOT NULL,
  PRIMARY KEY (SESSION_PRIMARY_ID, ATTRIBUTE_NAME),
  FOREIGN KEY (SESSION_PRIMARY_ID) REFERENCES teamsync.TS_SESSION(PRIMARY_ID) ON DELETE CASCADE
);

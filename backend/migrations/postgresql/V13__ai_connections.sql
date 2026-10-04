CREATE TABLE teamsync.ts_ai_token (
  id VARCHAR(36) PRIMARY KEY,
  user_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_user(id),
  name VARCHAR(80) NOT NULL,
  token_prefix VARCHAR(20) NOT NULL,
  token_hash CHAR(64) NOT NULL UNIQUE,
  can_write BOOLEAN NOT NULL DEFAULT FALSE,
  active_role VARCHAR(16) NOT NULL DEFAULT '',
  credential_revision BIGINT NOT NULL,
  created_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
  expires_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
  last_used_at TIMESTAMP(6) WITH TIME ZONE,
  revoked_at TIMESTAMP(6) WITH TIME ZONE
);
CREATE INDEX idx_ai_token_user ON teamsync.ts_ai_token(user_id,created_at DESC);

-- Receipts are committed with the business change. Removing the work item
-- also removes its receipt, so a deleted object's content cannot be replayed.
CREATE TABLE teamsync.ts_ai_mutation (
  id VARCHAR(36) PRIMARY KEY,
  actor_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_user(id),
  request_key VARCHAR(64) NOT NULL,
  request_hash CHAR(64) NOT NULL,
  project_id VARCHAR(36) REFERENCES teamsync.ts_project(id) ON DELETE CASCADE,
  item_id VARCHAR(36) REFERENCES teamsync.ts_work_item(id) ON DELETE CASCADE,
  todo_id VARCHAR(36) REFERENCES teamsync.ts_todo(id) ON DELETE CASCADE,
  response_json TEXT NOT NULL,
  response_status INTEGER NOT NULL,
  created_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
  UNIQUE (actor_id,request_key)
);

-- Append-only runtime audit. It deliberately contains neither token secrets,
-- tool arguments nor business response bodies.
CREATE TABLE teamsync.ts_ai_audit_event (
  id VARCHAR(36) PRIMARY KEY,
  actor_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_user(id),
  token_id VARCHAR(36) NOT NULL REFERENCES teamsync.ts_ai_token(id),
  request_id VARCHAR(64) NOT NULL,
  client_name VARCHAR(120) NOT NULL,
  operation VARCHAR(100) NOT NULL,
  method VARCHAR(8) NOT NULL,
  path VARCHAR(500) NOT NULL,
  status INTEGER NOT NULL,
  created_at TIMESTAMP(6) WITH TIME ZONE NOT NULL
);
CREATE INDEX idx_ai_audit_actor ON teamsync.ts_ai_audit_event(actor_id,created_at DESC);

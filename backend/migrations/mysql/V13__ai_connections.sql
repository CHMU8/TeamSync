CREATE TABLE ts_ai_token (
  id VARCHAR(36) PRIMARY KEY,
  user_id VARCHAR(36) NOT NULL,
  name VARCHAR(80) NOT NULL,
  token_prefix VARCHAR(20) NOT NULL,
  token_hash CHAR(64) NOT NULL UNIQUE,
  can_write BOOLEAN NOT NULL DEFAULT FALSE,
  active_role VARCHAR(16) NOT NULL DEFAULT '',
  credential_revision BIGINT NOT NULL,
  created_at DATETIME(6) NOT NULL,
  expires_at DATETIME(6) NOT NULL,
  last_used_at DATETIME(6),
  revoked_at DATETIME(6),
  FOREIGN KEY (user_id) REFERENCES ts_user(id),
  INDEX idx_ai_token_user(user_id,created_at DESC)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE ts_ai_mutation (
  id VARCHAR(36) PRIMARY KEY,
  actor_id VARCHAR(36) NOT NULL,
  request_key VARCHAR(64) NOT NULL,
  request_hash CHAR(64) NOT NULL,
  project_id VARCHAR(36),
  item_id VARCHAR(36),
  todo_id VARCHAR(36),
  response_json LONGTEXT NOT NULL,
  response_status INTEGER NOT NULL,
  created_at DATETIME(6) NOT NULL,
  FOREIGN KEY (actor_id) REFERENCES ts_user(id),
  FOREIGN KEY (project_id) REFERENCES ts_project(id) ON DELETE CASCADE,
  FOREIGN KEY (item_id) REFERENCES ts_work_item(id) ON DELETE CASCADE,
  FOREIGN KEY (todo_id) REFERENCES ts_todo(id) ON DELETE CASCADE,
  UNIQUE (actor_id,request_key)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE ts_ai_audit_event (
  id VARCHAR(36) PRIMARY KEY,
  actor_id VARCHAR(36) NOT NULL,
  token_id VARCHAR(36) NOT NULL,
  request_id VARCHAR(64) NOT NULL,
  client_name VARCHAR(120) NOT NULL,
  operation VARCHAR(100) NOT NULL,
  method VARCHAR(8) NOT NULL,
  path VARCHAR(500) NOT NULL,
  status INTEGER NOT NULL,
  created_at DATETIME(6) NOT NULL,
  FOREIGN KEY (actor_id) REFERENCES ts_user(id),
  FOREIGN KEY (token_id) REFERENCES ts_ai_token(id),
  INDEX idx_ai_audit_actor(actor_id,created_at DESC)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

ALTER TABLE ts_work_notification DROP CHECK ts_work_notification_chk_1;
ALTER TABLE ts_work_notification ADD CONSTRAINT ck_work_notice_event CHECK (event_type IN ('ASSIGNED','VERIFY','COMMENT','MENTION','STATUS','NEEDS_ASSIGNMENT','OWNER_CHANGED'));

CREATE TABLE ts_project_join_link (
 project_id VARCHAR(36) PRIMARY KEY,
 token_hash CHAR(64) UNIQUE,
 revision BIGINT NOT NULL DEFAULT 0,
 created_by VARCHAR(36) NOT NULL,
 created_at DATETIME(6) NOT NULL,
 expires_at DATETIME(6) NOT NULL,
 FOREIGN KEY(project_id) REFERENCES ts_project(id) ON DELETE CASCADE,
 FOREIGN KEY(created_by) REFERENCES ts_user(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE ts_project_join_request (
 id VARCHAR(36) PRIMARY KEY,
 project_id VARCHAR(36) NOT NULL,
 user_id VARCHAR(36) NOT NULL,
 status VARCHAR(16) NOT NULL CHECK(status IN ('PENDING','APPROVED','REJECTED','CANCELLED')),
 message TEXT NOT NULL,
 requested_roles TEXT NOT NULL,
 decision_note TEXT NOT NULL,
 decided_by VARCHAR(36),
 decided_at DATETIME(6) NULL,
 revision BIGINT NOT NULL DEFAULT 0,
 created_at DATETIME(6) NOT NULL,
 updated_at DATETIME(6) NOT NULL,
 UNIQUE(project_id,user_id),
 FOREIGN KEY(project_id) REFERENCES ts_project(id) ON DELETE CASCADE,
 FOREIGN KEY(user_id) REFERENCES ts_user(id),
 FOREIGN KEY(decided_by) REFERENCES ts_user(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE INDEX idx_join_request_project_status ON ts_project_join_request(project_id,status,updated_at);
CREATE INDEX idx_join_request_user ON ts_project_join_request(user_id,updated_at);
CREATE TABLE ts_project_join_event (
 id VARCHAR(36) PRIMARY KEY,
 request_id VARCHAR(36) NOT NULL,
 actor_id VARCHAR(36) NOT NULL,
 action VARCHAR(24) NOT NULL,
 note TEXT NOT NULL,
 created_at DATETIME(6) NOT NULL,
 FOREIGN KEY(request_id) REFERENCES ts_project_join_request(id) ON DELETE CASCADE,
 FOREIGN KEY(actor_id) REFERENCES ts_user(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE TABLE ts_project_join_notification (
 id VARCHAR(36) PRIMARY KEY,
 request_id VARCHAR(36) NOT NULL,
 project_id VARCHAR(36) NOT NULL,
 user_id VARCHAR(36) NOT NULL,
 event_type VARCHAR(24) NOT NULL,
 source_id VARCHAR(36) NOT NULL,
 created_at DATETIME(6) NOT NULL,
 read_at DATETIME(6) NULL,
 UNIQUE(user_id,source_id),
 FOREIGN KEY(request_id) REFERENCES ts_project_join_request(id) ON DELETE CASCADE,
 FOREIGN KEY(project_id) REFERENCES ts_project(id) ON DELETE CASCADE,
 FOREIGN KEY(user_id) REFERENCES ts_user(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
CREATE INDEX idx_join_notification_user ON ts_project_join_notification(user_id,created_at);

ALTER TABLE teamsync.ts_work_notification DROP CONSTRAINT ts_work_notification_event_type_check;
ALTER TABLE teamsync.ts_work_notification ADD CONSTRAINT ck_work_notice_event CHECK (event_type IN ('ASSIGNED','VERIFY','COMMENT','MENTION','STATUS','NEEDS_ASSIGNMENT','OWNER_CHANGED'));

CREATE TABLE teamsync.ts_project_join_link (
 project_id VARCHAR(36) PRIMARY KEY,
 token_hash CHAR(64) UNIQUE,
 revision BIGINT NOT NULL DEFAULT 0,
 created_by VARCHAR(36) NOT NULL,
 created_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
 expires_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
 FOREIGN KEY(project_id) REFERENCES teamsync.ts_project(id) ON DELETE CASCADE,
 FOREIGN KEY(created_by) REFERENCES teamsync.ts_user(id)
);
CREATE TABLE teamsync.ts_project_join_request (
 id VARCHAR(36) PRIMARY KEY,
 project_id VARCHAR(36) NOT NULL,
 user_id VARCHAR(36) NOT NULL,
 status VARCHAR(16) NOT NULL CHECK(status IN ('PENDING','APPROVED','REJECTED','CANCELLED')),
 message TEXT NOT NULL,
 requested_roles TEXT NOT NULL,
 decision_note TEXT NOT NULL,
 decided_by VARCHAR(36),
 decided_at TIMESTAMP(6) WITH TIME ZONE,
 revision BIGINT NOT NULL DEFAULT 0,
 created_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
 updated_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
 UNIQUE(project_id,user_id),
 FOREIGN KEY(project_id) REFERENCES teamsync.ts_project(id) ON DELETE CASCADE,
 FOREIGN KEY(user_id) REFERENCES teamsync.ts_user(id),
 FOREIGN KEY(decided_by) REFERENCES teamsync.ts_user(id)
);
CREATE INDEX idx_join_request_project_status ON teamsync.ts_project_join_request(project_id,status,updated_at);
CREATE INDEX idx_join_request_user ON teamsync.ts_project_join_request(user_id,updated_at);
CREATE TABLE teamsync.ts_project_join_event (
 id VARCHAR(36) PRIMARY KEY,
 request_id VARCHAR(36) NOT NULL,
 actor_id VARCHAR(36) NOT NULL,
 action VARCHAR(24) NOT NULL,
 note TEXT NOT NULL,
 created_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
 FOREIGN KEY(request_id) REFERENCES teamsync.ts_project_join_request(id) ON DELETE CASCADE,
 FOREIGN KEY(actor_id) REFERENCES teamsync.ts_user(id)
);
CREATE TABLE teamsync.ts_project_join_notification (
 id VARCHAR(36) PRIMARY KEY,
 request_id VARCHAR(36) NOT NULL,
 project_id VARCHAR(36) NOT NULL,
 user_id VARCHAR(36) NOT NULL,
 event_type VARCHAR(24) NOT NULL,
 source_id VARCHAR(36) NOT NULL,
 created_at TIMESTAMP(6) WITH TIME ZONE NOT NULL,
 read_at TIMESTAMP(6) WITH TIME ZONE,
 UNIQUE(user_id,source_id),
 FOREIGN KEY(request_id) REFERENCES teamsync.ts_project_join_request(id) ON DELETE CASCADE,
 FOREIGN KEY(project_id) REFERENCES teamsync.ts_project(id) ON DELETE CASCADE,
 FOREIGN KEY(user_id) REFERENCES teamsync.ts_user(id)
);
CREATE INDEX idx_join_notification_user ON teamsync.ts_project_join_notification(user_id,created_at);

CREATE TABLE ts_schedule_settings (
  id SMALLINT PRIMARY KEY CHECK (id = 1),
  weekday_hours DECIMAL(5,2) NOT NULL CHECK (weekday_hours BETWEEN 0 AND 24),
  weekend_hours DECIMAL(5,2) NOT NULL CHECK (weekend_hours BETWEEN 0 AND 24),
  revision BIGINT NOT NULL DEFAULT 0
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
INSERT INTO ts_schedule_settings(id,weekday_hours,weekend_hours) VALUES (1,8,0);

CREATE TABLE ts_capacity_day (
  user_id VARCHAR(36) NOT NULL,
  work_date DATE NOT NULL,
  base_hours DECIMAL(5,2) NULL CHECK (base_hours BETWEEN 0 AND 24),
  leave_hours DECIMAL(5,2) NOT NULL DEFAULT 0 CHECK (leave_hours BETWEEN 0 AND 24),
  reserved_hours DECIMAL(5,2) NOT NULL DEFAULT 0 CHECK (reserved_hours BETWEEN 0 AND 24),
  revision BIGINT NOT NULL DEFAULT 0,
  updated_by VARCHAR(36) NOT NULL,
  updated_at DATETIME(6) NOT NULL,
  PRIMARY KEY (user_id,work_date),
  FOREIGN KEY (user_id) REFERENCES ts_user(id),
  FOREIGN KEY (updated_by) REFERENCES ts_user(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE ts_schedule_plan (
  project_id VARCHAR(36) PRIMARY KEY,
  draft_revision BIGINT NOT NULL DEFAULT 0,
  published_version INTEGER NOT NULL DEFAULT 0,
  updated_by VARCHAR(36) NOT NULL,
  updated_at DATETIME(6) NOT NULL,
  FOREIGN KEY (project_id) REFERENCES ts_project(id),
  FOREIGN KEY (updated_by) REFERENCES ts_user(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE ts_schedule_draft (
  project_id VARCHAR(36) NOT NULL,
  item_id VARCHAR(36) NOT NULL,
  user_id VARCHAR(36) NOT NULL,
  work_date DATE NOT NULL,
  hours DECIMAL(5,2) NOT NULL CHECK (hours > 0 AND hours <= 24),
  PRIMARY KEY (project_id,item_id,user_id,work_date),
  FOREIGN KEY (project_id) REFERENCES ts_schedule_plan(project_id),
  FOREIGN KEY (project_id,item_id) REFERENCES ts_work_item(project_id,id),
  FOREIGN KEY (user_id) REFERENCES ts_user(id),
  INDEX idx_schedule_draft_person_date(user_id,work_date)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE ts_schedule_version (
  project_id VARCHAR(36) NOT NULL,
  version_no INTEGER NOT NULL CHECK (version_no > 0),
  reason TEXT NOT NULL,
  conflict_reason TEXT NOT NULL,
  published_by VARCHAR(36) NOT NULL,
  published_at DATETIME(6) NOT NULL,
  PRIMARY KEY (project_id,version_no),
  FOREIGN KEY (project_id) REFERENCES ts_schedule_plan(project_id),
  FOREIGN KEY (published_by) REFERENCES ts_user(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE ts_schedule_allocation (
  project_id VARCHAR(36) NOT NULL,
  version_no INTEGER NOT NULL,
  item_id VARCHAR(36) NOT NULL,
  user_id VARCHAR(36) NOT NULL,
  work_date DATE NOT NULL,
  hours DECIMAL(5,2) NOT NULL CHECK (hours > 0 AND hours <= 24),
  PRIMARY KEY (project_id,version_no,item_id,user_id,work_date),
  FOREIGN KEY (project_id,version_no) REFERENCES ts_schedule_version(project_id,version_no),
  FOREIGN KEY (project_id,item_id) REFERENCES ts_work_item(project_id,id),
  FOREIGN KEY (user_id) REFERENCES ts_user(id),
  INDEX idx_schedule_allocation_person_date(user_id,work_date)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE ts_schedule_notification (
  id VARCHAR(36) PRIMARY KEY,
  project_id VARCHAR(36) NOT NULL,
  version_no INTEGER NOT NULL,
  user_id VARCHAR(36) NOT NULL,
  created_at DATETIME(6) NOT NULL,
  read_at DATETIME(6) NULL,
  UNIQUE (project_id,version_no,user_id),
  FOREIGN KEY (project_id,version_no) REFERENCES ts_schedule_version(project_id,version_no),
  FOREIGN KEY (user_id) REFERENCES ts_user(id),
  INDEX idx_schedule_notification_user_time(user_id,created_at DESC)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

ALTER TABLE ts_work_item ADD COLUMN work_number BIGINT NULL;

UPDATE ts_work_item w
JOIN (SELECT id, ROW_NUMBER() OVER (ORDER BY created_at, id) AS work_number FROM ts_work_item) n ON n.id=w.id
SET w.work_number=n.work_number;

ALTER TABLE ts_work_item MODIFY COLUMN work_number BIGINT NOT NULL;
ALTER TABLE ts_work_item ADD CONSTRAINT uq_work_number UNIQUE (work_number);
ALTER TABLE ts_work_item ADD CONSTRAINT ck_work_number CHECK (work_number BETWEEN 1 AND 9007199254740991);

CREATE TABLE ts_work_number_counter (
  id INTEGER PRIMARY KEY CHECK (id=1),
  last_number BIGINT NOT NULL CHECK (last_number BETWEEN 0 AND 9007199254740991)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
INSERT INTO ts_work_number_counter(id,last_number)
SELECT 1,COALESCE(MAX(work_number),0) FROM ts_work_item;

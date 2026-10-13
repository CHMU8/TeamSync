ALTER TABLE teamsync.ts_work_item ADD COLUMN work_number BIGINT;

WITH numbered AS (
  SELECT id, ROW_NUMBER() OVER (ORDER BY created_at, id) AS work_number
  FROM teamsync.ts_work_item
)
UPDATE teamsync.ts_work_item w SET work_number=n.work_number
FROM numbered n WHERE n.id=w.id;

ALTER TABLE teamsync.ts_work_item ALTER COLUMN work_number SET NOT NULL;
ALTER TABLE teamsync.ts_work_item ADD CONSTRAINT uq_work_number UNIQUE (work_number);
ALTER TABLE teamsync.ts_work_item ADD CONSTRAINT ck_work_number CHECK (work_number BETWEEN 1 AND 9007199254740991);

CREATE TABLE teamsync.ts_work_number_counter (
  id INTEGER PRIMARY KEY CHECK (id=1),
  last_number BIGINT NOT NULL CHECK (last_number BETWEEN 0 AND 9007199254740991)
);
INSERT INTO teamsync.ts_work_number_counter(id,last_number)
SELECT 1,COALESCE(MAX(work_number),0) FROM teamsync.ts_work_item;

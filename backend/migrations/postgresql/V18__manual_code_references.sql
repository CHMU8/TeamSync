ALTER TABLE teamsync.ts_code_reference ALTER COLUMN scope_id DROP NOT NULL;
ALTER TABLE teamsync.ts_code_reference
 ADD COLUMN manual_value VARCHAR(2048) NOT NULL DEFAULT '',
 ADD COLUMN manual_key CHAR(64),
 ADD COLUMN manual_sha VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE teamsync.ts_code_reference ADD CONSTRAINT ck_code_reference_origin CHECK (
 (scope_id IS NOT NULL AND manual_key IS NULL AND manual_value='') OR
 (scope_id IS NULL AND manual_key IS NOT NULL AND manual_value<>'')
);
CREATE UNIQUE INDEX uq_code_manual_reference ON teamsync.ts_code_reference(item_id,comment_key,manual_key);
CREATE INDEX idx_code_manual_sha ON teamsync.ts_code_reference(manual_sha);

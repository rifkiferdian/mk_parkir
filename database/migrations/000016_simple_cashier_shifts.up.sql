ALTER TABLE cashier_shifts
 ADD COLUMN shift_period VARCHAR(10) NOT NULL DEFAULT '',
 ADD CONSTRAINT chk_shift_period CHECK (shift_period IN ('','pagi','siang')),
 DROP CONSTRAINT IF EXISTS chk_shift_closure,
 ADD CONSTRAINT chk_shift_closure CHECK (
  (status='open' AND closed_at IS NULL AND counted_cash IS NULL) OR
  (status='closed' AND closed_at IS NOT NULL) OR
  (status='approved' AND closed_at IS NOT NULL AND counted_cash IS NOT NULL)
 );

ALTER TABLE sessions ADD COLUMN selected_shift_id BIGINT UNSIGNED NULL;

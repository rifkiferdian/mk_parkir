ALTER TABLE cashier_shifts
 DROP CONSTRAINT chk_shift_closure,
 ADD CONSTRAINT chk_shift_closure CHECK (
  (status='open' AND closed_at IS NULL AND counted_cash IS NULL) OR
  (status IN ('closed','approved') AND closed_at IS NOT NULL AND counted_cash IS NOT NULL)
 ),
 DROP CONSTRAINT chk_shift_period,
 DROP COLUMN shift_period;
ALTER TABLE sessions DROP COLUMN selected_shift_id;

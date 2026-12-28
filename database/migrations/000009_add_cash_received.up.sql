ALTER TABLE parking_transactions ADD COLUMN cash_received BIGINT NULL, ADD CONSTRAINT chk_cash_received CHECK (cash_received IS NULL OR cash_received >= amount_rupiah);

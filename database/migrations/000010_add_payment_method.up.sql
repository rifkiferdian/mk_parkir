ALTER TABLE parking_transactions ADD COLUMN payment_method VARCHAR(16) NOT NULL DEFAULT 'cash', ADD CONSTRAINT chk_payment_method CHECK (payment_method IN ('cash','noncash'));

ALTER TABLE parking_transactions
 DROP CONSTRAINT IF EXISTS chk_parking_transactions_status,
 ADD CONSTRAINT chk_parking_transactions_status CHECK (status IN ('paid','cancelled')),
 ADD COLUMN cancelled_at DATETIME(6) NULL,
 ADD COLUMN cancelled_by BIGINT UNSIGNED NULL,
 ADD COLUMN cancellation_reason VARCHAR(500) NOT NULL DEFAULT '',
 ADD CONSTRAINT fk_parking_cancelled_by FOREIGN KEY (cancelled_by) REFERENCES users(id) ON DELETE RESTRICT;

INSERT INTO permissions(name,description) VALUES ('parking.cancel','Membatalkan transaksi parkir');
INSERT INTO role_permissions(role_id,permission_id)
SELECT r.id,p.id FROM roles r JOIN permissions p ON p.name='parking.cancel'
WHERE r.name IN ('admin','spv','superadmin');

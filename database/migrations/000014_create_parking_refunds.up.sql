ALTER TABLE parking_transactions ADD UNIQUE KEY uq_parking_transactions_store_id(store_id,id);
CREATE TABLE parking_refunds (
 id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
 transaction_id BIGINT UNSIGNED NOT NULL,
 store_id BIGINT UNSIGNED NOT NULL,
 amount_rupiah BIGINT NOT NULL,
 payment_method VARCHAR(16) NOT NULL,
 handed_by BIGINT UNSIGNED NOT NULL,
 handed_by_name VARCHAR(150) NOT NULL,
 refunded_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
 note VARCHAR(500) NOT NULL DEFAULT '',
 PRIMARY KEY(id),
 UNIQUE KEY uq_refund_transaction(transaction_id),
 KEY idx_refund_store_time(store_id,refunded_at),
 CONSTRAINT fk_refund_transaction FOREIGN KEY(store_id,transaction_id) REFERENCES parking_transactions(store_id,id) ON DELETE RESTRICT,
 CONSTRAINT fk_refund_handed_by FOREIGN KEY(handed_by) REFERENCES users(id) ON DELETE RESTRICT,
 CONSTRAINT chk_refund_amount CHECK(amount_rupiah>0),
 CONSTRAINT chk_refund_method CHECK(payment_method IN ('cash','noncash'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
INSERT INTO permissions(name,description) VALUES('parking.refund','Mencatat pengembalian penuh atas transaksi parkir batal');
INSERT INTO role_permissions(role_id,permission_id)
SELECT r.id,p.id FROM roles r JOIN permissions p ON p.name='parking.refund' WHERE r.name IN('spv','admin','superadmin');

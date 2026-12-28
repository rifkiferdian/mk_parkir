CREATE TABLE cashier_shifts (
 id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
 store_id BIGINT UNSIGNED NOT NULL,
 cashier_id BIGINT UNSIGNED NOT NULL,
 cashier_name VARCHAR(150) NOT NULL,
 status VARCHAR(16) NOT NULL DEFAULT 'open',
 opening_cash BIGINT NOT NULL,
 cash_revenue BIGINT NOT NULL DEFAULT 0,
 noncash_revenue BIGINT NOT NULL DEFAULT 0,
 paid_count BIGINT NOT NULL DEFAULT 0,
 cancelled_count BIGINT NOT NULL DEFAULT 0,
 expected_cash BIGINT NOT NULL DEFAULT 0,
 counted_cash BIGINT NULL,
 difference_cash BIGINT NOT NULL DEFAULT 0,
 closing_note VARCHAR(500) NOT NULL DEFAULT '',
 opened_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
 closed_at DATETIME(6) NULL,
 approved_at DATETIME(6) NULL,
 approved_by BIGINT UNSIGNED NULL,
 approval_note VARCHAR(500) NOT NULL DEFAULT '',
 open_cashier BIGINT UNSIGNED GENERATED ALWAYS AS (CASE WHEN status='open' THEN cashier_id ELSE NULL END) STORED,
 PRIMARY KEY(id),
 UNIQUE KEY uq_shift_owner(store_id,cashier_id,id),
 UNIQUE KEY uq_shift_open(store_id,open_cashier),
 KEY idx_shifts_store_opened(store_id,opened_at,id),
 CONSTRAINT fk_shift_store FOREIGN KEY(store_id) REFERENCES stores(id) ON DELETE RESTRICT,
 CONSTRAINT fk_shift_cashier FOREIGN KEY(cashier_id) REFERENCES users(id) ON DELETE RESTRICT,
 CONSTRAINT fk_shift_approver FOREIGN KEY(approved_by) REFERENCES users(id) ON DELETE RESTRICT,
 CONSTRAINT chk_shift_status CHECK(status IN ('open','closed','approved')),
 CONSTRAINT chk_shift_money CHECK(opening_cash>=0 AND (counted_cash IS NULL OR counted_cash>=0)),
 CONSTRAINT chk_shift_closure CHECK((status='open' AND closed_at IS NULL AND counted_cash IS NULL) OR (status IN ('closed','approved') AND closed_at IS NOT NULL AND counted_cash IS NOT NULL)),
 CONSTRAINT chk_shift_approval CHECK((status='approved' AND approved_by IS NOT NULL AND approved_at IS NOT NULL AND approved_by<>cashier_id) OR (status<>'approved' AND approved_by IS NULL AND approved_at IS NULL))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

ALTER TABLE parking_transactions ADD COLUMN shift_id BIGINT UNSIGNED NULL,
 ADD KEY idx_transactions_shift(shift_id),
 ADD CONSTRAINT fk_transactions_shift FOREIGN KEY(store_id,cashier_id,shift_id) REFERENCES cashier_shifts(store_id,cashier_id,id) ON DELETE RESTRICT;

INSERT INTO permissions(name,description) VALUES
 ('shifts.view','Melihat shift sendiri pada store aktif'),
 ('shifts.manage','Membuka dan menutup shift sendiri'),
 ('shifts.approve','Memeriksa seluruh shift store dan menyetujui penutupan');
INSERT INTO role_permissions(role_id,permission_id)
 SELECT r.id,p.id FROM roles r CROSS JOIN permissions p
 WHERE (r.name IN ('kasir','spv','admin','superadmin') AND p.name IN ('shifts.view','shifts.manage'))
 OR (r.name IN ('spv','admin','superadmin') AND p.name='shifts.approve');

START TRANSACTION;

INSERT INTO roles (name, description) VALUES
    ('kasir', 'Pembayaran dan cetak struk di store yang ditugaskan'),
    ('spv', 'Pengawasan transaksi dan laporan store'),
    ('admin', 'Pengelolaan pengguna dan tarif store'),
    ('superadmin', 'Pengelolaan seluruh store dan hak akses')
ON DUPLICATE KEY UPDATE name = VALUES(name);

INSERT INTO permissions (name, description) VALUES
    ('dashboard.view', 'Melihat dashboard'),
    ('parking.view', 'Melihat transaksi parkir'),
    ('parking.pay', 'Menerima pembayaran parkir'),
    ('parking.receipt.print', 'Mencetak dan mencetak ulang struk'),
    ('reports.view', 'Melihat laporan store'),
    ('parkingrates.manage', 'Mengelola tarif parkir store'),
    ('users.manage', 'Mengelola profil pengguna store tanpa mengubah hak akses'),
    ('access.manage', 'Mengelola role, permission, dan assignment akses'),
    ('stores.manage', 'Mengelola store')
ON DUPLICATE KEY UPDATE name = VALUES(name);

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
WHERE (r.name IN ('kasir', 'spv', 'admin') AND p.name IN (
    'dashboard.view', 'parking.view', 'parking.pay', 'parking.receipt.print'
)) OR (r.name IN ('spv', 'admin') AND p.name = 'reports.view')
   OR (r.name = 'admin' AND p.name IN ('parkingrates.manage', 'users.manage'))
   OR (r.name = 'superadmin' AND p.name IN (
    'dashboard.view', 'parking.view', 'parking.pay', 'parking.receipt.print',
    'reports.view', 'parkingrates.manage', 'users.manage', 'access.manage', 'stores.manage'
))
ON DUPLICATE KEY UPDATE role_id = VALUES(role_id);

COMMIT;

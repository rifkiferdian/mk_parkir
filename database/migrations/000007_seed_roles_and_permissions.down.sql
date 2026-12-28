-- Batalkan seed hanya jika role/permission awal belum ditugaskan atau dikembangkan.
-- Foreign key CASCADE juga menghapus assignment yang menggunakan data ini.
START TRANSACTION;
DELETE FROM roles WHERE name IN ('kasir', 'spv', 'admin', 'superadmin');
DELETE FROM permissions WHERE name IN (
    'dashboard.view', 'parking.view', 'parking.pay', 'parking.receipt.print',
    'reports.view', 'parkingrates.manage', 'users.manage', 'access.manage', 'stores.manage'
);
COMMIT;

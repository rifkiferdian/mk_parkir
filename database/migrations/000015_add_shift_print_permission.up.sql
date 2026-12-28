INSERT INTO permissions(name,description) VALUES('shifts.print','Melihat seluruh shift store dan mencetak riwayat transaksi per shift');
INSERT INTO role_permissions(role_id,permission_id)
 SELECT r.id,p.id FROM roles r JOIN permissions p ON p.name='shifts.print' WHERE r.name IN('spv','admin','superadmin');

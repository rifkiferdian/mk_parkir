INSERT INTO permissions (name,description) VALUES ('reports.crossstore','Melihat rekap lintas store pada store yang diberi izin');
INSERT INTO role_permissions(role_id,permission_id)
SELECT r.id,p.id FROM roles r JOIN permissions p ON p.name='reports.crossstore' WHERE r.name='superadmin';

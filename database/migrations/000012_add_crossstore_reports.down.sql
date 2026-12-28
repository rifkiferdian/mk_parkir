DELETE FROM store_user_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE name='reports.crossstore');
DELETE FROM role_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE name='reports.crossstore');
DELETE FROM permissions WHERE name='reports.crossstore';

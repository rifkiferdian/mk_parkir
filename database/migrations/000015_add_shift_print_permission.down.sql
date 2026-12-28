DELETE FROM store_user_permissions WHERE permission_id IN(SELECT id FROM permissions WHERE name='shifts.print');
DELETE FROM role_permissions WHERE permission_id IN(SELECT id FROM permissions WHERE name='shifts.print');
DELETE FROM permissions WHERE name='shifts.print';

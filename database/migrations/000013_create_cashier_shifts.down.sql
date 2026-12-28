ALTER TABLE parking_transactions DROP FOREIGN KEY fk_transactions_shift, DROP KEY idx_transactions_shift, DROP COLUMN shift_id;
DROP TABLE cashier_shifts;
DELETE FROM store_user_permissions WHERE permission_id IN(SELECT id FROM permissions WHERE name IN('shifts.view','shifts.manage','shifts.approve'));
DELETE FROM role_permissions WHERE permission_id IN(SELECT id FROM permissions WHERE name IN('shifts.view','shifts.manage','shifts.approve'));
DELETE FROM permissions WHERE name IN('shifts.view','shifts.manage','shifts.approve');

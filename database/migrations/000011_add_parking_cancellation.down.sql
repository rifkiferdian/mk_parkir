-- Rollback requires all cancelled transactions to be resolved before restoring the paid-only constraint.
ALTER TABLE parking_transactions
 DROP CONSTRAINT chk_parking_transactions_status,
 ADD CONSTRAINT chk_parking_transactions_status CHECK (status='paid');
ALTER TABLE parking_transactions DROP FOREIGN KEY fk_parking_cancelled_by,
 DROP COLUMN cancelled_at, DROP COLUMN cancelled_by, DROP COLUMN cancellation_reason;
DELETE FROM store_user_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE name='parking.cancel');
DELETE FROM role_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE name='parking.cancel');
DELETE FROM permissions WHERE name='parking.cancel';

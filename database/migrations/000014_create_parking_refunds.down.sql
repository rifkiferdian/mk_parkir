DROP TABLE parking_refunds;
ALTER TABLE parking_transactions DROP KEY uq_parking_transactions_store_id;
DELETE FROM store_user_permissions WHERE permission_id IN(SELECT id FROM permissions WHERE name='parking.refund');
DELETE FROM role_permissions WHERE permission_id IN(SELECT id FROM permissions WHERE name='parking.refund');
DELETE FROM permissions WHERE name='parking.refund';

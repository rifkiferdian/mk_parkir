package shift

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/go-sql-driver/mysql"
	"mk_parkir_v2/internal/modules/access"
	"strings"
	"unicode/utf8"
)

type Service struct{ DB *sql.DB }

func TotalsFor(ctx context.Context, tx *sql.Tx, id uint64) (Totals, error) {
	var totals Totals
	err := tx.QueryRowContext(ctx, "SELECT COALESCE(SUM(CASE WHEN status='paid' AND payment_method='cash' THEN amount_rupiah ELSE 0 END),0),COALESCE(SUM(CASE WHEN status='paid' AND payment_method='noncash' THEN amount_rupiah ELSE 0 END),0),COALESCE(SUM(status='paid'),0),COALESCE(SUM(status='cancelled'),0) FROM parking_transactions WHERE shift_id=?", id).Scan(&totals.Cash, &totals.Noncash, &totals.Paid, &totals.Cancelled)
	return totals, err
}
func (s *Service) Open(ctx context.Context, actor *access.Identity, opening int64, metadata map[string]any) (uint64, error) {
	if actor.Store == nil || !actor.Can("shifts.manage") {
		return 0, ErrForbidden
	}
	if opening < 0 || opening > 9007199254740991 {
		return 0, fmt.Errorf("%w: modal awal tidak valid.", ErrInput)
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var name string
	if err = tx.QueryRowContext(ctx, "SELECT name FROM users WHERE id=? AND is_active=1 LOCK IN SHARE MODE", actor.User.ID).Scan(&name); err != nil {
		return 0, err
	}
	var store uint64
	if err = tx.QueryRowContext(ctx, "SELECT id FROM stores WHERE id=? AND is_active=1 LOCK IN SHARE MODE", actor.Store.ID).Scan(&store); err != nil {
		return 0, err
	}
	result, err := tx.ExecContext(ctx, "INSERT INTO cashier_shifts(store_id,cashier_id,cashier_name,opening_cash,expected_cash) VALUES(?,?,?,?,?)", store, actor.User.ID, name, opening, opening)
	if err != nil {
		var duplicate *mysql.MySQLError
		if errors.As(err, &duplicate) && duplicate.Number == 1062 {
			return 0, fmt.Errorf("%w: masih ada shift aktif. Tutup shift tersebut sebelum membuka shift baru.", ErrConflict)
		}
		return 0, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}
	if metadata == nil {
		metadata = map[string]any{}
	}
	metadata["opening_cash"] = opening
	if err = access.Audit(ctx, tx, actor.User.ID, store, "shift.opened", "cashier_shift", uint64(id), metadata); err != nil {
		return 0, err
	}
	return uint64(id), tx.Commit()
}
func (s *Service) Close(ctx context.Context, actor *access.Identity, id uint64, counted int64, note string, metadata map[string]any) error {
	if actor.Store == nil || !actor.Can("shifts.manage") {
		return ErrForbidden
	}
	note = strings.TrimSpace(note)
	if counted < 0 || counted > 9007199254740991 || utf8.RuneCountInString(note) > 500 {
		return fmt.Errorf("%w: nominal atau catatan tidak valid.", ErrInput)
	}
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var status string
	var opening int64
	err = tx.QueryRowContext(ctx, "SELECT status,opening_cash FROM cashier_shifts WHERE id=? AND store_id=? AND cashier_id=? FOR UPDATE", id, actor.Store.ID, actor.User.ID).Scan(&status, &opening)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if status != "open" {
		return ErrConflict
	}
	totals, err := TotalsFor(ctx, tx, id)
	if err != nil {
		return err
	}
	expected := opening + totals.Cash
	if expected < opening {
		return errors.New("Total uang melampaui batas nominal.")
	}
	difference := counted - expected
	if difference != 0 && note == "" {
		return fmt.Errorf("%w: catatan selisih wajib diisi jika uang fisik berbeda dari perhitungan.", ErrInput)
	}
	_, err = tx.ExecContext(ctx, "UPDATE cashier_shifts SET status='closed',cash_revenue=?,noncash_revenue=?,paid_count=?,cancelled_count=?,expected_cash=?,counted_cash=?,difference_cash=?,closing_note=?,closed_at=UTC_TIMESTAMP(6) WHERE id=?", totals.Cash, totals.Noncash, totals.Paid, totals.Cancelled, expected, counted, difference, note, id)
	if err != nil {
		return err
	}
	if metadata == nil {
		metadata = map[string]any{}
	}
	metadata["expected_cash"] = expected
	metadata["counted_cash"] = counted
	metadata["difference_cash"] = difference
	metadata["note"] = note
	if err = access.Audit(ctx, tx, actor.User.ID, actor.Store.ID, "shift.closed", "cashier_shift", id, metadata); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Service) Approve(ctx context.Context, actor *access.Identity, id uint64, reviewedCancelled int, note string, metadata map[string]any) error {
	if actor.Store == nil || !actor.Can("shifts.approve") {
		return ErrForbidden
	}
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > 500 {
		return fmt.Errorf("%w: catatan maksimal 500 karakter.", ErrInput)
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var status string
	var owner uint64
	var cancelled int
	var counted sql.NullInt64
	err = tx.QueryRowContext(ctx, "SELECT status,cashier_id,cancelled_count,counted_cash FROM cashier_shifts WHERE id=? AND store_id=? FOR UPDATE", id, actor.Store.ID).Scan(&status, &owner, &cancelled, &counted)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if owner == actor.User.ID {
		return fmt.Errorf("%w: persetujuan harus dilakukan oleh SPV atau admin lain.", ErrInput)
	}
	if status != "closed" || !counted.Valid || cancelled != reviewedCancelled {
		return ErrConflict
	}
	_, err = tx.ExecContext(ctx, "UPDATE cashier_shifts SET status='approved',approved_by=?,approved_at=UTC_TIMESTAMP(6),approval_note=? WHERE id=?", actor.User.ID, note, id)
	if err != nil {
		return err
	}
	if metadata == nil {
		metadata = map[string]any{}
	}
	metadata["note"] = note
	if err = access.Audit(ctx, tx, actor.User.ID, actor.Store.ID, "shift.approved", "cashier_shift", id, metadata); err != nil {
		return err
	}
	return tx.Commit()
}

// Caller locks the shift before changing a transaction so cash totals and approval remain consistent.
func ReconcileCancellation(ctx context.Context, tx *sql.Tx, id uint64, actorID uint64, storeID uint64, reason string) error {
	var status string
	var opening int64
	var counted sql.NullInt64
	if err := tx.QueryRowContext(ctx, "SELECT status,opening_cash,counted_cash FROM cashier_shifts WHERE id=?", id).Scan(&status, &opening, &counted); err != nil {
		return err
	}
	if status == "open" {
		return nil
	}
	totals, err := TotalsFor(ctx, tx, id)
	if err != nil {
		return err
	}
	expected := opening + totals.Cash
	if expected < opening {
		return errors.New("Total uang melampaui batas nominal.")
	}
	difference := int64(0)
	if counted.Valid {
		difference = counted.Int64 - expected
	}
	_, err = tx.ExecContext(ctx, "UPDATE cashier_shifts SET status='closed',cash_revenue=?,noncash_revenue=?,paid_count=?,cancelled_count=?,expected_cash=?,difference_cash=?,approved_by=NULL,approved_at=NULL,approval_note='' WHERE id=?", totals.Cash, totals.Noncash, totals.Paid, totals.Cancelled, expected, difference, id)
	if err != nil {
		return err
	}
	return access.Audit(ctx, tx, actorID, storeID, "shift.recalculated", "cashier_shift", id, map[string]any{"previous_status": status, "reason": reason, "expected_cash": expected, "counted_cash": counted, "difference_cash": difference, "message": fmt.Sprintf("Pembatalan transaksi memperbarui shift #%d dan memerlukan pemeriksaan ulang.", id)})
}

package shift

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"mk_parkir_v2/internal/modules/access"
	"time"
)

type TransactionReport struct {
	Shift                          Shift
	StoreCode, StoreName, Timezone string
	Transactions                   []Transaction
	Revenue                        int64
}

func (s *Service) TransactionReport(ctx context.Context, actor *access.Identity, id uint64) (TransactionReport, error) {
	var report TransactionReport
	if actor == nil || actor.Store == nil || !actor.Can("shifts.print") {
		return report, ErrForbidden
	}
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return report, err
	}
	defer tx.Rollback()
	report.Shift, err = scanShift(tx.QueryRowContext(ctx, "SELECT "+shiftColumns+" FROM cashier_shifts s LEFT JOIN users u ON u.id=s.approved_by WHERE s.id=? AND s.store_id=?", id, actor.Store.ID))
	if errors.Is(err, sql.ErrNoRows) {
		return report, ErrNotFound
	}
	if err != nil {
		return report, err
	}
	if err = tx.QueryRowContext(ctx, "SELECT code,name,timezone FROM stores WHERE id=?", actor.Store.ID).Scan(&report.StoreCode, &report.StoreName, &report.Timezone); err != nil {
		return report, err
	}
	loc, err := time.LoadLocation(report.Timezone)
	if err != nil {
		return report, err
	}
	totals, err := TotalsFor(ctx, tx, id)
	if err != nil {
		return report, err
	}
	if totals.Cash > math.MaxInt64-totals.Noncash || report.Shift.Opening > math.MaxInt64-totals.Cash {
		return report, errors.New("Total nominal melampaui batas perhitungan.")
	}
	report.Shift.Cash = totals.Cash
	report.Shift.Noncash = totals.Noncash
	report.Shift.Paid = totals.Paid
	report.Shift.Cancelled = totals.Cancelled
	report.Shift.Expected = report.Shift.Opening + totals.Cash
	if report.Shift.Counted != nil {
		report.Shift.Difference = *report.Shift.Counted - report.Shift.Expected
	}
	report.Revenue = totals.Cash + totals.Noncash
	displayActor := *actor
	displayActor.Store = &access.Store{ID: actor.Store.ID, Code: report.StoreCode, Name: report.StoreName, Timezone: report.Timezone}
	format(&report.Shift, &displayActor)
	rows, err := tx.QueryContext(ctx, "SELECT id,receipt_number,parking_rate_name_snapshot,payment_method,status,paid_at,amount_rupiah FROM parking_transactions WHERE shift_id=? AND store_id=? AND cashier_id=? ORDER BY paid_at,id", id, actor.Store.ID, report.Shift.CashierID)
	if err != nil {
		return report, err
	}
	for rows.Next() {
		var item Transaction
		var paid time.Time
		if err = rows.Scan(&item.ID, &item.Number, &item.Rate, &item.Method, &item.Status, &paid, &item.Amount); err != nil {
			rows.Close()
			return report, err
		}
		item.Time = paid.In(loc).Format("02/01/2006 15:04:05")
		report.Transactions = append(report.Transactions, item)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return report, err
	}
	return report, tx.Commit()
}

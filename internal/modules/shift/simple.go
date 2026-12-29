package shift

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"mk_parkir_v2/internal/modules/access"
)

func PeriodLabel(period string) string {
	switch period {
	case "pagi":
		return "Shift Pagi"
	case "siang":
		return "Shift Siang"
	default:
		return "Shift"
	}
}

// SelectSimple resumes today's selected period or ends the previous period
// without inventing a physical cash count.
func (s *Service) SelectSimple(ctx context.Context, actor *access.Identity, period string, metadata map[string]any) (uint64, error) {
	if actor.Store == nil || !actor.CashierMode() || !actor.Can("shifts.manage") {
		return 0, ErrForbidden
	}
	if period != "pagi" && period != "siang" {
		return 0, fmt.Errorf("%w: pilih Shift Pagi atau Shift Siang.", ErrInput)
	}
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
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
	var membership uint64
	if err = tx.QueryRowContext(ctx, "SELECT id FROM store_users WHERE store_id=? AND user_id=? AND is_active=1 FOR UPDATE", store, actor.User.ID).Scan(&membership); err != nil {
		return 0, ErrForbidden
	}
	var id uint64
	var currentPeriod string
	var opened time.Time
	err = tx.QueryRowContext(ctx, "SELECT id,shift_period,opened_at FROM cashier_shifts WHERE store_id=? AND cashier_id=? AND status='open' FOR UPDATE", store, actor.User.ID).Scan(&id, &currentPeriod, &opened)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	loc, e := time.LoadLocation(actor.Store.Timezone)
	if e != nil {
		loc = time.UTC
	}
	sameDay := opened.In(loc).Format("2006-01-02") == time.Now().In(loc).Format("2006-01-02")
	if id != 0 && (currentPeriod != period || !sameDay) {
		totals, e := TotalsFor(ctx, tx, id)
		if e != nil {
			return 0, e
		}
		_, err = tx.ExecContext(ctx, "UPDATE cashier_shifts SET status='closed',cash_revenue=?,noncash_revenue=?,paid_count=?,cancelled_count=?,expected_cash=opening_cash+?,closed_at=UTC_TIMESTAMP(6),closing_note=? WHERE id=?", totals.Cash, totals.Noncash, totals.Paid, totals.Cancelled, totals.Cash, "Periode diakhiri otomatis saat memilih shift baru; uang fisik tidak dihitung.", id)
		if err != nil {
			return 0, err
		}
		if err = access.Audit(ctx, tx, actor.User.ID, store, "shift.ended", "cashier_shift", id, map[string]any{"automatic": true, "physical_cash_counted": false, "actor_name": actor.User.Name}); err != nil {
			return 0, err
		}
		id = 0
	}
	if id == 0 {
		result, e := tx.ExecContext(ctx, "INSERT INTO cashier_shifts(store_id,cashier_id,cashier_name,opening_cash,expected_cash,shift_period) VALUES(?,?,?,0,0,?)", store, actor.User.ID, name, period)
		if e != nil {
			return 0, e
		}
		inserted, e := result.LastInsertId()
		if e != nil {
			return 0, e
		}
		id = uint64(inserted)
		if metadata == nil {
			metadata = map[string]any{}
		}
		metadata["shift_period"] = period
		metadata["opening_cash"] = 0
		if err = access.Audit(ctx, tx, actor.User.ID, store, "shift.opened", "cashier_shift", id, metadata); err != nil {
			return 0, err
		}
	}
	result, err := tx.ExecContext(ctx, "UPDATE sessions SET selected_shift_id=? WHERE id=? AND user_id=?", id, actor.SessionID, actor.User.ID)
	if err != nil {
		return 0, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	// MySQL may report zero for an unchanged selection. Check ownership explicitly.
	if affected == 0 {
		var session uint64
		if err = tx.QueryRowContext(ctx, "SELECT id FROM sessions WHERE id=? AND user_id=? AND selected_shift_id=?", actor.SessionID, actor.User.ID, id).Scan(&session); err != nil {
			return 0, ErrForbidden
		}
	}
	return id, tx.Commit()
}

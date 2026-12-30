package shift

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"mk_parkir_v2/internal/modules/access"
	"time"
)

const shiftColumns = "s.id,s.store_id,s.cashier_id,s.cashier_name,s.status,s.shift_period,s.opening_cash,s.cash_revenue,s.noncash_revenue,s.expected_cash,s.counted_cash,s.difference_cash,s.paid_count,s.cancelled_count,s.closing_note,s.approval_note,COALESCE(u.name,''),s.opened_at,s.closed_at,s.approved_at"

type scanner interface{ Scan(...any) error }

func scanShift(row scanner) (Shift, error) {
	var shift Shift
	err := row.Scan(&shift.ID, &shift.StoreID, &shift.CashierID, &shift.Cashier, &shift.Status, &shift.Period, &shift.Opening, &shift.Cash, &shift.Noncash, &shift.Expected, &shift.Counted, &shift.Difference, &shift.Paid, &shift.Cancelled, &shift.ClosingNote, &shift.ApprovalNote, &shift.Approver, &shift.OpenedAt, &shift.ClosedAt, &shift.ApprovedAt)
	return shift, err
}
func format(shift *Shift, actor *access.Identity) {
	shift.PeriodLabel = PeriodLabel(shift.Period)
	loc, err := time.LoadLocation(actor.Store.Timezone)
	if err != nil {
		loc = time.UTC
	}
	shift.Opened = shift.OpenedAt.In(loc).Format("02/01/2006 15:04")
	if shift.ClosedAt != nil {
		shift.Closed = shift.ClosedAt.In(loc).Format("02/01/2006 15:04")
	}
	if shift.ApprovedAt != nil {
		shift.Approved = shift.ApprovedAt.In(loc).Format("02/01/2006 15:04")
	}
	shift.CanClose = shift.Status == "open" && shift.CashierID == actor.User.ID && actor.Can("shifts.manage")
	shift.CanApprove = shift.Counted != nil && shift.Status == "closed" && shift.CashierID != actor.User.ID && actor.Can("shifts.approve")
}
func (s *Service) Get(ctx context.Context, actor *access.Identity, id uint64) (Shift, error) {
	if actor.Store == nil {
		return Shift{}, ErrForbidden
	}
	where := "s.id=? AND s.store_id=?"
	args := []any{id, actor.Store.ID}
	if !actor.Can("shifts.approve") && !actor.Can("shifts.print") {
		where += " AND s.cashier_id=?"
		args = append(args, actor.User.ID)
	}
	shift, err := scanShift(s.DB.QueryRowContext(ctx, "SELECT "+shiftColumns+" FROM cashier_shifts s LEFT JOIN users u ON u.id=s.approved_by WHERE "+where, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return shift, ErrNotFound
	}
	if err != nil {
		return shift, err
	}
	if shift.Status == "open" {
		err = s.DB.QueryRowContext(ctx, "SELECT COALESCE(SUM(CASE WHEN status='paid' AND payment_method='cash' THEN amount_rupiah ELSE 0 END),0),COALESCE(SUM(CASE WHEN status='paid' AND payment_method='noncash' THEN amount_rupiah ELSE 0 END),0),COALESCE(SUM(status='paid'),0),COALESCE(SUM(status='cancelled'),0) FROM parking_transactions WHERE shift_id=?", id).Scan(&shift.Cash, &shift.Noncash, &shift.Paid, &shift.Cancelled)
		if err != nil {
			return shift, err
		}
		shift.Expected = shift.Opening + shift.Cash
	}
	err = s.DB.QueryRowContext(ctx, "SELECT COUNT(*),COALESCE(SUM(CASE WHEN t.payment_method='cash' THEN t.amount_rupiah ELSE 0 END),0),COALESCE(SUM(CASE WHEN t.payment_method='noncash' THEN t.amount_rupiah ELSE 0 END),0) FROM parking_transactions t WHERE t.shift_id=? AND t.status='cancelled' AND t.amount_rupiah>0 AND NOT EXISTS(SELECT 1 FROM parking_refunds f WHERE f.transaction_id=t.id)", id).Scan(&shift.PendingRefunds, &shift.PendingCash, &shift.PendingNoncash)
	if err != nil {
		return shift, err
	}
	format(&shift, actor)
	return shift, nil
}

type List struct {
	Items                                                []Shift
	Total, Open, Closed, Approved, Page, Pages, From, To int
	ActiveID                                             uint64
}

func (s *Service) List(ctx context.Context, actor *access.Identity, page int) (List, error) {
	var list List
	if actor.Store == nil {
		return list, ErrForbidden
	}
	where := "s.store_id=?"
	args := []any{actor.Store.ID}
	if !actor.Can("shifts.approve") && !actor.Can("shifts.print") {
		where += " AND s.cashier_id=?"
		args = append(args, actor.User.ID)
	}
	err := s.DB.QueryRowContext(ctx, "SELECT COUNT(*),COALESCE(SUM(status='open'),0),COALESCE(SUM(status='closed' AND counted_cash IS NOT NULL),0),COALESCE(SUM(status='approved'),0) FROM cashier_shifts s WHERE "+where, args...).Scan(&list.Total, &list.Open, &list.Closed, &list.Approved)
	if err != nil {
		return list, err
	}
	err = s.DB.QueryRowContext(ctx, "SELECT COALESCE(MAX(id),0) FROM cashier_shifts WHERE store_id=? AND cashier_id=? AND status='open'", actor.Store.ID, actor.User.ID).Scan(&list.ActiveID)
	if err != nil {
		return list, err
	}
	list.Pages = (list.Total + 19) / 20
	if list.Pages < 1 {
		list.Pages = 1
	}
	if page < 1 {
		page = 1
	}
	if page > list.Pages {
		page = list.Pages
	}
	list.Page = page
	offset := (page - 1) * 20
	queryArgs := append(append([]any{}, args...), offset)
	rows, err := s.DB.QueryContext(ctx, "SELECT "+shiftColumns+" FROM cashier_shifts s LEFT JOIN users u ON u.id=s.approved_by WHERE "+where+" ORDER BY s.opened_at DESC,s.id DESC LIMIT 20 OFFSET ?", queryArgs...)
	if err != nil {
		return list, err
	}
	defer rows.Close()
	for rows.Next() {
		shift, err := scanShift(rows)
		if err != nil {
			return list, err
		}
		format(&shift, actor)
		list.Items = append(list.Items, shift)
	}
	if err = rows.Err(); err != nil {
		return list, err
	}
	if list.Total > 0 {
		list.From = offset + 1
		list.To = offset + len(list.Items)
	}
	return list, nil
}

type Transaction struct {
	ID                                 uint64
	Number, Rate, Method, Status, Time string
	Amount                             int64
}

func (s *Service) Transactions(ctx context.Context, actor *access.Identity, id uint64) ([]Transaction, error) {
	rows, err := s.DB.QueryContext(ctx, "SELECT id,receipt_number,parking_rate_name_snapshot,payment_method,status,paid_at,amount_rupiah FROM parking_transactions WHERE shift_id=? AND store_id=? ORDER BY paid_at DESC,id DESC LIMIT 20", id, actor.Store.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	loc, err := time.LoadLocation(actor.Store.Timezone)
	if err != nil {
		loc = time.UTC
	}
	items := []Transaction{}
	for rows.Next() {
		var item Transaction
		var paid time.Time
		if err = rows.Scan(&item.ID, &item.Number, &item.Rate, &item.Method, &item.Status, &paid, &item.Amount); err != nil {
			return nil, err
		}
		item.Time = paid.In(loc).Format("02/01/2006 15:04")
		items = append(items, item)
	}
	return items, rows.Err()
}

type Event struct{ Action, Actor, Time, IP, Note string }

func (s *Service) Events(ctx context.Context, actor *access.Identity, id uint64) ([]Event, error) {
	rows, err := s.DB.QueryContext(ctx, "SELECT a.action,COALESCE(u.name,''),a.created_at,COALESCE(a.metadata,'{}') FROM audit_logs a LEFT JOIN users u ON u.id=a.actor_id WHERE a.entity_type='cashier_shift' AND a.entity_id=? AND a.store_id=? ORDER BY a.created_at DESC,a.id DESC LIMIT 20", id, actor.Store.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	loc, err := time.LoadLocation(actor.Store.Timezone)
	if err != nil {
		loc = time.UTC
	}
	events := []Event{}
	for rows.Next() {
		var event Event
		var at time.Time
		var metadata string
		if err = rows.Scan(&event.Action, &event.Actor, &at, &metadata); err != nil {
			return nil, err
		}
		var details struct {
			Name   string `json:"actor_name"`
			IP     string `json:"ip"`
			Note   string `json:"note"`
			Reason string `json:"reason"`
		}
		if err = json.Unmarshal([]byte(metadata), &details); err != nil {
			return nil, err
		}
		if details.Name != "" {
			event.Actor = details.Name
		}
		event.IP = details.IP
		event.Note = details.Note
		if event.Note == "" {
			event.Note = details.Reason
		}
		event.Time = at.In(loc).Format("02/01/2006 15:04:05")
		labels := map[string]string{"shift.opened": "Buka shift", "shift.closed": "Tutup shift", "shift.ended": "Periode shift selesai", "shift.resumed": "Lanjutkan shift", "shift.approved": "Persetujuan", "shift.recalculated": "Hitung ulang setelah pembatalan"}
		if label, ok := labels[event.Action]; ok {
			event.Action = label
		}
		events = append(events, event)
	}
	return events, rows.Err()
}

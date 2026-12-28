package report

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

type Summary struct {
	Revenue, Cash, Noncash, CancelledAmount, Average int64
	Paid, Cancelled, CashCount, NoncashCount         int
	CashPercent, NoncashPercent                      int
	Days, Rates, Cashiers                            []Group
}
type Group struct {
	Name                              string
	Amount                            int64
	Count, Cancelled, Percent, Height int
}
type Repository struct{ DB *sql.DB }

func (r *Repository) Summary(ctx context.Context, storeID uint64, start, end time.Time, zone, method string, rateID uint64) (Summary, error) {
	var out Summary
	tx, err := r.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	where := "store_id=? AND paid_at>=? AND paid_at<?"
	args := []any{storeID, start.UTC(), end.UTC()}
	if rateID > 0 {
		where += " AND parking_rate_id=?"
		args = append(args, rateID)
	}
	if method != "" {
		where += " AND payment_method=?"
		args = append(args, method)
	}
	err = tx.QueryRowContext(ctx, "SELECT COALESCE(SUM(CASE WHEN status='paid' THEN amount_rupiah ELSE 0 END),0),COALESCE(SUM(status='paid'),0),COALESCE(SUM(status='cancelled'),0),COALESCE(SUM(CASE WHEN status='cancelled' THEN amount_rupiah ELSE 0 END),0),COALESCE(SUM(CASE WHEN status='paid' AND payment_method='cash' THEN amount_rupiah ELSE 0 END),0),COALESCE(SUM(CASE WHEN status='paid' AND payment_method='noncash' THEN amount_rupiah ELSE 0 END),0),COALESCE(SUM(status='paid' AND payment_method='cash'),0),COALESCE(SUM(status='paid' AND payment_method='noncash'),0) FROM parking_transactions WHERE "+where, args...).Scan(&out.Revenue, &out.Paid, &out.Cancelled, &out.CancelledAmount, &out.Cash, &out.Noncash, &out.CashCount, &out.NoncashCount)
	if err != nil {
		return out, err
	}
	if out.Paid > 0 {
		out.Average = out.Revenue / int64(out.Paid)
		out.CashPercent = int(float64(out.CashCount) / float64(out.Paid) * 100)
		out.NoncashPercent = 100 - out.CashPercent
	}
	// Use a numeric timezone offset so MariaDB timezone tables are unnecessary.
	queries := []struct {
		expr, order string
		dest        *[]Group
		extra       []any
	}{
		{"DATE_FORMAT(CONVERT_TZ(paid_at,'+00:00',?), '%Y-%m-%d')", "label", &out.Days, []any{zone}},
		{"parking_rate_name_snapshot", "amount DESC,label", &out.Rates, nil},
		{"cashier_name_snapshot", "amount DESC,label", &out.Cashiers, nil},
	}
	for _, q := range queries {
		query := fmt.Sprintf("SELECT %s AS label,COALESCE(SUM(CASE WHEN status='paid' THEN amount_rupiah ELSE 0 END),0) AS amount,COALESCE(SUM(status='paid'),0),COALESCE(SUM(status='cancelled'),0) FROM parking_transactions WHERE %s GROUP BY label ORDER BY %s", q.expr, where, q.order)
		params := append(append([]any{}, q.extra...), args...)
		rows, e := tx.QueryContext(ctx, query, params...)
		if e != nil {
			return out, e
		}
		for rows.Next() {
			var g Group
			if e = rows.Scan(&g.Name, &g.Amount, &g.Count, &g.Cancelled); e != nil {
				rows.Close()
				return out, e
			}
			if out.Paid > 0 {
				g.Percent = int(float64(g.Count) / float64(out.Paid) * 100)
			}
			*q.dest = append(*q.dest, g)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return out, e
		}
	}
	var max int64
	for _, g := range out.Days {
		if g.Amount > max {
			max = g.Amount
		}
	}
	for i := range out.Days {
		if max > 0 {
			out.Days[i].Height = int(float64(out.Days[i].Amount) / float64(max) * 100)
		}
	}
	err = tx.Commit()
	return out, err
}

type RateOption struct {
	ID   uint64
	Name string
}

func (r *Repository) RateOptions(ctx context.Context, storeID uint64) ([]RateOption, error) {
	rows, err := r.DB.QueryContext(ctx, "SELECT id,name FROM parking_rates WHERE store_id=? ORDER BY name,id", storeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	options := []RateOption{}
	for rows.Next() {
		var option RateOption
		if err = rows.Scan(&option.ID, &option.Name); err != nil {
			return nil, err
		}
		options = append(options, option)
	}
	return options, rows.Err()
}

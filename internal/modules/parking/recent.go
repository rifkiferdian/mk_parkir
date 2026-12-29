package parking

import (
	"context"
	"time"
)

func (h *Handler) recentTransactions(ctx context.Context, storeID, cashierID uint64, loc *time.Location) ([]Receipt, error) {
	now := time.Now().In(loc)
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	end := start.AddDate(0, 0, 1)
	rows, err := h.DB.QueryContext(ctx, "SELECT id,receipt_number,parking_rate_name_snapshot,paid_at,amount_rupiah,status,store_code_snapshot FROM parking_transactions WHERE store_id=? AND cashier_id=? AND paid_at>=? AND paid_at<? ORDER BY paid_at DESC,id DESC LIMIT 10", storeID, cashierID, start.UTC(), end.UTC())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	recent := []Receipt{}
	for rows.Next() {
		var receipt Receipt
		var paid time.Time
		if err = rows.Scan(&receipt.ID, &receipt.Number, &receipt.Rate, &paid, &receipt.Amount, &receipt.Status, &receipt.StoreCode); err != nil {
			return nil, err
		}
		receipt.Time = paid.In(loc).Format("15:04:05")
		receipt.Number = displayNumber(receipt.Number, receipt.StoreCode, receipt.ID, paid)
		recent = append(recent, receipt)
	}
	return recent, rows.Err()
}

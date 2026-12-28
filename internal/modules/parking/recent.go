package parking

import (
	"context"
	"time"
)

func (h *Handler) recentTransactions(ctx context.Context, storeID, cashierID, shiftID uint64, loc *time.Location) ([]Receipt, error) {
	rows, err := h.DB.QueryContext(ctx, "SELECT id,receipt_number,parking_rate_name_snapshot,paid_at,amount_rupiah,status,store_code_snapshot FROM parking_transactions WHERE store_id=? AND cashier_id=? AND shift_id=? ORDER BY paid_at DESC,id DESC LIMIT 5", storeID, cashierID, shiftID)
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

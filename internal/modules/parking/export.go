package parking

import (
	"database/sql"
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"

	"time"
)

func (h *Handler) exportHistory(c *gin.Context, where string, args []any, loc *time.Location) {
	rows, err := h.DB.QueryContext(c.Request.Context(), "SELECT t.id,t.receipt_number,t.parking_rate_name_snapshot,t.cashier_name_snapshot,t.paid_at,t.amount_rupiah,t.payment_method,t.store_code_snapshot,t.status,t.cancellation_reason,t.cash_received,t.cancelled_at,COALESCE(u.name,''),COALESCE(f.id,0),COALESCE(f.amount_rupiah,0),COALESCE(f.payment_method,''),COALESCE(f.handed_by_name,''),f.refunded_at,COALESCE(f.note,''),t.payment_reference FROM (SELECT * FROM parking_transactions WHERE "+where+") t LEFT JOIN users u ON u.id=t.cancelled_by LEFT JOIN parking_refunds f ON f.transaction_id=t.id ORDER BY t.paid_at DESC,t.id DESC", args...)
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	defer rows.Close()
	book := excelize.NewFile()
	defer book.Close()
	headerStyle, err := book.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Color: "FFFFFF"}, Fill: excelize.Fill{Type: "pattern", Color: []string{"166534"}, Pattern: 1}})
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	headers := []any{"No.", "Nomor struk", "Store", "Waktu pembayaran (" + loc.String() + ")", "Nama tarif", "Kasir", "Metode", "Nominal (Rp)", "Uang diterima (Rp)", "Kembalian (Rp)", "Status", "Alasan pembatalan", "Dibatalkan oleh", "Waktu pembatalan (" + loc.String() + ")", "Status pengembalian", "Nominal pengembalian (Rp)", "Metode pengembalian", "Diserahkan oleh", "Waktu pengembalian (" + loc.String() + ")", "Catatan pengembalian", "Nomor referensi pembayaran"}
	sheetIndex := 0
	var writer *excelize.StreamWriter
	newSheet := func() error {
		sheetIndex++
		name := fmt.Sprintf("Riwayat %d", sheetIndex)
		if sheetIndex == 1 {
			if e := book.SetSheetName("Sheet1", name); e != nil {
				return e
			}
		} else {
			if _, e := book.NewSheet(name); e != nil {
				return e
			}
		}
		var e error
		writer, e = book.NewStreamWriter(name)
		if e != nil {
			return e
		}
		if e = writer.SetColWidth(1, 1, 8); e != nil {
			return e
		}
		if e = writer.SetColWidth(2, len(headers), 24); e != nil {
			return e
		}
		styled := make([]any, len(headers))
		for i, header := range headers {
			styled[i] = excelize.Cell{StyleID: headerStyle, Value: header}
		}
		return writer.SetRow("A1", styled)
	}
	if err = newSheet(); err != nil {
		h.Render.ServerError(c, err)
		return
	}
	number, row := 0, 2
	for rows.Next() {
		var receipt Receipt
		var paid time.Time
		var cash sql.NullInt64
		var cancelled sql.NullTime
		var cancelledBy string
		var refundedAt sql.NullTime
		if err = rows.Scan(&receipt.ID, &receipt.Number, &receipt.Rate, &receipt.Cashier, &paid, &receipt.Amount, &receipt.Method, &receipt.StoreCode, &receipt.Status, &receipt.Reason, &cash, &cancelled, &cancelledBy, &receipt.Refund.ID, &receipt.Refund.Amount, &receipt.Refund.Method, &receipt.Refund.By, &refundedAt, &receipt.Refund.Note, &receipt.Reference); err != nil {
			h.Render.ServerError(c, err)
			return
		}
		if row > 1048576 {
			if err = writer.Flush(); err != nil {
				h.Render.ServerError(c, err)
				return
			}
			if err = newSheet(); err != nil {
				h.Render.ServerError(c, err)
				return
			}
			row = 2
		}
		number++
		method := "Tunai"
		if receipt.Method == "noncash" {
			method = "Non tunai"
		}
		status := "Terbayar"
		if receipt.Status == "cancelled" {
			status = "Dibatalkan"
		}
		var cashCell, changeCell any
		if receipt.Method == "cash" && cash.Valid {
			cashCell = cash.Int64
			changeCell = cash.Int64 - receipt.Amount
		}
		cancelledTime := ""
		if cancelled.Valid {
			cancelledTime = cancelled.Time.In(loc).Format("02/01/2006 15:04:05")
		}
		data := []any{number, displayNumber(receipt.Number, receipt.StoreCode, receipt.ID, paid), receipt.StoreCode, paid.In(loc).Format("02/01/2006 15:04:05"), receipt.Rate, receipt.Cashier, method, receipt.Amount, cashCell, changeCell, status, receipt.Reason, cancelledBy, cancelledTime}
		refundStatus := ""
		var refundAmount any
		refundMethod := ""
		refundTime := ""
		if receipt.Status == "cancelled" {
			if receipt.Refund.ID > 0 {
				refundStatus = "Sudah dikembalikan"
				refundAmount = receipt.Refund.Amount
				refundMethod = "Tunai"
				if receipt.Refund.Method == "noncash" {
					refundMethod = "Non tunai"
				}
				if refundedAt.Valid {
					refundTime = refundedAt.Time.In(loc).Format("02/01/2006 15:04:05")
				}
			} else if receipt.Amount > 0 {
				refundStatus = "Belum dicatat"
			} else {
				refundStatus = "Tidak perlu"
			}
		}
		data = append(data, refundStatus, refundAmount, refundMethod, receipt.Refund.By, refundTime, receipt.Refund.Note, receipt.Reference)
		if err = writer.SetRow(fmt.Sprintf("A%d", row), data); err != nil {
			h.Render.ServerError(c, err)
			return
		}
		row++
	}
	if err = rows.Err(); err != nil {
		h.Render.ServerError(c, err)
		return
	}
	if err = writer.Flush(); err != nil {
		h.Render.ServerError(c, err)
		return
	}
	if err = c.Request.Context().Err(); err != nil {
		return
	}
	buffer, err := book.WriteToBuffer()
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=riwayat-transaksi-%s.xlsx", time.Now().Format("20060102-150405")))
	c.Data(200, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", buffer.Bytes())
}

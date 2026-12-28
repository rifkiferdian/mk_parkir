package parking

import (
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/gin-gonic/gin"
	"mk_parkir_v2/internal/http/response"
	"time"
)

type Activity struct {
	Name, Action, Time, IP, Device, Reason string
}

func (h *Handler) Activity(c *gin.Context) {
	actor := response.Identity(c)
	if actor.Store == nil {
		h.Render.Error(c, 400, "Pilih store terlebih dahulu.")
		return
	}
	var receipt Receipt
	var paid time.Time
	scope := "id=? AND store_id=?"
	args := []any{c.Param("id"), actor.Store.ID}
	if actor.CashierMode() {
		scope += " AND cashier_id=?"
		args = append(args, actor.User.ID)
	}
	err := h.DB.QueryRowContext(c.Request.Context(), "SELECT id,receipt_number,store_code_snapshot,paid_at,status,amount_rupiah FROM parking_transactions WHERE "+scope, args...).Scan(&receipt.ID, &receipt.Number, &receipt.StoreCode, &paid, &receipt.Status, &receipt.Amount)
	if errors.Is(err, sql.ErrNoRows) {
		h.Render.Error(c, 404, "Transaksi tidak ditemukan.")
		return
	}
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	receipt.Number = displayNumber(receipt.Number, receipt.StoreCode, receipt.ID, paid)
	rows, err := h.DB.QueryContext(c.Request.Context(), "SELECT a.action,COALESCE(u.name,''),a.created_at,COALESCE(a.metadata,'{}') FROM audit_logs a LEFT JOIN users u ON u.id=a.actor_id WHERE a.store_id=? AND a.entity_type='parking_transaction' AND a.entity_id=? AND a.action IN ('parking.paid','parking.cancelled','parking.refunded') ORDER BY a.created_at,a.id", actor.Store.ID, receipt.ID)
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	defer rows.Close()
	loc, err := time.LoadLocation(actor.Store.Timezone)
	if err != nil {
		loc = time.UTC
	}
	items := []Activity{}
	for rows.Next() {
		var item Activity
		var at time.Time
		var metadata string
		if err = rows.Scan(&item.Action, &item.Name, &at, &metadata); err != nil {
			h.Render.ServerError(c, err)
			return
		}
		var details struct {
			Name   string `json:"actor_name"`
			IP     string `json:"ip"`
			Device string `json:"device"`
			Reason string `json:"reason"`
		}
		if err = json.Unmarshal([]byte(metadata), &details); err != nil {
			h.Render.ServerError(c, err)
			return
		}
		if details.Name != "" {
			item.Name = details.Name
		}
		item.IP = details.IP
		item.Device = details.Device
		item.Reason = details.Reason
		item.Time = at.In(loc).Format("02/01/2006 15:04:05 MST")
		if item.Action == "parking.refunded" {
			item.Action = "Pengembalian uang"
		} else if item.Action == "parking.paid" {
			item.Action = "Pembayaran"
		} else {
			item.Action = "Pembatalan"
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		h.Render.ServerError(c, err)
		return
	}
	receipt.Refund, err = h.loadRefund(c.Request.Context(), receipt.ID, loc)
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	h.Render.HTML(c, 200, "parking-activity", gin.H{"Title": "Aktivitas Transaksi", "NavPath": "/parking", "Receipt": receipt, "Activities": items})
}

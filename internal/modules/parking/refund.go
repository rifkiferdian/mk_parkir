package parking

import (
	"context"
	"database/sql"
	"errors"
	"github.com/gin-gonic/gin"
	"mk_parkir_v2/internal/http/response"
	"mk_parkir_v2/internal/modules/access"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type RefundInfo struct {
	ID                     uint64
	Amount                 int64
	Method, By, Time, Note string
}

func (h *Handler) loadRefund(ctx context.Context, transactionID uint64, loc *time.Location) (RefundInfo, error) {
	var info RefundInfo
	var at time.Time
	err := h.DB.QueryRowContext(ctx, "SELECT id,amount_rupiah,payment_method,handed_by_name,refunded_at,note FROM parking_refunds WHERE transaction_id=?", transactionID).Scan(&info.ID, &info.Amount, &info.Method, &info.By, &at, &info.Note)
	if errors.Is(err, sql.ErrNoRows) {
		return info, nil
	}
	if err != nil {
		return info, err
	}
	info.Time = at.In(loc).Format("02/01/2006 15:04:05 MST")
	return info, nil
}
func (h *Handler) RefundPage(c *gin.Context) {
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
	err := h.DB.QueryRowContext(c.Request.Context(), "SELECT id,receipt_number,store_code_snapshot,paid_at,status,amount_rupiah,payment_method,cancellation_reason FROM parking_transactions WHERE "+scope, args...).Scan(&receipt.ID, &receipt.Number, &receipt.StoreCode, &paid, &receipt.Status, &receipt.Amount, &receipt.Method, &receipt.Reason)
	if errors.Is(err, sql.ErrNoRows) {
		h.Render.Error(c, 404, "Transaksi tidak ditemukan.")
		return
	}
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	if receipt.Status != "cancelled" {
		h.Render.Error(c, 409, "Pengembalian tersedia untuk transaksi yang dibatalkan.")
		return
	}
	loc, err := time.LoadLocation(actor.Store.Timezone)
	if err != nil {
		loc = time.UTC
	}
	receipt.Number = displayNumber(receipt.Number, receipt.StoreCode, receipt.ID, paid)
	receipt.Refund, err = h.loadRefund(c.Request.Context(), receipt.ID, loc)
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	h.Render.HTML(c, 200, "parking-refund", gin.H{"Receipt": receipt})
}
func (h *Handler) RecordRefund(c *gin.Context) {
	actor := response.Identity(c)
	if actor == nil || !actor.Can("parking.refund") {
		h.Render.Error(c, 403, "Anda belum memiliki izin pencatatan pengembalian.")
		return
	}
	if actor.Store == nil {
		h.Render.Error(c, 400, "Pilih store terlebih dahulu.")
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	note := strings.TrimSpace(c.PostForm("note"))
	if err != nil || id == 0 || utf8.RuneCountInString(note) > 500 {
		h.Render.Error(c, 400, "Transaksi atau catatan tidak valid. Catatan maksimal 500 karakter.")
		return
	}
	if c.PostForm("confirmed") != "1" {
		h.Render.Error(c, 400, "Konfirmasi bahwa uang sudah diserahkan kepada pelanggan.")
		return
	}
	ctx := c.Request.Context()
	tx, err := h.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	defer tx.Rollback()
	var status, method string
	var amount int64
	err = tx.QueryRowContext(ctx, "SELECT status,amount_rupiah,payment_method FROM parking_transactions WHERE id=? AND store_id=? FOR UPDATE", id, actor.Store.ID).Scan(&status, &amount, &method)
	if errors.Is(err, sql.ErrNoRows) {
		h.Render.Error(c, 404, "Transaksi tidak ditemukan pada store aktif.")
		return
	}
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	if status != "cancelled" || amount <= 0 {
		h.Render.Error(c, 409, "Transaksi ini belum dapat dicatat sebagai pengembalian.")
		return
	}
	quoted, e := strconv.ParseInt(c.PostForm("amount"), 10, 64)
	if e != nil || quoted != amount || c.PostForm("payment_method") != method {
		h.Render.Error(c, 400, "Nominal dan metode pengembalian harus sesuai pembayaran semula.")
		return
	}
	var existing uint64
	err = tx.QueryRowContext(ctx, "SELECT id FROM parking_refunds WHERE transaction_id=?", id).Scan(&existing)
	if err == nil {
		c.Redirect(303, refundReturnURL(c))
		return
	}
	if !errors.Is(err, sql.ErrNoRows) {
		h.Render.ServerError(c, err)
		return
	}
	var name string
	if err = tx.QueryRowContext(ctx, "SELECT name FROM users WHERE id=? AND is_active=1 LOCK IN SHARE MODE", actor.User.ID).Scan(&name); err != nil {
		h.Render.ServerError(c, err)
		return
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO parking_refunds(transaction_id,store_id,amount_rupiah,payment_method,handed_by,handed_by_name,note) VALUES(?,?,?,?,?,?,?)", id, actor.Store.ID, amount, method, actor.User.ID, name, note)
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	if err = access.Audit(ctx, tx, actor.User.ID, actor.Store.ID, "parking.refunded", "parking_transaction", id, gin.H{"amount": amount, "method": method, "actor_name": name, "ip": c.ClientIP(), "device": requestDevice(c), "reason": note}); err != nil {
		h.Render.ServerError(c, err)
		return
	}
	if err = tx.Commit(); err != nil {
		h.Render.ServerError(c, err)
		return
	}
	c.Redirect(303, refundReturnURL(c))
}
func refundReturnURL(c *gin.Context) string {
	target, err := url.Parse(c.PostForm("return_to"))
	if err != nil || target.IsAbs() || target.Host != "" || target.Path != "/parking" {
		target = &url.URL{Path: "/parking"}
	}
	values := target.Query()
	values.Set("refunded", "1")
	target.RawQuery = values.Encode()
	target.Fragment = ""
	return target.String()
}

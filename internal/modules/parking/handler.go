package parking

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/go-sql-driver/mysql"
	"mk_parkir_v2/internal/http/response"
	"mk_parkir_v2/internal/modules/access"
	"mk_parkir_v2/internal/modules/shift"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type Handler struct {
	DB     *sql.DB
	Render *response.Renderer
}
type Rate struct {
	ID         uint64
	Name, Icon string
	Amount     int64
}
type Receipt struct {
	Refund                                                       RefundInfo
	Status, Reason                                               string
	StoreCode                                                    string
	Method                                                       string
	Reference                                                    string
	ID                                                           uint64
	Number, Name, Address, Footer, Cashier, Rate, Timezone, Time string
	Amount, Cash, Change                                         int64
	CashRecorded                                                 bool
}

func token() (string, error) {
	b := make([]byte, 24)
	_, err := rand.Read(b)
	return hex.EncodeToString(b), err
}
func (h *Handler) Routes(g *gin.RouterGroup, permission gin.HandlerFunc) {
	r := g.Group("/parking", permission)
	r.GET("/new", h.New)
	r.POST("/pay", h.Pay)
	r.GET("/receipts/:id", h.Receipt)
}
func (h *Handler) New(c *gin.Context) { h.page(c, 200, "") }
func (h *Handler) page(c *gin.Context, status int, message string) {
	actor := response.Identity(c)
	if actor.Store == nil {
		h.Render.Error(c, 400, "Pilih store terlebih dahulu.")
		return
	}
	var shiftID uint64
	var shiftOpened time.Time
	var shiftPeriod string
	err := h.DB.QueryRowContext(c.Request.Context(), "SELECT id,opened_at,shift_period FROM cashier_shifts WHERE store_id=? AND cashier_id=? AND status='open'", actor.Store.ID, actor.User.ID).Scan(&shiftID, &shiftOpened, &shiftPeriod)
	if errors.Is(err, sql.ErrNoRows) {
		c.Redirect(303, "/shifts?required=1")
		return
	}
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	if actor.CashierMode() && actor.SessionID > 0 {
		loc, e := time.LoadLocation(actor.Store.Timezone)
		if e != nil {
			loc = time.UTC
		}
		if actor.SelectedShiftID != shiftID || shiftPeriod == "" || shiftOpened.In(loc).Format("2006-01-02") != time.Now().In(loc).Format("2006-01-02") {
			c.Redirect(303, "/shifts?required=1")
			return
		}
	}
	rows, err := h.DB.QueryContext(c.Request.Context(), "SELECT id,name,icon,amount_rupiah FROM parking_rates WHERE store_id=? AND is_active=1 ORDER BY CASE WHEN LOWER(TRIM(name))='motor' OR icon='fa-motorcycle' THEN 0 ELSE 1 END,name,id", actor.Store.ID)
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	defer rows.Close()
	rates := []Rate{}
	for rows.Next() {
		var r Rate
		if err = rows.Scan(&r.ID, &r.Name, &r.Icon, &r.Amount); err != nil {
			h.Render.ServerError(c, err)
			return
		}
		rates = append(rates, r)
	}
	if err = rows.Err(); err != nil {
		h.Render.ServerError(c, err)
		return
	}
	key, err := token()
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	var shiftSales int64
	var shiftTransactions int
	shiftStarted := ""
	if actor.CashierMode() {
		if err = h.DB.QueryRowContext(c.Request.Context(), "SELECT COUNT(*),COALESCE(SUM(amount_rupiah),0) FROM parking_transactions WHERE shift_id=? AND status='paid'", shiftID).Scan(&shiftTransactions, &shiftSales); err != nil {
			h.Render.ServerError(c, err)
			return
		}
		loc, e := time.LoadLocation(actor.Store.Timezone)
		if e != nil {
			loc = time.UTC
		}
		shiftStarted = shiftOpened.In(loc).Format("15:04")
	}
	loc, e := time.LoadLocation(actor.Store.Timezone)
	if e != nil {
		loc = time.UTC
	}
	recent, err := h.recentTransactions(c.Request.Context(), actor.Store.ID, actor.User.ID, loc)
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	title := "Pembayaran Parkir"
	if actor.CashierMode() {
		title = "POS Parkir"
	}
	h.Render.HTML(c, status, "parking-payment", gin.H{"Title": title, "Recent": recent, "ShiftStarted": shiftStarted, "ShiftLabel": shift.PeriodLabel(shiftPeriod), "ShiftSales": shiftSales, "ShiftTransactions": shiftTransactions, "Rates": rates, "Key": key, "ShiftID": shiftID, "Error": message, "PaymentMethod": c.PostForm("payment_method"), "PaymentReference": c.PostForm("payment_reference")})
}
func (h *Handler) Pay(c *gin.Context) {
	printSuffix := ""
	if c.PostForm("auto_print") == "1" {
		printSuffix = "?print=1"
	}
	actor := response.Identity(c)
	if actor.Store == nil {
		h.Render.Error(c, 400, "Pilih store terlebih dahulu.")
		return
	}
	storeID, e1 := strconv.ParseUint(c.PostForm("store_id"), 10, 64)
	rateID, e2 := strconv.ParseUint(c.PostForm("rate_id"), 10, 64)
	shiftID, e5 := strconv.ParseUint(c.PostForm("shift_id"), 10, 64)
	cash, e3 := strconv.ParseInt(c.PostForm("cash"), 10, 64)
	method := c.PostForm("payment_method")
	if method == "" {
		method = "cash"
	}
	if method != "cash" && method != "noncash" {
		h.page(c, 400, "Pilih metode pembayaran yang tersedia.")
		return
	}
	reference := ""
	if method == "noncash" {
		reference = strings.TrimSpace(c.PostForm("payment_reference"))
		if reference == "" || utf8.RuneCountInString(reference) > 100 || strings.IndexFunc(reference, unicode.IsControl) >= 0 {
			h.page(c, 400, "Nomor referensi non tunai wajib diisi, maksimal 100 karakter.")
			return
		}
		cash = 0
		e3 = nil
	}
	key := c.PostForm("key")
	decoded, e4 := hex.DecodeString(key)
	if e1 != nil || e2 != nil || e3 != nil || e4 != nil || e5 != nil || shiftID == 0 || len(decoded) != 24 || storeID != actor.Store.ID || cash < 0 {
		h.page(c, 400, "Periksa store, tarif, dan uang diterima.")
		return
	}
	if actor.CashierMode() && actor.SessionID > 0 && actor.SelectedShiftID != shiftID {
		h.page(c, 400, "Pilih shift terlebih dahulu.")
		return
	}
	ctx := c.Request.Context()
	tx, err := h.DB.BeginTx(ctx, nil)
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	defer tx.Rollback()
	var prior uint64
	err = tx.QueryRowContext(ctx, "SELECT id FROM parking_transactions WHERE store_id=? AND cashier_id=? AND idempotency_key=?", storeID, actor.User.ID, key).Scan(&prior)
	if err == nil {
		c.Redirect(303, fmt.Sprintf("/parking/receipts/%d%s", prior, printSuffix))
		return
	}
	if !errors.Is(err, sql.ErrNoRows) {
		h.Render.ServerError(c, err)
		return
	}
	var lockedShift uint64
	var lockedOpened time.Time
	err = tx.QueryRowContext(ctx, "SELECT id,opened_at FROM cashier_shifts WHERE id=? AND store_id=? AND cashier_id=? AND status='open' FOR UPDATE", shiftID, storeID, actor.User.ID).Scan(&lockedShift, &lockedOpened)
	if errors.Is(err, sql.ErrNoRows) {
		h.Render.Error(c, 409, "Shift pembayaran sudah ditutup atau berubah. Buka ulang halaman pembayaran.")
		return
	}
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	if actor.CashierMode() && actor.SessionID > 0 {
		loc, e := time.LoadLocation(actor.Store.Timezone)
		if e != nil {
			loc = time.UTC
		}
		if lockedOpened.In(loc).Format("2006-01-02") != time.Now().In(loc).Format("2006-01-02") {
			h.Render.Error(c, 409, "Tanggal shift sudah berganti. Pilih shift kembali.")
			return
		}
	}
	var code, name, address, zone, footer, rateName, cashier string
	var amount int64
	err = tx.QueryRowContext(ctx, "SELECT code,name,address,timezone,receipt_footer FROM stores WHERE id=? AND is_active=1 LOCK IN SHARE MODE", storeID).Scan(&code, &name, &address, &zone, &footer)
	if err != nil {
		h.page(c, 409, "Store sudah tidak aktif. Pilih store kembali.")
		return
	}
	err = tx.QueryRowContext(ctx, "SELECT name,amount_rupiah FROM parking_rates WHERE id=? AND store_id=? AND is_active=1 LOCK IN SHARE MODE", rateID, storeID).Scan(&rateName, &amount)
	if err != nil {
		h.page(c, 409, "Tarif sudah berubah atau nonaktif. Pilih tarif kembali.")
		return
	}
	quoted, e := strconv.ParseInt(c.PostForm("quoted_amount"), 10, 64)
	if method == "noncash" {
		cash = amount
	}
	if e != nil || quoted != amount || cash < amount {
		h.page(c, 400, "Nominal tarif berubah atau uang diterima kurang. Periksa kembali pembayaran.")
		return
	}
	err = tx.QueryRowContext(ctx, "SELECT name FROM users WHERE id=? AND is_active=1 LOCK IN SHARE MODE", actor.User.ID).Scan(&cashier)
	if err != nil {
		h.Render.Error(c, 403, "Akun sudah tidak aktif.")
		return
	}
	number := "PK-" + time.Now().UTC().Format("20060102") + "-" + key
	result, err := tx.ExecContext(ctx, "INSERT INTO parking_transactions (store_id,cashier_id,parking_rate_id,receipt_number,idempotency_key,amount_rupiah,status,paid_at,store_code_snapshot,store_name_snapshot,store_address_snapshot,store_timezone_snapshot,receipt_footer_snapshot,cashier_name_snapshot,parking_rate_name_snapshot,cash_received,payment_method,shift_id,payment_reference) VALUES (?,?,?,?,?,?,'paid',UTC_TIMESTAMP(6),?,?,?,?,?,?,?,?,?,?,?)", storeID, actor.User.ID, rateID, number, key, amount, code, name, address, zone, footer, cashier, rateName, cash, method, shiftID, reference)
	if err != nil {
		var duplicate *mysql.MySQLError
		if errors.As(err, &duplicate) && duplicate.Number == 1062 {
			tx.Rollback()
			if e := h.DB.QueryRowContext(ctx, "SELECT id FROM parking_transactions WHERE store_id=? AND cashier_id=? AND idempotency_key=?", storeID, actor.User.ID, key).Scan(&prior); e == nil {
				c.Redirect(303, fmt.Sprintf("/parking/receipts/%d%s", prior, printSuffix))
				return
			}
		}
		h.Render.ServerError(c, err)
		return
	}
	id, err := result.LastInsertId()
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	shortNumber := fmt.Sprintf("%s-%s-%06d", code, time.Now().UTC().Format("060102"), id)
	if _, err = tx.ExecContext(ctx, "UPDATE parking_transactions SET receipt_number=? WHERE id=?", shortNumber, id); err != nil {
		h.Render.ServerError(c, err)
		return
	}
	if err = access.Audit(ctx, tx, actor.User.ID, storeID, "parking.paid", "parking_transaction", uint64(id), gin.H{"amount": amount, "cash": cash, "method": method, "payment_reference": reference, "shift_id": shiftID, "actor_name": cashier, "ip": c.ClientIP(), "device": requestDevice(c)}); err != nil {
		h.Render.ServerError(c, err)
		return
	}
	if err = tx.Commit(); err != nil {
		h.Render.ServerError(c, err)
		return
	}
	c.Redirect(http.StatusSeeOther, fmt.Sprintf("/parking/receipts/%d%s", id, printSuffix))
}
func (h *Handler) Receipt(c *gin.Context) {
	actor := response.Identity(c)
	if actor.Store == nil {
		h.Render.Error(c, 400, "Pilih store terlebih dahulu.")
		return
	}
	var r Receipt
	var paid time.Time
	scope := "id=? AND store_id=? AND cashier_id=?"
	args := []any{c.Param("id"), actor.Store.ID, actor.User.ID}
	history := strings.HasPrefix(c.Request.URL.Path, "/parking/history/")
	if history && !actor.CashierMode() {
		scope = "id=? AND store_id=?"
		args = args[:2]
	}
	err := h.DB.QueryRowContext(c.Request.Context(), "SELECT id,receipt_number,store_name_snapshot,store_address_snapshot,receipt_footer_snapshot,cashier_name_snapshot,parking_rate_name_snapshot,store_timezone_snapshot,paid_at,amount_rupiah,COALESCE(cash_received,amount_rupiah),payment_method,payment_reference,store_code_snapshot,status,cancellation_reason FROM parking_transactions WHERE "+scope, args...).Scan(&r.ID, &r.Number, &r.Name, &r.Address, &r.Footer, &r.Cashier, &r.Rate, &r.Timezone, &paid, &r.Amount, &r.Cash, &r.Method, &r.Reference, &r.StoreCode, &r.Status, &r.Reason)
	if errors.Is(err, sql.ErrNoRows) {
		h.Render.Error(c, 404, "Struk tidak ditemukan.")
		return
	}
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	loc, err := time.LoadLocation(r.Timezone)
	if err != nil {
		loc = time.UTC
	}
	r.Time = paid.In(loc).Format("02/01/2006 15:04:05")
	r.Number = displayNumber(r.Number, r.StoreCode, r.ID, paid)
	r.Change = r.Cash - r.Amount
	r.Refund, err = h.loadRefund(c.Request.Context(), r.ID, loc)
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	if c.Query("preview") == "1" {
		if !actor.Can("parking.receipt.print") {
			h.Render.Error(c, 403, "Anda belum memiliki izin mencetak ulang struk.")
			return
		}
		h.Render.HTML(c, 200, "receipt-preview", gin.H{"Receipt": r})
		return
	}
	h.Render.HTML(c, 200, "parking-receipt", gin.H{"Title": "Pembayaran Berhasil", "Receipt": r, "NavPath": "/parking/new", "History": history, "AutoPrint": !history && c.Query("print") == "1" && r.Status == "paid"})
}

func displayNumber(number, code string, id uint64, paid time.Time) string {
	if strings.HasPrefix(number, "PK-") {
		return fmt.Sprintf("%s-%s-%06d", code, paid.UTC().Format("060102"), id)
	}
	return number
}

func requestDevice(c *gin.Context) string {
	agent := []rune(c.Request.UserAgent())
	if len(agent) > 1000 {
		agent = agent[:1000]
	}
	return string(agent)
}

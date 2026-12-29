package integration

import (
	"bytes"
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
	"mk_parkir_v2/internal/http/response"
	"mk_parkir_v2/internal/modules/access"
	"mk_parkir_v2/internal/modules/parking"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestParkingPaymentCashAndRetry(t *testing.T) {
	db := webDatabase(t)
	for _, query := range []string{
		"INSERT INTO stores(id,code,name,address) VALUES(1,'PAY','Store bayar','Alamat')",
		"INSERT INTO users(id,name,username,password_hash) VALUES(1,'Kasir','kasir','test')",
		"INSERT INTO parking_rates(id,store_id,name,amount_rupiah) VALUES(1,1,'Motor',2000),(99,1,'Mobil',5000)",
		"INSERT INTO cashier_shifts(id,store_id,cashier_id,cashier_name,opening_cash) VALUES(1,1,1,'Kasir',100000)",
	} {
		if _, err := db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	handler := &parking.Handler{DB: db, Render: &response.Renderer{}}
	engine := gin.New()
	engine.SetFuncMap(response.Funcs())
	engine.LoadHTMLGlob("../../web/templates/*.html")
	actor := &access.Identity{User: access.User{ID: 1, Name: "Kasir"}, Store: &access.Store{ID: 1}, Permissions: map[string]bool{}}
	engine.Use(func(c *gin.Context) {
		c.Set("identity", actor)
	})
	handler.Routes(engine.Group("/"), func(c *gin.Context) { c.Next() })
	engine.GET("/parking", handler.History)
	engine.GET("/parking/export.xlsx", handler.ExportHistory)
	engine.GET("/parking/:id/activity", handler.Activity)
	engine.POST("/parking/:id/cancel", handler.Cancel)
	values := url.Values{"shift_id": {"1"}, "store_id": {"1"}, "rate_id": {"1"}, "cash": {"5000"}, "quoted_amount": {"2000"}, "key": {strings.Repeat("ab", 24)}}
	pay := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/parking/pay", strings.NewReader(values.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("User-Agent", "Cashier-PC-Test Windows")
		req.RemoteAddr = "192.0.2.25:12345"
		out := httptest.NewRecorder()
		engine.ServeHTTP(out, req)
		return out
	}
	page := httptest.NewRecorder()
	engine.ServeHTTP(page, httptest.NewRequest("GET", "/parking/new", nil))
	if page.Code != 200 || !strings.Contains(page.Body.String(), "Motor") {
		t.Fatalf("payment page failed: %s", page.Body.String())
	}
	if strings.Index(page.Body.String(), "<strong>Motor</strong>") > strings.Index(page.Body.String(), "<strong>Mobil</strong>") || !strings.Contains(page.Body.String(), `name="rate_id" value="1" data-amount="2000" required checked autofocus`) {
		t.Fatal("Motor is not the first and default POS vehicle")
	}
	values.Set("auto_print", "1")
	first := pay()
	if first.Code != 303 {
		t.Fatalf("payment failed: %d %s", first.Code, first.Body.String())
	}
	if !strings.HasSuffix(first.Header().Get("Location"), "?print=1") {
		t.Fatal("payment did not request receipt auto print")
	}
	receipt := httptest.NewRecorder()
	engine.ServeHTTP(receipt, httptest.NewRequest("GET", first.Header().Get("Location"), nil))
	if receipt.Code != 200 || !strings.Contains(receipt.Body.String(), "Rp 3.000") {
		t.Fatalf("receipt failed: %s", receipt.Body.String())
	}
	if !strings.Contains(receipt.Body.String(), "data-auto-print") {
		t.Fatal("saved receipt missing auto print marker")
	}
	plainReceipt := httptest.NewRecorder()
	engine.ServeHTTP(plainReceipt, httptest.NewRequest("GET", strings.TrimSuffix(first.Header().Get("Location"), "?print=1"), nil))
	if plainReceipt.Code != 200 || strings.Contains(plainReceipt.Body.String(), "data-auto-print") {
		t.Fatal("ordinary receipt view should not auto print")
	}
	var savedNumber string
	if err := db.QueryRow("SELECT receipt_number FROM parking_transactions WHERE idempotency_key=?", strings.Repeat("ab", 24)).Scan(&savedNumber); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(savedNumber, "PAY-") || !strings.HasSuffix(savedNumber, "-000001") {
		t.Fatalf("invalid store receipt: %s", savedNumber)
	}
	if !strings.Contains(receipt.Body.String(), savedNumber) {
		t.Fatal("receipt number differs from stored number")
	}
	retry := pay()
	if retry.Code != 303 || retry.Header().Get("Location") != first.Header().Get("Location") {
		t.Fatal("retry produced a different receipt")
	}
	var count int
	var cash, amount int64
	if err := db.QueryRow("SELECT COUNT(*),MAX(cash_received),MAX(amount_rupiah) FROM parking_transactions").Scan(&count, &cash, &amount); err != nil {
		t.Fatal(err)
	}
	if count != 1 || cash != 5000 || cash-amount != 3000 {
		t.Fatalf("invalid payment: %d %d %d", count, cash, amount)
	}
	values.Set("key", strings.Repeat("cd", 24))
	values.Set("cash", "1000")
	if out := pay(); out.Code != 400 {
		t.Fatalf("underpayment accepted: %d", out.Code)
	}
	values.Set("cash", "5000")
	values.Set("store_id", "2")
	if out := pay(); out.Code != 400 {
		t.Fatal("different store accepted")
	}

	values.Set("store_id", "1")
	values.Set("key", strings.Repeat("ef", 24))
	values.Set("payment_method", "noncash")
	values.Del("cash")
	for _, invalid := range []string{"", "   ", strings.Repeat("a", 101), "REF\nINVALID"} {
		values.Set("payment_reference", invalid)
		if out := pay(); out.Code != 400 {
			t.Fatalf("invalid noncash reference accepted: %q %d", invalid, out.Code)
		}
	}
	values.Set("payment_reference", "  001234-QRIS-TEST  ")
	noncash := pay()
	if noncash.Code != 303 {
		t.Fatalf("noncash failed: %d %s", noncash.Code, noncash.Body.String())
	}
	var method, reference string
	if err := db.QueryRow("SELECT payment_method,cash_received,payment_reference FROM parking_transactions WHERE idempotency_key=?", values.Get("key")).Scan(&method, &cash, &reference); err != nil {
		t.Fatal(err)
	}
	if method != "noncash" || cash != 2000 || reference != "001234-QRIS-TEST" {
		t.Fatalf("invalid noncash: %s %d", method, cash)
	}
	noncashReceipt := httptest.NewRecorder()
	engine.ServeHTTP(noncashReceipt, httptest.NewRequest("GET", noncash.Header().Get("Location"), nil))
	if noncashReceipt.Code != 200 || !strings.Contains(noncashReceipt.Body.String(), "Non tunai") || !strings.Contains(noncashReceipt.Body.String(), "001234-QRIS-TEST") {
		t.Fatal("noncash receipt missing method")
	}
	if _, err := db.Exec("INSERT INTO stores(id,code,name,address) VALUES(2,'OTHER','Store lain','Alamat')"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO parking_rates(id,store_id,name,amount_rupiah) VALUES(2,2,'Mobil',5000)"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO parking_transactions(store_id,cashier_id,parking_rate_id,receipt_number,idempotency_key,amount_rupiah,paid_at,store_code_snapshot,store_name_snapshot,store_address_snapshot,store_timezone_snapshot,cashier_name_snapshot,parking_rate_name_snapshot) SELECT 2,cashier_id,2,'OTHER-RECEIPT','other-key',5000,paid_at,'OTHER','Store lain','Alamat',store_timezone_snapshot,cashier_name_snapshot,'Mobil' FROM parking_transactions LIMIT 1"); err != nil {
		t.Fatal(err)
	}
	history := httptest.NewRecorder()
	engine.ServeHTTP(history, httptest.NewRequest("GET", "/parking?method=noncash", nil))
	if history.Code != 200 || !strings.Contains(history.Body.String(), "Riwayat Transaksi") || strings.Contains(history.Body.String(), "OTHER-RECEIPT") {
		t.Fatalf("history scope or render failed: %d %s", history.Code, history.Body.String())
	}
	if strings.Contains(history.Body.String(), "PK-"+time.Now().UTC().Format("20060102")+"-"+strings.Repeat("ab", 24)) {
		t.Fatal("cash transaction leaked into noncash filter")
	}
	if !strings.Contains(history.Body.String(), "Ref: 001234-QRIS-TEST") {
		t.Fatal("history missing payment reference")
	}
	referenceSearch := httptest.NewRecorder()
	engine.ServeHTTP(referenceSearch, httptest.NewRequest("GET", "/parking?q=001234-QRIS-TEST", nil))
	if referenceSearch.Code != 200 || !strings.Contains(referenceSearch.Body.String(), "Ref: 001234-QRIS-TEST") {
		t.Fatal("reference search failed")
	}
	cashHistory := httptest.NewRecorder()
	engine.ServeHTTP(cashHistory, httptest.NewRequest("GET", "/parking?method=cash", nil))
	if cashHistory.Code != 200 || !strings.Contains(cashHistory.Body.String(), `class="history-amount history-cash">Rp 5.000</td>`) || !strings.Contains(cashHistory.Body.String(), `class="history-amount history-change">Rp 3.000</td>`) {
		t.Fatalf("cash history missing original tender or change: %d %s", cashHistory.Code, cashHistory.Body.String())
	}
	if !strings.Contains(history.Body.String(), `class="history-amount history-cash">&mdash;</td>`) || !strings.Contains(history.Body.String(), `class="history-amount history-change">&mdash;</td>`) {
		t.Fatal("noncash history displays cash tender or change")
	}
	invalidDate := httptest.NewRecorder()
	engine.ServeHTTP(invalidDate, httptest.NewRequest("GET", "/parking?start=2026-12-31&end=2026-01-01", nil))
	if invalidDate.Code != 400 {
		t.Fatal("invalid date range accepted")
	}
	cancel := func(id string, reason string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/parking/"+id+"/cancel", strings.NewReader(url.Values{"reason": {reason}}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("User-Agent", "Cashier-PC-Test Windows")
		req.RemoteAddr = "192.0.2.25:12345"
		out := httptest.NewRecorder()
		engine.ServeHTTP(out, req)
		return out
	}
	if out := cancel("1", "Salah input"); out.Code != 403 {
		t.Fatal("cashier cancellation allowed")
	}
	actor.Permissions["parking.cancel"] = true
	if out := cancel("1", ""); out.Code != 400 {
		t.Fatal("empty cancellation reason allowed")
	}
	if out := cancel("3", "Salah store"); out.Code != 409 {
		t.Fatal("cross-store cancellation allowed")
	}
	if out := cancel("1", "Salah input"); out.Code != 303 {
		t.Fatalf("cancel failed: %d %s", out.Code, out.Body.String())
	}
	if out := cancel("1", "Diulang"); out.Code != 409 {
		t.Fatal("repeated cancellation allowed")
	}
	var status, reason string
	var auditCount int
	if err := db.QueryRow("SELECT status,cancellation_reason FROM parking_transactions WHERE id=1").Scan(&status, &reason); err != nil {
		t.Fatal(err)
	}
	if status != "cancelled" || reason != "Salah input" {
		t.Fatal("cancellation not saved")
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM audit_logs WHERE action='parking.cancelled' AND entity_id=1").Scan(&auditCount); err != nil || auditCount != 1 {
		t.Fatal("missing cancellation audit")
	}
	cancelledReceipt := httptest.NewRecorder()
	engine.ServeHTTP(cancelledReceipt, httptest.NewRequest("GET", first.Header().Get("Location"), nil))
	if cancelledReceipt.Code != 200 || !strings.Contains(cancelledReceipt.Body.String(), "DIBATALKAN") {
		t.Fatal("cancelled receipt missing status")
	}
	activity := httptest.NewRecorder()
	engine.ServeHTTP(activity, httptest.NewRequest("GET", "/parking/1/activity", nil))
	for _, expected := range []string{"Pembayaran", "Pembatalan", "Kasir", "192.0.2.25", "Cashier-PC-Test Windows", "Salah input"} {
		if activity.Code != 200 || !strings.Contains(activity.Body.String(), expected) {
			t.Fatalf("activity missing %s: %d %s", expected, activity.Code, activity.Body.String())
		}
	}
	otherActivity := httptest.NewRecorder()
	engine.ServeHTTP(otherActivity, httptest.NewRequest("GET", "/parking/3/activity", nil))
	if otherActivity.Code != 404 {
		t.Fatal("foreign or missing activity allowed")
	}
	actor.Permissions = map[string]bool{}
	actor.Superadmin = true
	if out := cancel("2", "Superadmin membatalkan"); out.Code != 303 {
		t.Fatalf("superadmin cancellation denied: %d %s", out.Code, out.Body.String())
	}
	for i := 0; i < 25; i++ {
		_, err := db.Exec("INSERT INTO parking_transactions(store_id,cashier_id,parking_rate_id,receipt_number,idempotency_key,amount_rupiah,paid_at,store_code_snapshot,store_name_snapshot,store_address_snapshot,store_timezone_snapshot,cashier_name_snapshot,parking_rate_name_snapshot) VALUES(1,1,1,?,?,2000,UTC_TIMESTAMP(6),'PAY','Store bayar','Alamat','Asia/Jakarta','Kasir','=Motor')", fmt.Sprintf("PAGE-%d", i), fmt.Sprintf("page-key-%d", i))
		if err != nil {
			t.Fatal(err)
		}
	}
	firstPage := httptest.NewRecorder()
	engine.ServeHTTP(firstPage, httptest.NewRequest("GET", "/parking", nil))
	if firstPage.Code != 200 || strings.Count(firstPage.Body.String(), `class="history-receipt-number"`) != 20 {
		t.Fatal("first page must contain 20 transactions")
	}
	secondPage := httptest.NewRecorder()
	engine.ServeHTTP(secondPage, httptest.NewRequest("GET", "/parking?page=2", nil))
	if secondPage.Code != 200 || strings.Count(secondPage.Body.String(), `class="history-receipt-number"`) != 7 {
		t.Fatal("second page must contain remaining 7 transactions")
	}
	download := httptest.NewRecorder()
	engine.ServeHTTP(download, httptest.NewRequest("GET", "/parking/export.xlsx?page=2", nil))
	if download.Code != 200 || !strings.Contains(download.Header().Get("Content-Disposition"), ".xlsx") {
		t.Fatalf("export failed: %d", download.Code)
	}
	workbook, err := excelize.OpenReader(bytes.NewReader(download.Body.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	defer workbook.Close()
	exportRows, err := workbook.GetRows("Riwayat 1")
	if err != nil || len(exportRows) != 28 {
		t.Fatalf("export must include 27 store transactions: %d %v", len(exportRows), err)
	}
	formula, err := workbook.GetCellFormula("Riwayat 1", "E2")
	if err != nil || formula != "" {
		t.Fatal("exported text became formula")
	}
	filteredDownload := httptest.NewRecorder()
	engine.ServeHTTP(filteredDownload, httptest.NewRequest("GET", "/parking/export.xlsx?method=noncash&rate_id=1", nil))
	filteredBook, err := excelize.OpenReader(bytes.NewReader(filteredDownload.Body.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	defer filteredBook.Close()
	filteredRows, err := filteredBook.GetRows("Riwayat 1")
	if err != nil || len(filteredRows) != 2 {
		t.Fatalf("export filter failed: %d %v", len(filteredRows), err)
	}
}

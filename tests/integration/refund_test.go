package integration

import (
	"bytes"
	"context"
	"database/sql"
	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
	"mk_parkir_v2/internal/http/response"
	"mk_parkir_v2/internal/modules/access"
	"mk_parkir_v2/internal/modules/parking"
	"mk_parkir_v2/internal/modules/shift"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
)

func TestParkingRefundRecording(t *testing.T) {
	db := webDatabase(t)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO stores(id,code,name,address) VALUES(1,'MK1','Store satu','Alamat'),(2,'MK2','Store dua','Alamat')")
	exec("INSERT INTO users(id,name,username,password_hash) VALUES(1,'Kasir','kasir','test'),(2,'Supervisor','spv','test')")
	exec("INSERT INTO store_users(id,store_id,user_id) VALUES(1,1,1),(2,1,2),(3,2,2)")
	exec("INSERT INTO store_user_roles(store_user_id,role_id) SELECT 1,id FROM roles WHERE name='kasir'")
	exec("INSERT INTO store_user_roles(store_user_id,role_id) SELECT 2,id FROM roles WHERE name='spv'")
	exec("INSERT INTO store_user_roles(store_user_id,role_id) SELECT 3,id FROM roles WHERE name='spv'")
	exec("INSERT INTO parking_rates(id,store_id,name,amount_rupiah) VALUES(1,1,'Motor',2000),(2,2,'Motor',4000)")
	exec("INSERT INTO cashier_shifts(id,store_id,cashier_id,cashier_name,opening_cash) VALUES(1,1,1,'Kasir',100000)")
	exec("INSERT INTO parking_transactions(id,store_id,cashier_id,parking_rate_id,receipt_number,idempotency_key,amount_rupiah,status,payment_method,paid_at,store_code_snapshot,store_name_snapshot,store_address_snapshot,store_timezone_snapshot,cashier_name_snapshot,parking_rate_name_snapshot,shift_id) VALUES(1,1,1,1,'MK1-001','r1',2000,'cancelled','cash',UTC_TIMESTAMP(6),'MK1','Store satu','Alamat','Asia/Jakarta','Kasir','Motor',1),(2,1,1,1,'MK1-002','r2',3000,'cancelled','noncash',UTC_TIMESTAMP(6),'MK1','Store satu','Alamat','Asia/Jakarta','Kasir','Motor',1),(3,1,1,1,'MK1-003','r3',5000,'paid','cash',UTC_TIMESTAMP(6),'MK1','Store satu','Alamat','Asia/Jakarta','Kasir','Motor',1),(4,2,1,2,'MK2-004','r4',4000,'cancelled','cash',UTC_TIMESTAMP(6),'MK2','Store dua','Alamat','Asia/Jakarta','Kasir','Motor',NULL),(5,1,1,1,'MK1-005','r5',0,'cancelled','cash',UTC_TIMESTAMP(6),'MK1','Store satu','Alamat','Asia/Jakarta','Kasir','Motor',NULL)")
	permissions := &access.Service{DB: db}
	resolve := func(id uint64, store int64) *access.Identity {
		t.Helper()
		actor, err := permissions.Resolve(context.Background(), access.User{ID: id}, 0, sql.NullInt64{Int64: store, Valid: true})
		if err != nil {
			t.Fatal(err)
		}
		return actor
	}
	cashier := resolve(1, 1)
	supervisor := resolve(2, 1)
	if cashier.Can("parking.refund") || !supervisor.Can("parking.refund") {
		t.Fatal("invalid refund permissions")
	}
	actor := cashier
	engine := gin.New()
	engine.SetFuncMap(response.Funcs())
	engine.LoadHTMLGlob("../../web/templates/*.html")
	engine.Use(func(c *gin.Context) { c.Set("identity", actor) })
	handler := &parking.Handler{DB: db, Render: &response.Renderer{}}
	engine.GET("/parking/:id/refund", handler.RefundPage)
	engine.POST("/parking/:id/refund", handler.RecordRefund)
	engine.GET("/parking/:id/activity", handler.Activity)
	engine.GET("/parking", handler.History)
	engine.GET("/parking/export.xlsx", handler.ExportHistory)
	handler.Routes(engine.Group("/"), func(c *gin.Context) { c.Next() })
	request := func(method, path string, values url.Values) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(values.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("User-Agent", "Refund Windows")
		req.RemoteAddr = "192.0.2.25:12345"
		out := httptest.NewRecorder()
		engine.ServeHTTP(out, req)
		return out
	}
	values := url.Values{"amount": {"2000"}, "payment_method": {"cash"}, "confirmed": {"1"}, "note": {"Diserahkan langsung"}, "return_to": {"/parking?method=cash&page=2"}}
	if out := request("POST", "/parking/1/refund", values); out.Code != 403 {
		t.Fatal("cashier recorded refund without permission")
	}
	actor = supervisor
	if out := request("GET", "/parking/4/refund", nil); out.Code != 404 {
		t.Fatal("foreign store refund visible")
	}
	if out := request("POST", "/parking/4/refund", values); out.Code != 404 {
		t.Fatal("foreign store refund recorded")
	}
	values.Del("confirmed")
	if out := request("POST", "/parking/1/refund", values); out.Code != 400 {
		t.Fatal("unconfirmed refund accepted")
	}
	values.Set("confirmed", "1")
	values.Set("amount", "1")
	if out := request("POST", "/parking/1/refund", values); out.Code != 400 {
		t.Fatal("altered refund amount accepted")
	}
	values.Set("amount", "2000")
	values.Set("payment_method", "noncash")
	if out := request("POST", "/parking/1/refund", values); out.Code != 400 {
		t.Fatal("altered refund method accepted")
	}
	values.Set("payment_method", "cash")
	if out := request("POST", "/parking/3/refund", values); out.Code != 409 {
		t.Fatal("paid transaction refunded")
	}
	if out := request("POST", "/parking/5/refund", values); out.Code != 409 {
		t.Fatal("zero-value refund accepted")
	}
	pending := request("GET", "/parking/1/refund", nil)
	if pending.Code != 200 || !strings.Contains(pending.Body.String(), "Pengembalian belum dicatat") {
		t.Fatal("pending refund modal missing")
	}
	shifts := &shift.Service{DB: db}
	before, err := shifts.Get(context.Background(), cashier, 1)
	if err != nil || before.Expected != 105000 || before.PendingRefunds != 2 || before.PendingCash != 2000 {
		t.Fatalf("incorrect pending totals: %+v %v", before, err)
	}
	var results [2]*httptest.ResponseRecorder
	var wg sync.WaitGroup
	for i := range results {
		wg.Add(1)
		go func(i int) { defer wg.Done(); results[i] = request("POST", "/parking/1/refund", values) }(i)
	}
	wg.Wait()
	for _, result := range results {
		if result.Code != 303 || result.Header().Get("Location") != "/parking?method=cash&page=2&refunded=1" {
			t.Fatalf("recording failed: %d %s", result.Code, result.Body.String())
		}
	}
	var count, audit int
	var amount int64
	var name, method string
	if err = db.QueryRow("SELECT COUNT(*),MAX(amount_rupiah),MAX(handed_by_name),MAX(payment_method) FROM parking_refunds WHERE transaction_id=1").Scan(&count, &amount, &name, &method); err != nil {
		t.Fatal(err)
	}
	if count != 1 || amount != 2000 || name != "Supervisor" || method != "cash" {
		t.Fatal("invalid or duplicate refund")
	}
	db.QueryRow("SELECT COUNT(*) FROM audit_logs WHERE action='parking.refunded' AND entity_id=1").Scan(&audit)
	if audit != 1 {
		t.Fatal("refund audit duplicated")
	}
	after, err := shifts.Get(context.Background(), cashier, 1)
	if err != nil || after.Expected != before.Expected || after.PendingRefunds != 1 || after.PendingCash != 0 {
		t.Fatalf("refund counted twice in shift: %+v %v", after, err)
	}
	completed := request("GET", "/parking/1/refund", nil)
	if completed.Code != 200 || !strings.Contains(completed.Body.String(), "Uang sudah dikembalikan") || !strings.Contains(completed.Body.String(), "Supervisor") {
		t.Fatal("completed refund missing")
	}
	exec("UPDATE users SET name='Nama baru' WHERE id=2")
	completed = request("GET", "/parking/1/refund", nil)
	if !strings.Contains(completed.Body.String(), "Supervisor") {
		t.Fatal("handed-by snapshot changed")
	}
	activity := request("GET", "/parking/1/activity", nil)
	for _, text := range []string{"Pengembalian uang", "Supervisor", "192.0.2.25", "Refund Windows", "Diserahkan langsung"} {
		if activity.Code != 200 || !strings.Contains(activity.Body.String(), text) {
			t.Fatalf("refund activity missing %s", text)
		}
	}
	actor = cashier
	receipt := request("GET", "/parking/receipts/1", nil)
	if receipt.Code != 200 || !strings.Contains(receipt.Body.String(), "Uang dikembalikan Rp 2.000") {
		t.Fatal("cancelled receipt missing refund record")
	}
	actor = supervisor
	values.Set("amount", "3000")
	values.Set("payment_method", "noncash")
	if out := request("POST", "/parking/2/refund", values); out.Code != 303 {
		t.Fatalf("noncash refund failed: %d %s", out.Code, out.Body.String())
	}
	download := request("GET", "/parking/export.xlsx", nil)
	book, err := excelize.OpenReader(bytes.NewReader(download.Body.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	exported, err := book.GetRows("Riwayat 1")
	if err != nil {
		t.Fatal(err)
	}
	var returned int
	for _, row := range exported[1:] {
		if len(row) > 14 && row[14] == "Sudah dikembalikan" {
			returned++
		}
	}
	if returned != 2 {
		t.Fatalf("Excel refund details missing: %+v", exported)
	}
	history := request("GET", "/parking", nil)
	if history.Code != 200 || !strings.Contains(history.Body.String(), "Sudah dikembalikan") {
		t.Fatal("history refund status missing")
	}
}

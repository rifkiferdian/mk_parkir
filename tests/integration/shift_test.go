package integration

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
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

func TestCashierShiftLifecycle(t *testing.T) {
	db := webDatabase(t)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO stores(id,code,name,address) VALUES(1,'MK1','Store satu','Alamat'),(2,'MK2','Store dua','Alamat')")
	exec("INSERT INTO users(id,name,username,password_hash) VALUES(1,'Kasir satu','kasir1','test'),(2,'Supervisor','spv','test'),(3,'Kasir dua','kasir2','test')")
	exec("INSERT INTO store_users(id,store_id,user_id) VALUES(1,1,1),(2,1,2),(3,1,3),(4,2,2)")
	exec("INSERT INTO store_user_roles(store_user_id,role_id) SELECT 1,id FROM roles WHERE name='kasir'")
	exec("INSERT INTO store_user_roles(store_user_id,role_id) SELECT 3,id FROM roles WHERE name='kasir'")
	exec("INSERT INTO store_user_roles(store_user_id,role_id) SELECT 2,id FROM roles WHERE name='spv'")
	exec("INSERT INTO store_user_roles(store_user_id,role_id) SELECT 4,id FROM roles WHERE name='spv'")
	exec("INSERT INTO parking_rates(id,store_id,name,amount_rupiah) VALUES(1,1,'Motor',2000),(2,1,'Mobil',3000)")
	permissions := &access.Service{DB: db}
	resolve := func(id uint64, store int64) *access.Identity {
		t.Helper()
		actor, err := permissions.Resolve(context.Background(), access.User{ID: id, Name: fmt.Sprintf("User %d", id)}, 0, sql.NullInt64{Int64: store, Valid: true})
		if err != nil {
			t.Fatal(err)
		}
		return actor
	}
	cashier := resolve(1, 1)
	supervisor := resolve(2, 1)
	other := resolve(3, 1)
	if !cashier.Can("shifts.manage") || cashier.Can("shifts.approve") || !supervisor.Can("shifts.approve") {
		t.Fatal("invalid seeded shift permissions")
	}
	service := &shift.Service{DB: db}
	actor := cashier
	engine := gin.New()
	engine.SetFuncMap(response.Funcs())
	engine.LoadHTMLGlob("../../web/templates/*.html")
	engine.Use(func(c *gin.Context) { c.Set("identity", actor) })
	handler := &shift.Handler{Service: service, Render: &response.Renderer{}}
	payments := &parking.Handler{DB: db, Render: &response.Renderer{}}
	engine.GET("/shifts", handler.Index)
	engine.POST("/shifts", handler.Open)
	engine.GET("/shifts/:id", handler.Detail)
	engine.GET("/shifts/:id/receipt", handler.ClosingReceipt)
	engine.POST("/shifts/:id/close", handler.Close)
	engine.POST("/shifts/:id/approve", handler.Approve)
	payments.Routes(engine.Group("/"), func(c *gin.Context) { c.Next() })
	engine.POST("/parking/:id/cancel", payments.Cancel)
	request := func(method, path string, values url.Values) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(values.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("User-Agent", "ShiftTest Windows")
		req.RemoteAddr = "192.0.2.55:12345"
		out := httptest.NewRecorder()
		engine.ServeHTTP(out, req)
		return out
	}
	if out := request("GET", "/parking/new", nil); out.Code != 303 || out.Header().Get("Location") != "/shifts?required=1" {
		t.Fatal("payment page allowed without shift")
	}
	// Retain manual reconciliation coverage for existing shifts.
	actor = supervisor
	if out := request("GET", "/shifts", nil); out.Code != 200 || strings.Contains(out.Body.String(), `data-open-shift-modal`) {
		t.Fatal("supervisor still sees shift opening controls")
	}
	if out := request("POST", "/shifts", url.Values{"opening_cash": {"999999"}}); out.Code != 403 {
		t.Fatalf("supervisor opened a shift: %d %s", out.Code, out.Body.String())
	}
	if _, err := service.Open(context.Background(), supervisor, 0, nil); !errors.Is(err, shift.ErrForbidden) {
		t.Fatal("supervisor can open a shift through service")
	}
	if err := service.Close(context.Background(), supervisor, 1, 0, "", nil); !errors.Is(err, shift.ErrForbidden) {
		t.Fatal("supervisor can close a cashier shift")
	}
	actor = cashier
	if _, err := service.Open(context.Background(), cashier, 100000, nil); err != nil {
		t.Fatalf("opening failed: %v", err)
	}
	var id uint64
	if err := db.QueryRow("SELECT id FROM cashier_shifts WHERE cashier_id=1 AND status='open'").Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Open(context.Background(), cashier, 100000, nil); !errors.Is(err, shift.ErrConflict) {
		t.Fatal("duplicate active shift allowed")
	}
	if _, err := service.Open(context.Background(), cashier, -1, nil); !errors.Is(err, shift.ErrInput) {
		t.Fatal("negative opening cash allowed")
	}
	if out := request("GET", fmt.Sprintf("/shifts/%d/receipt", id), nil); out.Code != 409 {
		t.Fatal("open shift closing receipt allowed")
	}
	values := url.Values{"store_id": {"1"}, "rate_id": {"1"}, "quoted_amount": {"2000"}, "cash": {"5000"}, "shift_id": {fmt.Sprint(id)}, "key": {strings.Repeat("ab", 24)}}
	payment := request("POST", "/parking/pay", values)
	if payment.Code != 303 {
		t.Fatalf("payment failed: %d %s", payment.Code, payment.Body.String())
	}
	values.Set("key", strings.Repeat("cd", 24))
	values.Set("rate_id", "2")
	values.Set("quoted_amount", "3000")
	values.Set("payment_method", "noncash")
	values.Set("payment_reference", "SHIFT-REF-001")
	values.Del("cash")
	if out := request("POST", "/parking/pay", values); out.Code != 303 {
		t.Fatalf("noncash failed: %d %s", out.Code, out.Body.String())
	}
	current, err := service.Get(context.Background(), cashier, id)
	if err != nil || current.Expected != 102000 || current.Noncash != 3000 || current.Paid != 2 {
		t.Fatalf("incorrect live cash: %+v %v", current, err)
	}
	if _, err = service.Get(context.Background(), other, id); !errors.Is(err, shift.ErrNotFound) {
		t.Fatal("other cashier can view shift")
	}
	if err = service.Close(context.Background(), other, id, 101000, "Salah hitung", nil); !errors.Is(err, shift.ErrNotFound) {
		t.Fatal("other cashier can close shift")
	}
	if err = service.Close(context.Background(), cashier, id, 101000, "", nil); !errors.Is(err, shift.ErrInput) {
		t.Fatal("missing discrepancy reason accepted")
	}
	closed := request("POST", fmt.Sprintf("/shifts/%d/close", id), url.Values{"counted_cash": {"101.000"}, "note": {"Selisih kurang 1.000"}, "print_receipt": {"1"}})
	if closed.Code != 303 {
		t.Fatalf("closing failed: %d %s", closed.Code, closed.Body.String())
	}
	if closed.Header().Get("Location") != fmt.Sprintf("/shifts/%d/receipt?print=1", id) {
		t.Fatal("closing did not redirect to printable receipt")
	}
	receipt := request("GET", closed.Header().Get("Location"), nil)
	if receipt.Code != 200 {
		t.Fatalf("closing receipt failed: %d %s", receipt.Code, receipt.Body.String())
	}
	for _, text := range []string{"BUKTI TUTUP SHIFT", "PENDAPATAN PARKIR", "PEMERIKSAAN UANG TUNAI", "Tunai yang dihitung", "SELISIH KURANG", "Rp 101.000", "Rp 2.000", "Rp 3.000", "Rp 5.000", "Rp 1.000", "data-auto-print"} {
		if !strings.Contains(receipt.Body.String(), text) {
			t.Fatalf("closing receipt missing %q", text)
		}
	}
	actor = other
	if out := request("GET", fmt.Sprintf("/shifts/%d/receipt", id), nil); out.Code != 404 {
		t.Fatal("other cashier can print closing receipt")
	}
	actor = resolve(2, 2)
	if out := request("GET", fmt.Sprintf("/shifts/%d/receipt", id), nil); out.Code != 404 {
		t.Fatal("closing receipt escaped active store")
	}
	actor = cashier
	reprint := request("GET", fmt.Sprintf("/shifts/%d/receipt", id), nil)
	if reprint.Code != 200 || strings.Contains(reprint.Body.String(), "data-auto-print") {
		t.Fatal("ordinary closing receipt view should not auto print")
	}
	current, err = service.Get(context.Background(), cashier, id)
	if err != nil || current.Status != "closed" || current.Difference != -1000 || current.Counted == nil || *current.Counted != 101000 {
		t.Fatalf("incorrect closure: %+v %v", current, err)
	}
	if err = service.Close(context.Background(), cashier, id, 101000, "Ulang", nil); !errors.Is(err, shift.ErrConflict) {
		t.Fatal("repeated close allowed")
	}
	if err = service.Approve(context.Background(), cashier, id, 0, "", nil); !errors.Is(err, shift.ErrForbidden) {
		t.Fatal("cashier can approve")
	}
	selfAdmin := *cashier
	selfAdmin.Superadmin = true
	if err = service.Approve(context.Background(), &selfAdmin, id, 0, "", nil); !errors.Is(err, shift.ErrInput) {
		t.Fatal("self approval allowed")
	}
	if err = service.Approve(context.Background(), resolve(2, 2), id, 0, "", nil); !errors.Is(err, shift.ErrNotFound) {
		t.Fatal("other store approval allowed")
	}
	actor = supervisor
	approved := request("POST", fmt.Sprintf("/shifts/%d/approve", id), url.Values{"cancelled_count": {"0"}, "approval_note": {"Sudah diperiksa"}})
	if approved.Code != 303 {
		t.Fatalf("approval failed: %d %s", approved.Code, approved.Body.String())
	}
	actor = cashier
	details := request("GET", fmt.Sprintf("/shifts/%d", id), nil)
	if details.Code != 200 || !strings.Contains(details.Body.String(), "Sudah diperiksa") || !strings.Contains(details.Body.String(), "Aktivitas shift") {
		t.Fatalf("detail render failed: %d %s", details.Code, details.Body.String())
	}
	values.Set("key", strings.Repeat("ef", 24))
	if out := request("POST", "/parking/pay", values); out.Code != 409 {
		t.Fatal("payment accepted on closed shift")
	}
	// A retry of an already committed payment still returns its original receipt.
	values.Set("key", strings.Repeat("ab", 24))
	if out := request("POST", "/parking/pay", values); out.Code != 303 || out.Header().Get("Location") != payment.Header().Get("Location") {
		t.Fatal("closed shift payment retry duplicated")
	}
	actor = supervisor
	cancelled := request("POST", "/parking/1/cancel", url.Values{"reason": {"Salah tarif"}})
	if cancelled.Code != 303 {
		t.Fatalf("cancellation failed: %d %s", cancelled.Code, cancelled.Body.String())
	}
	current, err = service.Get(context.Background(), supervisor, id)
	if err != nil || current.Status != "closed" || current.Expected != 100000 || current.Difference != 1000 || current.Cancelled != 1 || current.Paid != 1 || current.ApprovedAt != nil {
		t.Fatalf("approval not reset after cancellation: %+v %v", current, err)
	}
	if err = service.Approve(context.Background(), supervisor, id, 0, "Stale", nil); !errors.Is(err, shift.ErrConflict) {
		t.Fatal("stale review accepted")
	}
	if err = service.Approve(context.Background(), supervisor, id, 1, "Diperiksa ulang", nil); err != nil {
		t.Fatal(err)
	}
	events, err := service.Events(context.Background(), supervisor, id)
	if err != nil || len(events) != 5 {
		t.Fatalf("missing shift audit: %d %v", len(events), err)
	}
	actor = cashier
	nextID, err := service.Open(context.Background(), cashier, 50000, nil)
	if err != nil {
		t.Fatal(err)
	}
	values.Set("key", strings.Repeat("12", 24))
	if out := request("POST", "/parking/pay", values); out.Code != 409 {
		t.Fatal("stale form attached payment to new shift")
	}
	values.Set("shift_id", fmt.Sprint(nextID))
	values.Set("rate_id", "1")
	values.Set("quoted_amount", "2000")
	values.Set("payment_method", "cash")
	values.Set("cash", "5000")
	// Payment and closing serialize on the shift row and preserve the final cash calculation.
	var wg sync.WaitGroup
	wg.Add(2)
	var concurrentPay *httptest.ResponseRecorder
	var closeErr error
	go func() { defer wg.Done(); concurrentPay = request("POST", "/parking/pay", values) }()
	go func() {
		defer wg.Done()
		closeErr = service.Close(context.Background(), cashier, nextID, 50000, "Uji hitung bersamaan", nil)
	}()
	wg.Wait()
	if closeErr != nil {
		t.Fatal(closeErr)
	}
	if concurrentPay.Code != 303 && concurrentPay.Code != 409 {
		t.Fatalf("unexpected race payment: %d %s", concurrentPay.Code, concurrentPay.Body.String())
	}
	var actualCash int64
	if err = db.QueryRow("SELECT COALESCE(SUM(amount_rupiah),0) FROM parking_transactions WHERE shift_id=? AND status='paid' AND payment_method='cash'", nextID).Scan(&actualCash); err != nil {
		t.Fatal(err)
	}
	current, err = service.Get(context.Background(), cashier, nextID)
	if err != nil || current.Status != "closed" || current.Expected != 50000+actualCash || current.Difference != -actualCash {
		t.Fatalf("concurrent closure inconsistent: %+v %v", current, err)
	}
	actor = supervisor
	list := request("GET", "/shifts", nil)
	if list.Code != 200 || !strings.Contains(list.Body.String(), "Menunggu pemeriksaan") {
		t.Fatalf("list render failed: %d %s", list.Code, list.Body.String())
	}
}

package integration

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"mk_parkir_v2/internal/http/response"
	"mk_parkir_v2/internal/modules/access"
	"mk_parkir_v2/internal/modules/shift"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestShiftTransactionPDFPermissionsAndAllRows(t *testing.T) {
	db := webDatabase(t)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO stores(id,code,name,address) VALUES(1,'MK1','Store satu','Alamat'),(2,'MK2','Store dua','Alamat')")
	exec("INSERT INTO users(id,name,username,password_hash) VALUES(1,'Kasir','kasir','test'),(2,'Supervisor','spv','test'),(3,'Admin','admin','test'),(4,'Superadmin','superadmin','test'),(5,'Accounting','accounting','test')")
	exec("INSERT INTO store_users(id,store_id,user_id) VALUES(1,1,1),(2,1,2),(3,1,3),(4,1,5),(5,2,2)")
	for _, pair := range []struct {
		id   int
		role string
	}{{1, "kasir"}, {2, "spv"}, {3, "admin"}, {5, "spv"}} {
		exec("INSERT INTO store_user_roles(store_user_id,role_id) SELECT ?,id FROM roles WHERE name=?", pair.id, pair.role)
	}
	exec("INSERT INTO user_global_roles(user_id,role_id) SELECT 4,id FROM roles WHERE name='superadmin'")
	exec("INSERT INTO store_user_permissions(store_user_id,permission_id) SELECT 4,id FROM permissions WHERE name='shifts.print'")
	exec("INSERT INTO cashier_shifts(id,store_id,cashier_id,cashier_name,opening_cash) VALUES(1,1,1,'Kasir',100000),(2,2,1,'Kasir',0)")
	exec("INSERT INTO parking_rates(id,store_id,name,amount_rupiah) VALUES(1,1,'Motor',2000),(2,2,'Motor',2000)")
	for i := 1; i <= 67; i++ {
		status := "paid"
		if i%10 == 0 {
			status = "cancelled"
		}
		method := "cash"
		if i%2 == 0 {
			method = "noncash"
		}
		exec("INSERT INTO parking_transactions(store_id,cashier_id,parking_rate_id,receipt_number,idempotency_key,amount_rupiah,status,payment_method,paid_at,store_code_snapshot,store_name_snapshot,store_address_snapshot,store_timezone_snapshot,cashier_name_snapshot,parking_rate_name_snapshot,shift_id) VALUES(1,1,1,?,?,2000,?, ?,?,'MK1','Store satu','Alamat','Asia/Jakarta','Kasir',?,1)", fmt.Sprintf("ROW-%03d", i), fmt.Sprintf("pdf-key-%d", i), status, method, time.Date(2026, 1, 2, 0, i, 0, 0, time.UTC), "Motor Café")
	}
	permissions := &access.Service{DB: db}
	resolve := func(id uint64, store int64) *access.Identity {
		t.Helper()
		actor, err := permissions.Resolve(context.Background(), access.User{ID: id, Name: fmt.Sprintf("User %d", id)}, 0, sql.NullInt64{Int64: store, Valid: true})
		if err != nil {
			t.Fatal(err)
		}
		return actor
	}
	service := &shift.Service{DB: db}
	for _, id := range []uint64{2, 3, 4, 5} {
		actor := resolve(id, 1)
		if !actor.Can("shifts.print") {
			t.Fatalf("print access missing for user %d", id)
		}
		report, err := service.TransactionReport(context.Background(), actor, 1)
		if err != nil {
			t.Fatal(err)
		}
		if len(report.Transactions) != 67 || report.Transactions[66].Number != "ROW-067" || report.Revenue != 122000 || report.Shift.Paid != 61 || report.Shift.Cancelled != 6 || report.Shift.Cash != 68000 || report.Shift.Noncash != 54000 {
			t.Fatalf("incomplete report: %+v %v", report, err)
		}
		if report.Transactions[0].Time != "02/01/2026 07:01:00" {
			t.Fatalf("wrong timezone: %s", report.Transactions[0].Time)
		}
		if _, err = service.TransactionReport(context.Background(), actor, 2); !errors.Is(err, shift.ErrNotFound) {
			t.Fatal("report escaped selected store")
		}
	}
	cashier := resolve(1, 1)
	if _, err := service.TransactionReport(context.Background(), cashier, 1); !errors.Is(err, shift.ErrForbidden) {
		t.Fatal("cashier can print administrative report")
	}
	accounting := resolve(5, 1)
	if !accounting.Can("shifts.view") || accounting.Can("shifts.approve") {
		t.Fatal("print-only permission incorrectly grants approval")
	}
	if _, err := service.Get(context.Background(), accounting, 1); err != nil {
		t.Fatal("print-only user cannot open shift detail")
	}
	actor := resolve(2, 1)
	engine := gin.New()
	engine.SetFuncMap(response.Funcs())
	engine.LoadHTMLGlob("../../web/templates/*.html")
	engine.Use(func(c *gin.Context) { c.Set("identity", actor) })
	handler := &shift.Handler{Service: service, Render: &response.Renderer{AppName: "MK Parkir"}}
	engine.GET("/shifts/:id/transactions.pdf", handler.PrintTransactions)
	engine.GET("/shifts/:id", handler.Detail)
	out := httptest.NewRecorder()
	engine.ServeHTTP(out, httptest.NewRequest("GET", "/shifts/1/transactions.pdf", nil))
	if out.Code != 200 || out.Header().Get("Content-Type") != "application/pdf" || !strings.HasPrefix(out.Header().Get("Content-Disposition"), "inline;") || !bytes.HasPrefix(out.Body.Bytes(), []byte("%PDF-")) {
		t.Fatalf("invalid inline PDF: %d %s", out.Code, out.Body.String())
	}
	pages := bytes.Count(out.Body.Bytes(), []byte("/Type /Page")) - bytes.Count(out.Body.Bytes(), []byte("/Type /Pages"))
	if pages < 2 {
		t.Fatalf("multi-page report expected, got %d pages", pages)
	}
	detail := httptest.NewRecorder()
	engine.ServeHTTP(detail, httptest.NewRequest("GET", "/shifts/1", nil))
	if detail.Code != 200 || !strings.Contains(detail.Body.String(), "/shifts/1/transactions.pdf") || !strings.Contains(detail.Body.String(), `target="_blank"`) {
		t.Fatal("PDF button not opening new tab")
	}
	actor = cashier
	denied := httptest.NewRecorder()
	engine.ServeHTTP(denied, httptest.NewRequest("GET", "/shifts/1/transactions.pdf", nil))
	if denied.Code != 403 {
		t.Fatal("cashier PDF endpoint allowed")
	}
	empty, err := service.TransactionReport(context.Background(), resolve(2, 2), 2)
	if err != nil || len(empty.Transactions) != 0 || empty.Revenue != 0 {
		t.Fatalf("empty report failed: %+v %v", empty, err)
	}
}

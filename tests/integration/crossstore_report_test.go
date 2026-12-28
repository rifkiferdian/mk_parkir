package integration

import (
	"context"
	"database/sql"
	"github.com/gin-gonic/gin"
	"mk_parkir_v2/internal/http/response"
	"mk_parkir_v2/internal/modules/access"
	"mk_parkir_v2/internal/modules/report"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCrossStoreReportPermissions(t *testing.T) {
	db := webDatabase(t)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO stores(id,code,name,address,timezone,is_active) VALUES(1,'A','Store A','Alamat','Asia/Jakarta',1),(2,'B','Store B','Alamat','Asia/Makassar',1),(3,'C','Store C','Alamat','Asia/Jakarta',1),(4,'D','Store D','Alamat','Asia/Jakarta',0)")
	exec("INSERT INTO users(id,name,username,password_hash) VALUES(1,'Accounting','accounting','test'),(2,'Kasir','kasir','test')")
	exec("INSERT INTO parking_rates(id,store_id,name,amount_rupiah) VALUES(1,1,'Motor',2000),(2,2,'Motor',2000),(3,3,'Motor',2000),(4,4,'Motor',2000)")
	exec("INSERT INTO store_users(id,store_id,user_id) VALUES(1,1,1),(2,2,1),(3,3,1),(4,4,1)")
	exec("INSERT INTO roles(name,description) VALUES('accounting','Laporan lintas store')")
	exec("INSERT INTO role_permissions(role_id,permission_id) SELECT r.id,p.id FROM roles r JOIN permissions p ON p.name='reports.crossstore' WHERE r.name='accounting'")
	exec("INSERT INTO store_user_roles(store_user_id,role_id) SELECT 2,id FROM roles WHERE name='accounting'")
	exec("INSERT INTO store_user_permissions(store_user_id,permission_id) SELECT 1,id FROM permissions WHERE name='reports.crossstore'")
	for _, f := range []struct {
		store              int
		amount             int
		status, method, at string
	}{
		{1, 1000, "paid", "cash", "2026-12-27 16:30:00"},
		{1, 2000, "paid", "cash", "2026-12-28 10:00:00"},
		{2, 3000, "paid", "noncash", "2026-12-27 16:30:00"},
		{2, 9000, "cancelled", "cash", "2026-12-28 10:00:00"},
		{3, 50000, "paid", "cash", "2026-12-28 10:00:00"},
		{4, 7000, "paid", "cash", "2026-12-28 10:00:00"},
	} {
		exec("INSERT INTO parking_transactions(store_id,cashier_id,parking_rate_id,receipt_number,idempotency_key,amount_rupiah,status,payment_method,paid_at,store_code_snapshot,store_name_snapshot,store_address_snapshot,store_timezone_snapshot,cashier_name_snapshot,parking_rate_name_snapshot) VALUES(?,2,?,UUID(),UUID(),?,?,?,?, 'STORE','Store','Alamat','Asia/Jakarta','Kasir','Motor')", f.store, f.store, f.amount, f.status, f.method, f.at)
	}
	service := &access.Service{DB: db}
	actor, err := service.Resolve(context.Background(), access.User{ID: 1, Name: "Accounting"}, 0, sql.NullInt64{Int64: 3, Valid: true})
	if err != nil {
		t.Fatal(err)
	}
	if !actor.Can("reports.crossstore") || actor.Permissions["reports.crossstore"] {
		t.Fatal("cross-store menu must work independently of selected store")
	}
	repo := &report.Repository{DB: db}
	summary, err := repo.CrossStoreSummary(context.Background(), actor, "2026-12-28", "2026-12-28", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(summary.Stores) != 2 || summary.Revenue != 5000 || summary.Cash != 2000 || summary.Noncash != 3000 || summary.Cancelled != 1 || summary.CancelledAmount != 9000 {
		t.Fatalf("wrong scoped totals: %+v", summary)
	}
	filtered, err := repo.CrossStoreSummary(context.Background(), actor, "2026-12-28", "2026-12-28", "noncash")
	if err != nil || filtered.Revenue != 3000 || len(filtered.Stores) != 2 {
		t.Fatalf("wrong method filter: %+v %v", filtered, err)
	}
	super := &access.Identity{Superadmin: true}
	all, err := repo.CrossStoreSummary(context.Background(), super, "2026-12-28", "2026-12-28", "")
	if err != nil || len(all.Stores) != 4 || all.Revenue != 62000 {
		t.Fatalf("wrong superadmin totals: %+v %v", all, err)
	}
	engine := gin.New()
	engine.SetFuncMap(response.Funcs())
	engine.LoadHTMLGlob("../../web/templates/*.html")
	engine.Use(func(c *gin.Context) { c.Set("identity", actor) })
	handler := &report.Handler{Repository: repo, Render: &response.Renderer{}}
	engine.GET("/reports/stores", handler.CrossStore)
	out := httptest.NewRecorder()
	engine.ServeHTTP(out, httptest.NewRequest("GET", "/reports/stores?start=2026-12-28&end=2026-12-28", nil))
	if out.Code != 200 || !strings.Contains(out.Body.String(), "Rp 5.000") || strings.Contains(out.Body.String(), `class="crossstore-name"><strong>C</strong>`) {
		t.Fatalf("invalid report render: %d %s", out.Code, out.Body.String())
	}
	exec("DELETE FROM store_user_permissions WHERE store_user_id=1")
	reduced, err := repo.CrossStoreSummary(context.Background(), actor, "2026-12-28", "2026-12-28", "")
	if err != nil || len(reduced.Stores) != 1 || reduced.Revenue != 3000 {
		t.Fatalf("revoked direct permission leaked: %+v %v", reduced, err)
	}
	exec("UPDATE store_users SET is_active=0 WHERE id=2")
	if _, err = repo.CrossStoreSummary(context.Background(), actor, "2026-12-28", "2026-12-28", ""); err == nil {
		t.Fatal("revoked membership still allowed")
	}
	resolved, err := service.Resolve(context.Background(), access.User{ID: 1}, 0, sql.NullInt64{Int64: 3, Valid: true})
	if err != nil || resolved.Can("reports.crossstore") {
		t.Fatal("revoked report permission remains in menu")
	}
}

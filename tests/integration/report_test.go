package integration

import (
	"context"
	"fmt"
	"github.com/gin-gonic/gin"
	"mk_parkir_v2/internal/http/response"
	"mk_parkir_v2/internal/modules/access"
	"mk_parkir_v2/internal/modules/report"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestReportStorePeriodAndCancellation(t *testing.T) {
	db := webDatabase(t)
	for _, q := range []string{
		"INSERT INTO stores(id,code,name,address) VALUES(1,'A','Store A','Alamat'),(2,'B','Store B','Alamat')",
		"INSERT INTO users(id,name,username,password_hash) VALUES(1,'Kasir','kasir','test')",
		"INSERT INTO parking_rates(id,store_id,name,amount_rupiah) VALUES(1,1,'Motor',2000),(2,2,'Mobil',5000)",
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	fixtures := []struct {
		store, rate        int
		amount             int64
		at, method, status string
	}{
		{1, 1, 2000, "2026-12-27 17:00:00", "cash", "paid"},
		{1, 1, 3000, "2026-12-28 16:59:59", "noncash", "paid"},
		{1, 1, 9000, "2026-12-28 10:00:00", "cash", "cancelled"},
		{1, 1, 7000, "2026-12-28 17:00:00", "cash", "paid"},
		{2, 2, 50000, "2026-12-28 10:00:00", "cash", "paid"},
	}
	for i, f := range fixtures {
		_, err := db.Exec("INSERT INTO parking_transactions(store_id,cashier_id,parking_rate_id,receipt_number,idempotency_key,amount_rupiah,status,paid_at,store_code_snapshot,store_name_snapshot,store_address_snapshot,store_timezone_snapshot,cashier_name_snapshot,parking_rate_name_snapshot,payment_method) VALUES(?,1,?,?,?,?,?,?,'A','Store','Alamat','Asia/Jakarta','Kasir','Motor',?)", f.store, f.rate, i, i, f.amount, f.status, f.at, f.method)
		if err != nil {
			t.Fatal(err)
		}
	}
	loc, _ := time.LoadLocation("Asia/Jakarta")
	start := time.Date(2026, 12, 28, 0, 0, 0, 0, loc)
	repo := &report.Repository{DB: db}
	summary, err := repo.Summary(context.Background(), 1, start, start.AddDate(0, 0, 1), "+07:00", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Revenue != 5000 || summary.Paid != 2 || summary.Cancelled != 1 || summary.CancelledAmount != 9000 || summary.Cash != 2000 || summary.Noncash != 3000 || summary.Average != 2500 {
		t.Fatalf("invalid report: %+v", summary)
	}
	if len(summary.Days) != 1 || summary.Days[0].Name != "2026-12-28" || summary.Days[0].Amount != 5000 {
		t.Fatalf("wrong local date: %+v", summary.Days)
	}
	filtered, err := repo.Summary(context.Background(), 1, start, start.AddDate(0, 0, 1), "+07:00", "noncash", 0)
	if err != nil || filtered.Revenue != 3000 || filtered.Paid != 1 || filtered.Cancelled != 0 {
		t.Fatalf("wrong method filter: %+v %v", filtered, err)
	}
	engine := gin.New()
	engine.SetFuncMap(response.Funcs())
	engine.LoadHTMLGlob("../../web/templates/*.html")
	engine.Use(func(c *gin.Context) {
		c.Set("identity", &access.Identity{User: access.User{ID: 1}, Store: &access.Store{ID: 1, Name: "Store A", Timezone: "Asia/Jakarta"}})
	})
	handler := &report.Handler{Repository: repo, Render: &response.Renderer{}}
	engine.GET("/reports", handler.Index)
	out := httptest.NewRecorder()
	engine.ServeHTTP(out, httptest.NewRequest("GET", "/reports?start=2026-12-28&end=2026-12-28", nil))
	if out.Code != 200 || !strings.Contains(out.Body.String(), "Rp 5.000") || !strings.Contains(out.Body.String(), "Rekap kasir") {
		t.Fatalf("render failed: %d %s", out.Code, out.Body.String())
	}
	empty, err := repo.Summary(context.Background(), 1, start.AddDate(0, 0, -5), start.AddDate(0, 0, -4), "+07:00", "", 0)
	if err != nil || empty.Revenue != 0 || empty.Paid != 0 {
		t.Fatalf("invalid empty report: %+v %v", empty, err)
	}
	rateFiltered, err := repo.Summary(context.Background(), 1, start, start.AddDate(0, 0, 1), "+07:00", "", 1)
	if err != nil || rateFiltered.Revenue != 5000 || rateFiltered.Cancelled != 1 {
		t.Fatalf("wrong rate totals: %+v %v", rateFiltered, err)
	}
	foreignRate, err := repo.Summary(context.Background(), 1, start, start.AddDate(0, 0, 1), "+07:00", "", 2)
	if err != nil || foreignRate.Revenue != 0 || foreignRate.Paid != 0 {
		t.Fatal("rate filter escaped store")
	}
	options, err := repo.RateOptions(context.Background(), 1)
	if err != nil || len(options) != 1 || options[0].ID != 1 {
		t.Fatalf("invalid rate options: %+v %v", options, err)
	}
	ratePage := httptest.NewRecorder()
	engine.ServeHTTP(ratePage, httptest.NewRequest("GET", "/reports?start=2026-12-28&end=2026-12-28&rate_id=1", nil))
	if ratePage.Code != 200 || !strings.Contains(ratePage.Body.String(), "Nama tarif") || !strings.Contains(ratePage.Body.String(), `value="1" selected`) {
		t.Fatalf("rate filter render failed: %d %s", ratePage.Code, ratePage.Body.String())
	}
	for day := 1; day <= 25; day++ {
		_, err := db.Exec("INSERT INTO parking_transactions(store_id,cashier_id,parking_rate_id,receipt_number,idempotency_key,amount_rupiah,paid_at,store_code_snapshot,store_name_snapshot,store_address_snapshot,store_timezone_snapshot,cashier_name_snapshot,parking_rate_name_snapshot) VALUES(1,1,1,?,?,2000,?,'A','Store','Alamat','Asia/Jakarta','Kasir','Motor')", fmt.Sprintf("daily-%d", day), fmt.Sprintf("daily-key-%d", day), fmt.Sprintf("2026-11-%02d 10:00:00", day))
		if err != nil {
			t.Fatal(err)
		}
	}
	dailyPage := httptest.NewRecorder()
	engine.ServeHTTP(dailyPage, httptest.NewRequest("GET", "/reports?start=2026-11-01&end=2026-11-30&rate_id=1&method=cash&daily_page=2", nil))
	body := dailyPage.Body.String()
	index := strings.Index(body, `id="report-daily"`)
	if dailyPage.Code != 200 || index < 0 {
		t.Fatal("daily pagination not rendered")
	}
	dailyBody := body[index:]
	if !strings.Contains(dailyBody, "2026-11-21") || strings.Contains(dailyBody, "2026-11-01</td>") || !strings.Contains(dailyBody, ">25</strong> hari") || !strings.Contains(body, "Rp 50.000") {
		t.Fatalf("invalid daily pagination: %s", dailyBody)
	}
	if !strings.Contains(dailyBody, "rate_id=1") || !strings.Contains(dailyBody, "method=cash") {
		t.Fatal("daily pagination lost filters")
	}
}

package integration

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
	"github.com/golang-migrate/migrate/v4"
	migratemysql "github.com/golang-migrate/migrate/v4/database/mysql"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/joho/godotenv"
	"golang.org/x/crypto/bcrypt"

	projectdb "mk_parkir_v2/database"
	"mk_parkir_v2/internal/app"
	"mk_parkir_v2/internal/config"
	"mk_parkir_v2/internal/http/middleware"
	"mk_parkir_v2/internal/modules/access"
	"mk_parkir_v2/internal/modules/auth"
	"mk_parkir_v2/internal/modules/dashboard"
)

func TestMain(m *testing.M) {
	// Pilihan eksplisit untuk menguji server lokal memakai kredensial .env.
	// Selalu membuat database sementara; tidak mengubah database aplikasi.
	if os.Getenv("MK_PARKIR_TEST_LOCAL") == "1" && os.Getenv("MYSQL_TEST_DSN") == "" {
		if err := godotenv.Load("../../.env"); err != nil {
			fmt.Fprintln(os.Stderr, "Tidak dapat membaca .env untuk test lokal")
			os.Exit(1)
		}
		cfg := mysqldriver.NewConfig()
		cfg.User = os.Getenv("DB_USER")
		cfg.Passwd = os.Getenv("DB_PASSWORD")
		cfg.Net = "tcp"
		host, port := os.Getenv("DB_HOST"), os.Getenv("DB_PORT")
		if host == "" {
			host = "127.0.0.1"
		}
		if port == "" {
			port = "3306"
		}
		cfg.Addr = host + ":" + port
		os.Setenv("MYSQL_TEST_DSN", cfg.FormatDSN())
	}
	os.Exit(m.Run())
}

func webDatabase(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("MYSQL_TEST_DSN")
	if dsn == "" {
		t.Skip("MYSQL_TEST_DSN belum diatur")
	}
	cfg, err := mysqldriver.ParseDSN(dsn)
	if err != nil {
		t.Fatal("DSN test tidak valid")
	}
	cfg.DBName = ""
	cfg.MultiStatements = true
	cfg.ParseTime = true
	cfg.Timeout = 5 * time.Second
	cfg.Params = map[string]string{"charset": "utf8mb4", "time_zone": "'+00:00'"}
	admin, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("mk_parkir_web_test_%d", time.Now().UnixNano())
	if _, err = admin.Exec("CREATE DATABASE `" + name + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci"); err != nil {
		admin.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec("DROP DATABASE `" + name + "`"); err != nil {
			t.Error(err)
		}
		admin.Close()
	})
	cfg.DBName = name
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	driver, err := migratemysql.WithInstance(db, &migratemysql.Config{})
	if err != nil {
		t.Fatal(err)
	}
	source, err := iofs.New(projectdb.Migrations, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	m, err := migrate.NewWithInstance("iofs", source, "mysql", driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.Close() })
	if err = m.Up(); err != nil {
		t.Fatal(err)
	}
	return db
}

func testServer(t *testing.T, db *sql.DB) *httptest.Server {
	t.Helper()
	t.Chdir(filepath.Join("..", ".."))
	router, err := app.Router(db, config.Config{AppName: "MK Parkir", Environment: "test", CookieName: "test_session", SessionTTL: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	return server
}

var csrfPattern = regexp.MustCompile(`name="_csrf" value="([a-f0-9]+)"`)

func TestWebLoginDashboard(t *testing.T) {
	db := webDatabase(t)
	server := testServer(t, db)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	get := func(path string) (int, string) {
		t.Helper()
		res, err := client.Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(body)
	}
	post := func(path string, values url.Values) (int, string) {
		t.Helper()
		res, err := client.PostForm(server.URL+path, values)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(body)
	}
	if status, _ := get("/dashboard"); status != 303 {
		t.Fatal("anonymous dashboard allowed")
	}
	status, body := get("/setup")
	if status != 200 {
		t.Fatalf("setup status %d: %s", status, body)
	}
	match := csrfPattern.FindStringSubmatch(body)
	if len(match) != 2 {
		t.Fatal("missing CSRF")
	}
	csrf := match[1]
	password, err := middleware.Token()
	if err != nil {
		t.Fatal(err)
	}
	password = password[:24]
	setup := url.Values{"_csrf": {csrf}, "name": {"Test Admin"}, "username": {"test.admin"}, "password": {password}, "confirmation": {password}}
	if status, body := post("/setup", setup); status != 303 {
		t.Fatalf("setup: %d %s", status, body)
	}
	if status, _ := get("/setup"); status != 303 {
		t.Fatal("setup still open")
	}
	if status, _ := post("/login", url.Values{"username": {"test.admin"}, "password": {password}}); status != 403 {
		t.Fatal("login without CSRF allowed")
	}
	if status, _ := post("/login", url.Values{"_csrf": {csrf}, "username": {"test.admin"}, "password": {"wrong"}}); status != 401 {
		t.Fatal("wrong password allowed")
	}
	if status, body := post("/login", url.Values{"_csrf": {csrf}, "username": {"test.admin"}, "password": {password}}); status != 303 {
		t.Fatalf("login: %d %s", status, body)
	}
	status, body = get("/dashboard")
	if status != 200 || !strings.Contains(body, "Belum ada transaksi") || !strings.Contains(body, "Role &amp; Permission") {
		t.Fatalf("dashboard: %d %s", status, body)
	}
	csrf = csrfPattern.FindStringSubmatch(body)[1]
	if strings.Contains(body, `href="/parking/new"`) {
		t.Fatal("superadmin still sees payment entry")
	}
	if status, _ := get("/parking/new"); status != 403 {
		t.Fatal("superadmin can open payment entry")
	}
	if status, _ := post("/parking/pay", url.Values{"_csrf": {csrf}}); status != 403 {
		t.Fatal("superadmin can submit payment")
	}
	if status, body := get("/reports"); status != 400 || !strings.Contains(body, "Pilih store terlebih dahulu.") {
		t.Fatalf("report without store: %d %s", status, body)
	}
	if status, _ := post("/store/switch", url.Values{"_csrf": {csrf}, "store_id": {"999"}}); status != 403 {
		t.Fatal("unauthorized store switch allowed")
	}
	res, err := client.Get(server.URL + "/dashboard")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	cookies := jar.Cookies(res.Request.URL)
	var oldSession string
	for _, cookie := range cookies {
		if cookie.Name == "test_session" {
			oldSession = cookie.Value
		}
	}
	if status, _ := post("/logout", url.Values{"_csrf": {csrf}}); status != 303 {
		t.Fatal("logout failed")
	}
	if status, _ := get("/dashboard"); status != 303 {
		t.Fatal("session remained after logout")
	}
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM sessions WHERE token_hash=?", auth.HashToken(oldSession)).Scan(&count); err != nil || count != 0 {
		t.Fatal("session not revoked")
	}
}

func TestStoreIsolationAndDashboardData(t *testing.T) {
	db := webDatabase(t)
	ctx := context.Background()
	permissions := &access.Service{DB: db}
	service, err := auth.NewService(db, permissions, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	secret, _ := middleware.Token()
	if err := service.Setup(ctx, "Owner", "owner", secret[:24], secret[:24]); err != nil {
		t.Fatal(err)
	}
	if err := service.Setup(ctx, "Owner 2", "owner2", secret[:24], secret[:24]); !errors.Is(err, auth.ErrSetupClosed) {
		t.Fatal("second setup allowed")
	}
	execSQL := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(secret[:24]), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	execSQL("INSERT INTO users(id,name,username,password_hash) VALUES(2,'Cashier 1','cashier1',?),(3,'Cashier 2','cashier2',?)", hash, hash)
	execSQL("INSERT INTO stores(id,code,name,address) VALUES(1,'MK1','Store satu','Alamat'),(2,'MK2','Store dua','Alamat')")
	execSQL("INSERT INTO store_users(id,store_id,user_id) VALUES(1,1,2),(2,2,3)")
	execSQL("INSERT INTO store_user_roles(store_user_id,role_id) SELECT 1,id FROM roles WHERE name='kasir'")
	execSQL("INSERT INTO store_user_roles(store_user_id,role_id) SELECT 2,id FROM roles WHERE name='kasir'")
	execSQL("INSERT INTO parking_rates(id,store_id,name,amount_rupiah) VALUES(1,1,'Motor',2000),(2,2,'Mobil',5000)")
	transaction := `INSERT INTO parking_transactions(store_id,cashier_id,parking_rate_id,receipt_number,idempotency_key,amount_rupiah,paid_at,store_code_snapshot,store_name_snapshot,store_address_snapshot,store_timezone_snapshot,cashier_name_snapshot,parking_rate_name_snapshot) VALUES(?,?,?,?,?,?,UTC_TIMESTAMP(6),'MK','Store','Alamat','Asia/Jakarta','Kasir','Motor')`
	execSQL(transaction, 1, 2, 1, "MK1-001", "req1", 2000)
	execSQL(transaction, 2, 3, 2, "MK2-001", "req2", 5000)
	identity, err := permissions.Resolve(ctx, access.User{ID: 2, Name: "Cashier 1"}, 0, sql.NullInt64{Int64: 2, Valid: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(identity.Stores) != 1 || identity.Store.ID != 1 || identity.Can("reports.view") || identity.Can("stores.manage") {
		t.Fatal("store/permission isolation broken")
	}
	summary, err := (&dashboard.Repository{DB: db}).Summary(ctx, identity)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Revenue != 2000 || summary.Transactions != 1 || summary.WeekRevenue != 2000 || len(summary.Recent) != 1 || summary.Recent[0].Receipt != "MK1-001" {
		t.Fatalf("summary leaked other store: %+v", summary)
	}
	token, err := service.Login(ctx, "cashier1", secret[:24], "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Login(ctx, "cashier1", secret[:24], token); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Identity(ctx, token); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("old session was not rotated")
	}
	token, err = service.Login(ctx, "cashier1", secret[:24], "")
	if err != nil {
		t.Fatal(err)
	}
	server := testServer(t, db)
	req, _ := http.NewRequest("GET", server.URL+"/stores", nil)
	req.AddCookie(&http.Cookie{Name: "test_session", Value: token})
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 403 {
		t.Fatal("permission not enforced on route")
	}
	execSQL("UPDATE store_users SET is_active=0 WHERE id=1")
	revoked, err := service.Identity(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	if revoked.Can("dashboard.view") || len(revoked.Stores) != 0 {
		t.Fatal("revoked membership retained access")
	}
	execSQL("UPDATE users SET is_active=0 WHERE id=2")
	if _, err := service.Identity(ctx, token); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("inactive user retained session")
	}
}

func TestBrowserUI(t *testing.T) {
	script := os.Getenv("MK_PARKIR_BROWSER_SCRIPT")
	if script == "" {
		t.Skip("browser check not requested")
	}
	absolute, err := filepath.Abs(script)
	if err != nil {
		t.Fatal(err)
	}
	db := webDatabase(t)
	server := testServer(t, db)
	password, _ := middleware.Token()
	command := exec.Command("node", absolute)
	command.Env = append(os.Environ(), "APP_TEST_URL="+server.URL, "APP_TEST_PASSWORD="+password[:24])
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("browser check: %v\n%s", err, output)
	} else {
		t.Log(string(output))
	}
}

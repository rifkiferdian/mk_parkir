package integration

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
	"mk_parkir_v2/internal/http/middleware"
	"mk_parkir_v2/internal/modules/access"
	"mk_parkir_v2/internal/modules/auth"
	"mk_parkir_v2/internal/modules/store"
)

func TestStoreModule(t *testing.T) {
	db := webDatabase(t)
	ctx := context.Background()
	permissions := &access.Service{DB: db}
	authentication, err := auth.NewService(db, permissions, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	password, _ := middleware.Token()
	password = password[:24]
	if err := authentication.Setup(ctx, "Owner", "owner", password, password); err != nil {
		t.Fatal(err)
	}
	token, err := authentication.Login(ctx, "owner", password, "")
	if err != nil {
		t.Fatal(err)
	}
	server := testServer(t, db)
	base, _ := url.Parse(server.URL)
	jar, _ := cookiejar.New(nil)
	jar.SetCookies(base, []*http.Cookie{{Name: "test_session", Value: token}})
	client := &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	request := func(method, path string, values url.Values) (int, string) {
		t.Helper()
		var body io.Reader
		if values != nil {
			body = strings.NewReader(values.Encode())
		}
		req, err := http.NewRequest(method, server.URL+path, body)
		if err != nil {
			t.Fatal(err)
		}
		if values != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		content, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(content)
	}
	status, body := request("GET", "/stores", nil)
	if status != 200 || !strings.Contains(body, "Store pertama, awal yang baru.") {
		t.Fatalf("empty store page: %d %s", status, body)
	}
	csrf := csrfPattern.FindStringSubmatch(body)[1]
	values := func(code, name, active string) url.Values {
		return url.Values{"_csrf": {csrf}, "code": {code}, "name": {name}, "address": {"Jalan Merdeka 10"}, "timezone": {"Asia/Jakarta"}, "receipt_footer": {"Terima kasih <b>pengunjung</b>"}, "is_active": {active}}
	}
	invalid := values("MK1", "Store Satu", "1")
	invalid.Set("timezone", "invalid")
	if status, body := request("POST", "/stores", invalid); status != 422 || !strings.Contains(body, "Pilih zona waktu") {
		t.Fatalf("invalid form: %d %s", status, body)
	}
	if status, body := request("POST", "/stores", values(" mk1 ", "Store Satu", "1")); status != 303 {
		t.Fatalf("create: %d %s", status, body)
	}
	if status, body := request("POST", "/stores", values("MK2", "Store Dua", "1")); status != 303 {
		t.Fatalf("create 2: %d %s", status, body)
	}
	if status, body := request("POST", "/stores", values("MK3", "Store Tiga", "0")); status != 303 {
		t.Fatalf("create inactive: %d %s", status, body)
	}
	if status, body := request("POST", "/stores", values("mk1", "Duplikat", "1")); status != 422 || !strings.Contains(body, "Kode store sudah digunakan") {
		t.Fatalf("duplicate: %d %s", status, body)
	}
	repository := &store.Repository{DB: db}
	service := &store.Service{Repository: repository}
	identity, err := authentication.Identity(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	list, err := repository.List(ctx, identity, store.Filter{Page: 999})
	if err != nil {
		t.Fatal(err)
	}
	if list.Stats.Total != 3 || list.Stats.Active != 2 || list.Stats.Inactive != 1 || list.Filter.Page != 1 {
		t.Fatalf("wrong list: %+v", list)
	}
	for _, q := range []string{"%", "_"} {
		list, err := repository.List(ctx, identity, store.Filter{Query: q, Page: 1})
		if err != nil || list.Total != 0 {
			t.Fatalf("search wildcard not escaped: %q %+v %v", q, list, err)
		}
	}
	status, body = request("GET", "/stores?q=Store+Dua&status=active", nil)
	if status != 200 || !strings.Contains(body, "Store Dua") || strings.Contains(body, `aria-label="Edit store MK1"`) {
		t.Fatal("search/status filtering failed")
	}
	status, body = request("GET", "/stores/1/edit", nil)
	if status != 200 || !strings.Contains(body, "&lt;b&gt;pengunjung&lt;/b&gt;") || !strings.Contains(body, "Pratinjau struk") {
		t.Fatalf("edit form: %d %s", status, body)
	}
	item, err := repository.Get(ctx, identity, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO parking_rates(id,store_id,name,amount_rupiah) VALUES(1,1,'Motor',2000)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO parking_transactions(store_id,cashier_id,parking_rate_id,receipt_number,idempotency_key,amount_rupiah,paid_at,store_code_snapshot,store_name_snapshot,store_address_snapshot,store_timezone_snapshot,cashier_name_snapshot,parking_rate_name_snapshot) VALUES(1,1,1,'MK1-001','request-001',2000,UTC_TIMESTAMP(6),'MK1','Store Satu','Alamat semula','Asia/Jakarta','Owner','Motor')`); err != nil {
		t.Fatal(err)
	}
	oldVersion := item.Version()
	edit := values("MK1", "Store Satu Diperbarui", "1")
	edit.Set("version", strconv.FormatInt(oldVersion, 10))
	edit.Set("timezone", "Asia/Makassar")
	if status, body := request("POST", "/stores/1", edit); status != 303 {
		t.Fatalf("edit: %d %s", status, body)
	}
	if status, _ := request("POST", "/stores/1", edit); status != 409 {
		t.Fatal("stale edit overwrote store")
	}
	item, err = repository.Get(ctx, identity, 1)
	if err != nil || item.Name != "Store Satu Diperbarui" || item.Timezone != "Asia/Makassar" {
		t.Fatalf("edit not persisted: %+v %v", item, err)
	}
	if err := authentication.SwitchStore(ctx, identity, 1); err != nil {
		t.Fatal(err)
	}
	statusValues := url.Values{"_csrf": {csrf}, "version": {strconv.FormatInt(item.Version(), 10)}, "is_active": {"0"}}
	if status, body := request("POST", "/stores/1/status", statusValues); status != 303 {
		t.Fatalf("deactivate: %d %s", status, body)
	}
	var activeStore sql.NullInt64
	if err := db.QueryRow("SELECT active_store_id FROM sessions WHERE token_hash=?", auth.HashToken(token)).Scan(&activeStore); err != nil || activeStore.Valid {
		t.Fatal("inactive store remained selected")
	}
	identity, err = authentication.Identity(ctx, token)
	if err != nil || len(identity.Stores) != 1 || identity.Store.ID != 2 {
		t.Fatalf("inactive store available: %+v %v", identity, err)
	}
	item, err = repository.Get(ctx, identity, 1)
	if err != nil {
		t.Fatal(err)
	}
	statusValues.Set("version", strconv.FormatInt(item.Version(), 10))
	statusValues.Set("is_active", "1")
	if status, body := request("POST", "/stores/1/status", statusValues); status != 303 {
		t.Fatalf("reactivate: %d %s", status, body)
	}
	if status, _ := request("POST", "/stores/1/status", statusValues); status != 303 {
		t.Fatal("repeated status request should be idempotent")
	}
	var snapshot string
	if err := db.QueryRow("SELECT store_name_snapshot FROM parking_transactions WHERE receipt_number='MK1-001'").Scan(&snapshot); err != nil || snapshot != "Store Satu" {
		t.Fatal("store changes removed or changed receipt history")
	}
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM audit_logs WHERE entity_type='stores'").Scan(&count); err != nil || count != 6 {
		t.Fatalf("audit expected 6 entries, got %d (%v)", count, err)
	}
	if status, _ := request("GET", "/stores/999/edit", nil); status != 404 {
		t.Fatal("missing store did not return 404")
	}
	if status, _ := request("POST", "/stores/1/status", url.Values{"is_active": {"0"}}); status != 403 {
		t.Fatal("store mutation without CSRF allowed")
	}
	// Hanya store yang diberi permission stores.manage boleh dikelola oleh akun non-global.
	hash, _ := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if _, err := db.Exec("INSERT INTO users(id,name,username,password_hash) VALUES(2,'Manager','manager',?)", hash); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO store_users(id,store_id,user_id) VALUES(1,1,2),(2,2,2)"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO store_user_roles(store_user_id,role_id) SELECT 1,id FROM roles WHERE name='admin'"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO store_user_permissions(store_user_id,permission_id) SELECT 1,id FROM permissions WHERE name='stores.manage'"); err != nil {
		t.Fatal(err)
	}
	manager, err := permissions.Resolve(ctx, access.User{ID: 2}, 0, sql.NullInt64{Int64: 1, Valid: true})
	if err != nil {
		t.Fatal(err)
	}
	list, err = repository.List(ctx, manager, store.Filter{Page: 1})
	if err != nil || list.Total != 1 || list.Items[0].ID != 1 {
		t.Fatalf("per-store manage scope leaked: %+v %v", list, err)
	}
	if _, err := repository.Get(ctx, manager, 2); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("manager read unmanaged store")
	}
	input := store.Input{Code: "MK2", Name: "Changed", Address: "Alamat", Timezone: "Asia/Jakarta", Status: "1", Version: 1}
	if err := service.Update(ctx, manager, 2, input); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("manager edited unmanaged store")
	}
	if err := service.SetStatus(ctx, manager, 2, false, 1); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("manager deactivated unmanaged store")
	}
	if _, err := service.Create(ctx, manager, input); !errors.Is(err, store.ErrForbidden) {
		t.Fatal("scoped manager created a global store")
	}
	managerToken, err := authentication.Login(ctx, "manager", password, "")
	if err != nil {
		t.Fatal(err)
	}
	jar.SetCookies(base, []*http.Cookie{{Name: "test_session", Value: managerToken}})
	if status, _ := request("GET", "/stores/2/edit", nil); status != 404 {
		t.Fatal("route exposed unmanaged store")
	}
	if status, _ := request("GET", "/stores/new", nil); status != 403 {
		t.Fatal("scoped manager accessed creation form")
	}
	if status, _ := request("POST", "/stores", values("MK99", "Unauthorized", "1")); status != 403 {
		t.Fatal("scoped manager created a store via HTTP")
	}
	other, err := repository.Get(ctx, identity, 2)
	if err != nil {
		t.Fatal(err)
	}
	malicious := values("MK2", "Unauthorized edit", "1")
	malicious.Set("version", strconv.FormatInt(other.Version(), 10))
	if status, _ := request("POST", "/stores/2", malicious); status != 404 {
		t.Fatal("route edited unmanaged store")
	}
	malicious = url.Values{"_csrf": {csrf}, "version": {strconv.FormatInt(other.Version(), 10)}, "is_active": {"0"}}
	if status, _ := request("POST", "/stores/2/status", malicious); status != 404 {
		t.Fatal("route deactivated unmanaged store")
	}
	// Pagination tetap berbatas sepuluh item dan mempertahankan hasil pencarian.
	for n := 4; n <= 15; n++ {
		if _, err := db.Exec("INSERT INTO stores(code,name,address) VALUES(?,?,?)", fmt.Sprintf("MK%02d", n), "Cabang tambahan", "Alamat"); err != nil {
			t.Fatal(err)
		}
	}
	identity, err = authentication.Identity(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	list, err = repository.List(ctx, identity, store.Filter{Page: 2})
	if err != nil || len(list.Items) != 5 || list.From != 11 || list.To != 15 || list.HasNext || !list.HasPrevious {
		t.Fatalf("pagination: %+v %v", list, err)
	}
}

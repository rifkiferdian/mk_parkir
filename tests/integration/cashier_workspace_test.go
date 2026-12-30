package integration

import (
	"bytes"
	"fmt"
	"github.com/xuri/excelize/v2"
	"golang.org/x/crypto/bcrypt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestCashierWorkspaceAndOwnTransactions(t *testing.T) {
	db := webDatabase(t)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	password := "cashier-test-password"
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	exec("INSERT INTO stores(id,code,name,address) VALUES(1,'MK1','Store satu','Alamat'),(2,'MK2','Store dua','Alamat')")
	exec("INSERT INTO users(id,name,username,password_hash) VALUES(1,'Kasir satu','kasir1',?),(2,'Kasir dua','kasir2',?),(3,'Supervisor','spv',?)", hash, hash, hash)
	exec("INSERT INTO store_users(id,store_id,user_id) VALUES(1,1,1),(2,1,2),(3,1,3),(4,2,1)")
	exec("INSERT INTO store_user_roles(store_user_id,role_id) SELECT 1,id FROM roles WHERE name='kasir'")
	exec("INSERT INTO store_user_roles(store_user_id,role_id) SELECT 2,id FROM roles WHERE name='kasir'")
	exec("INSERT INTO store_user_roles(store_user_id,role_id) SELECT 3,id FROM roles WHERE name='spv'")
	exec("INSERT INTO store_user_roles(store_user_id,role_id) SELECT 4,id FROM roles WHERE name='kasir'")
	exec("INSERT INTO parking_rates(id,store_id,name,amount_rupiah) VALUES(1,1,'Motor',2000),(2,2,'Mobil',3000)")
	server := testServer(t, db)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	request := func(method, path string, values url.Values) (int, http.Header, []byte) {
		t.Helper()
		var response *http.Response
		var err error
		if method == "POST" {
			response, err = client.PostForm(server.URL+path, values)
		} else {
			response, err = client.Get(server.URL + path)
		}
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatal(err)
		}
		return response.StatusCode, response.Header, body
	}
	_, _, body := request("GET", "/login", nil)
	token := csrfPattern.FindSubmatch(body)
	if len(token) != 2 {
		t.Fatal("csrf missing")
	}
	csrf := string(token[1])
	status, header, _ := request("POST", "/login", url.Values{"_csrf": {csrf}, "username": {"kasir1"}, "password": {password}})
	if status != 303 || header.Get("Location") != "/" {
		t.Fatal("cashier login landing failed")
	}
	status, header, _ = request("GET", "/", nil)
	if status != 303 || header.Get("Location") != "/parking/new" {
		t.Fatal("cashier home is not POS")
	}
	status, header, _ = request("GET", "/parking/new", nil)
	if status != 303 || header.Get("Location") != "/shifts?required=1" {
		t.Fatal("cashier must open shift first")
	}
	status, _, body = request("GET", "/shifts?required=1", nil)
	if status != 200 || !bytes.Contains(body, []byte("cashier-app")) || !bytes.Contains(body, []byte("Shift Pagi")) || !bytes.Contains(body, []byte("Shift Siang")) || bytes.Contains(body, []byte("opening_cash")) || bytes.Contains(body, []byte("Shift Saya")) || bytes.Contains(body, []byte(`id="sidebar"`)) {
		t.Fatalf("invalid cashier shift screen: %d %s", status, body)
	}
	if bytes.Count(body, []byte(`aria-label="Menu kasir"`)) != 1 || bytes.Contains(body, []byte(`href="/users"`)) || bytes.Contains(body, []byte(`href="/reports"`)) {
		t.Fatal("cashier menu contains management pages")
	}
	csrf = string(csrfPattern.FindSubmatch(body)[1])
	status, _, _ = request("POST", "/shifts", url.Values{"_csrf": {csrf}, "period": {"pagi"}})
	if status != 303 {
		t.Fatal("cashier shift open failed")
	}
	status, _, body = request("GET", "/parking/new", nil)
	if status != 200 || !bytes.Contains(body, []byte("Shift Pagi aktif")) || bytes.Contains(body, []byte("Shift Saya")) || !bytes.Contains(body, []byte(`href="/shifts/1" class="pos-shift-detail" data-pos-shift-detail aria-keyshortcuts="F5"`)) || bytes.Contains(body, []byte("F10")) {
		t.Fatalf("cashier POS not simplified: %d %s", status, body)
	}
	status, _, body = request("GET", "/shifts?history=1", nil)
	if status != 200 || !bytes.Contains(body, []byte("Riwayat shift")) || !bytes.Contains(body, []byte(`href="/shifts/1" class="store-edit-link"`)) || bytes.Contains(body, []byte("opening_cash")) {
		t.Fatalf("cashier shift history missing or old cash opening form visible: %d %s", status, body)
	}
	var opening int64
	var period string
	if err := db.QueryRow("SELECT opening_cash,shift_period FROM cashier_shifts WHERE id=1").Scan(&opening, &period); err != nil || opening != 0 || period != "pagi" {
		t.Fatalf("simple shift did not save zero opening and morning period: %d %s %v", opening, period, err)
	}
	exec("INSERT INTO parking_transactions(id,store_id,cashier_id,parking_rate_id,receipt_number,idempotency_key,amount_rupiah,status,paid_at,store_code_snapshot,store_name_snapshot,store_address_snapshot,store_timezone_snapshot,cashier_name_snapshot,parking_rate_name_snapshot,shift_id) VALUES(1,1,1,1,'OWN-RECEIPT','own',2000,'paid',UTC_TIMESTAMP(6),'MK1','Store satu','Alamat','Asia/Jakarta','Kasir satu','Motor',1),(2,1,2,1,'OTHER-RECEIPT','other',2000,'cancelled',UTC_TIMESTAMP(6),'MK1','Store satu','Alamat','Asia/Jakarta','Kasir dua','Motor',NULL)")
	status, _, body = request("GET", "/parking/new", nil)
	if status != 200 || !bytes.Contains(body, []byte("POS Parkir")) || !bytes.Contains(body, []byte("cashier-shift-context")) || !bytes.Contains(body, []byte("Rp 2.000")) {
		t.Fatalf("invalid POS: %d %s", status, body)
	}
	status, _, body = request("GET", "/parking", nil)
	if status != 200 || !bytes.Contains(body, []byte("OWN-RECEIPT")) || bytes.Contains(body, []byte("OTHER-RECEIPT")) {
		t.Fatal("cashier history leaked other cashier data")
	}
	for _, path := range []string{"/parking/2/activity", "/parking/2/refund", "/parking/history/2?preview=1", "/parking/receipts/2"} {
		status, _, _ = request("GET", path, nil)
		if status != 404 {
			t.Fatalf("cashier accessed %s: %d", path, status)
		}
	}
	status, _, body = request("GET", "/parking/1/activity", nil)
	if status != 200 {
		t.Fatal("own activity denied")
	}
	status, _, body = request("GET", "/parking/export.xlsx", nil)
	if status != 200 {
		t.Fatal("own export denied")
	}
	book, err := excelize.OpenReader(bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	rows, err := book.GetRows("Riwayat 1")
	if err != nil || len(rows) != 2 || rows[1][1] != "OWN-RECEIPT" {
		t.Fatalf("cashier export leaked: %+v %v", rows, err)
	}
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	for _, item := range []struct {
		number string
		at     time.Time
	}{
		{"TODAY-MIDNIGHT", today},
		{"YESTERDAY", today.Add(-time.Microsecond)},
		{"TOMORROW", today.AddDate(0, 0, 1)},
	} {
		exec("INSERT INTO parking_transactions(store_id,cashier_id,parking_rate_id,receipt_number,idempotency_key,amount_rupiah,status,paid_at,store_code_snapshot,store_name_snapshot,store_address_snapshot,store_timezone_snapshot,cashier_name_snapshot,parking_rate_name_snapshot,shift_id) VALUES(1,1,1,?,?,2000,'paid',?,'MK1','Store satu','Alamat','Asia/Jakarta','Kasir satu','Motor',1)", item.number, item.number, item.at.UTC())
	}
	status, _, body = request("GET", "/parking/new", nil)
	if status != 200 || !bytes.Contains(body, []byte("TODAY-MIDNIGHT")) || bytes.Contains(body, []byte("YESTERDAY")) || bytes.Contains(body, []byte("TOMORROW")) {
		t.Fatalf("POS daily boundaries incorrect: %d %s", status, body)
	}
	for i := 1; i <= 12; i++ {
		exec("INSERT INTO parking_transactions(store_id,cashier_id,parking_rate_id,receipt_number,idempotency_key,amount_rupiah,status,paid_at,store_code_snapshot,store_name_snapshot,store_address_snapshot,store_timezone_snapshot,cashier_name_snapshot,parking_rate_name_snapshot,shift_id) VALUES(1,1,1,?,?,2000,'paid',?,'MK1','Store satu','Alamat','Asia/Jakarta','Kasir satu','Motor',1)", fmt.Sprintf("RECENT-%d", i), fmt.Sprintf("recent-%d", i), today.Add(time.Duration(i)*time.Minute).UTC())
	}
	exec("INSERT INTO cashier_shifts(id,store_id,cashier_id,cashier_name,status,opening_cash,counted_cash,closed_at) VALUES(2,1,1,'Kasir satu','closed',0,0,UTC_TIMESTAMP(6))")
	exec("INSERT INTO parking_transactions(store_id,cashier_id,parking_rate_id,receipt_number,idempotency_key,amount_rupiah,status,paid_at,store_code_snapshot,store_name_snapshot,store_address_snapshot,store_timezone_snapshot,cashier_name_snapshot,parking_rate_name_snapshot,shift_id) VALUES(1,1,1,'OLD-SHIFT','old-shift',2000,'paid','2099-12-30 10:00:00','MK1','Store satu','Alamat','Asia/Jakarta','Kasir satu','Motor',2)")
	status, _, body = request("GET", "/parking/new", nil)
	if status != 200 || bytes.Count(body, []byte(`class="pos-recent-rate"`)) != 10 || bytes.Count(body, []byte("data-receipt-preview")) != 10 || bytes.Contains(body, []byte(`data-receipt-number="RECENT-1"`)) || bytes.Contains(body, []byte(`data-receipt-number="RECENT-2"`)) || bytes.Contains(body, []byte("OLD-SHIFT")) || bytes.Contains(body, []byte("OTHER-RECEIPT")) {
		t.Fatalf("invalid POS recent scope or limit: %d %s", status, body)
	}
	if bytes.Index(body, []byte("RECENT-12")) > bytes.Index(body, []byte("RECENT-11")) {
		t.Fatal("recent transactions not ordered newest first")
	}
	status, _, body = request("GET", "/parking/receipts/1?preview=1", nil)
	if status != 200 || !bytes.Contains(body, []byte("OWN-RECEIPT")) || bytes.Contains(body, []byte("<!doctype")) {
		t.Fatal("POS receipt preview is not a partial")
	}
	exec("UPDATE parking_rates SET is_active=0 WHERE id=1")
	status, _, body = request("GET", "/parking/new", nil)
	if status != 200 || !bytes.Contains(body, []byte("RECENT-12")) {
		t.Fatal("recent receipts disappeared when tariffs became inactive")
	}
	exec("UPDATE parking_rates SET is_active=1 WHERE id=1")
	exec("DELETE rp FROM role_permissions rp JOIN roles r ON r.id=rp.role_id JOIN permissions p ON p.id=rp.permission_id WHERE r.name='kasir' AND p.name='parking.receipt.print'")
	status, _, _ = request("GET", "/parking/receipts/1?preview=1", nil)
	if status != 403 {
		t.Fatal("receipt preview accepted without print permission")
	}
	status, _, body = request("GET", "/parking/new", nil)
	if status != 200 || bytes.Contains(body, []byte("data-receipt-preview")) {
		t.Fatal("print buttons visible without permission")
	}
	status, _, _ = request("GET", "/users", nil)
	if status != 403 {
		t.Fatal("cashier management access allowed")
	}
	status, _, body = request("GET", "/shifts/1", nil)
	csrf = string(csrfPattern.FindSubmatch(body)[1])
	status, header, _ = request("POST", "/store/switch", url.Values{"_csrf": {csrf}, "store_id": {"2"}})
	if status != 303 || header.Get("Location") != "/" {
		t.Fatal("store switch does not resolve cashier landing")
	}
	status, _, body = request("GET", "/parking", nil)
	if status != 200 || bytes.Contains(body, []byte("OWN-RECEIPT")) {
		t.Fatal("cashier store scope incorrect")
	}
	status, _, _ = request("GET", "/parking/1/activity", nil)
	if status != 404 {
		t.Fatal("previous store receipt accessible after switch")
	}
	status, _, _ = request("POST", "/shifts/1/resume", url.Values{"_csrf": {csrf}})
	if status != 404 {
		t.Fatal("previous store shift can be resumed after switching store")
	}
	// A separate SPV session retains the administrative view and store-wide history.
	jar, _ = cookiejar.New(nil)
	client.Jar = jar
	_, _, body = request("GET", "/login", nil)
	csrf = string(csrfPattern.FindSubmatch(body)[1])
	status, _, _ = request("POST", "/login", url.Values{"_csrf": {csrf}, "username": {"spv"}, "password": {password}})
	if status != 303 {
		t.Fatal("spv login failed")
	}
	status, header, _ = request("GET", "/", nil)
	if status != 303 || header.Get("Location") != "/dashboard" {
		t.Fatal("spv landing changed")
	}
	status, _, body = request("GET", "/parking", nil)
	if status != 200 || !bytes.Contains(body, []byte(`id="sidebar"`)) || !bytes.Contains(body, []byte("OTHER-RECEIPT")) || strings.Contains(string(body), `class="app-page cashier-app"`) {
		t.Fatal("supervisor view or scope changed")
	}
	// A new login must choose a period even when an earlier shift is active.
	jar, _ = cookiejar.New(nil)
	client.Jar = jar
	_, _, body = request("GET", "/login", nil)
	csrf = string(csrfPattern.FindSubmatch(body)[1])
	status, _, _ = request("POST", "/login", url.Values{"_csrf": {csrf}, "username": {"kasir1"}, "password": {password}})
	if status != 303 {
		t.Fatal("cashier relogin failed")
	}
	status, header, _ = request("GET", "/parking/new", nil)
	if status != 303 || header.Get("Location") != "/shifts?required=1" {
		t.Fatal("new cashier session skipped period selection")
	}
	_, _, body = request("GET", "/shifts", nil)
	csrf = string(csrfPattern.FindSubmatch(body)[1])
	// Resuming after logout and across midnight preserves the original shift.
	previousStart := time.Now().UTC().Add(-24 * time.Hour).Truncate(time.Microsecond)
	exec("UPDATE cashier_shifts SET opened_at=? WHERE id=1", previousStart)
	status, _, body = request("GET", "/shifts", nil)
	if status != 200 || !bytes.Contains(body, []byte("Lanjutkan shift")) || !bytes.Contains(body, []byte("/shifts/1/resume")) {
		t.Fatal("active shift resume option missing")
	}
	csrf = string(csrfPattern.FindSubmatch(body)[1])
	var shiftsBefore, shiftsAfter int
	if err := db.QueryRow("SELECT COUNT(*) FROM cashier_shifts").Scan(&shiftsBefore); err != nil {
		t.Fatal(err)
	}
	status, header, _ = request("POST", "/shifts/1/resume", url.Values{"_csrf": {csrf}})
	if status != 303 || header.Get("Location") != "/parking/new" {
		t.Fatal("resume did not open POS")
	}
	status, _, body = request("GET", "/parking/new", nil)
	if status != 200 || !bytes.Contains(body, []byte("Shift Pagi aktif")) {
		t.Fatalf("previous-day resumed shift blocked POS: %d %s", status, body)
	}
	status, _, _ = request("POST", "/shifts/1/resume", url.Values{"_csrf": {csrf}})
	if status != 303 {
		t.Fatal("repeated resume failed")
	}
	var resumedStart time.Time
	var resumedStatus string
	if err := db.QueryRow("SELECT COUNT(*) FROM cashier_shifts").Scan(&shiftsAfter); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT opened_at,status FROM cashier_shifts WHERE id=1").Scan(&resumedStart, &resumedStatus); err != nil || shiftsBefore != shiftsAfter || !resumedStart.Equal(previousStart) || resumedStatus != "open" {
		t.Fatal("resume changed or duplicated the original shift", err)
	}
	status, _, _ = request("POST", "/shifts/2/resume", url.Values{"_csrf": {csrf}})
	if status != 409 {
		t.Fatal("closed shift resumed")
	}
	status, _, _ = request("POST", "/shifts/999999/resume", url.Values{"_csrf": {csrf}})
	if status != 404 {
		t.Fatal("missing shift resumed")
	}
	// Restore fixture date for the separate new-period selection checks.
	exec("UPDATE cashier_shifts SET opened_at=UTC_TIMESTAMP(6) WHERE id=1")
	status, _, _ = request("POST", "/shifts", url.Values{"_csrf": {csrf}, "period": {"malam"}})
	if status != 400 {
		t.Fatal("unknown shift period accepted")
	}
	status, _, _ = request("POST", "/shifts", url.Values{"_csrf": {csrf}, "period": {"pagi"}})
	if status != 303 {
		t.Fatal("morning period resume failed")
	}
	var activeID uint64
	if err := db.QueryRow("SELECT id FROM cashier_shifts WHERE cashier_id=1 AND store_id=1 AND status='open'").Scan(&activeID); err != nil || activeID != 1 {
		t.Fatal("same period created a duplicate shift", err)
	}
	status, _, body = request("GET", "/shifts", nil)
	if status != 200 || bytes.Contains(body, []byte("shift-period-card")) || !bytes.Contains(body, []byte("Detail / tutup shift")) || !bytes.Contains(body, []byte("Lanjutkan shift")) || !bytes.Contains(body, []byte("F6")) {
		t.Fatal("active shift page still offers a new period or lacks active actions")
	}
	status, _, body = request("POST", "/shifts", url.Values{"_csrf": {csrf}, "period": {"siang"}})
	if status != 409 || bytes.Contains(body, []byte("shift-period-card")) {
		t.Fatal("new period accepted while an earlier shift is open")
	}
	var oldStatus string
	var counted *int64
	if err := db.QueryRow("SELECT status,counted_cash FROM cashier_shifts WHERE id=1").Scan(&oldStatus, &counted); err != nil || oldStatus != "open" || counted != nil {
		t.Fatal("rejected new period changed the active shift", err)
	}
	var realCash int64
	if err := db.QueryRow("SELECT COALESCE(SUM(amount_rupiah),0) FROM parking_transactions WHERE shift_id=1 AND status='paid' AND payment_method='cash'").Scan(&realCash); err != nil {
		t.Fatal(err)
	}
	status, _, _ = request("POST", "/shifts/1/close", url.Values{"_csrf": {csrf}, "counted_cash": {fmt.Sprint(realCash)}})
	if status != 303 {
		t.Fatal("closing active shift failed")
	}
	status, _, body = request("GET", "/shifts", nil)
	if status != 200 || bytes.Count(body, []byte("shift-period-card")) != 2 || bytes.Contains(body, []byte("Lanjutkan shift")) {
		t.Fatal("period choices did not return after closure")
	}
	status, _, _ = request("POST", "/shifts", url.Values{"_csrf": {csrf}, "period": {"siang"}, "opening_cash": {"999999"}})
	if status != 303 {
		t.Fatal("afternoon selection failed after morning closure")
	}
	status, _, body = request("GET", "/parking/new", nil)
	if status != 200 || !bytes.Contains(body, []byte("Shift Siang aktif")) || !bytes.Contains(body, []byte("RECENT-12")) {
		t.Fatalf("afternoon POS failed: %d %s", status, body)
	}
	if err := db.QueryRow("SELECT opening_cash,shift_period FROM cashier_shifts WHERE cashier_id=1 AND store_id=1 AND status='open'").Scan(&opening, &period); err != nil || opening != 0 || period != "siang" {
		t.Fatal("afternoon shift used client supplied opening balance", err)
	}

}

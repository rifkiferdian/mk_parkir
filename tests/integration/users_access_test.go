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
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
	"mk_parkir_v2/internal/modules/access"
	"mk_parkir_v2/internal/modules/auth"
	"mk_parkir_v2/internal/modules/user"
)

func TestUsersAndAccessManagement(t *testing.T) {
	db := webDatabase(t)
	ctx := context.Background()
	permissions := &access.Service{DB: db}
	authentication, err := auth.NewService(db, permissions, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	secret := "test-password-unique"
	if err := authentication.Setup(ctx, "Owner", "owner", secret, secret); err != nil {
		t.Fatal(err)
	}
	token, err := authentication.Login(ctx, "owner", secret, "")
	if err != nil {
		t.Fatal(err)
	}
	owner, err := authentication.Identity(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	execSQL := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	execSQL("INSERT INTO stores(id,code,name,address) VALUES(1,'MK1','Store 1','Alamat'),(2,'MK2','Store 2','Alamat')")
	roles, err := permissions.Roles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	roleIDs := map[string]uint64{}
	for _, role := range roles {
		roleIDs[role.Name] = role.ID
	}
	catalogue, err := permissions.Permissions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	permissionIDs := map[string]uint64{}
	for _, permission := range catalogue {
		permissionIDs[permission.Name] = permission.ID
	}
	repository := &user.Repository{DB: db}
	users := &user.Service{Repository: repository, Access: permissions}
	makeInput := func(name, username string, sid, rid uint64) user.Input {
		return user.Input{Name: name, Username: username, Password: "testpw", Confirmation: "testpw", Status: "1", StoreID: sid, RoleID: rid}
	}
	cashierID, err := users.Save(ctx, owner, 0, makeInput("Cashier", "cashier", 1, roleIDs["kasir"]))
	if err != nil {
		t.Fatal(err)
	}
	var hash string
	if err := db.QueryRow("SELECT password_hash FROM users WHERE id=?", cashierID).Scan(&hash); err != nil || hash == "testpw" || bcrypt.CompareHashAndPassword([]byte(hash), []byte("testpw")) != nil {
		t.Fatal("password not hashed")
	}
	if _, err := users.Save(ctx, owner, 0, makeInput("Duplicate", "CASHIER", 1, roleIDs["kasir"])); err == nil {
		t.Fatal("duplicate username accepted")
	}
	var before int
	db.QueryRow("SELECT COUNT(*) FROM users").Scan(&before)
	if _, err := users.Save(ctx, owner, 0, makeInput("Invalid", "invalid-role", 1, roleIDs["superadmin"])); err == nil {
		t.Fatal("global role assigned as store role")
	}
	var after int
	db.QueryRow("SELECT COUNT(*) FROM users").Scan(&after)
	if before != after {
		t.Fatal("failed creation was not rolled back")
	}
	cashToken, err := authentication.Login(ctx, "cashier", "testpw", "")
	if err != nil {
		t.Fatal(err)
	}
	person, err := repository.Get(ctx, owner, cashierID)
	if err != nil {
		t.Fatal(err)
	}
	stale := person.Version()
	if err := users.SaveAssignment(ctx, owner, cashierID, user.Assignment{StoreID: 2, Status: "1", RoleIDs: []uint64{roleIDs["spv"]}, PermissionIDs: []uint64{permissionIDs["parkingrates.manage"]}, Version: person.Version()}, true); err != nil {
		t.Fatal(err)
	}
	if err := users.SaveAssignment(ctx, owner, cashierID, user.Assignment{StoreID: 2, Status: "1", Version: stale}, false); !errors.Is(err, access.ErrConflict) {
		t.Fatal("stale assignment accepted")
	}
	cash, err := authentication.Identity(ctx, cashToken)
	if err != nil {
		t.Fatal(err)
	}
	if len(cash.Stores) != 2 || !cash.Can("parking.pay") || cash.Can("reports.view") {
		t.Fatal("MK1 scope incorrect")
	}
	if err := authentication.SwitchStore(ctx, cash, 2); err != nil {
		t.Fatal(err)
	}
	cash, err = authentication.Identity(ctx, cashToken)
	if err != nil {
		t.Fatal(err)
	}
	if !cash.Can("reports.view") || !cash.Can("parkingrates.manage") {
		t.Fatal("MK2 role and direct permission missing")
	}
	customID, err := permissions.SavePermission(ctx, owner, 0, access.PermissionInput{Name: "reports.export", Description: "Export laporan"})
	if err != nil {
		t.Fatal(err)
	}
	roleID, err := permissions.SaveRole(ctx, owner, 0, access.RoleInput{Name: "auditor", Description: "Role audit", PermissionIDs: []uint64{permissionIDs["dashboard.view"], customID}})
	if err != nil {
		t.Fatal(err)
	}
	initialPermissions, _ := permissions.Permissions(ctx)
	for _, p := range initialPermissions {
		if p.ID == customID {
			if err := permissions.DeletePermission(ctx, owner, p.ID, p.Version()); err == nil {
				t.Fatal("permission referenced by role was deleted")
			}
		}
	}
	person, _ = repository.Get(ctx, owner, cashierID)
	if err := users.SaveAssignment(ctx, owner, cashierID, user.Assignment{StoreID: 2, Status: "1", RoleIDs: []uint64{roleID}, Version: person.Version()}, false); err != nil {
		t.Fatal(err)
	}
	cash, err = authentication.Identity(ctx, cashToken)
	if err != nil {
		t.Fatal(err)
	}
	if !cash.Can("reports.export") || cash.Can("reports.view") || cash.Can("parkingrates.manage") {
		t.Fatal("role reassignment retained removed permissions")
	}
	currentPermissions, _ := permissions.Permissions(ctx)
	for _, p := range currentPermissions {
		if p.ID == customID {
			if _, err := permissions.SavePermission(ctx, owner, p.ID, access.PermissionInput{Name: p.Name, Description: "Ekspor laporan diperbarui", Version: p.Version()}); err != nil {
				t.Fatal(err)
			}
			if _, err := permissions.SavePermission(ctx, owner, p.ID, access.PermissionInput{Name: p.Name, Description: "Data lama", Version: p.Version()}); !errors.Is(err, access.ErrConflict) {
				t.Fatal("stale permission edit accepted")
			}
		}
	}
	roles, _ = permissions.Roles(ctx)
	var auditor access.Role
	var kasir access.Role
	for _, role := range roles {
		if role.ID == roleID {
			auditor = role
		}
		if role.Name == "kasir" {
			kasir = role
		}
	}
	if _, err := permissions.SaveRole(ctx, owner, roleID, access.RoleInput{Name: "auditor", Description: "Tanpa export", PermissionIDs: []uint64{permissionIDs["dashboard.view"]}, Version: auditor.Version()}); err != nil {
		t.Fatal(err)
	}
	cash, err = authentication.Identity(ctx, cashToken)
	if err != nil || cash.Can("reports.export") {
		t.Fatal("role permission changes did not apply to live session")
	}
	if err := permissions.DeleteRole(ctx, owner, roleID, auditor.Version()); err == nil {
		t.Fatal("assigned role deleted")
	}
	person, _ = repository.Get(ctx, owner, cashierID)
	if err := users.SaveAssignment(ctx, owner, cashierID, user.Assignment{StoreID: 2, Status: "1", RoleIDs: []uint64{roleIDs["superadmin"]}, Version: person.Version()}, false); err == nil {
		t.Fatal("superadmin role injected into membership")
	}
	if err := users.SaveAssignment(ctx, owner, cashierID, user.Assignment{StoreID: 2, Status: "1", PermissionIDs: []uint64{999999}, Version: person.Version()}, false); err == nil {
		t.Fatal("unknown direct permission accepted")
	}
	if err := users.AssignmentStatus(ctx, owner, cashierID, 2, false, person.Version()); err != nil {
		t.Fatal(err)
	}
	cash, err = authentication.Identity(ctx, cashToken)
	if err != nil || len(cash.Stores) != 1 || cash.Store.ID != 1 {
		t.Fatal("inactive membership retained access")
	}
	person, _ = repository.Get(ctx, owner, cashierID)
	if err := users.AssignmentStatus(ctx, owner, cashierID, 2, true, person.Version()); err != nil {
		t.Fatal(err)
	}
	adminID, err := users.Save(ctx, owner, 0, makeInput("Admin MK1", "admin1", 1, roleIDs["admin"]))
	if err != nil {
		t.Fatal(err)
	}
	adminToken, err := authentication.Login(ctx, "admin1", "testpw", "")
	if err != nil {
		t.Fatal(err)
	}
	admin, err := authentication.Identity(ctx, adminToken)
	if err != nil {
		t.Fatal(err)
	}
	if admin.User.ID != adminID || !admin.Can("users.manage") {
		t.Fatal("admin assignment failed")
	}
	simpleID, err := users.Save(ctx, owner, 0, makeInput("Single Cashier", "simple", 1, roleIDs["kasir"]))
	if err != nil {
		t.Fatal(err)
	}
	otherID, err := users.Save(ctx, owner, 0, makeInput("Other Store", "other", 2, roleIDs["kasir"]))
	if err != nil {
		t.Fatal(err)
	}
	simple, err := repository.Get(ctx, admin, simpleID)
	if err != nil || !simple.Editable {
		t.Fatal("admin cannot manage single-store cashier")
	}
	edit := user.Input{Name: "Edited Cashier", Username: "simple", Status: "1", Password: "newpass", Confirmation: "newpass", Version: simple.Version()}
	simpleToken, err := authentication.Login(ctx, "simple", "testpw", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := users.Save(ctx, admin, simpleID, edit); err != nil {
		t.Fatal(err)
	}
	if _, err := authentication.Identity(ctx, simpleToken); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("password change did not revoke session")
	}
	if _, err := authentication.Login(ctx, "simple", "testpw", ""); !errors.Is(err, auth.ErrCredentials) {
		t.Fatal("old password still works")
	}
	simpleToken, err = authentication.Login(ctx, "simple", "newpass", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := users.Save(ctx, admin, simpleID, edit); !errors.Is(err, access.ErrConflict) {
		t.Fatal("stale profile edit accepted")
	}
	shared, err := repository.Get(ctx, admin, cashierID)
	if err != nil || shared.Editable {
		t.Fatal("shared account editable by store admin")
	}
	if _, err := users.Save(ctx, admin, cashierID, user.Input{Name: shared.Name, Username: shared.Username, Status: "1", Version: shared.Version()}); !errors.Is(err, access.ErrNotFound) {
		t.Fatal("admin edited shared account")
	}
	if _, err := repository.Get(ctx, admin, otherID); !errors.Is(err, access.ErrNotFound) {
		t.Fatal("admin read account in another store")
	}
	list, err := repository.List(ctx, admin, user.Filter{Page: 1})
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range list.Items {
		if item.Superadmin || strings.Contains(item.StoreCodes, "MK2") {
			t.Fatal("list leaked global/cross-store metadata")
		}
	}
	if filtered, err := repository.List(ctx, admin, user.Filter{Page: 1, StoreID: 2}); err != nil || filtered.Matched != list.Matched {
		t.Fatal("store-local list accepted a cross-store filter")
	}
	if _, err := users.Save(ctx, admin, 0, makeInput("Escalation", "escalation", 1, roleIDs["admin"])); !errors.Is(err, access.ErrForbidden) {
		t.Fatal("admin assigned role during user creation")
	}
	escalated := makeInput("Escalation", "escalation", 1, 0)
	escalated.Superadmin = true
	if _, err := users.Save(ctx, admin, 0, escalated); !errors.Is(err, access.ErrForbidden) {
		t.Fatal("admin created superadmin")
	}
	pendingID, err := users.Save(ctx, admin, 0, makeInput("Pending", "pending", 1, 0))
	if err != nil {
		t.Fatal(err)
	}
	var assigned int
	db.QueryRow(`SELECT COUNT(*) FROM store_users su JOIN store_user_roles ur ON ur.store_user_id=su.id WHERE su.user_id=?`, pendingID).Scan(&assigned)
	if assigned != 0 {
		t.Fatal("admin silently assigned privileges")
	}
	limitedRole, err := permissions.SaveRole(ctx, owner, 0, access.RoleInput{Name: "profile_only", PermissionIDs: []uint64{permissionIDs["users.manage"]}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := users.Save(ctx, owner, 0, makeInput("Limited manager", "limited", 1, limitedRole)); err != nil {
		t.Fatal(err)
	}
	limitedToken, err := authentication.Login(ctx, "limited", "testpw", "")
	if err != nil {
		t.Fatal(err)
	}
	limited, err := authentication.Identity(ctx, limitedToken)
	if err != nil {
		t.Fatal(err)
	}
	simple, _ = repository.Get(ctx, owner, simpleID)
	if _, err := users.Save(ctx, limited, simpleID, user.Input{Name: simple.Name, Username: simple.Username, Status: "1", Password: "stolen", Confirmation: "stolen", Version: simple.Version()}); !errors.Is(err, access.ErrNotFound) {
		t.Fatal("users.manage alone reset an account with additional permissions")
	}
	// Seluruh otorisasi di dalam transaksi harus memakai koneksi yang sama.
	db.SetMaxOpenConns(1)
	bounded, cancel := context.WithTimeout(ctx, 3*time.Second)
	_, err = users.Save(bounded, admin, 0, makeInput("One connection", "single-connection", 1, 0))
	cancel()
	db.SetMaxOpenConns(15)
	if err != nil {
		t.Fatalf("administrative transaction required an extra connection: %v", err)
	}
	originalOwner, _ := repository.Get(ctx, owner, owner.User.ID)
	if _, err := users.Save(ctx, owner, owner.User.ID, user.Input{Name: "Owner", Username: "owner", Status: "0", Superadmin: true, Version: originalOwner.Version()}); err == nil {
		t.Fatal("self deactivation allowed")
	}
	if _, err := users.Save(ctx, owner, owner.User.ID, user.Input{Name: "Owner", Username: "owner", Status: "1", Superadmin: false, Version: originalOwner.Version()}); err == nil {
		t.Fatal("self global demotion allowed")
	}
	second := makeInput("Owner Two", "owner2", 0, 0)
	second.Superadmin = true
	secondID, err := users.Save(ctx, owner, 0, second)
	if err != nil {
		t.Fatal(err)
	}
	secondToken, err := authentication.Login(ctx, "owner2", "testpw", "")
	if err != nil {
		t.Fatal(err)
	}
	staleOwner, err := authentication.Identity(ctx, secondToken)
	if err != nil {
		t.Fatal(err)
	}
	secondUser, _ := repository.Get(ctx, owner, secondID)
	if _, err := users.Save(ctx, owner, secondID, user.Input{Name: secondUser.Name, Username: secondUser.Username, Status: "1", Superadmin: false, Version: secondUser.Version()}); err != nil {
		t.Fatal(err)
	}
	if _, err := permissions.SaveRole(ctx, staleOwner, 0, access.RoleInput{Name: "unauthorized"}); !errors.Is(err, access.ErrForbidden) {
		t.Fatal("revoked superadmin identity could still mutate access")
	}
	if _, err := users.Save(ctx, staleOwner, 0, makeInput("Unauthorized", "unauthorized", 0, 0)); !errors.Is(err, access.ErrForbidden) {
		t.Fatal("revoked superadmin identity could still create user")
	}
	if _, err := permissions.SaveRole(ctx, admin, 0, access.RoleInput{Name: "unauthorized"}); !errors.Is(err, access.ErrForbidden) {
		t.Fatal("admin created global role")
	}
	if _, err := permissions.SaveRole(ctx, owner, kasir.ID, access.RoleInput{Name: "renamed", Version: kasir.Version()}); err == nil {
		t.Fatal("builtin role renamed")
	}
	if err := permissions.DeleteRole(ctx, owner, roleIDs["kasir"], kasir.Version()); err == nil {
		t.Fatal("builtin role deleted")
	}
	catalogue, _ = permissions.Permissions(ctx)
	var builtin access.Permission
	var custom access.Permission
	for _, p := range catalogue {
		if p.Name == "dashboard.view" {
			builtin = p
		}
		if p.ID == customID {
			custom = p
		}
	}
	if _, err := permissions.SavePermission(ctx, owner, builtin.ID, access.PermissionInput{Name: "dashboard.changed", Version: builtin.Version()}); err == nil {
		t.Fatal("builtin permission renamed")
	}
	if err := permissions.DeletePermission(ctx, owner, builtin.ID, builtin.Version()); err == nil {
		t.Fatal("builtin permission deleted")
	}
	if err := permissions.DeletePermission(ctx, owner, customID, custom.Version()); err != nil {
		t.Fatal("unused permission could not be deleted", err)
	}
	unused, err := permissions.SaveRole(ctx, owner, 0, access.RoleInput{Name: "unused_role"})
	if err != nil {
		t.Fatal(err)
	}
	roles, _ = permissions.Roles(ctx)
	for _, r := range roles {
		if r.ID == unused {
			if err := permissions.DeleteRole(ctx, owner, unused, r.Version()); err != nil {
				t.Fatal(err)
			}
		}
	}
	simple, _ = repository.Get(ctx, owner, simpleID)
	if _, err := users.Save(ctx, owner, simpleID, user.Input{Name: simple.Name, Username: simple.Username, Status: "0", Version: simple.Version()}); err != nil {
		t.Fatal(err)
	}
	if _, err := authentication.Identity(ctx, simpleToken); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("disabled account session retained")
	}
	var metadata string
	rows, err := db.Query(`SELECT metadata FROM audit_logs WHERE action LIKE 'users.%'`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		if err := rows.Scan(&metadata); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(metadata, "testpw") || strings.Contains(metadata, "newpass") || strings.Contains(metadata, "$2") {
			t.Fatal("audit leaked password/hash")
		}
	}
	rows.Close()
	// Verifikasi route dan CSRF selain pemeriksaan di service.
	adminUser, _ := repository.Get(ctx, owner, adminID)
	if err := users.SaveAssignment(ctx, owner, adminID, user.Assignment{StoreID: 1, Status: "1", RoleIDs: []uint64{roleIDs["admin"]}, PermissionIDs: []uint64{permissionIDs["access.manage"]}, Version: adminUser.Version()}, false); err != nil {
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
		req, _ := http.NewRequest(method, server.URL+path, body)
		if values != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(data)
	}
	for _, path := range []string{"/users", "/users/new", "/access", "/access/permissions", "/access/roles/new", fmt.Sprintf("/users/%d/access", cashierID), fmt.Sprintf("/users/%d/access/2/edit", cashierID)} {
		if status, body := request("GET", path, nil); status != 200 {
			t.Fatalf("page %s: %d %s", path, status, body)
		}
	}
	status, body := request("GET", "/access/roles/new", nil)
	if status != 200 || !strings.Contains(body, "parking.pay") {
		t.Fatal("permission matrix not rendered")
	}
	csrf := csrfPattern.FindStringSubmatch(body)[1]
	if status, body := request("POST", "/access/roles", url.Values{"_csrf": {csrf}, "name": {"admin"}}); status != 422 || strings.Contains(body, `name="name" value="admin" minlength="2" maxlength="100" placeholder="Contoh: kepala_kasir" required readonly`) {
		t.Fatal("duplicate role form locked name input")
	}
	if status, _ := request("POST", "/access/roles", url.Values{"name": {"withoutcsrf"}}); status != 403 {
		t.Fatal("role mutation without CSRF accepted")
	}
	jar.SetCookies(base, []*http.Cookie{{Name: "test_session", Value: adminToken}})
	if status, body := request("GET", "/users", nil); status != 200 || strings.Contains(body, `href="/access"`) {
		t.Fatal("store-local access.manage exposed global management navigation")
	}
	if status, _ := request("GET", "/access", nil); status != 403 {
		t.Fatal("admin could open global access management")
	}
	if status, _ := request("POST", fmt.Sprintf("/users/%d/access", simpleID), url.Values{"_csrf": {csrf}, "store_id": {"2"}, "is_active": {"1"}}); status != 403 {
		t.Fatal("admin assigned cross-store access through HTTP")
	}
	if status, _ := request("GET", fmt.Sprintf("/users/%d/edit", otherID), nil); status != 404 {
		t.Fatal("admin opened cross-store profile")
	}
	if status, _ := request("GET", fmt.Sprintf("/users/%d/edit", cashierID), nil); status != 404 {
		t.Fatal("admin opened shared-account edit")
	}
}

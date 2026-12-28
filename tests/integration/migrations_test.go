package integration

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
	"github.com/golang-migrate/migrate/v4"
	migratemysql "github.com/golang-migrate/migrate/v4/database/mysql"
	"github.com/golang-migrate/migrate/v4/source/iofs"

	projectdb "mk_parkir_v2/database"
)

// MYSQL_TEST_DSN menunjuk server test, misalnya user:password@tcp(127.0.0.1:3306)/.
// Test membuat dan menghapus database unik sendiri; membutuhkan izin CREATE/DROP DATABASE.
func TestMigrationsMariaDB(t *testing.T) {
	dsn := os.Getenv("MYSQL_TEST_DSN")
	if dsn == "" {
		t.Skip("MYSQL_TEST_DSN belum diatur; integrasi membutuhkan MariaDB test")
	}
	cfg, err := mysqldriver.ParseDSN(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.DBName = ""
	cfg.MultiStatements = true
	cfg.ParseTime = true
	cfg.Timeout = 10 * time.Second
	cfg.Params = map[string]string{"charset": "utf8mb4", "time_zone": "'+00:00'"}
	admin, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	name := fmt.Sprintf("mk_parkir_migration_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec("CREATE DATABASE `" + name + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci"); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := admin.Exec("DROP DATABASE `" + name + "`"); err != nil {
			t.Error(err)
		}
	}()
	cfg.DBName = name
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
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
	defer m.Close()
	if err := m.Up(); err != nil {
		t.Fatal(err)
	}
	if err := m.Up(); !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("up ulang: %v", err)
	}
	for table, expected := range map[string]int{"roles": 4, "permissions": 15, "role_permissions": 43} {
		var count int
		if err := db.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != expected {
			t.Fatalf("%s: got %d want %d", table, count, expected)
		}
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	rejected := func(query string, number uint16) {
		t.Helper()
		_, err := db.Exec(query)
		var dbErr *mysqldriver.MySQLError
		if !errors.As(err, &dbErr) || dbErr.Number != number {
			t.Fatalf("expected MariaDB error %d, got %v", number, err)
		}
	}
	exec("INSERT INTO stores(id,code,name,address) VALUES (1,'MK1','Store 1','Alamat'),(2,'MK2','Store 2','Alamat')")
	exec("INSERT INTO users(id,name,username,password_hash) VALUES(1,'Kasir','kasir','test-hash')")
	exec("INSERT INTO parking_rates(id,store_id,name,amount_rupiah) VALUES(1,1,'Motor',2000),(2,2,'Motor',3000)")
	rejected("INSERT INTO parking_rates(store_id,name,amount_rupiah) VALUES(1,'Negatif',-1)", 4025)
	transaction := `INSERT INTO parking_transactions (
        store_id,cashier_id,parking_rate_id,receipt_number,idempotency_key,amount_rupiah,paid_at,
        store_code_snapshot,store_name_snapshot,store_address_snapshot,store_timezone_snapshot,
        cashier_name_snapshot,parking_rate_name_snapshot
    ) VALUES (1,1,?,?,?,2000,UTC_TIMESTAMP(6),'MK1','Store 1','Alamat','Asia/Jakarta','Kasir','Motor')`
	exec(transaction, 1, "MK1-001", "request-001")
	for _, tc := range []struct {
		rate         int
		receipt, key string
		code         uint16
	}{
		{1, "MK1-001", "request-002", 1062},
		{1, "MK1-002", "request-001", 1062},
		{2, "MK1-002", "request-002", 1452},
	} {
		_, err := db.Exec(transaction, tc.rate, tc.receipt, tc.key)
		var dbErr *mysqldriver.MySQLError
		if !errors.As(err, &dbErr) || dbErr.Number != tc.code {
			t.Fatalf("constraint: got %v, want %d", err, tc.code)
		}
	}
	exec("UPDATE parking_rates SET name='Motor baru', amount_rupiah=5000 WHERE id=1")
	var amount int64
	var snapshot string
	if err := db.QueryRow("SELECT amount_rupiah,parking_rate_name_snapshot FROM parking_transactions WHERE id=1").Scan(&amount, &snapshot); err != nil {
		t.Fatal(err)
	}
	if amount != 2000 || snapshot != "Motor" {
		t.Fatal("snapshot struk berubah")
	}
	rejected("DELETE FROM parking_rates WHERE id=1", 1451)
	if err := m.Steps(-1); err != nil {
		t.Fatal(err)
	}
	if err := m.Up(); err != nil {
		t.Fatal(err)
	}
	if err := m.Down(); err != nil {
		t.Fatal(err)
	}
	var tables int
	if err := db.QueryRow("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=? AND table_name <> 'schema_migrations'", name).Scan(&tables); err != nil {
		t.Fatal(err)
	}
	if tables != 0 {
		t.Fatalf("rollback menyisakan %d tabel", tables)
	}
	if err := m.Up(); err != nil {
		t.Fatalf("migrasi ulang setelah rollback: %v", err)
	}
}

package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"strconv"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
	"github.com/golang-migrate/migrate/v4"
	migratemysql "github.com/golang-migrate/migrate/v4/database/mysql"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/joho/godotenv"

	projectdb "mk_parkir_v2/database"
)

func main() {
	log.SetFlags(0)
	if err := run(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func run(args []string) (result error) {
	if len(args) == 1 && (args[0] == "help" || args[0] == "--help") {
		fmt.Println("Penggunaan: go run ./cmd/migrate up | down [jumlah] | version")
		fmt.Println("down membatalkan 1 migrasi secara default dan dapat menghapus data.")
		return nil
	}
	command, steps, err := parseArgs(args)
	if err != nil {
		return err
	}
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("membaca .env: %w", err)
	}
	cfg, err := connectionConfig()
	if err != nil {
		return err
	}
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		return fmt.Errorf("membuka koneksi database: %w", err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("koneksi MariaDB gagal; periksa DB_* dan pastikan database sudah dibuat: %w", err)
	}
	driver, err := migratemysql.WithInstance(db, &migratemysql.Config{})
	if err != nil {
		return fmt.Errorf("menyiapkan driver migrasi: %w", err)
	}
	source, err := iofs.New(projectdb.Migrations, "migrations")
	if err != nil {
		return fmt.Errorf("membaca migrasi: %w", err)
	}
	m, err := migrate.NewWithInstance("iofs", source, "mysql", driver)
	if err != nil {
		source.Close()
		driver.Close()
		return fmt.Errorf("menyiapkan migrasi: %w", err)
	}
	defer func() {
		sourceErr, databaseErr := m.Close()
		result = errors.Join(result, sourceErr, databaseErr)
	}()
	m.LockTimeout = 15 * time.Second
	switch command {
	case "up":
		err = m.Up()
	case "down":
		err = m.Steps(-steps)
	case "version":
		return printVersion(m)
	}
	if errors.Is(err, migrate.ErrNoChange) {
		fmt.Println("Tidak ada perubahan migrasi.")
		return nil
	}
	if err != nil {
		return fmt.Errorf("migrasi gagal (periksa status version sebelum mencoba ulang): %w", err)
	}
	return printVersion(m)
}

func parseArgs(args []string) (string, int, error) {
	usage := errors.New("penggunaan: go run ./cmd/migrate up | down [jumlah] | version")
	if len(args) == 0 {
		return "", 0, usage
	}
	switch args[0] {
	case "up", "version":
		if len(args) == 1 {
			return args[0], 0, nil
		}
	case "down":
		if len(args) == 1 {
			return "down", 1, nil
		}
		if len(args) == 2 {
			n, err := strconv.Atoi(args[1])
			if err == nil && n > 0 {
				return "down", n, nil
			}
		}
	}
	return "", 0, usage
}

func connectionConfig() (*mysqldriver.Config, error) {
	if os.Getenv("DB_NAME") == "" || os.Getenv("DB_USER") == "" {
		return nil, errors.New("DB_NAME dan DB_USER wajib diisi di .env atau environment")
	}
	host := envOr("DB_HOST", "127.0.0.1")
	port := envOr("DB_PORT", "3306")
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return nil, errors.New("DB_PORT harus antara 1 dan 65535")
	}
	cfg := mysqldriver.NewConfig()
	cfg.User = os.Getenv("DB_USER")
	cfg.Passwd = os.Getenv("DB_PASSWORD")
	cfg.Net = "tcp"
	cfg.Addr = net.JoinHostPort(host, port)
	cfg.DBName = os.Getenv("DB_NAME")
	cfg.ParseTime = true
	cfg.Loc = time.UTC
	// Hanya koneksi migrasi yang memerlukan banyak statement dalam satu file.
	cfg.MultiStatements = true
	cfg.Timeout = 10 * time.Second
	cfg.ReadTimeout = 5 * time.Minute
	cfg.WriteTimeout = 30 * time.Second
	cfg.Params = map[string]string{"charset": "utf8mb4", "time_zone": "'+00:00'"}
	return cfg, nil
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func printVersion(m *migrate.Migrate) error {
	version, dirty, err := m.Version()
	if errors.Is(err, migrate.ErrNilVersion) {
		fmt.Println("Belum ada migrasi yang diterapkan.")
		return nil
	}
	if err != nil {
		return err
	}
	fmt.Printf("Versi migrasi: %d, dirty: %t\n", version, dirty)
	return nil
}

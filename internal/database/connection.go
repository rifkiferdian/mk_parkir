package database

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"time"

	"github.com/go-sql-driver/mysql"
	"mk_parkir_v2/internal/config"
)

func Open(ctx context.Context, cfg config.Config) (*sql.DB, error) {
	options := mysql.NewConfig()
	options.User, options.Passwd, options.DBName = cfg.DBUser, cfg.DBPassword, cfg.DBName
	options.Net, options.Addr = "tcp", net.JoinHostPort(cfg.DBHost, cfg.DBPort)
	options.ParseTime, options.Loc = true, time.UTC
	options.Timeout, options.ReadTimeout, options.WriteTimeout = 5*time.Second, 15*time.Second, 15*time.Second
	options.Params = map[string]string{"charset": "utf8mb4", "time_zone": "'+00:00'"}
	db, err := sql.Open("mysql", options.FormatDSN())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(15)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("koneksi MariaDB: %w", err)
	}
	var version int
	var dirty bool
	if err := db.QueryRowContext(ctx, "SELECT version,dirty FROM schema_migrations LIMIT 1").Scan(&version, &dirty); err != nil || dirty || version < 7 {
		db.Close()
		return nil, fmt.Errorf("database belum siap; jalankan go run ./cmd/migrate up (versi=%d, dirty=%t)", version, dirty)
	}
	return db, nil
}

package store

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
	"mk_parkir_v2/internal/modules/access"
)

var (
	ErrNotFound  = errors.New("Store tidak ditemukan atau tidak dapat Anda akses.")
	ErrForbidden = errors.New("Hanya superadmin yang dapat menambah store baru.")
	ErrConflict  = errors.New("Data store sudah berubah. Muat ulang halaman untuk melihat data terbaru sebelum menyimpan kembali.")
	codePattern  = regexp.MustCompile(`^[A-Z0-9][A-Z0-9_-]{0,31}$`)
)

type Service struct{ Repository *Repository }

func Normalize(input Input) Input {
	input.Code = strings.ToUpper(strings.TrimSpace(input.Code))
	input.Name = strings.TrimSpace(input.Name)
	input.Address = strings.TrimSpace(input.Address)
	input.Timezone = strings.TrimSpace(input.Timezone)
	input.ReceiptFooter = strings.TrimSpace(input.ReceiptFooter)
	return input
}

func Validate(input Input) FieldErrors {
	fields := FieldErrors{}
	if !codePattern.MatchString(input.Code) {
		fields["code"] = "Kode 1–32 karakter; gunakan huruf, angka, garis bawah, atau tanda minus. Awali dengan huruf/angka."
	}
	if input.Name == "" || utf8.RuneCountInString(input.Name) > 150 {
		fields["name"] = "Nama store wajib diisi, maksimal 150 karakter."
	}
	if input.Address == "" || utf8.RuneCountInString(input.Address) > 2000 {
		fields["address"] = "Alamat wajib diisi, maksimal 2.000 karakter."
	}
	validZone := false
	for _, zone := range Zones {
		if input.Timezone == zone.Value {
			validZone = true
			break
		}
	}
	if !validZone {
		fields["timezone"] = "Pilih zona waktu WIB, WITA, atau WIT."
	}
	if utf8.RuneCountInString(input.ReceiptFooter) > 500 {
		fields["receipt_footer"] = "Footer struk maksimal 500 karakter."
	}
	if input.Status != "1" && input.Status != "0" {
		fields["is_active"] = "Pilih status store yang valid."
	}
	return fields
}

func duplicate(err error) error {
	var dbErr *mysql.MySQLError
	if errors.As(err, &dbErr) && dbErr.Number == 1062 {
		return FieldErrors{"code": "Kode store sudah digunakan. Pilih kode lain."}
	}
	return err
}

func (s *Service) Create(ctx context.Context, identity *access.Identity, input Input) (uint64, error) {
	if !identity.Superadmin {
		return 0, ErrForbidden
	}
	input = Normalize(input)
	if fields := Validate(input); len(fields) > 0 {
		return 0, fields
	}
	tx, err := s.Repository.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `INSERT INTO stores(code,name,address,timezone,receipt_footer,is_active) VALUES(?,?,?,?,?,?)`, input.Code, input.Name, input.Address, input.Timezone, input.ReceiptFooter, input.Status == "1")
	if err != nil {
		return 0, duplicate(err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}
	after, err := scanStore(tx.QueryRowContext(ctx, `SELECT `+columns+` FROM stores s WHERE s.id=?`, id))
	if err != nil {
		return 0, err
	}
	if err := writeAudit(ctx, tx, identity.User.ID, "stores.created", nil, after); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return uint64(id), nil
}

func (s *Service) Update(ctx context.Context, identity *access.Identity, id uint64, input Input) error {
	input = Normalize(input)
	if fields := Validate(input); len(fields) > 0 {
		return fields
	}
	tx, err := s.Repository.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	before, err := s.Repository.locked(ctx, tx, identity, id)
	if err != nil {
		return err
	}
	if input.Version != before.Version() {
		return ErrConflict
	}
	// Pastikan versi selalu bertambah, termasuk pada jam sistem yang mundur.
	now := time.Now().UTC().Truncate(time.Microsecond)
	if !now.After(before.UpdatedAt) {
		now = before.UpdatedAt.Add(time.Microsecond)
	}
	_, err = tx.ExecContext(ctx, `UPDATE stores SET code=?,name=?,address=?,timezone=?,receipt_footer=?,is_active=?,updated_at=? WHERE id=?`, input.Code, input.Name, input.Address, input.Timezone, input.ReceiptFooter, input.Status == "1", now, id)
	if err != nil {
		return duplicate(err)
	}
	if input.Status == "0" {
		if _, err := tx.ExecContext(ctx, `UPDATE sessions SET active_store_id=NULL WHERE active_store_id=?`, id); err != nil {
			return err
		}
	}
	after, err := scanStore(tx.QueryRowContext(ctx, `SELECT `+columns+` FROM stores s WHERE s.id=?`, id))
	if err != nil {
		return err
	}
	if err := writeAudit(ctx, tx, identity.User.ID, "stores.updated", &before, after); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) SetStatus(ctx context.Context, identity *access.Identity, id uint64, active bool, version int64) error {
	tx, err := s.Repository.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	before, err := s.Repository.locked(ctx, tx, identity, id)
	if err != nil {
		return err
	}
	if before.Active == active {
		return nil
	}
	if version != before.Version() {
		return ErrConflict
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	if !now.After(before.UpdatedAt) {
		now = before.UpdatedAt.Add(time.Microsecond)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE stores SET is_active=?,updated_at=? WHERE id=?`, active, now, id); err != nil {
		return err
	}
	if !active {
		if _, err := tx.ExecContext(ctx, `UPDATE sessions SET active_store_id=NULL WHERE active_store_id=?`, id); err != nil {
			return err
		}
	}
	after := before
	after.Active = active
	after.UpdatedAt = now
	action := "stores.deactivated"
	if active {
		action = "stores.activated"
	}
	if err := writeAudit(ctx, tx, identity.User.ID, action, &before, after); err != nil {
		return err
	}
	return tx.Commit()
}

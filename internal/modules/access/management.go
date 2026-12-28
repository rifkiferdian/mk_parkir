package access

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"time"
)

var ErrForbidden = errors.New("Pengaturan hak akses hanya dapat dilakukan oleh superadmin.")
var ErrNotFound = errors.New("Data tidak ditemukan atau tidak dapat diakses.")
var ErrConflict = errors.New("Data telah berubah. Muat ulang halaman sebelum menyimpan kembali.")

type FieldErrors map[string]string

func (e FieldErrors) Error() string { return "Periksa kembali data formulir." }

// Urutan lock yang sama digunakan seluruh perubahan akun dan hak akses.
func LockAdministration(ctx context.Context, tx *sql.Tx) (uint64, error) {
	var id uint64
	err := tx.QueryRowContext(ctx, `SELECT id FROM roles WHERE name='superadmin' FOR UPDATE`).Scan(&id)
	return id, err
}
func RequireSuperadmin(ctx context.Context, tx *sql.Tx, actor *Identity) error {
	if actor == nil || !actor.Superadmin {
		return ErrForbidden
	}
	var allowed bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM users u JOIN user_global_roles ug ON ug.user_id=u.id JOIN roles r ON r.id=ug.role_id WHERE u.id=? AND u.is_active=1 AND r.name='superadmin')`, actor.User.ID).Scan(&allowed); err != nil {
		return err
	}
	if !allowed {
		return ErrForbidden
	}
	return nil
}
func Audit(ctx context.Context, tx *sql.Tx, actorID uint64, storeID any, action, entity string, entityID uint64, metadata any) error {
	data, err := json.Marshal(metadata)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO audit_logs(store_id,actor_id,action,entity_type,entity_id,metadata) VALUES(?,?,?,?,?,?)`, storeID, actorID, action, entity, entityID, string(data))
	return err
}
func NextVersion(before time.Time) time.Time {
	now := time.Now().UTC().Truncate(time.Microsecond)
	if !now.After(before) {
		return before.Add(time.Microsecond)
	}
	return now
}

func FormIDs(values []string) []uint64 {
	result := []uint64{}
	for _, value := range values {
		id, err := strconv.ParseUint(value, 10, 64)
		if err != nil || id == 0 {
			return []uint64{0}
		}
		result = append(result, id)
	}
	return result
}

package user

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
	"golang.org/x/crypto/bcrypt"
	"mk_parkir_v2/internal/modules/access"
)

type Service struct {
	Repository *Repository
	Access     *access.Service
}

var usernamePattern = regexp.MustCompile(`^[a-zA-Z0-9_.-]{3,50}$`)

func Validate(input Input, creating bool) access.FieldErrors {
	fields := access.FieldErrors{}
	if strings.TrimSpace(input.Name) == "" || utf8.RuneCountInString(input.Name) > 150 {
		fields["name"] = "Nama wajib diisi, maksimal 150 karakter."
	}
	if !usernamePattern.MatchString(input.Username) {
		fields["username"] = "Username 3–50 karakter: huruf, angka, titik, garis bawah, atau minus."
	}
	if creating || input.Password != "" || input.Confirmation != "" {
		if utf8.RuneCountInString(input.Password) < 6 || len(input.Password) > 72 {
			fields["password"] = "Kata sandi minimal 6 karakter dan maksimal 72 byte."
		}
		if input.Password != input.Confirmation {
			fields["confirmation"] = "Konfirmasi kata sandi belum sama."
		}
	}
	if input.Status != "0" && input.Status != "1" {
		fields["is_active"] = "Status pengguna tidak valid."
	}
	return fields
}
func duplicateUser(err error) error {
	var dbErr *mysql.MySQLError
	if errors.As(err, &dbErr) && dbErr.Number == 1062 {
		return access.FieldErrors{"username": "Username sudah digunakan oleh akun lain."}
	}
	return err
}
func (s *Service) authorize(ctx context.Context, tx *sql.Tx, actor *access.Identity) (*access.Identity, error) {
	if actor.Superadmin {
		return actor, access.RequireSuperadmin(ctx, tx, actor)
	}
	if actor.Store == nil || !actor.Can("users.manage") {
		return nil, access.ErrForbidden
	}
	var memberID uint64
	err := tx.QueryRowContext(ctx, `SELECT su.id FROM store_users su JOIN stores s ON s.id=su.store_id JOIN users u ON u.id=su.user_id WHERE su.user_id=? AND su.store_id=? AND su.is_active=1 AND s.is_active=1 AND u.is_active=1`, actor.User.ID, actor.Store.ID).Scan(&memberID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, access.ErrForbidden
	}
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT p.name FROM permissions p JOIN role_permissions rp ON rp.permission_id=p.id JOIN store_user_roles ur ON ur.role_id=rp.role_id JOIN roles r ON r.id=ur.role_id WHERE ur.store_user_id=? AND r.name<>'superadmin' UNION SELECT p.name FROM permissions p JOIN store_user_permissions up ON up.permission_id=p.id WHERE up.store_user_id=?`, memberID, memberID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	live := *actor
	live.Permissions = map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		live.Permissions[name] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if !live.Can("users.manage") {
		return nil, access.ErrForbidden
	}
	return &live, nil
}
func target(ctx context.Context, tx *sql.Tx, id uint64) (User, error) {
	var item User
	err := tx.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users u WHERE u.id=? FOR UPDATE`, id).Scan(&item.ID, &item.Name, &item.Username, &item.Active, &item.UpdatedAt, &item.Superadmin)
	if errors.Is(err, sql.ErrNoRows) {
		return item, access.ErrNotFound
	}
	return item, err
}
func (s *Service) editable(ctx context.Context, tx *sql.Tx, actor *access.Identity, id uint64) error {
	if actor.Superadmin {
		return nil
	}
	where, args := scope(actor)
	args = append([]any{actor.Store.ID}, args...)
	args = append(args, id)
	var allowed bool
	err := tx.QueryRowContext(ctx, `SELECT (`+editableSQL(actor)+`) FROM users u WHERE `+where+` AND u.id=?`, args...).Scan(&allowed)
	if errors.Is(err, sql.ErrNoRows) || err == nil && !allowed {
		return access.ErrNotFound
	}
	return err
}
func (s *Service) Save(ctx context.Context, actor *access.Identity, id uint64, input Input) (uint64, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.Username = strings.TrimSpace(input.Username)
	if fields := Validate(input, id == 0); len(fields) > 0 {
		return 0, fields
	}
	if !actor.Superadmin && (input.Superadmin || input.RoleID != 0 || input.StoreID != 0 && (actor.Store == nil || input.StoreID != actor.Store.ID)) {
		return 0, access.ErrForbidden
	}
	if id > 0 && (input.StoreID != 0 || input.RoleID != 0) {
		return 0, access.FieldErrors{"store_id": "Ubah penugasan store melalui halaman Atur akses."}
	}
	var hash []byte
	var err error
	if id == 0 || input.Password != "" {
		hash, err = bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
		if err != nil {
			return 0, err
		}
	}
	tx, err := s.Repository.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	globalRole, err := access.LockAdministration(ctx, tx)
	if err != nil {
		return 0, err
	}
	actor, err = s.authorize(ctx, tx, actor)
	if err != nil {
		return 0, err
	}
	var before *User
	action := "users.created"
	if id > 0 {
		item, err := target(ctx, tx, id)
		if err != nil {
			return 0, err
		}
		if err := s.editable(ctx, tx, actor, id); err != nil {
			return 0, err
		}
		if item.Version() != input.Version {
			return 0, access.ErrConflict
		}
		if id == actor.User.ID && input.Status == "0" {
			return 0, access.FieldErrors{"is_active": "Anda tidak dapat menonaktifkan akun sendiri."}
		}
		if item.Superadmin && (!input.Superadmin || input.Status == "0") {
			if id == actor.User.ID {
				return 0, access.FieldErrors{"superadmin": "Akses superadmin akun sendiri tidak dapat dicabut."}
			}
			var count int
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(DISTINCT u.id) FROM users u JOIN user_global_roles ug ON ug.user_id=u.id WHERE ug.role_id=? AND u.is_active=1`, globalRole).Scan(&count); err != nil {
				return 0, err
			}
			if item.Active && count <= 1 {
				return 0, access.FieldErrors{"superadmin": "Minimal satu superadmin aktif harus tetap tersedia."}
			}
		}
		before = &item
		action = "users.updated"
	}
	if id == 0 {
		result, err := tx.ExecContext(ctx, `INSERT INTO users(name,username,password_hash,is_active) VALUES(?,?,?,?)`, input.Name, input.Username, hash, input.Status == "1")
		if err != nil {
			return 0, duplicateUser(err)
		}
		created, err := result.LastInsertId()
		if err != nil {
			return 0, err
		}
		id = uint64(created)
		storeID := input.StoreID
		if !actor.Superadmin {
			storeID = actor.Store.ID
		}
		if !input.Superadmin && storeID > 0 {
			var exists bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM stores WHERE id=? AND is_active=1)`, storeID).Scan(&exists); err != nil {
				return 0, err
			}
			if !exists {
				return 0, access.FieldErrors{"store_id": "Pilih store aktif yang tersedia."}
			}
			result, err := tx.ExecContext(ctx, `INSERT INTO store_users(store_id,user_id) VALUES(?,?)`, storeID, id)
			if err != nil {
				return 0, err
			}
			memberID, err := result.LastInsertId()
			if err != nil {
				return 0, err
			}
			if input.RoleID > 0 {
				var name string
				err := tx.QueryRowContext(ctx, `SELECT name FROM roles WHERE id=?`, input.RoleID).Scan(&name)
				if errors.Is(err, sql.ErrNoRows) || name == "superadmin" {
					return 0, access.FieldErrors{"role_id": "Pilih role store yang valid."}
				}
				if err != nil {
					return 0, err
				}
				if _, err := tx.ExecContext(ctx, `INSERT INTO store_user_roles(store_user_id,role_id) VALUES(?,?)`, memberID, input.RoleID); err != nil {
					return 0, err
				}
			}
		} else if input.RoleID > 0 {
			return 0, access.FieldErrors{"store_id": "Pilih store untuk penugasan role."}
		}
	} else {
		if _, err := tx.ExecContext(ctx, `UPDATE users SET name=?,username=?,is_active=?,updated_at=? WHERE id=?`, input.Name, input.Username, input.Status == "1", access.NextVersion(before.UpdatedAt), id); err != nil {
			return 0, duplicateUser(err)
		}
		if hash != nil {
			if _, err := tx.ExecContext(ctx, `UPDATE users SET password_hash=? WHERE id=?`, hash, id); err != nil {
				return 0, err
			}
		}
	}
	if actor.Superadmin {
		if input.Superadmin {
			if _, err := tx.ExecContext(ctx, `INSERT INTO user_global_roles(user_id,role_id) VALUES(?,?) ON DUPLICATE KEY UPDATE role_id=VALUES(role_id)`, id, globalRole); err != nil {
				return 0, err
			}
		} else {
			if _, err := tx.ExecContext(ctx, `DELETE FROM user_global_roles WHERE user_id=? AND role_id=?`, id, globalRole); err != nil {
				return 0, err
			}
		}
	}
	if id > 0 && (input.Status == "0" || hash != nil && before != nil || before != nil && before.Superadmin != input.Superadmin) {
		if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id=?`, id); err != nil {
			return 0, err
		}
	}
	if err := access.Audit(ctx, tx, actor.User.ID, nil, action, "users", id, map[string]any{"name": input.Name, "username": input.Username, "is_active": input.Status == "1", "superadmin": input.Superadmin, "password_changed": hash != nil, "initial_store_id": input.StoreID, "initial_role_id": input.RoleID}); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

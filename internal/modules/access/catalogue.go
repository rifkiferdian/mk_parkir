package access

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
)

type Permission struct {
	ID                       uint64
	Name, Description, Group string
	UpdatedAt                time.Time
	Roles, Users             int
	Selected, Builtin        bool
}

func (p Permission) Version() int64 { return p.UpdatedAt.UnixMicro() }

type PermissionGroup struct {
	Name  string
	Items []Permission
}
type Role struct {
	ID                        uint64
	Name, Description         string
	UpdatedAt                 time.Time
	Users                     int
	Permissions               []Permission
	Builtin, Global, Selected bool
}

func (r Role) Version() int64 { return r.UpdatedAt.UnixMicro() }

type RoleInput struct {
	Name, Description string
	PermissionIDs     []uint64
	Version           int64
}
type PermissionInput struct {
	Name, Description string
	Version           int64
}

var systemPermissions = map[string]bool{"dashboard.view": true, "parking.view": true, "parking.pay": true, "shifts.view": true, "shifts.manage": true, "shifts.approve": true, "shifts.print": true, "parking.cancel": true, "parking.refund": true, "parking.receipt.print": true, "reports.view": true, "reports.crossstore": true, "parkingrates.manage": true, "users.manage": true, "access.manage": true, "stores.manage": true}
var systemRoles = map[string]bool{"kasir": true, "spv": true, "admin": true, "superadmin": true}
var roleName = regexp.MustCompile(`^[a-z][a-z0-9_-]{1,99}$`)
var permissionName = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`)

func IsBuiltinRole(name string) bool       { return systemRoles[name] }
func IsBuiltinPermission(name string) bool { return systemPermissions[name] }

func (s *Service) RoleBuiltin(ctx context.Context, id uint64) (bool, error) {
	var name string
	err := s.DB.QueryRowContext(ctx, `SELECT name FROM roles WHERE id=?`, id).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	return systemRoles[name], err
}
func (s *Service) PermissionBuiltin(ctx context.Context, id uint64) (bool, error) {
	var name string
	err := s.DB.QueryRowContext(ctx, `SELECT name FROM permissions WHERE id=?`, id).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	return systemPermissions[name], err
}
func MarkPermissions(items []Permission, selected []uint64) []PermissionGroup {
	set := map[uint64]bool{}
	for _, id := range selected {
		set[id] = true
	}
	for n := range items {
		items[n].Selected = set[items[n].ID]
	}
	return Groups(items)
}

func Groups(items []Permission) []PermissionGroup {
	var groups []PermissionGroup
	positions := map[string]int{}
	labels := map[string]string{"dashboard": "Dashboard", "shifts": "Shift kasir", "parking": "Parkir & struk", "reports": "Laporan", "parkingrates": "Tarif parkir", "users": "Pengguna", "access": "Role & permission", "stores": "Store"}
	for _, item := range items {
		prefix := strings.SplitN(item.Name, ".", 2)[0]
		label := labels[prefix]
		if label == "" {
			label = prefix
		}
		pos, ok := positions[prefix]
		if !ok {
			pos = len(groups)
			positions[prefix] = pos
			groups = append(groups, PermissionGroup{Name: label})
		}
		item.Group = label
		groups[pos].Items = append(groups[pos].Items, item)
	}
	return groups
}
func uniqueIDs(ids []uint64) ([]uint64, error) {
	if len(ids) > 500 {
		return nil, FieldErrors{"permissions": "Pilihan terlalu banyak."}
	}
	result := []uint64{}
	seen := map[uint64]bool{}
	for _, id := range ids {
		if id == 0 {
			return nil, FieldErrors{"permissions": "Pilihan permission tidak valid."}
		}
		if !seen[id] {
			seen[id] = true
			result = append(result, id)
		}
	}
	return result, nil
}
func duplicate(err error, field, message string) error {
	var mysqlErr *mysql.MySQLError
	if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 {
		return FieldErrors{field: message}
	}
	return err
}

func (s *Service) Permissions(ctx context.Context) ([]Permission, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT p.id,p.name,p.description,p.updated_at,(SELECT COUNT(*) FROM role_permissions rp WHERE rp.permission_id=p.id),(SELECT COUNT(*) FROM store_user_permissions up WHERE up.permission_id=p.id) FROM permissions p ORDER BY p.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []Permission
	for rows.Next() {
		var item Permission
		if err := rows.Scan(&item.ID, &item.Name, &item.Description, &item.UpdatedAt, &item.Roles, &item.Users); err != nil {
			return nil, err
		}
		item.Builtin = systemPermissions[item.Name]
		items = append(items, item)
	}
	return items, rows.Err()
}
func (s *Service) Roles(ctx context.Context) ([]Role, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT r.id,r.name,r.description,r.updated_at,(SELECT COUNT(*) FROM store_user_roles ur WHERE ur.role_id=r.id)+(SELECT COUNT(*) FROM user_global_roles ug WHERE ug.role_id=r.id) FROM roles r ORDER BY (r.name='superadmin') DESC,r.name`)
	if err != nil {
		return nil, err
	}
	var items []Role
	index := map[uint64]int{}
	for rows.Next() {
		var item Role
		if err := rows.Scan(&item.ID, &item.Name, &item.Description, &item.UpdatedAt, &item.Users); err != nil {
			rows.Close()
			return nil, err
		}
		item.Builtin = systemRoles[item.Name]
		item.Global = item.Name == "superadmin"
		index[item.ID] = len(items)
		items = append(items, item)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	rows, err = s.DB.QueryContext(ctx, `SELECT rp.role_id,p.id,p.name,p.description FROM role_permissions rp JOIN permissions p ON p.id=rp.permission_id ORDER BY p.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id uint64
		var permission Permission
		if err := rows.Scan(&id, &permission.ID, &permission.Name, &permission.Description); err != nil {
			return nil, err
		}
		if pos, ok := index[id]; ok {
			items[pos].Permissions = append(items[pos].Permissions, permission)
		}
	}
	return items, rows.Err()
}
func roleRow(ctx context.Context, tx *sql.Tx, id uint64) (Role, error) {
	var r Role
	err := tx.QueryRowContext(ctx, `SELECT id,name,description,updated_at FROM roles WHERE id=? FOR UPDATE`, id).Scan(&r.ID, &r.Name, &r.Description, &r.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrNotFound
	}
	r.Builtin = systemRoles[r.Name]
	r.Global = r.Name == "superadmin"
	return r, err
}
func (s *Service) SaveRole(ctx context.Context, actor *Identity, id uint64, input RoleInput) (uint64, error) {
	input.Name = strings.ToLower(strings.TrimSpace(input.Name))
	input.Description = strings.TrimSpace(input.Description)
	fields := FieldErrors{}
	if !roleName.MatchString(input.Name) {
		fields["name"] = "Nama role 2–100 karakter: huruf kecil, angka, minus, atau garis bawah."
	}
	if utf8.RuneCountInString(input.Description) > 255 {
		fields["description"] = "Deskripsi maksimal 255 karakter."
	}
	if len(fields) > 0 {
		return 0, fields
	}
	ids, err := uniqueIDs(input.PermissionIDs)
	if err != nil {
		return 0, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if _, err := LockAdministration(ctx, tx); err != nil {
		return 0, err
	}
	if err := RequireSuperadmin(ctx, tx, actor); err != nil {
		return 0, err
	}
	var before *Role
	if id > 0 {
		item, err := roleRow(ctx, tx, id)
		if err != nil {
			return 0, err
		}
		if item.Global {
			return 0, FieldErrors{"name": "Role superadmin adalah role global bawaan dan tidak dapat diubah."}
		}
		if item.Version() != input.Version {
			return 0, ErrConflict
		}
		if item.Builtin && input.Name != item.Name {
			return 0, FieldErrors{"name": "Nama role bawaan tidak dapat diganti."}
		}
		before = &item
	}
	if input.Name == "superadmin" {
		return 0, FieldErrors{"name": "Nama superadmin dikhususkan untuk role global bawaan."}
	}
	for _, permissionID := range ids {
		var exists bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM permissions WHERE id=?)`, permissionID).Scan(&exists); err != nil {
			return 0, err
		}
		if !exists {
			return 0, FieldErrors{"permissions": "Ada permission yang sudah tidak tersedia. Muat ulang halaman."}
		}
	}
	action := "roles.created"
	if id == 0 {
		result, err := tx.ExecContext(ctx, `INSERT INTO roles(name,description) VALUES(?,?)`, input.Name, input.Description)
		if err != nil {
			return 0, duplicate(err, "name", "Nama role sudah digunakan.")
		}
		created, err := result.LastInsertId()
		if err != nil {
			return 0, err
		}
		id = uint64(created)
	} else {
		action = "roles.updated"
		if _, err := tx.ExecContext(ctx, `UPDATE roles SET name=?,description=?,updated_at=? WHERE id=?`, input.Name, input.Description, NextVersion(before.UpdatedAt), id); err != nil {
			return 0, duplicate(err, "name", "Nama role sudah digunakan.")
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM role_permissions WHERE role_id=?`, id); err != nil {
			return 0, err
		}
	}
	for _, permissionID := range ids {
		if _, err := tx.ExecContext(ctx, `INSERT INTO role_permissions(role_id,permission_id) VALUES(?,?)`, id, permissionID); err != nil {
			return 0, err
		}
	}
	if err := Audit(ctx, tx, actor.User.ID, nil, action, "roles", id, map[string]any{"name": input.Name, "permission_ids": ids}); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}
func (s *Service) DeleteRole(ctx context.Context, actor *Identity, id uint64, version int64) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := LockAdministration(ctx, tx); err != nil {
		return err
	}
	if err := RequireSuperadmin(ctx, tx, actor); err != nil {
		return err
	}
	item, err := roleRow(ctx, tx, id)
	if err != nil {
		return err
	}
	if item.Builtin {
		return FieldErrors{"role": "Role bawaan tidak dapat dihapus."}
	}
	if item.Version() != version {
		return ErrConflict
	}
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM store_user_roles WHERE role_id=?)+(SELECT COUNT(*) FROM user_global_roles WHERE role_id=?)`, id, id).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return FieldErrors{"role": "Role masih ditugaskan ke pengguna. Lepaskan penugasannya sebelum menghapus."}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM roles WHERE id=?`, id); err != nil {
		return err
	}
	if err := Audit(ctx, tx, actor.User.ID, nil, "roles.deleted", "roles", id, map[string]any{"name": item.Name}); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Service) SavePermission(ctx context.Context, actor *Identity, id uint64, input PermissionInput) (uint64, error) {
	input.Name = strings.ToLower(strings.TrimSpace(input.Name))
	input.Description = strings.TrimSpace(input.Description)
	fields := FieldErrors{}
	if len(input.Name) > 100 || !permissionName.MatchString(input.Name) {
		fields["name"] = "Gunakan nama seperti reports.export, maksimal 100 karakter."
	}
	if utf8.RuneCountInString(input.Description) > 255 {
		fields["description"] = "Deskripsi maksimal 255 karakter."
	}
	if len(fields) > 0 {
		return 0, fields
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if _, err := LockAdministration(ctx, tx); err != nil {
		return 0, err
	}
	if err := RequireSuperadmin(ctx, tx, actor); err != nil {
		return 0, err
	}
	action := "permissions.created"
	if id == 0 {
		result, err := tx.ExecContext(ctx, `INSERT INTO permissions(name,description) VALUES(?,?)`, input.Name, input.Description)
		if err != nil {
			return 0, duplicate(err, "name", "Nama permission sudah digunakan.")
		}
		created, err := result.LastInsertId()
		if err != nil {
			return 0, err
		}
		id = uint64(created)
	} else {
		var name string
		var at time.Time
		err := tx.QueryRowContext(ctx, `SELECT name,updated_at FROM permissions WHERE id=? FOR UPDATE`, id).Scan(&name, &at)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, ErrNotFound
		}
		if err != nil {
			return 0, err
		}
		if at.UnixMicro() != input.Version {
			return 0, ErrConflict
		}
		if systemPermissions[name] && name != input.Name {
			return 0, FieldErrors{"name": "Nama permission bawaan tidak dapat diganti."}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE permissions SET name=?,description=?,updated_at=? WHERE id=?`, input.Name, input.Description, NextVersion(at), id); err != nil {
			return 0, duplicate(err, "name", "Nama permission sudah digunakan.")
		}
		action = "permissions.updated"
	}
	if err := Audit(ctx, tx, actor.User.ID, nil, action, "permissions", id, map[string]any{"name": input.Name, "description": input.Description}); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}
func (s *Service) DeletePermission(ctx context.Context, actor *Identity, id uint64, version int64) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := LockAdministration(ctx, tx); err != nil {
		return err
	}
	if err := RequireSuperadmin(ctx, tx, actor); err != nil {
		return err
	}
	var name string
	var at time.Time
	err = tx.QueryRowContext(ctx, `SELECT name,updated_at FROM permissions WHERE id=? FOR UPDATE`, id).Scan(&name, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if systemPermissions[name] {
		return FieldErrors{"permission": "Permission bawaan tidak dapat dihapus."}
	}
	if at.UnixMicro() != version {
		return ErrConflict
	}
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM role_permissions WHERE permission_id=?)+(SELECT COUNT(*) FROM store_user_permissions WHERE permission_id=?)`, id, id).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return FieldErrors{"permission": "Permission masih digunakan oleh role atau pengguna."}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM permissions WHERE id=?`, id); err != nil {
		return err
	}
	if err := Audit(ctx, tx, actor.User.ID, nil, "permissions.deleted", "permissions", id, map[string]any{"name": name}); err != nil {
		return err
	}
	return tx.Commit()
}

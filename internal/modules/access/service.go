package access

import (
	"context"
	"database/sql"
	"fmt"
)

type User struct {
	ID             uint64
	Name, Username string
}
type Store struct {
	ID                   uint64
	Code, Name, Timezone string
}
type Identity struct {
	User              User
	SessionID         uint64
	SelectedShiftID   uint64
	Superadmin        bool
	CrossStoreReports bool
	Stores            []Store
	Store             *Store
	Role              string
	Permissions       map[string]bool
}

func (i *Identity) Can(permission string) bool {
	// Payment entry belongs exclusively to the cashier POS workspace.
	if permission == "parking.pay" {
		return i.CashierMode()
	}
	if permission == "shifts.manage" {
		return i.CashierMode() && i.Permissions[permission]
	}
	if i.Superadmin || i.Permissions[permission] {
		return true
	}
	switch permission {
	case "reports.crossstore":
		return i.CrossStoreReports
	case "shifts.view":
		return i.Permissions["shifts.manage"] || i.Permissions["shifts.approve"] || i.Permissions["shifts.print"]
	}
	return false
}

// CashierMode follows operational permissions, including custom cashier roles.
func (i *Identity) CashierMode() bool {
	if i == nil || i.Superadmin || i.CrossStoreReports || !i.Permissions["parking.pay"] {
		return false
	}
	allowed := map[string]bool{"dashboard.view": true, "parking.view": true, "parking.pay": true, "parking.receipt.print": true, "shifts.view": true, "shifts.manage": true}
	for permission, granted := range i.Permissions {
		if granted && !allowed[permission] {
			return false
		}
	}
	return true
}
func (i *Identity) HomePath() string {
	if i.CashierMode() {
		return "/parking/new"
	}
	return "/dashboard"
}

type Service struct{ DB *sql.DB }

func (s *Service) Resolve(ctx context.Context, user User, sessionID uint64, active sql.NullInt64) (*Identity, error) {
	identity := &Identity{User: user, SessionID: sessionID, Permissions: map[string]bool{}, Role: "Pengguna"}
	err := s.DB.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM user_global_roles ug JOIN roles r ON r.id=ug.role_id WHERE ug.user_id=? AND r.name='superadmin')`, user.ID).Scan(&identity.Superadmin)
	if err != nil {
		return nil, err
	}
	query := `SELECT s.id,s.code,s.name,s.timezone FROM stores s WHERE s.is_active=1`
	args := []any{}
	if !identity.Superadmin {
		query += ` AND EXISTS(SELECT 1 FROM store_users su WHERE su.store_id=s.id AND su.user_id=? AND su.is_active=1)`
		args = append(args, user.ID)
	}
	rows, err := s.DB.QueryContext(ctx, query+" ORDER BY s.code", args...)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var store Store
		if err := rows.Scan(&store.ID, &store.Code, &store.Name, &store.Timezone); err != nil {
			rows.Close()
			return nil, err
		}
		identity.Stores = append(identity.Stores, store)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	for n := range identity.Stores {
		if active.Valid && identity.Stores[n].ID == uint64(active.Int64) {
			identity.Store = &identity.Stores[n]
			break
		}
	}
	// Tanpa store tersimpan, pilih store pertama yang memang boleh diakses.
	if identity.Store == nil && len(identity.Stores) > 0 {
		identity.Store = &identity.Stores[0]
	}
	if identity.Superadmin {
		identity.Role = "Superadmin"
		return identity, nil
	}
	if err := s.DB.QueryRowContext(ctx, reportsScopeExists, user.ID).Scan(&identity.CrossStoreReports); err != nil {
		return nil, err
	}
	if identity.Store == nil {
		return identity, nil
	}
	var memberID uint64
	if err := s.DB.QueryRowContext(ctx, `SELECT id FROM store_users WHERE store_id=? AND user_id=? AND is_active=1`, identity.Store.ID, user.ID).Scan(&memberID); err != nil {
		return nil, err
	}
	rows, err = s.DB.QueryContext(ctx, `SELECT p.name FROM permissions p JOIN role_permissions rp ON rp.permission_id=p.id JOIN store_user_roles ur ON ur.role_id=rp.role_id JOIN roles r ON r.id=ur.role_id WHERE ur.store_user_id=? AND r.name <> 'superadmin'
 UNION SELECT p.name FROM permissions p JOIN store_user_permissions up ON up.permission_id=p.id WHERE up.store_user_id=?`, memberID, memberID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return nil, err
		}
		identity.Permissions[name] = true
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	var role sql.NullString
	err = s.DB.QueryRowContext(ctx, `SELECT GROUP_CONCAT(r.name ORDER BY r.name SEPARATOR ', ') FROM roles r JOIN store_user_roles ur ON ur.role_id=r.id WHERE ur.store_user_id=? AND r.name <> 'superadmin'`, memberID).Scan(&role)
	if err != nil {
		return nil, fmt.Errorf("role pengguna: %w", err)
	}
	if role.Valid {
		identity.Role = role.String
	}
	return identity, nil
}

// Report access is evaluated independently of the currently selected store.
const reportsScopeExists = `SELECT EXISTS(
 SELECT 1 FROM store_users su JOIN stores s ON s.id=su.store_id
 WHERE su.user_id=? AND su.is_active=1 AND s.is_active=1 AND (
 EXISTS(SELECT 1 FROM store_user_permissions up JOIN permissions p ON p.id=up.permission_id WHERE up.store_user_id=su.id AND p.name='reports.crossstore')
 OR EXISTS(SELECT 1 FROM store_user_roles ur JOIN role_permissions rp ON rp.role_id=ur.role_id JOIN permissions p ON p.id=rp.permission_id JOIN roles r ON r.id=ur.role_id WHERE ur.store_user_id=su.id AND r.name<>'superadmin' AND p.name='reports.crossstore')
 ))`

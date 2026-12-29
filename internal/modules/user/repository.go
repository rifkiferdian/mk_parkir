package user

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"mk_parkir_v2/internal/modules/access"
)

type Repository struct{ DB *sql.DB }

const userColumns = `u.id,u.name,u.username,u.is_active,u.updated_at,EXISTS(SELECT 1 FROM user_global_roles ug JOIN roles gr ON gr.id=ug.role_id WHERE ug.user_id=u.id AND gr.name='superadmin')`

func scope(actor *access.Identity) (string, []any) {
	if actor.Superadmin {
		return "1=1", nil
	}
	if actor.Store == nil || !actor.Can("users.manage") {
		return "1=0", nil
	}
	return `EXISTS(SELECT 1 FROM store_users su WHERE su.user_id=u.id AND su.store_id=? AND su.is_active=1) AND NOT EXISTS(SELECT 1 FROM user_global_roles ug WHERE ug.user_id=u.id)`, []any{actor.Store.ID}
}

// Akun lintas store dan akun dengan akses di atas kasir dikelola superadmin.
func editableSQL(actor *access.Identity) string {
	query := `NOT EXISTS(SELECT 1 FROM user_global_roles ug WHERE ug.user_id=u.id)
 AND NOT EXISTS(SELECT 1 FROM store_users su2 WHERE su2.user_id=u.id AND su2.store_id<>?)
 AND NOT EXISTS(SELECT 1 FROM store_users su3 JOIN store_user_roles ur ON ur.store_user_id=su3.id JOIN roles r ON r.id=ur.role_id WHERE su3.user_id=u.id AND r.name<>'kasir')
 AND NOT EXISTS(SELECT 1 FROM store_users su4 JOIN store_user_permissions up ON up.store_user_id=su4.id JOIN permissions p ON p.id=up.permission_id WHERE su4.user_id=u.id AND p.name NOT IN ('dashboard.view','parking.view','parking.pay','parking.receipt.print','shifts.view','shifts.manage'))
 AND NOT EXISTS(SELECT 1 FROM store_users su5 JOIN store_user_roles ur2 ON ur2.store_user_id=su5.id JOIN role_permissions rp ON rp.role_id=ur2.role_id JOIN permissions p2 ON p2.id=rp.permission_id WHERE su5.user_id=u.id AND p2.name NOT IN ('dashboard.view','parking.view','parking.pay','parking.receipt.print','shifts.view','shifts.manage'))`
	// Nama berasal dari konstanta aplikasi; akun pengelola tidak boleh mereset
	// akun dengan kemampuan yang tidak dimilikinya sendiri.
	for _, name := range []string{"dashboard.view", "parking.view", "parking.pay", "parking.receipt.print", "shifts.view", "shifts.manage"} {
		// Admins retain authority over assigned cashier permissions even though
		// payment entry itself is restricted to the POS workspace.
		if (name == "parking.pay" || name == "shifts.manage") && actor.Permissions[name] {
			continue
		}
		if !actor.Can(name) {
			query += ` AND NOT EXISTS(SELECT 1 FROM store_users sm JOIN store_user_permissions dp ON dp.store_user_id=sm.id JOIN permissions pp ON pp.id=dp.permission_id WHERE sm.user_id=u.id AND pp.name='` + name + `') AND NOT EXISTS(SELECT 1 FROM store_users sm JOIN store_user_roles rr ON rr.store_user_id=sm.id JOIN role_permissions rp ON rp.role_id=rr.role_id JOIN permissions pp ON pp.id=rp.permission_id WHERE sm.user_id=u.id AND pp.name='` + name + `')`
		}
	}
	return query
}

func (r *Repository) Get(ctx context.Context, actor *access.Identity, id uint64) (User, error) {
	where, args := scope(actor)
	args = append(args, id)
	var u User
	err := r.DB.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users u WHERE `+where+` AND u.id=?`, args...).Scan(&u.ID, &u.Name, &u.Username, &u.Active, &u.UpdatedAt, &u.Superadmin)
	if errors.Is(err, sql.ErrNoRows) {
		return u, access.ErrNotFound
	}
	if err != nil {
		return u, err
	}
	u.Editable = actor.Superadmin
	if !u.Editable && actor.Store != nil {
		if err := r.DB.QueryRowContext(ctx, `SELECT `+editableSQL(actor)+` FROM users u WHERE u.id=?`, actor.Store.ID, id).Scan(&u.Editable); err != nil {
			return u, err
		}
	}
	return u, nil
}
func (r *Repository) List(ctx context.Context, actor *access.Identity, filter Filter) (List, error) {
	if !actor.Superadmin {
		filter.StoreID = 0
	}
	result := List{Filter: filter}
	where, args := scope(actor)
	if err := r.DB.QueryRowContext(ctx, `SELECT COUNT(*),COALESCE(SUM(u.is_active=1),0),COALESCE(SUM(u.is_active=0),0) FROM users u WHERE `+where, args...).Scan(&result.Total, &result.Active, &result.Inactive); err != nil {
		return result, err
	}
	if filter.Status == "active" {
		where += " AND u.is_active=1"
	}
	if filter.Status == "inactive" {
		where += " AND u.is_active=0"
	}
	if filter.Query != "" {
		query := "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(filter.Query) + "%"
		where += ` AND (u.name LIKE ? ESCAPE '!' OR u.username LIKE ? ESCAPE '!')`
		args = append(args, query, query)
	}
	if filter.StoreID > 0 {
		where += ` AND EXISTS(SELECT 1 FROM store_users su WHERE su.user_id=u.id AND su.store_id=?)`
		args = append(args, filter.StoreID)
	}
	if err := r.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM users u WHERE `+where, args...).Scan(&result.Matched); err != nil {
		return result, err
	}
	result.Pages = (result.Matched + 9) / 10
	if result.Pages < 1 {
		result.Pages = 1
	}
	if result.Filter.Page < 1 {
		result.Filter.Page = 1
	}
	if result.Filter.Page > result.Pages {
		result.Filter.Page = result.Pages
	}
	editable := "1"
	queryArgs := []any{}
	if !actor.Superadmin {
		editable = "0"
		if actor.Store != nil {
			editable = editableSQL(actor)
			queryArgs = append(queryArgs, actor.Store.ID)
		}
	}
	aggregateScope := ""
	if !actor.Superadmin {
		aggregateScope = " AND su.store_id=?"
		storeID := uint64(0)
		if actor.Store != nil {
			storeID = actor.Store.ID
		}
		queryArgs = append(queryArgs, storeID, storeID)
	}
	queryArgs = append(queryArgs, args...)
	queryArgs = append(queryArgs, 10, (result.Filter.Page-1)*10)
	rows, err := r.DB.QueryContext(ctx, `SELECT `+userColumns+`,(`+editable+`),
 (SELECT GROUP_CONCAT(DISTINCT s.code ORDER BY s.code SEPARATOR ', ') FROM store_users su JOIN stores s ON s.id=su.store_id WHERE su.user_id=u.id AND su.is_active=1`+aggregateScope+`),
 (SELECT GROUP_CONCAT(DISTINCT r.name ORDER BY r.name SEPARATOR ', ') FROM store_users su JOIN store_user_roles ur ON ur.store_user_id=su.id JOIN roles r ON r.id=ur.role_id WHERE su.user_id=u.id AND su.is_active=1`+aggregateScope+`),
 (SELECT COUNT(*) FROM store_users su WHERE su.user_id=u.id)
 FROM users u WHERE `+where+` ORDER BY u.name,u.id LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var item User
		var stores, roles sql.NullString
		if err := rows.Scan(&item.ID, &item.Name, &item.Username, &item.Active, &item.UpdatedAt, &item.Superadmin, &item.Editable, &stores, &roles, &item.Memberships); err != nil {
			return result, err
		}
		item.StoreCodes = stores.String
		item.RoleNames = roles.String
		result.Items = append(result.Items, item)
	}
	if err := rows.Err(); err != nil {
		return result, err
	}
	if result.Matched > 0 {
		result.From = (result.Filter.Page-1)*10 + 1
		result.To = result.From + len(result.Items) - 1
	}
	result.Previous = result.Filter.Page - 1
	result.Next = result.Filter.Page + 1
	result.HasPrevious = result.Filter.Page > 1
	result.HasNext = result.Filter.Page < result.Pages
	return result, nil
}
func (r *Repository) Stores(ctx context.Context) ([]StoreChoice, error) {
	rows, err := r.DB.QueryContext(ctx, `SELECT id,code,name,is_active FROM stores ORDER BY code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var stores []StoreChoice
	for rows.Next() {
		var item StoreChoice
		if err := rows.Scan(&item.ID, &item.Code, &item.Name, &item.Active); err != nil {
			return nil, err
		}
		stores = append(stores, item)
	}
	return stores, rows.Err()
}
func (r *Repository) Memberships(ctx context.Context, userID uint64) ([]Membership, error) {
	rows, err := r.DB.QueryContext(ctx, `SELECT su.id,su.store_id,s.code,s.name,su.is_active,s.is_active FROM store_users su JOIN stores s ON s.id=su.store_id WHERE su.user_id=? ORDER BY s.code`, userID)
	if err != nil {
		return nil, err
	}
	var result []Membership
	for rows.Next() {
		var item Membership
		if err := rows.Scan(&item.ID, &item.StoreID, &item.StoreCode, &item.StoreName, &item.Active, &item.StoreActive); err != nil {
			rows.Close()
			return nil, err
		}
		result = append(result, item)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	for n := range result {
		roles, err := r.DB.QueryContext(ctx, `SELECT r.name FROM roles r JOIN store_user_roles ur ON ur.role_id=r.id WHERE ur.store_user_id=? ORDER BY r.name`, result[n].ID)
		if err != nil {
			return nil, err
		}
		for roles.Next() {
			var name string
			if err := roles.Scan(&name); err != nil {
				roles.Close()
				return nil, err
			}
			result[n].Roles = append(result[n].Roles, name)
		}
		err = roles.Err()
		roles.Close()
		if err != nil {
			return nil, err
		}
		direct, err := r.DB.QueryContext(ctx, `SELECT p.name FROM permissions p JOIN store_user_permissions up ON up.permission_id=p.id WHERE up.store_user_id=? ORDER BY p.name`, result[n].ID)
		if err != nil {
			return nil, err
		}
		for direct.Next() {
			var name string
			if err := direct.Scan(&name); err != nil {
				direct.Close()
				return nil, err
			}
			result[n].Direct = append(result[n].Direct, name)
		}
		err = direct.Err()
		direct.Close()
		if err != nil {
			return nil, err
		}
	}
	return result, nil
}

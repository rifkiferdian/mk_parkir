package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"mk_parkir_v2/internal/modules/access"
)

type Repository struct{ DB *sql.DB }

type rowScanner interface{ Scan(...any) error }

const columns = `s.id,s.code,s.name,s.address,s.timezone,s.receipt_footer,s.is_active,s.created_at,s.updated_at`

func scanStore(row rowScanner) (Store, error) {
	var item Store
	err := row.Scan(&item.ID, &item.Code, &item.Name, &item.Address, &item.Timezone, &item.ReceiptFooter, &item.Active, &item.CreatedAt, &item.UpdatedAt)
	return item, err
}

// Hak pengelolaan diperiksa pada store tujuan, bukan hanya store aktif di session.
func scope(identity *access.Identity) (string, []any) {
	if identity.Superadmin {
		return "1=1", nil
	}
	return `EXISTS (SELECT 1 FROM store_users su JOIN users u ON u.id=su.user_id WHERE su.store_id=s.id AND su.user_id=? AND su.is_active=1 AND u.is_active=1 AND (
 EXISTS (SELECT 1 FROM store_user_permissions up JOIN permissions p ON p.id=up.permission_id WHERE up.store_user_id=su.id AND p.name='stores.manage') OR
 EXISTS (SELECT 1 FROM store_user_roles ur JOIN roles r ON r.id=ur.role_id JOIN role_permissions rp ON rp.role_id=r.id JOIN permissions p ON p.id=rp.permission_id WHERE ur.store_user_id=su.id AND r.name<>'superadmin' AND p.name='stores.manage')
 ))`, []any{identity.User.ID}
}

func filters(identity *access.Identity, filter Filter) (string, []any) {
	where, args := scope(identity)
	if filter.Status == "active" {
		where += " AND s.is_active=1"
	}
	if filter.Status == "inactive" {
		where += " AND s.is_active=0"
	}
	if filter.Query != "" {
		// Gunakan ! sebagai escape agar % dan _ pada input dicari secara literal.
		escaped := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(filter.Query)
		like := "%" + escaped + "%"
		where += ` AND (s.code LIKE ? ESCAPE '!' OR s.name LIKE ? ESCAPE '!' OR s.address LIKE ? ESCAPE '!')`
		args = append(args, like, like, like)
	}
	return where, args
}

func (r *Repository) List(ctx context.Context, identity *access.Identity, filter Filter) (List, error) {
	const perPage = 10
	result := List{Filter: filter}
	accessible, args := scope(identity)
	if err := r.DB.QueryRowContext(ctx, `SELECT COUNT(*),COALESCE(SUM(s.is_active=1),0),COALESCE(SUM(s.is_active=0),0) FROM stores s WHERE `+accessible, args...).Scan(&result.Stats.Total, &result.Stats.Active, &result.Stats.Inactive); err != nil {
		return result, err
	}
	where, args := filters(identity, filter)
	if err := r.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM stores s WHERE `+where, args...).Scan(&result.Total); err != nil {
		return result, err
	}
	result.Pages = (result.Total + perPage - 1) / perPage
	if result.Pages < 1 {
		result.Pages = 1
	}
	if result.Filter.Page < 1 {
		result.Filter.Page = 1
	}
	if result.Filter.Page > result.Pages {
		result.Filter.Page = result.Pages
	}
	offset := (result.Filter.Page - 1) * perPage
	args = append(args, perPage, offset)
	rows, err := r.DB.QueryContext(ctx, `SELECT `+columns+`,
 (SELECT COUNT(*) FROM store_users su JOIN users u ON u.id=su.user_id WHERE su.store_id=s.id AND su.is_active=1 AND u.is_active=1),
 (SELECT COUNT(*) FROM parking_rates pr WHERE pr.store_id=s.id AND pr.is_active=1)
 FROM stores s WHERE `+where+` ORDER BY s.code,s.id LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var item Store
		if err := rows.Scan(&item.ID, &item.Code, &item.Name, &item.Address, &item.Timezone, &item.ReceiptFooter, &item.Active, &item.CreatedAt, &item.UpdatedAt, &item.Users, &item.Rates); err != nil {
			return result, err
		}
		result.Items = append(result.Items, item)
	}
	if err := rows.Err(); err != nil {
		return result, err
	}
	if result.Total > 0 {
		result.From = offset + 1
		result.To = offset + len(result.Items)
	}
	result.Previous = result.Filter.Page - 1
	result.Next = result.Filter.Page + 1
	result.HasPrevious = result.Filter.Page > 1
	result.HasNext = result.Filter.Page < result.Pages
	return result, nil
}

func (r *Repository) Get(ctx context.Context, identity *access.Identity, id uint64) (Store, error) {
	where, args := scope(identity)
	args = append(args, id)
	item, err := scanStore(r.DB.QueryRowContext(ctx, `SELECT `+columns+` FROM stores s WHERE `+where+` AND s.id=?`, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return item, ErrNotFound
	}
	return item, err
}

func (r *Repository) locked(ctx context.Context, tx *sql.Tx, identity *access.Identity, id uint64) (Store, error) {
	where, args := scope(identity)
	args = append(args, id)
	item, err := scanStore(tx.QueryRowContext(ctx, `SELECT `+columns+` FROM stores s WHERE `+where+` AND s.id=? FOR UPDATE`, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return item, ErrNotFound
	}
	return item, err
}

func writeAudit(ctx context.Context, tx *sql.Tx, actor uint64, action string, before *Store, after Store) error {
	metadata, err := json.Marshal(struct {
		Before *Store `json:"before,omitempty"`
		After  Store  `json:"after"`
	}{before, after})
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO audit_logs(store_id,actor_id,action,entity_type,entity_id,metadata) VALUES(?,?,?,'stores',?,?)`, after.ID, actor, action, after.ID, string(metadata))
	return err
}

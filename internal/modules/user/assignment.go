package user

import (
	"context"
	"database/sql"
	"errors"

	"mk_parkir_v2/internal/modules/access"
)

func ids(input []uint64) ([]uint64, error) {
	if len(input) > 500 {
		return nil, access.FieldErrors{"permissions": "Pilihan terlalu banyak."}
	}
	seen := map[uint64]bool{}
	out := []uint64{}
	for _, id := range input {
		if id == 0 {
			return nil, access.FieldErrors{"permissions": "Pilihan role/permission tidak valid."}
		}
		if !seen[id] {
			out = append(out, id)
			seen[id] = true
		}
	}
	return out, nil
}

func (s *Service) AssignmentOptions(ctx context.Context, actor *access.Identity, userID, storeID uint64) (AssignmentOptions, Assignment, error) {
	var out AssignmentOptions
	input := Assignment{StoreID: storeID, Status: "1"}
	if !actor.Superadmin {
		return out, input, access.ErrForbidden
	}
	person, err := s.Repository.Get(ctx, actor, userID)
	if err != nil {
		return out, input, err
	}
	out.User = person
	input.Version = person.Version()
	out.Assignments, err = s.Repository.Memberships(ctx, userID)
	if err != nil {
		return out, input, err
	}
	out.Stores, err = s.Repository.Stores(ctx)
	if err != nil {
		return out, input, err
	}
	roles, err := s.Access.Roles(ctx)
	if err != nil {
		return out, input, err
	}
	for _, role := range roles {
		if !role.Global {
			out.Roles = append(out.Roles, role)
		}
	}
	permissions, err := s.Access.Permissions(ctx)
	if err != nil {
		return out, input, err
	}
	if storeID > 0 {
		var memberID uint64
		var active bool
		err := s.Repository.DB.QueryRowContext(ctx, `SELECT id,is_active FROM store_users WHERE user_id=? AND store_id=?`, userID, storeID).Scan(&memberID, &active)
		if errors.Is(err, sql.ErrNoRows) {
			return out, input, access.ErrNotFound
		}
		if err != nil {
			return out, input, err
		}
		if !active {
			input.Status = "0"
		}
		rows, err := s.Repository.DB.QueryContext(ctx, `SELECT role_id FROM store_user_roles WHERE store_user_id=?`, memberID)
		if err != nil {
			return out, input, err
		}
		for rows.Next() {
			var id uint64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return out, input, err
			}
			input.RoleIDs = append(input.RoleIDs, id)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return out, input, err
		}
		rows, err = s.Repository.DB.QueryContext(ctx, `SELECT permission_id FROM store_user_permissions WHERE store_user_id=?`, memberID)
		if err != nil {
			return out, input, err
		}
		for rows.Next() {
			var id uint64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return out, input, err
			}
			input.PermissionIDs = append(input.PermissionIDs, id)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return out, input, err
		}
	}
	out.Groups = access.Groups(permissions)
	return out, input, nil
}

func (s *Service) SaveAssignment(ctx context.Context, actor *access.Identity, userID uint64, input Assignment, creating bool) error {
	if input.StoreID == 0 {
		return access.FieldErrors{"store_id": "Pilih store terlebih dahulu."}
	}
	if input.Status != "0" && input.Status != "1" {
		return access.FieldErrors{"is_active": "Status penugasan tidak valid."}
	}
	roleIDs, err := ids(input.RoleIDs)
	if err != nil {
		return err
	}
	permissionIDs, err := ids(input.PermissionIDs)
	if err != nil {
		return err
	}
	tx, err := s.Repository.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	globalRole, err := access.LockAdministration(ctx, tx)
	if err != nil {
		return err
	}
	if err := access.RequireSuperadmin(ctx, tx, actor); err != nil {
		return err
	}
	person, err := target(ctx, tx, userID)
	if err != nil {
		return err
	}
	if person.Version() != input.Version {
		return access.ErrConflict
	}
	var exists bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM stores WHERE id=?)`, input.StoreID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return access.FieldErrors{"store_id": "Store sudah tidak tersedia."}
	}
	for _, roleID := range roleIDs {
		if roleID == globalRole {
			return access.FieldErrors{"roles": "Superadmin hanya boleh ditetapkan sebagai akses global melalui profil pengguna."}
		}
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM roles WHERE id=?)`, roleID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return access.FieldErrors{"roles": "Ada role yang sudah tidak tersedia."}
		}
	}
	for _, permissionID := range permissionIDs {
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM permissions WHERE id=?)`, permissionID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return access.FieldErrors{"permissions": "Ada permission yang sudah tidak tersedia."}
		}
	}
	var memberID uint64
	err = tx.QueryRowContext(ctx, `SELECT id FROM store_users WHERE user_id=? AND store_id=? FOR UPDATE`, userID, input.StoreID).Scan(&memberID)
	if creating {
		if err == nil {
			return access.FieldErrors{"store_id": "Pengguna sudah ditugaskan di store ini. Gunakan Edit akses."}
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		result, err := tx.ExecContext(ctx, `INSERT INTO store_users(store_id,user_id,is_active) VALUES(?,?,?)`, input.StoreID, userID, input.Status == "1")
		if err != nil {
			return err
		}
		id, err := result.LastInsertId()
		if err != nil {
			return err
		}
		memberID = uint64(id)
	} else {
		if errors.Is(err, sql.ErrNoRows) {
			return access.ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE store_users SET is_active=? WHERE id=?`, input.Status == "1", memberID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM store_user_roles WHERE store_user_id=?`, memberID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM store_user_permissions WHERE store_user_id=?`, memberID); err != nil {
			return err
		}
	}
	for _, roleID := range roleIDs {
		if _, err := tx.ExecContext(ctx, `INSERT INTO store_user_roles(store_user_id,role_id) VALUES(?,?)`, memberID, roleID); err != nil {
			return err
		}
	}
	for _, permissionID := range permissionIDs {
		if _, err := tx.ExecContext(ctx, `INSERT INTO store_user_permissions(store_user_id,permission_id) VALUES(?,?)`, memberID, permissionID); err != nil {
			return err
		}
	}
	if input.Status == "0" {
		if _, err := tx.ExecContext(ctx, `UPDATE sessions SET active_store_id=NULL WHERE user_id=? AND active_store_id=?`, userID, input.StoreID); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE users SET updated_at=? WHERE id=?`, access.NextVersion(person.UpdatedAt), userID); err != nil {
		return err
	}
	if err := access.Audit(ctx, tx, actor.User.ID, input.StoreID, "users.access.updated", "store_users", memberID, map[string]any{"user_id": userID, "role_ids": roleIDs, "direct_permission_ids": permissionIDs, "is_active": input.Status == "1"}); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) AssignmentStatus(ctx context.Context, actor *access.Identity, userID, storeID uint64, active bool, version int64) error {
	tx, err := s.Repository.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := access.LockAdministration(ctx, tx); err != nil {
		return err
	}
	if err := access.RequireSuperadmin(ctx, tx, actor); err != nil {
		return err
	}
	person, err := target(ctx, tx, userID)
	if err != nil {
		return err
	}
	var memberID uint64
	var current bool
	err = tx.QueryRowContext(ctx, `SELECT id,is_active FROM store_users WHERE user_id=? AND store_id=? FOR UPDATE`, userID, storeID).Scan(&memberID, &current)
	if errors.Is(err, sql.ErrNoRows) {
		return access.ErrNotFound
	}
	if err != nil {
		return err
	}
	if current == active {
		return nil
	}
	if person.Version() != version {
		return access.ErrConflict
	}
	if _, err := tx.ExecContext(ctx, `UPDATE store_users SET is_active=? WHERE id=?`, active, memberID); err != nil {
		return err
	}
	if !active {
		if _, err := tx.ExecContext(ctx, `UPDATE sessions SET active_store_id=NULL WHERE user_id=? AND active_store_id=?`, userID, storeID); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE users SET updated_at=? WHERE id=?`, access.NextVersion(person.UpdatedAt), userID); err != nil {
		return err
	}
	if err := access.Audit(ctx, tx, actor.User.ID, storeID, "users.membership.status", "store_users", memberID, map[string]any{"user_id": userID, "is_active": active}); err != nil {
		return err
	}
	return tx.Commit()
}

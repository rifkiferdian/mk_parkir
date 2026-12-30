package shift

import (
	"context"
	"database/sql"
	"errors"

	"github.com/gin-gonic/gin"
	"mk_parkir_v2/internal/http/response"
	"mk_parkir_v2/internal/modules/access"
	"strconv"
)

func (s *Service) Active(ctx context.Context, actor *access.Identity) (*Shift, error) {
	if actor == nil || actor.Store == nil {
		return nil, ErrForbidden
	}
	var id uint64
	err := s.DB.QueryRowContext(ctx, "SELECT id FROM cashier_shifts WHERE store_id=? AND cashier_id=? AND status='open'", actor.Store.ID, actor.User.ID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	current, err := s.Get(ctx, actor, id)
	if err != nil {
		return nil, err
	}
	if current.Status != "open" {
		return nil, nil
	}
	return &current, nil
}

// Resume attaches the existing open shift to this login session. It preserves
// the original opening time, period, cash balances, and transaction links.
func (s *Service) Resume(ctx context.Context, actor *access.Identity, id uint64, metadata map[string]any) error {
	if actor == nil || actor.Store == nil || !actor.Can("shifts.manage") || actor.SessionID == 0 {
		return ErrForbidden
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var status string
	err = tx.QueryRowContext(ctx, "SELECT status FROM cashier_shifts WHERE id=? AND store_id=? AND cashier_id=? FOR UPDATE", id, actor.Store.ID, actor.User.ID).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if status != "open" {
		return ErrConflict
	}
	result, err := tx.ExecContext(ctx, "UPDATE sessions SET selected_shift_id=? WHERE id=? AND user_id=? AND expires_at>UTC_TIMESTAMP(6) AND (active_store_id=? OR active_store_id IS NULL)", id, actor.SessionID, actor.User.ID, actor.Store.ID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		var session uint64
		err = tx.QueryRowContext(ctx, "SELECT id FROM sessions WHERE id=? AND user_id=? AND selected_shift_id=? AND expires_at>UTC_TIMESTAMP(6) AND (active_store_id=? OR active_store_id IS NULL)", actor.SessionID, actor.User.ID, id, actor.Store.ID).Scan(&session)
		if err != nil {
			return ErrForbidden
		}
	}
	if err = access.Audit(ctx, tx, actor.User.ID, actor.Store.ID, "shift.resumed", "cashier_shift", id, metadata); err != nil {
		return err
	}
	return tx.Commit()
}

func (h *Handler) selection(c *gin.Context, status int, message string) {
	active, err := h.Service.Active(c.Request.Context(), response.Identity(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	h.Render.HTML(c, status, "shift-select", gin.H{"Title": "Pilih Shift", "ActiveShift": active, "Error": message})
}

func (h *Handler) Resume(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		h.fail(c, ErrNotFound)
		return
	}
	if err = h.Service.Resume(c.Request.Context(), response.Identity(c), id, requestMetadata(c)); err != nil {
		h.fail(c, err)
		return
	}
	c.Redirect(303, "/parking/new")
}

package parking

import (
	"database/sql"
	"github.com/gin-gonic/gin"
	"mk_parkir_v2/internal/http/response"
	"mk_parkir_v2/internal/modules/access"
	"mk_parkir_v2/internal/modules/shift"
	"strconv"
	"strings"
	"unicode/utf8"
)

func (h *Handler) Cancel(c *gin.Context) {
	actor := response.Identity(c)
	if actor == nil || !actor.Can("parking.cancel") {
		h.Render.Error(c, 403, "Anda tidak memiliki izin pembatalan transaksi.")
		return
	}
	if actor.Store == nil {
		h.Render.Error(c, 400, "Pilih store terlebih dahulu.")
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	reason := strings.TrimSpace(c.PostForm("reason"))
	if err != nil || id == 0 || reason == "" || utf8.RuneCountInString(reason) > 500 {
		h.Render.Error(c, 400, "Isi alasan pembatalan antara 1 dan 500 karakter.")
		return
	}
	tx, err := h.DB.BeginTx(c.Request.Context(), &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	defer tx.Rollback()
	var shiftID sql.NullInt64
	err = tx.QueryRowContext(c.Request.Context(), "SELECT shift_id FROM parking_transactions WHERE id=? AND store_id=?", id, actor.Store.ID).Scan(&shiftID)
	if err == sql.ErrNoRows {
		h.Render.Error(c, 409, "Transaksi tidak tersedia pada store aktif.")
		return
	}
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	if shiftID.Valid {
		var locked uint64
		if err = tx.QueryRowContext(c.Request.Context(), "SELECT id FROM cashier_shifts WHERE id=? FOR UPDATE", shiftID.Int64).Scan(&locked); err != nil {
			h.Render.ServerError(c, err)
			return
		}
	}
	result, err := tx.ExecContext(c.Request.Context(), "UPDATE parking_transactions SET status='cancelled',cancelled_at=UTC_TIMESTAMP(6),cancelled_by=?,cancellation_reason=? WHERE id=? AND store_id=? AND status='paid'", actor.User.ID, reason, id, actor.Store.ID)
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	count, err := result.RowsAffected()
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	if count == 0 {
		h.Render.Error(c, 409, "Transaksi sudah dibatalkan atau tidak tersedia pada store aktif.")
		return
	}
	if shiftID.Valid {
		if err = shift.ReconcileCancellation(c.Request.Context(), tx, uint64(shiftID.Int64), actor.User.ID, actor.Store.ID, reason); err != nil {
			h.Render.ServerError(c, err)
			return
		}
	}
	if err = access.Audit(c.Request.Context(), tx, actor.User.ID, actor.Store.ID, "parking.cancelled", "parking_transaction", id, gin.H{"reason": reason, "actor_name": actor.User.Name, "ip": c.ClientIP(), "device": requestDevice(c)}); err != nil {
		h.Render.ServerError(c, err)
		return
	}
	if err = tx.Commit(); err != nil {
		h.Render.ServerError(c, err)
		return
	}
	c.Redirect(303, "/parking?cancelled=1")
}

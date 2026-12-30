package shift

import (
	"strconv"

	"github.com/gin-gonic/gin"
	"mk_parkir_v2/internal/http/response"
)

func (h *Handler) ClosingReceipt(c *gin.Context) {
	actor := response.Identity(c)
	if actor == nil || !actor.Can("shifts.view") {
		h.fail(c, ErrForbidden)
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		h.fail(c, ErrNotFound)
		return
	}
	if actor.Store == nil {
		h.Render.Error(c, 400, "Pilih store terlebih dahulu.")
		return
	}
	current, err := h.Service.Get(c.Request.Context(), actor, id)
	if err != nil {
		h.fail(c, err)
		return
	}
	if current.Status == "open" || current.Counted == nil {
		h.Render.Error(c, 409, "Tutup shift dan isi uang riil terlebih dahulu untuk mencetak bukti.")
		return
	}
	differenceAmount := current.Difference
	if differenceAmount < 0 {
		differenceAmount = -differenceAmount
	}
	h.Render.HTML(c, 200, "shift-closing-receipt", gin.H{
		"Title": "Bukti Tutup Shift", "NavPath": "/shifts", "Shift": current,
		"TotalRevenue": current.Cash + current.Noncash, "DifferenceAmount": differenceAmount, "AutoPrint": c.Query("print") == "1",
	})
}

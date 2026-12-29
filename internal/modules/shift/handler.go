package shift

import (
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"mk_parkir_v2/internal/http/response"
	"strconv"
	"strings"
	"unicode/utf8"
)

type Handler struct {
	Service *Service
	Render  *response.Renderer
}

func (h *Handler) Index(c *gin.Context) {
	actor := response.Identity(c)
	if actor.Store == nil {
		h.Render.Error(c, 400, "Pilih store terlebih dahulu.")
		return
	}
	if actor.CashierMode() && c.Query("history") != "1" {
		h.Render.HTML(c, 200, "shift-select", gin.H{"Title": "Pilih Shift"})
		return
	}
	page, _ := strconv.Atoi(c.Query("page"))
	list, err := h.Service.List(c.Request.Context(), actor, page)
	if err != nil {
		h.fail(c, err)
		return
	}
	previous, next := "", ""
	if list.Page > 1 {
		previous = fmt.Sprintf("/shifts?history=1&page=%d", list.Page-1)
	}
	if list.Page < list.Pages {
		next = fmt.Sprintf("/shifts?history=1&page=%d", list.Page+1)
	}
	h.Render.HTML(c, 200, "shifts", gin.H{"Title": "Shift Kasir", "List": list, "Required": c.Query("required") == "1", "Previous": previous, "Next": next})
}
func (h *Handler) Detail(c *gin.Context) { h.detail(c, 200, "") }
func (h *Handler) detail(c *gin.Context, status int, message string) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		h.Render.Error(c, 404, ErrNotFound.Error())
		return
	}
	actor := response.Identity(c)
	if actor.Store == nil {
		h.Render.Error(c, 400, "Pilih store terlebih dahulu.")
		return
	}
	shift, err := h.Service.Get(c.Request.Context(), actor, id)
	if err != nil {
		h.fail(c, err)
		return
	}
	transactions, err := h.Service.Transactions(c.Request.Context(), actor, id)
	if err != nil {
		h.fail(c, err)
		return
	}
	events, err := h.Service.Events(c.Request.Context(), actor, id)
	if err != nil {
		h.fail(c, err)
		return
	}
	h.Render.HTML(c, status, "shift-detail", gin.H{"Title": "Detail Shift", "NavPath": "/shifts", "Shift": shift, "Transactions": transactions, "Events": events, "Error": message, "CountedInput": c.PostForm("counted_cash"), "ClosingInput": c.PostForm("note"), "Saved": c.Query("saved")})
}
func requestMetadata(c *gin.Context) map[string]any {
	agent := []rune(c.Request.UserAgent())
	if len(agent) > 1000 {
		agent = agent[:1000]
	}
	return map[string]any{"ip": c.ClientIP(), "device": string(agent), "actor_name": response.Identity(c).User.Name}
}
func (h *Handler) Open(c *gin.Context) {
	if response.Identity(c).CashierMode() {
		_, err := h.Service.SelectSimple(c.Request.Context(), response.Identity(c), c.PostForm("period"), requestMetadata(c))
		if err != nil {
			if errors.Is(err, ErrInput) {
				h.Render.HTML(c, 400, "shift-select", gin.H{"Title": "Pilih Shift", "Error": err.Error()})
			} else {
				h.fail(c, err)
			}
			return
		}
		c.Redirect(303, "/parking/new")
		return
	}
	amount, err := ParseMoney(c.PostForm("opening_cash"))
	if err != nil {
		h.Render.Error(c, 400, err.Error())
		return
	}
	id, err := h.Service.Open(c.Request.Context(), response.Identity(c), amount, requestMetadata(c))
	if err != nil {
		h.fail(c, err)
		return
	}
	if response.Identity(c).CashierMode() {
		c.Redirect(303, "/parking/new")
		return
	}
	c.Redirect(303, fmt.Sprintf("/shifts/%d?saved=opened", id))
}
func (h *Handler) Close(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		h.Render.Error(c, 400, "Shift tidak valid.")
		return
	}
	amount, err := ParseMoney(c.PostForm("counted_cash"))
	if err != nil {
		h.detail(c, 400, err.Error())
		return
	}
	note := strings.TrimSpace(c.PostForm("note"))
	if utf8.RuneCountInString(note) > 500 {
		h.detail(c, 400, "Catatan maksimal 500 karakter.")
		return
	}
	err = h.Service.Close(c.Request.Context(), response.Identity(c), id, amount, note, requestMetadata(c))
	if err != nil {
		if !errors.Is(err, ErrInput) && !errors.Is(err, ErrConflict) {
			h.fail(c, err)
		} else {
			h.detail(c, 409, err.Error())
		}
		return
	}
	if c.PostForm("print_receipt") == "1" {
		c.Redirect(303, fmt.Sprintf("/shifts/%d/receipt?print=1", id))
		return
	}
	c.Redirect(303, fmt.Sprintf("/shifts/%d?saved=closed", id))
}
func (h *Handler) Approve(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		h.Render.Error(c, 400, "Shift tidak valid.")
		return
	}
	note := strings.TrimSpace(c.PostForm("approval_note"))
	if utf8.RuneCountInString(note) > 500 {
		h.detail(c, 400, "Catatan maksimal 500 karakter.")
		return
	}
	reviewed, parseErr := strconv.Atoi(c.PostForm("cancelled_count"))
	if parseErr != nil || reviewed < 0 {
		h.detail(c, 400, "Muat ulang data sebelum menyetujui.")
		return
	}
	if err = h.Service.Approve(c.Request.Context(), response.Identity(c), id, reviewed, note, requestMetadata(c)); err != nil {
		if !errors.Is(err, ErrInput) && !errors.Is(err, ErrConflict) {
			h.fail(c, err)
		} else {
			h.detail(c, 409, err.Error())
		}
		return
	}
	c.Redirect(303, fmt.Sprintf("/shifts/%d?saved=approved", id))
}
func (h *Handler) fail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrForbidden):
		h.Render.Error(c, 403, err.Error())
	case errors.Is(err, ErrNotFound):
		h.Render.Error(c, 404, err.Error())
	case errors.Is(err, ErrInput):
		h.Render.Error(c, 400, err.Error())
	case errors.Is(err, ErrConflict):
		h.Render.Error(c, 409, err.Error())
	default:
		h.Render.ServerError(c, err)
	}
}

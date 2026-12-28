package store

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"mk_parkir_v2/internal/http/response"
)

type Handler struct {
	Service *Service
	Render  *response.Renderer
}

func (h *Handler) Routes(group *gin.RouterGroup, permission gin.HandlerFunc) {
	stores := group.Group("/stores", permission)
	stores.GET("", h.Index)
	stores.GET("/new", h.New)
	stores.POST("", h.Create)
	stores.GET("/:id/edit", h.Edit)
	stores.POST("/:id", h.Update)
	stores.POST("/:id/status", h.Status)
}

func listURL(filter Filter, page int) string {
	values := url.Values{}
	if filter.Query != "" {
		values.Set("q", filter.Query)
	}
	if filter.Status != "" {
		values.Set("status", filter.Status)
	}
	if page > 1 {
		values.Set("page", strconv.Itoa(page))
	}
	if encoded := values.Encode(); encoded != "" {
		return "/stores?" + encoded
	}
	return "/stores"
}

func (h *Handler) Index(c *gin.Context) {
	page, _ := strconv.Atoi(c.Query("page"))
	if page < 1 {
		page = 1
	}
	query := strings.TrimSpace(c.Query("q"))
	if utf8.RuneCountInString(query) > 100 {
		query = string([]rune(query)[:100])
	}
	filter := Filter{Query: query, Status: c.Query("status"), Page: page}
	if filter.Status != "active" && filter.Status != "inactive" {
		filter.Status = ""
	}
	result, err := h.Service.Repository.List(c.Request.Context(), response.Identity(c), filter)
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	first, last := result.Filter.Page-2, result.Filter.Page+2
	if first < 1 {
		first = 1
	}
	if last > result.Pages {
		last = result.Pages
	}
	for n := first; n <= last; n++ {
		result.PageLinks = append(result.PageLinks, PageLink{Number: n, URL: listURL(result.Filter, n), Current: n == result.Filter.Page})
	}
	messages := map[string]string{"created": "Store baru berhasil ditambahkan.", "updated": "Perubahan store berhasil disimpan.", "activated": "Store berhasil diaktifkan.", "deactivated": "Store berhasil dinonaktifkan. Riwayat transaksi tetap tersimpan."}
	h.Render.HTML(c, http.StatusOK, "stores", gin.H{"Title": "Store", "List": result, "Success": messages[c.Query("saved")], "PreviousURL": listURL(result.Filter, result.Previous), "NextURL": listURL(result.Filter, result.Next)})
}

func readInput(c *gin.Context) Input {
	version, _ := strconv.ParseInt(c.PostForm("version"), 10, 64)
	return Normalize(Input{Code: c.PostForm("code"), Name: c.PostForm("name"), Address: c.PostForm("address"), Timezone: c.PostForm("timezone"), ReceiptFooter: c.PostForm("receipt_footer"), Status: c.PostForm("is_active"), Version: version})
}

func (h *Handler) form(c *gin.Context, status int, input Input, id uint64, fields FieldErrors, message string) {
	title, action := "Tambah Store", "/stores"
	if id > 0 {
		title = "Edit Store"
		action = fmt.Sprintf("/stores/%d", id)
	}
	h.Render.HTML(c, status, "store-form", gin.H{"Title": title, "NavPath": "/stores", "Form": input, "StoreID": id, "Editing": id > 0, "Action": action, "Errors": fields, "Error": message, "Zones": Zones})
}

func (h *Handler) New(c *gin.Context) {
	if !response.Identity(c).Superadmin {
		h.Render.Error(c, http.StatusForbidden, ErrForbidden.Error())
		return
	}
	h.form(c, http.StatusOK, Input{Timezone: "Asia/Jakarta", Status: "1"}, 0, nil, "")
}

func (h *Handler) Create(c *gin.Context) {
	input := readInput(c)
	_, err := h.Service.Create(c.Request.Context(), response.Identity(c), input)
	if err != nil {
		h.formError(c, err, input, 0)
		return
	}
	c.Redirect(http.StatusSeeOther, "/stores?saved=created")
}

func storeID(c *gin.Context) (uint64, error) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		return 0, ErrNotFound
	}
	return id, nil
}

func (h *Handler) Edit(c *gin.Context) {
	id, err := storeID(c)
	if err != nil {
		h.Render.Error(c, http.StatusNotFound, ErrNotFound.Error())
		return
	}
	item, err := h.Service.Repository.Get(c.Request.Context(), response.Identity(c), id)
	if err != nil {
		h.formError(c, err, Input{}, id)
		return
	}
	status := "0"
	if item.Active {
		status = "1"
	}
	h.form(c, http.StatusOK, Input{Code: item.Code, Name: item.Name, Address: item.Address, Timezone: item.Timezone, ReceiptFooter: item.ReceiptFooter, Status: status, Version: item.Version()}, id, nil, "")
}

func (h *Handler) Update(c *gin.Context) {
	id, err := storeID(c)
	if err != nil {
		h.Render.Error(c, http.StatusNotFound, ErrNotFound.Error())
		return
	}
	input := readInput(c)
	if err := h.Service.Update(c.Request.Context(), response.Identity(c), id, input); err != nil {
		h.formError(c, err, input, id)
		return
	}
	c.Redirect(http.StatusSeeOther, "/stores?saved=updated")
}

func (h *Handler) Status(c *gin.Context) {
	id, err := storeID(c)
	if err != nil {
		h.Render.Error(c, http.StatusNotFound, ErrNotFound.Error())
		return
	}
	status := c.PostForm("is_active")
	version, err := strconv.ParseInt(c.PostForm("version"), 10, 64)
	if err != nil || version <= 0 || (status != "1" && status != "0") {
		h.Render.Error(c, http.StatusBadRequest, "Status atau versi store tidak valid. Muat ulang halaman.")
		return
	}
	if err := h.Service.SetStatus(c.Request.Context(), response.Identity(c), id, status == "1", version); err != nil {
		h.formError(c, err, Input{}, id)
		return
	}
	message := "deactivated"
	if status == "1" {
		message = "activated"
	}
	c.Redirect(http.StatusSeeOther, "/stores?saved="+message)
}

func (h *Handler) formError(c *gin.Context, err error, input Input, id uint64) {
	var fields FieldErrors
	switch {
	case errors.As(err, &fields):
		h.form(c, http.StatusUnprocessableEntity, input, id, fields, "Periksa kembali data yang ditandai di bawah.")
	case errors.Is(err, ErrNotFound):
		h.Render.Error(c, http.StatusNotFound, err.Error())
	case errors.Is(err, ErrForbidden):
		h.Render.Error(c, http.StatusForbidden, err.Error())
	case errors.Is(err, ErrConflict):
		if c.Request.URL.Path == fmt.Sprintf("/stores/%d/status", id) {
			h.Render.Error(c, http.StatusConflict, err.Error())
			return
		}
		h.form(c, http.StatusConflict, input, id, nil, err.Error())
	default:
		h.Render.ServerError(c, err)
	}
}

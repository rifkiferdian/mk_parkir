package user

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"mk_parkir_v2/internal/http/response"
	"mk_parkir_v2/internal/modules/access"
)

type Handler struct {
	Service *Service
	Render  *response.Renderer
}

func (h *Handler) Routes(group *gin.RouterGroup, permission gin.HandlerFunc) {
	routes := group.Group("/users", permission)
	routes.GET("", h.Index)
	routes.GET("/new", h.New)
	routes.POST("", h.Create)
	routes.GET("/:id/edit", h.Edit)
	routes.POST("/:id", h.Update)
	routes.POST("/:id/status", h.Status)
	routes.GET("/:id/access", h.global, h.AccessIndex)
	routes.GET("/:id/access/new", h.global, h.NewAssignment)
	routes.POST("/:id/access", h.global, h.CreateAssignment)
	routes.GET("/:id/access/:store/edit", h.global, h.EditAssignment)
	routes.POST("/:id/access/:store", h.global, h.UpdateAssignment)
	routes.POST("/:id/access/:store/status", h.global, h.AssignmentStatus)
}
func (h *Handler) global(c *gin.Context) {
	if !response.Identity(c).Superadmin {
		h.Render.Error(c, 403, access.ErrForbidden.Error())
		c.Abort()
		return
	}
	c.Next()
}
func userID(c *gin.Context) (uint64, error) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		return 0, access.ErrNotFound
	}
	return id, nil
}
func storeID(c *gin.Context) (uint64, error) {
	id, err := strconv.ParseUint(c.Param("store"), 10, 64)
	if err != nil || id == 0 {
		return 0, access.ErrNotFound
	}
	return id, nil
}
func listURL(filter Filter, page int) string {
	values := url.Values{}
	if filter.Query != "" {
		values.Set("q", filter.Query)
	}
	if filter.Status != "" {
		values.Set("status", filter.Status)
	}
	if filter.StoreID > 0 {
		values.Set("store_id", strconv.FormatUint(filter.StoreID, 10))
	}
	if page > 1 {
		values.Set("page", strconv.Itoa(page))
	}
	if query := values.Encode(); query != "" {
		return "/users?" + query
	}
	return "/users"
}
func (h *Handler) Index(c *gin.Context) {
	page, _ := strconv.Atoi(c.Query("page"))
	sid, _ := strconv.ParseUint(c.Query("store_id"), 10, 64)
	query := strings.TrimSpace(c.Query("q"))
	if len([]rune(query)) > 100 {
		query = string([]rune(query)[:100])
	}
	filter := Filter{Query: query, Status: c.Query("status"), Page: page, StoreID: sid}
	if filter.Status != "active" && filter.Status != "inactive" {
		filter.Status = ""
	}
	list, err := h.Service.Repository.List(c.Request.Context(), response.Identity(c), filter)
	if err != nil {
		h.fail(c, err)
		return
	}
	first, last := list.Filter.Page-2, list.Filter.Page+2
	if first < 1 {
		first = 1
	}
	if last > list.Pages {
		last = list.Pages
	}
	for n := first; n <= last; n++ {
		list.PageLinks = append(list.PageLinks, PageLink{Number: n, URL: listURL(list.Filter, n), Current: n == list.Filter.Page})
	}
	stores := []StoreChoice{}
	if response.Identity(c).Superadmin {
		stores, err = h.Service.Repository.Stores(c.Request.Context())
		if err != nil {
			h.fail(c, err)
			return
		}
	}
	messages := map[string]string{"created": "Pengguna baru berhasil ditambahkan.", "updated": "Data pengguna berhasil disimpan.", "status": "Status pengguna berhasil diperbarui."}
	h.Render.HTML(c, 200, "users", gin.H{"Title": "Pengguna", "List": list, "Stores": stores, "PreviousURL": listURL(list.Filter, list.Previous), "NextURL": listURL(list.Filter, list.Next), "Success": messages[c.Query("saved")]})
}
func (h *Handler) form(c *gin.Context, status int, id uint64, input Input, fields access.FieldErrors, message string) {
	title, action := "Tambah Pengguna", "/users"
	if id > 0 {
		title = "Edit Pengguna"
		action = fmt.Sprintf("/users/%d", id)
	}
	stores := []StoreChoice{}
	roles := []access.Role{}
	var err error
	if response.Identity(c).Superadmin {
		stores, err = h.Service.Repository.Stores(c.Request.Context())
		if err != nil {
			h.fail(c, err)
			return
		}
		all, err := h.Service.Access.Roles(c.Request.Context())
		if err != nil {
			h.fail(c, err)
			return
		}
		for _, role := range all {
			if !role.Global {
				roles = append(roles, role)
			}
		}
	}
	h.Render.HTML(c, status, "user-form", gin.H{"Title": title, "NavPath": "/users", "Action": action, "Form": input, "Editing": id > 0, "UserID": id, "Stores": stores, "Roles": roles, "Errors": fields, "Error": message})
}
func readInput(c *gin.Context) Input {
	version, _ := strconv.ParseInt(c.PostForm("version"), 10, 64)
	sid, _ := strconv.ParseUint(c.PostForm("store_id"), 10, 64)
	rid, _ := strconv.ParseUint(c.PostForm("role_id"), 10, 64)
	return Input{Name: strings.TrimSpace(c.PostForm("name")), Username: strings.TrimSpace(c.PostForm("username")), Password: c.PostForm("password"), Confirmation: c.PostForm("confirmation"), Status: c.PostForm("is_active"), Superadmin: c.PostForm("superadmin") == "1", StoreID: sid, RoleID: rid, Version: version}
}
func (h *Handler) New(c *gin.Context) {
	input := Input{Status: "1"}
	actor := response.Identity(c)
	if actor.Store != nil {
		input.StoreID = actor.Store.ID
	}
	if actor.Superadmin && input.StoreID > 0 {
		roles, err := h.Service.Access.Roles(c.Request.Context())
		if err != nil {
			h.fail(c, err)
			return
		}
		for _, role := range roles {
			if role.Name == "kasir" {
				input.RoleID = role.ID
				break
			}
		}
	}
	h.form(c, 200, 0, input, nil, "")
}
func (h *Handler) Edit(c *gin.Context) {
	id, err := userID(c)
	if err != nil {
		h.fail(c, err)
		return
	}
	item, err := h.Service.Repository.Get(c.Request.Context(), response.Identity(c), id)
	if err != nil {
		h.fail(c, err)
		return
	}
	if !item.Editable {
		h.fail(c, access.ErrNotFound)
		return
	}
	status := "0"
	if item.Active {
		status = "1"
	}
	h.form(c, 200, id, Input{Name: item.Name, Username: item.Username, Status: status, Superadmin: item.Superadmin, Version: item.Version()}, nil, "")
}
func (h *Handler) save(c *gin.Context, id uint64) {
	input := readInput(c)
	_, err := h.Service.Save(c.Request.Context(), response.Identity(c), id, input)
	if err != nil {
		var fields access.FieldErrors
		if errors.As(err, &fields) {
			h.form(c, 422, id, input, fields, "Periksa kembali data yang ditandai.")
			return
		}
		if errors.Is(err, access.ErrConflict) {
			h.form(c, 409, id, input, nil, err.Error())
			return
		}
		h.fail(c, err)
		return
	}
	message := "created"
	if id > 0 {
		message = "updated"
	}
	c.Redirect(303, "/users?saved="+message)
}
func (h *Handler) Create(c *gin.Context) { h.save(c, 0) }
func (h *Handler) Update(c *gin.Context) {
	id, err := userID(c)
	if err != nil {
		h.fail(c, err)
		return
	}
	h.save(c, id)
}
func (h *Handler) Status(c *gin.Context) {
	id, err := userID(c)
	if err != nil {
		h.fail(c, err)
		return
	}
	status := c.PostForm("is_active")
	if status != "0" && status != "1" {
		h.Render.Error(c, 400, "Status pengguna tidak valid.")
		return
	}
	version, _ := strconv.ParseInt(c.PostForm("version"), 10, 64)
	item, err := h.Service.Repository.Get(c.Request.Context(), response.Identity(c), id)
	if err != nil {
		h.fail(c, err)
		return
	}
	_, err = h.Service.Save(c.Request.Context(), response.Identity(c), id, Input{Name: item.Name, Username: item.Username, Status: status, Superadmin: item.Superadmin, Version: version})
	if err != nil {
		h.fail(c, err)
		return
	}
	c.Redirect(303, "/users?saved=status")
}
func (h *Handler) AccessIndex(c *gin.Context) {
	id, err := userID(c)
	if err != nil {
		h.fail(c, err)
		return
	}
	options, _, err := h.Service.AssignmentOptions(c.Request.Context(), response.Identity(c), id, 0)
	if err != nil {
		h.fail(c, err)
		return
	}
	message := ""
	if c.Query("saved") == "1" {
		message = "Penugasan akses pengguna berhasil disimpan."
	}
	h.Render.HTML(c, 200, "user-access", gin.H{"Title": "Akses Pengguna", "NavPath": "/users", "Options": options, "Success": message})
}
func (h *Handler) assignmentForm(c *gin.Context, status int, id uint64, input Assignment, editing bool, fields access.FieldErrors, message string) {
	sid := uint64(0)
	if editing {
		sid = input.StoreID
	}
	options, _, err := h.Service.AssignmentOptions(c.Request.Context(), response.Identity(c), id, sid)
	if err != nil {
		h.fail(c, err)
		return
	}
	roleSet, permissionSet := map[uint64]bool{}, map[uint64]bool{}
	for _, rid := range input.RoleIDs {
		roleSet[rid] = true
	}
	for _, pid := range input.PermissionIDs {
		permissionSet[pid] = true
	}
	for n := range options.Roles {
		options.Roles[n].Selected = roleSet[options.Roles[n].ID]
	}
	for g := range options.Groups {
		for p := range options.Groups[g].Items {
			options.Groups[g].Items[p].Selected = permissionSet[options.Groups[g].Items[p].ID]
		}
	}
	action := fmt.Sprintf("/users/%d/access", id)
	title := "Tambah Akses Store"
	if editing {
		action += fmt.Sprintf("/%d", input.StoreID)
		title = "Edit Akses Store"
	}
	h.Render.HTML(c, status, "assignment-form", gin.H{"Title": title, "NavPath": "/users", "Action": action, "Options": options, "Form": input, "Editing": editing, "Errors": fields, "Error": message})
}
func (h *Handler) NewAssignment(c *gin.Context) {
	id, err := userID(c)
	if err != nil {
		h.fail(c, err)
		return
	}
	_, input, err := h.Service.AssignmentOptions(c.Request.Context(), response.Identity(c), id, 0)
	if err != nil {
		h.fail(c, err)
		return
	}
	h.assignmentForm(c, 200, id, input, false, nil, "")
}
func (h *Handler) EditAssignment(c *gin.Context) {
	id, err := userID(c)
	if err != nil {
		h.fail(c, err)
		return
	}
	sid, err := storeID(c)
	if err != nil {
		h.fail(c, err)
		return
	}
	_, input, err := h.Service.AssignmentOptions(c.Request.Context(), response.Identity(c), id, sid)
	if err != nil {
		h.fail(c, err)
		return
	}
	h.assignmentForm(c, 200, id, input, true, nil, "")
}
func (h *Handler) saveAssignment(c *gin.Context, creating bool) {
	id, err := userID(c)
	if err != nil {
		h.fail(c, err)
		return
	}
	sid, _ := strconv.ParseUint(c.PostForm("store_id"), 10, 64)
	if !creating {
		sid, err = storeID(c)
		if err != nil {
			h.fail(c, err)
			return
		}
	}
	version, _ := strconv.ParseInt(c.PostForm("version"), 10, 64)
	input := Assignment{StoreID: sid, Status: c.PostForm("is_active"), RoleIDs: access.FormIDs(c.PostFormArray("roles")), PermissionIDs: access.FormIDs(c.PostFormArray("permissions")), Version: version}
	if err := h.Service.SaveAssignment(c.Request.Context(), response.Identity(c), id, input, creating); err != nil {
		var fields access.FieldErrors
		if errors.As(err, &fields) {
			h.assignmentForm(c, 422, id, input, !creating, fields, "Periksa kembali penugasan akses.")
			return
		}
		if errors.Is(err, access.ErrConflict) {
			h.assignmentForm(c, 409, id, input, !creating, nil, err.Error())
			return
		}
		h.fail(c, err)
		return
	}
	c.Redirect(303, fmt.Sprintf("/users/%d/access?saved=1", id))
}
func (h *Handler) CreateAssignment(c *gin.Context) { h.saveAssignment(c, true) }
func (h *Handler) UpdateAssignment(c *gin.Context) { h.saveAssignment(c, false) }
func (h *Handler) AssignmentStatus(c *gin.Context) {
	id, err := userID(c)
	if err != nil {
		h.fail(c, err)
		return
	}
	sid, err := storeID(c)
	if err != nil {
		h.fail(c, err)
		return
	}
	version, _ := strconv.ParseInt(c.PostForm("version"), 10, 64)
	status := c.PostForm("is_active")
	if status != "0" && status != "1" {
		h.Render.Error(c, 400, "Status penugasan tidak valid.")
		return
	}
	if err := h.Service.AssignmentStatus(c.Request.Context(), response.Identity(c), id, sid, status == "1", version); err != nil {
		h.fail(c, err)
		return
	}
	c.Redirect(303, fmt.Sprintf("/users/%d/access?saved=1", id))
}
func (h *Handler) fail(c *gin.Context, err error) {
	var fields access.FieldErrors
	switch {
	case errors.Is(err, access.ErrForbidden):
		h.Render.Error(c, 403, err.Error())
	case errors.Is(err, access.ErrNotFound):
		h.Render.Error(c, 404, err.Error())
	case errors.Is(err, access.ErrConflict):
		h.Render.Error(c, 409, err.Error())
	case errors.As(err, &fields):
		for _, message := range fields {
			h.Render.Error(c, 422, message)
			return
		}
	default:
		h.Render.ServerError(c, err)
	}
}

package accessui

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"mk_parkir_v2/internal/http/response"
	"mk_parkir_v2/internal/modules/access"
)

type Handler struct {
	Service *access.Service
	Render  *response.Renderer
}

func (h *Handler) global(c *gin.Context) {
	if identity := response.Identity(c); identity == nil || !identity.Superadmin {
		h.Render.Error(c, http.StatusForbidden, access.ErrForbidden.Error())
		c.Abort()
		return
	}
	c.Next()
}
func (h *Handler) Routes(group *gin.RouterGroup, permission gin.HandlerFunc) {
	routes := group.Group("/access", permission, h.global)
	routes.GET("", h.Index)
	routes.GET("/roles/new", h.NewRole)
	routes.POST("/roles", h.CreateRole)
	routes.GET("/roles/:id/edit", h.EditRole)
	routes.POST("/roles/:id", h.UpdateRole)
	routes.POST("/roles/:id/delete", h.DeleteRole)
	routes.GET("/permissions", h.PermissionIndex)
	routes.GET("/permissions/new", h.NewPermission)
	routes.POST("/permissions", h.CreatePermission)
	routes.GET("/permissions/:id/edit", h.EditPermission)
	routes.POST("/permissions/:id", h.UpdatePermission)
	routes.POST("/permissions/:id/delete", h.DeletePermission)
}
func routeID(c *gin.Context) (uint64, error) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		return 0, access.ErrNotFound
	}
	return id, nil
}
func (h *Handler) Index(c *gin.Context) {
	roles, err := h.Service.Roles(c.Request.Context())
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	permissions, err := h.Service.Permissions(c.Request.Context())
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	query := strings.TrimSpace(c.Query("q"))
	filtered := []access.Role{}
	assigned := 0
	for _, role := range roles {
		assigned += role.Users
		if query == "" || strings.Contains(strings.ToLower(role.Name+" "+role.Description), strings.ToLower(query)) {
			filtered = append(filtered, role)
		}
	}
	messages := map[string]string{"created": "Role berhasil ditambahkan.", "updated": "Role dan permission berhasil disimpan.", "deleted": "Role berhasil dihapus."}
	h.Render.HTML(c, http.StatusOK, "access-index", gin.H{"Title": "Role & Permission", "NavPath": "/access", "Roles": filtered, "RoleCount": len(roles), "PermissionCount": len(permissions), "AssignmentCount": assigned, "Query": query, "Success": messages[c.Query("saved")]})
}
func (h *Handler) roleForm(c *gin.Context, status int, id uint64, input access.RoleInput, fields access.FieldErrors, message string, builtin bool) {
	builtin = false
	if id > 0 {
		var err error
		builtin, err = h.Service.RoleBuiltin(c.Request.Context(), id)
		if err != nil {
			h.fail(c, err)
			return
		}
	}
	permissions, err := h.Service.Permissions(c.Request.Context())
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	action := "/access/roles"
	title := "Tambah Role"
	if id > 0 {
		action = fmt.Sprintf("/access/roles/%d", id)
		title = "Edit Role"
	}
	h.Render.HTML(c, status, "role-form", gin.H{"Title": title, "NavPath": "/access", "Action": action, "Form": input, "Editing": id > 0, "Builtin": builtin, "Groups": access.MarkPermissions(permissions, input.PermissionIDs), "Errors": fields, "Error": message, "RoleID": id})
}
func (h *Handler) NewRole(c *gin.Context) { h.roleForm(c, 200, 0, access.RoleInput{}, nil, "", false) }
func readRole(c *gin.Context) access.RoleInput {
	version, _ := strconv.ParseInt(c.PostForm("version"), 10, 64)
	return access.RoleInput{Name: c.PostForm("name"), Description: c.PostForm("description"), PermissionIDs: access.FormIDs(c.PostFormArray("permissions")), Version: version}
}
func (h *Handler) EditRole(c *gin.Context) {
	id, err := routeID(c)
	if err != nil {
		h.fail(c, err)
		return
	}
	roles, err := h.Service.Roles(c.Request.Context())
	if err != nil {
		h.fail(c, err)
		return
	}
	for _, role := range roles {
		if role.ID == id {
			if role.Global {
				h.Render.Error(c, 403, "Role superadmin memiliki akses global dan tidak perlu diubah.")
				return
			}
			input := access.RoleInput{Name: role.Name, Description: role.Description, Version: role.Version()}
			for _, p := range role.Permissions {
				input.PermissionIDs = append(input.PermissionIDs, p.ID)
			}
			h.roleForm(c, 200, id, input, nil, "", role.Builtin)
			return
		}
	}
	h.fail(c, access.ErrNotFound)
}
func (h *Handler) saveRole(c *gin.Context, id uint64) {
	input := readRole(c)
	_, err := h.Service.SaveRole(c.Request.Context(), response.Identity(c), id, input)
	if err != nil {
		var fields access.FieldErrors
		if errors.As(err, &fields) {
			h.roleForm(c, 422, id, input, fields, "Periksa kembali data formulir.", access.IsBuiltinRole(input.Name))
			return
		}
		if errors.Is(err, access.ErrConflict) {
			h.roleForm(c, 409, id, input, nil, err.Error(), access.IsBuiltinRole(input.Name))
			return
		}
		h.fail(c, err)
		return
	}
	message := "created"
	if id > 0 {
		message = "updated"
	}
	c.Redirect(303, "/access?saved="+message)
}
func (h *Handler) CreateRole(c *gin.Context) { h.saveRole(c, 0) }
func (h *Handler) UpdateRole(c *gin.Context) {
	id, err := routeID(c)
	if err != nil {
		h.fail(c, err)
		return
	}
	h.saveRole(c, id)
}
func (h *Handler) DeleteRole(c *gin.Context) {
	id, err := routeID(c)
	if err != nil {
		h.fail(c, err)
		return
	}
	version, _ := strconv.ParseInt(c.PostForm("version"), 10, 64)
	if err := h.Service.DeleteRole(c.Request.Context(), response.Identity(c), id, version); err != nil {
		h.fail(c, err)
		return
	}
	c.Redirect(303, "/access?saved=deleted")
}
func (h *Handler) PermissionIndex(c *gin.Context) {
	items, err := h.Service.Permissions(c.Request.Context())
	if err != nil {
		h.fail(c, err)
		return
	}
	query := strings.TrimSpace(c.Query("q"))
	filtered := []access.Permission{}
	for _, item := range items {
		if query == "" || strings.Contains(strings.ToLower(item.Name+" "+item.Description), strings.ToLower(query)) {
			filtered = append(filtered, item)
		}
	}
	messages := map[string]string{"created": "Permission berhasil ditambahkan.", "updated": "Permission berhasil disimpan.", "deleted": "Permission berhasil dihapus."}
	h.Render.HTML(c, 200, "permission-index", gin.H{"Title": "Permission", "NavPath": "/access", "Groups": access.Groups(filtered), "Count": len(items), "Query": query, "Success": messages[c.Query("saved")]})
}
func (h *Handler) permissionForm(c *gin.Context, status int, id uint64, input access.PermissionInput, fields access.FieldErrors, message string, builtin bool) {
	builtin = false
	if id > 0 {
		var err error
		builtin, err = h.Service.PermissionBuiltin(c.Request.Context(), id)
		if err != nil {
			h.fail(c, err)
			return
		}
	}
	title, action := "Tambah Permission", "/access/permissions"
	if id > 0 {
		title = "Edit Permission"
		action = fmt.Sprintf("/access/permissions/%d", id)
	}
	h.Render.HTML(c, status, "permission-form", gin.H{"Title": title, "NavPath": "/access", "Form": input, "Action": action, "Editing": id > 0, "PermissionID": id, "Builtin": builtin, "Errors": fields, "Error": message})
}
func (h *Handler) NewPermission(c *gin.Context) {
	h.permissionForm(c, 200, 0, access.PermissionInput{}, nil, "", false)
}
func (h *Handler) EditPermission(c *gin.Context) {
	id, err := routeID(c)
	if err != nil {
		h.fail(c, err)
		return
	}
	items, err := h.Service.Permissions(c.Request.Context())
	if err != nil {
		h.fail(c, err)
		return
	}
	for _, item := range items {
		if item.ID == id {
			h.permissionForm(c, 200, id, access.PermissionInput{Name: item.Name, Description: item.Description, Version: item.Version()}, nil, "", item.Builtin)
			return
		}
	}
	h.fail(c, access.ErrNotFound)
}
func (h *Handler) savePermission(c *gin.Context, id uint64) {
	version, _ := strconv.ParseInt(c.PostForm("version"), 10, 64)
	input := access.PermissionInput{Name: c.PostForm("name"), Description: c.PostForm("description"), Version: version}
	_, err := h.Service.SavePermission(c.Request.Context(), response.Identity(c), id, input)
	if err != nil {
		var fields access.FieldErrors
		if errors.As(err, &fields) {
			h.permissionForm(c, 422, id, input, fields, "Periksa kembali data formulir.", access.IsBuiltinPermission(input.Name))
			return
		}
		if errors.Is(err, access.ErrConflict) {
			h.permissionForm(c, 409, id, input, nil, err.Error(), access.IsBuiltinPermission(input.Name))
			return
		}
		h.fail(c, err)
		return
	}
	message := "created"
	if id > 0 {
		message = "updated"
	}
	c.Redirect(303, "/access/permissions?saved="+message)
}
func (h *Handler) CreatePermission(c *gin.Context) { h.savePermission(c, 0) }
func (h *Handler) UpdatePermission(c *gin.Context) {
	id, err := routeID(c)
	if err != nil {
		h.fail(c, err)
		return
	}
	h.savePermission(c, id)
}
func (h *Handler) DeletePermission(c *gin.Context) {
	id, err := routeID(c)
	if err != nil {
		h.fail(c, err)
		return
	}
	version, _ := strconv.ParseInt(c.PostForm("version"), 10, 64)
	if err := h.Service.DeletePermission(c.Request.Context(), response.Identity(c), id, version); err != nil {
		h.fail(c, err)
		return
	}
	c.Redirect(303, "/access/permissions?saved=deleted")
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

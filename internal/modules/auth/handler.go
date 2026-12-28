package auth

import (
	"database/sql"
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"mk_parkir_v2/internal/config"
	"mk_parkir_v2/internal/http/response"
)

type attempt struct {
	Count int
	Until time.Time
}
type limiter struct {
	mu      sync.Mutex
	entries map[string]attempt
}

func (l *limiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	for key, item := range l.entries {
		if now.After(item.Until) {
			delete(l.entries, key)
		}
	}
	item := l.entries[key]
	if item.Count >= 5 || len(l.entries) >= 10000 {
		return false
	}
	if item.Count == 0 {
		item.Until = now.Add(15 * time.Minute)
	}
	item.Count++
	l.entries[key] = item
	return true
}
func (l *limiter) clear(key string) { l.mu.Lock(); defer l.mu.Unlock(); delete(l.entries, key) }

type Handler struct {
	Service *Service
	Config  config.Config
	Render  *response.Renderer
	limits  limiter
}

func NewHandler(s *Service, cfg config.Config, r *response.Renderer) *Handler {
	return &Handler{Service: s, Config: cfg, Render: r, limits: limiter{entries: map[string]attempt{}}}
}

func (h *Handler) cookie(c *gin.Context, token string, remove bool) {
	maxAge := int(h.Config.SessionTTL.Seconds())
	expires := time.Now().Add(h.Config.SessionTTL)
	if remove {
		maxAge = -1
		expires = time.Unix(1, 0)
	}
	http.SetCookie(c.Writer, &http.Cookie{Name: h.Config.CookieName, Value: token, Path: "/", HttpOnly: true, Secure: h.Config.CookieSecure, SameSite: http.SameSiteLaxMode, MaxAge: maxAge, Expires: expires})
}

func (h *Handler) Session() gin.HandlerFunc {
	return func(c *gin.Context) {
		token, _ := c.Cookie(h.Config.CookieName)
		if token != "" {
			identity, err := h.Service.Identity(c.Request.Context(), token)
			if err == nil {
				c.Set("identity", identity)
			} else if errors.Is(err, sql.ErrNoRows) {
				h.cookie(c, "", true)
			} else {
				h.Render.ServerError(c, err)
				c.Abort()
				return
			}
		}
		c.Next()
	}
}

func (h *Handler) Required() gin.HandlerFunc {
	return func(c *gin.Context) {
		if response.Identity(c) == nil {
			c.Redirect(http.StatusSeeOther, "/login")
			c.Abort()
			return
		}
		c.Next()
	}
}
func (h *Handler) Permission(name string) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := response.Identity(c)
		if id == nil || !id.Can(name) {
			h.Render.Error(c, http.StatusForbidden, "Anda belum memiliki izin untuk mengakses halaman ini. Hubungi admin untuk mengatur akses store Anda.")
			c.Abort()
			return
		}
		c.Next()
	}
}

func (h *Handler) LoginPage(c *gin.Context) {
	if response.Identity(c) != nil {
		c.Redirect(http.StatusSeeOther, "/dashboard")
		return
	}
	setup, err := h.Service.NeedsSetup(c.Request.Context())
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	if setup {
		c.Redirect(http.StatusSeeOther, "/setup")
		return
	}
	h.Render.HTML(c, http.StatusOK, "login", gin.H{"Title": "Masuk", "Created": c.Query("created") == "1", "LoggedOut": c.Query("logout") == "1"})
}

func (h *Handler) Login(c *gin.Context) {
	username := strings.TrimSpace(c.PostForm("username"))
	if !h.limits.allow(c.ClientIP()) {
		h.Render.HTML(c, http.StatusTooManyRequests, "login", gin.H{"Title": "Masuk", "Error": "Terlalu banyak percobaan. Coba lagi dalam 15 menit.", "Username": username})
		return
	}
	old, _ := c.Cookie(h.Config.CookieName)
	token, err := h.Service.Login(c.Request.Context(), username, c.PostForm("password"), old)
	if errors.Is(err, ErrCredentials) {
		h.Render.HTML(c, http.StatusUnauthorized, "login", gin.H{"Title": "Masuk", "Error": err.Error(), "Username": username})
		return
	}
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	h.limits.clear(c.ClientIP())
	h.cookie(c, token, false)
	c.Redirect(http.StatusSeeOther, "/dashboard")
}

func (h *Handler) SetupPage(c *gin.Context) {
	if !h.setupAllowed(c) {
		return
	}
	h.Render.HTML(c, http.StatusOK, "setup", gin.H{"Title": "Buat akun pertama"})
}
func (h *Handler) setupAllowed(c *gin.Context) bool {
	ip := net.ParseIP(c.ClientIP())
	if ip == nil || !ip.IsLoopback() {
		h.Render.Error(c, http.StatusForbidden, "Pembuatan akun pertama dilakukan melalui localhost pada komputer server.")
		return false
	}
	setup, err := h.Service.NeedsSetup(c.Request.Context())
	if err != nil {
		h.Render.ServerError(c, err)
		return false
	}
	if !setup {
		c.Redirect(http.StatusSeeOther, "/login")
		return false
	}
	return true
}
func (h *Handler) Setup(c *gin.Context) {
	if !h.setupAllowed(c) {
		return
	}
	if !h.limits.allow("setup:" + c.ClientIP()) {
		h.Render.Error(c, http.StatusTooManyRequests, "Terlalu banyak percobaan. Coba lagi dalam 15 menit.")
		return
	}
	name, username := strings.TrimSpace(c.PostForm("name")), strings.TrimSpace(c.PostForm("username"))
	err := h.Service.Setup(c.Request.Context(), name, username, c.PostForm("password"), c.PostForm("confirmation"))
	if err != nil {
		if errors.Is(err, ErrSetupClosed) {
			c.Redirect(http.StatusSeeOther, "/login")
			return
		}
		if validation := ValidateSetup(name, username, c.PostForm("password"), c.PostForm("confirmation")); validation != nil {
			h.Render.HTML(c, http.StatusUnprocessableEntity, "setup", gin.H{"Title": "Buat akun pertama", "Error": validation.Error(), "Name": name, "Username": username})
			return
		}
		h.Render.ServerError(c, err)
		return
	}
	c.Redirect(http.StatusSeeOther, "/login?created=1")
}

func (h *Handler) Logout(c *gin.Context) {
	token, _ := c.Cookie(h.Config.CookieName)
	if err := h.Service.Logout(c.Request.Context(), token); err != nil {
		h.Render.ServerError(c, err)
		return
	}
	h.cookie(c, "", true)
	c.Redirect(http.StatusSeeOther, "/login?logout=1")
}

func (h *Handler) SwitchStore(c *gin.Context) {
	identity := response.Identity(c)
	storeID, err := strconv.ParseUint(c.PostForm("store_id"), 10, 64)
	if err != nil {
		h.Render.Error(c, http.StatusBadRequest, "Store tidak valid.")
		return
	}
	if err := h.Service.SwitchStore(c.Request.Context(), identity, storeID); errors.Is(err, ErrStoreAccess) {
		h.Render.Error(c, http.StatusForbidden, err.Error())
		return
	} else if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	c.Redirect(http.StatusSeeOther, "/dashboard")
}

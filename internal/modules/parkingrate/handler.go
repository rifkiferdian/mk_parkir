package parkingrate

import (
	"database/sql"
	"errors"
	"github.com/gin-gonic/gin"
	"github.com/go-sql-driver/mysql"
	"mk_parkir_v2/internal/http/response"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"
)

type Handler struct {
	DB     *sql.DB
	Render *response.Renderer
}
type Rate struct {
	ID      uint64
	Name    string
	Amount  int64
	Active  bool
	Version string
	Icon    string
}

func (h *Handler) Routes(g *gin.RouterGroup, permission gin.HandlerFunc) {
	r := g.Group("/parking-rates", permission)
	r.GET("", h.Index)
	r.POST("", h.Save)
	r.POST("/:id/delete", h.Delete)
}
func (h *Handler) Index(c *gin.Context) {
	identity := response.Identity(c)
	if identity.Store == nil {
		h.Render.Error(c, 400, "Pilih store terlebih dahulu.")
		return
	}
	rows, err := h.DB.QueryContext(c.Request.Context(), "SELECT id,name,amount_rupiah,is_active,icon,DATE_FORMAT(updated_at,'%Y-%m-%d %H:%i:%s.%f') FROM parking_rates WHERE store_id=? ORDER BY is_active DESC,name,id", identity.Store.ID)
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	defer rows.Close()
	rates := []Rate{}
	for rows.Next() {
		var rate Rate
		if err = rows.Scan(&rate.ID, &rate.Name, &rate.Amount, &rate.Active, &rate.Icon, &rate.Version); err != nil {
			h.Render.ServerError(c, err)
			return
		}
		rates = append(rates, rate)
	}
	if err = rows.Err(); err != nil {
		h.Render.ServerError(c, err)
		return
	}
	active := 0
	for _, rate := range rates {
		if rate.Active {
			active++
		}
	}
	h.Render.HTML(c, 200, "parking-rates", gin.H{"Title": "Tarif Parkir", "Rates": rates, "ActiveCount": active, "InactiveCount": len(rates) - active, "Success": c.Query("saved") == "1"})
}
func (h *Handler) Save(c *gin.Context) {
	identity := response.Identity(c)
	if identity.Store == nil {
		h.Render.Error(c, 400, "Pilih store terlebih dahulu.")
		return
	}
	name := strings.TrimSpace(c.PostForm("name"))
	amount, err := strconv.ParseInt(c.PostForm("amount"), 10, 64)
	active := c.PostForm("active") == "1"
	if name == "" || utf8.RuneCountInString(name) > 100 || err != nil || amount < 0 {
		h.Render.Error(c, 400, "Isi nama tarif maksimal 100 karakter dan nominal rupiah bulat minimal 0.")
		return
	}
	icon := c.PostForm("icon")
	if icon == "" {
		icon = "fa-tags"
	}
	switch icon {
	case "fa-tags", "fa-motorcycle", "fa-car", "fa-bicycle", "fa-truck", "fa-bus":
	default:
		h.Render.Error(c, 400, "Pilih ikon tarif yang tersedia.")
		return
	}
	var result sql.Result
	if c.PostForm("id") == "" {
		result, err = h.DB.ExecContext(c.Request.Context(), "INSERT INTO parking_rates (store_id,name,amount_rupiah,is_active,icon) VALUES (?,?,?,?,?)", identity.Store.ID, name, amount, active, icon)
	} else {
		id, parseErr := strconv.ParseUint(c.PostForm("id"), 10, 64)
		if parseErr != nil || id == 0 {
			h.Render.Error(c, 400, "Tarif tidak valid.")
			return
		}
		result, err = h.DB.ExecContext(c.Request.Context(), "UPDATE parking_rates SET name=?,amount_rupiah=?,is_active=?,icon=?,updated_at=CURRENT_TIMESTAMP(6) WHERE id=? AND store_id=? AND updated_at=?", name, amount, active, icon, id, identity.Store.ID, c.PostForm("version"))
	}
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
		h.Render.Error(c, 409, "Data tarif berubah atau tidak tersedia. Muat ulang halaman lalu coba kembali.")
		return
	}
	c.Redirect(http.StatusSeeOther, "/parking-rates?saved=1")
}
func (h *Handler) Delete(c *gin.Context) {
	identity := response.Identity(c)
	if identity.Store == nil {
		h.Render.Error(c, 400, "Pilih store terlebih dahulu.")
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		h.Render.Error(c, 400, "Tarif tidak valid.")
		return
	}
	result, err := h.DB.ExecContext(c.Request.Context(), "DELETE FROM parking_rates WHERE id=? AND store_id=? AND updated_at=?", id, identity.Store.ID, c.PostForm("version"))
	if err != nil {
		var dbErr *mysql.MySQLError
		if errors.As(err, &dbErr) && dbErr.Number == 1451 {
			h.Render.Error(c, 409, "Tarif sudah digunakan dalam transaksi. Ubah status tarif menjadi nonaktif.")
			return
		}
		h.Render.ServerError(c, err)
		return
	}
	count, err := result.RowsAffected()
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	if count == 0 {
		h.Render.Error(c, 409, "Tarif berubah atau sudah dihapus. Muat ulang halaman.")
		return
	}
	c.Redirect(http.StatusSeeOther, "/parking-rates?saved=1")
}

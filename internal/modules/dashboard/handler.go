package dashboard

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"mk_parkir_v2/internal/http/response"
)

type Handler struct {
	Repository *Repository
	Render     *response.Renderer
}

func (h *Handler) Index(c *gin.Context) {
	summary, err := h.Repository.Summary(c.Request.Context(), response.Identity(c))
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	h.Render.HTML(c, http.StatusOK, "dashboard", gin.H{"Title": "Dashboard", "Summary": summary})
}

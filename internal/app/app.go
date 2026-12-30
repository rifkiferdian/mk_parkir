package app

import (
	"context"
	"database/sql"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"mk_parkir_v2/internal/config"
	"mk_parkir_v2/internal/http/middleware"
	"mk_parkir_v2/internal/http/response"
	"mk_parkir_v2/internal/modules/access"
	accessui "mk_parkir_v2/internal/modules/access/ui"
	"mk_parkir_v2/internal/modules/auth"
	"mk_parkir_v2/internal/modules/dashboard"
	"mk_parkir_v2/internal/modules/parking"
	"mk_parkir_v2/internal/modules/parkingrate"
	"mk_parkir_v2/internal/modules/report"
	"mk_parkir_v2/internal/modules/shift"
	"mk_parkir_v2/internal/modules/store"
	"mk_parkir_v2/internal/modules/user"
)

func Router(db *sql.DB, cfg config.Config) (http.Handler, error) {
	if cfg.Environment == "production" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery())
	if err := r.SetTrustedProxies(nil); err != nil {
		return nil, err
	}
	r.SetFuncMap(response.Funcs())
	r.LoadHTMLGlob("web/templates/*.html")
	r.Static("/static", "web/static")
	r.GET("/health", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if err := db.PingContext(ctx); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unavailable"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	render := &response.Renderer{AppName: cfg.AppName}
	permissions := &access.Service{DB: db}
	service, err := auth.NewService(db, permissions, cfg.SessionTTL)
	if err != nil {
		return nil, err
	}
	authentication := auth.NewHandler(service, cfg, render)
	r.Use(middleware.CSRF(cfg.CookieSecure), authentication.Session())
	r.GET("/", func(c *gin.Context) {
		target := "/login"
		if response.Identity(c) != nil {
			target = response.Identity(c).HomePath()
		}
		c.Redirect(http.StatusSeeOther, target)
	})
	r.GET("/login", authentication.LoginPage)
	r.POST("/login", authentication.Login)
	r.GET("/setup", authentication.SetupPage)
	r.POST("/setup", authentication.Setup)
	protected := r.Group("/", authentication.Required())
	protected.POST("/logout", authentication.Logout)
	protected.POST("/store/switch", authentication.SwitchStore)
	dash := &dashboard.Handler{Repository: &dashboard.Repository{DB: db}, Render: render}
	protected.GET("/dashboard", authentication.Permission("dashboard.view"), dash.Index)
	stores := &store.Handler{Service: &store.Service{Repository: &store.Repository{DB: db}}, Render: render}
	stores.Routes(protected, authentication.Permission("stores.manage"))
	rates := &parkingrate.Handler{DB: db, Render: render}
	rates.Routes(protected, authentication.Permission("parkingrates.manage"))
	shifts := &shift.Handler{Service: &shift.Service{DB: db}, Render: render}
	protected.GET("/shifts", authentication.Permission("shifts.view"), shifts.Index)
	protected.GET("/shifts/:id/receipt", authentication.Permission("shifts.view"), shifts.ClosingReceipt)
	protected.GET("/shifts/:id/transactions.pdf", authentication.Permission("shifts.print"), shifts.PrintTransactions)
	protected.GET("/shifts/:id", authentication.Permission("shifts.view"), shifts.Detail)
	protected.POST("/shifts", authentication.Permission("shifts.manage"), shifts.Open)
	protected.POST("/shifts/:id/resume", authentication.Permission("shifts.manage"), shifts.Resume)
	protected.POST("/shifts/:id/close", authentication.Permission("shifts.manage"), shifts.Close)
	protected.POST("/shifts/:id/approve", authentication.Permission("shifts.approve"), shifts.Approve)
	payments := &parking.Handler{DB: db, Render: render}
	payments.Routes(protected, authentication.Permission("parking.pay"))
	protected.GET("/parking/:id/refund", authentication.Permission("parking.view"), payments.RefundPage)
	protected.POST("/parking/:id/refund", authentication.Permission("parking.refund"), payments.RecordRefund)
	protected.POST("/parking/:id/cancel", authentication.Permission("parking.cancel"), payments.Cancel)
	protected.GET("/parking/:id/activity", authentication.Permission("parking.view"), payments.Activity)
	protected.GET("/parking/export.xlsx", authentication.Permission("parking.view"), payments.ExportHistory)
	protected.GET("/parking", authentication.Permission("parking.view"), payments.History)
	protected.GET("/parking/history/:id", authentication.Permission("parking.view"), authentication.Permission("parking.receipt.print"), payments.Receipt)
	reports := &report.Handler{Repository: &report.Repository{DB: db}, Render: render}
	protected.GET("/reports/stores", authentication.Permission("reports.crossstore"), reports.CrossStore)
	protected.GET("/reports", authentication.Permission("reports.view"), reports.Index)
	users := &user.Handler{Service: &user.Service{Repository: &user.Repository{DB: db}, Access: permissions}, Render: render}
	users.Routes(protected, authentication.Permission("users.manage"))
	accessPages := &accessui.Handler{Service: permissions, Render: render}
	accessPages.Routes(protected, authentication.Permission("access.manage"))
	for _, menu := range response.Menus {
		if !menu.Planned {
			continue
		}
		protected.GET(menu.Path, authentication.Permission(menu.Permission), func(c *gin.Context) {
			render.HTML(c, http.StatusOK, "planned", gin.H{"Title": menu.Label, "Menu": menu})
		})
	}
	r.NoRoute(func(c *gin.Context) { render.Error(c, http.StatusNotFound, "Halaman yang Anda cari tidak ditemukan.") })
	return http.NewCrossOriginProtection().Handler(r), nil
}

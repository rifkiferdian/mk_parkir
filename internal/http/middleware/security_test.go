package middleware

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestCSRF(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(CSRF(false))
	router.GET("/", func(c *gin.Context) { c.String(200, c.GetString("csrf")) })
	router.POST("/", func(c *gin.Context) { c.Status(204) })
	initial := httptest.NewRecorder()
	router.ServeHTTP(initial, httptest.NewRequest("GET", "/", nil))
	token := initial.Body.String()
	cookie := initial.Result().Cookies()[0]
	if len(token) != 64 || !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode {
		t.Fatal("CSRF cookie not secured")
	}
	for _, tc := range []struct {
		token  string
		cookie bool
		status int
	}{{token, true, 204}, {"wrong", true, 403}, {token, false, 403}, {"", true, 403}} {
		req := httptest.NewRequest("POST", "/", strings.NewReader(url.Values{"_csrf": {tc.token}}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if tc.cookie {
			req.AddCookie(cookie)
		}
		result := httptest.NewRecorder()
		router.ServeHTTP(result, req)
		if result.Code != tc.status {
			t.Fatalf("got %d want %d", result.Code, tc.status)
		}
	}
}

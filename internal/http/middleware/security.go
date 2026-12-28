package middleware

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

func Token() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func CSRF(secure bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		c.Header("Referrer-Policy", "same-origin")
		token, _ := c.Cookie("mk_csrf")
		decoded, err := hex.DecodeString(token)
		valid := err == nil && len(decoded) == 32
		if c.Request.Method == http.MethodGet || c.Request.Method == http.MethodHead {
			if !valid {
				token, err = Token()
				if err != nil {
					c.AbortWithStatus(http.StatusInternalServerError)
					return
				}
				http.SetCookie(c.Writer, &http.Cookie{Name: "mk_csrf", Value: token, Path: "/", HttpOnly: true, Secure: secure, SameSite: http.SameSiteStrictMode})
			}
		} else {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16*1024)
			submitted := c.PostForm("_csrf")
			if submitted == "" {
				submitted = c.GetHeader("X-CSRF-Token")
			}
			if !valid || subtle.ConstantTimeCompare([]byte(token), []byte(submitted)) != 1 {
				c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "Sesi formulir kedaluwarsa. Muat ulang halaman lalu coba kembali."})
				return
			}
		}
		c.Set("csrf", token)
		c.Next()
	}
}

func SafeName(name string) string {
	fields := strings.Fields(name)
	if len(fields) == 0 {
		return "Pengguna"
	}
	return fields[0]
}

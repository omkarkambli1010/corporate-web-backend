// Package api is the HTTP surface the website calls.
package api

import (
	"crypto/subtle"
	"errors"
	"log"
	"net/http"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"

	"corporate-web-backend/internal/config"
	"corporate-web-backend/internal/store"
)

var slugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,79}$`)

func New(cfg config.Config, st *store.Store) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	// No proxy sits in front of this service, so no forwarding header is trusted.
	_ = r.SetTrustedProxies(nil)
	r.Use(gin.Recovery(), cors(cfg.AllowedOrigins), securityHeaders())

	r.GET("/healthz", func(c *gin.Context) {
		if err := st.Ping(c.Request.Context()); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"ok": false})
			return
		}
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	// Every route is /api/v1/public/<action-name>/<params>: a static action name
	// that says what the call does, then the dynamic part. Keep that pattern for
	// new endpoints, and update the website's callers (corporate-web-rev
	// src/server/cms) in the same change.
	pub := r.Group("/api/v1/public", bearer(cfg.Token))

	// GET /api/v1/public/get-page/:slug - the published payload of one page
	// ({seo, page, sections, menus, footer, settings}); 404 for an unknown or
	// disabled page.
	pub.GET("/get-page/:slug", func(c *gin.Context) {
		slug := strings.ToLower(c.Param("slug"))
		if !slugRe.MatchString(slug) {
			fail(c, http.StatusNotFound, "not_found", "No published page.")
			return
		}
		serve(c, func() ([]byte, error) { return st.Page(c.Request.Context(), slug) })
	})

	// GET /api/v1/public/get-site - site settings, menus and footer.
	pub.GET("/get-site", func(c *gin.Context) {
		serve(c, func() ([]byte, error) { return st.Site(c.Request.Context()) })
	})
	return r
}

// serve wraps a payload as {"ok":true,"data":...}, the shape the website already reads.
func serve(c *gin.Context, load func() ([]byte, error)) {
	body, err := load()
	switch {
	case errors.Is(err, store.ErrNotFound):
		fail(c, http.StatusNotFound, "not_found", "No published content.")
	case err != nil:
		log.Printf("payload error: %v", err)
		fail(c, http.StatusServiceUnavailable, "unavailable", "Content is temporarily unavailable.")
	default:
		c.Header("Cache-Control", "public, max-age=5")
		c.Data(http.StatusOK, "application/json; charset=utf-8", append(append([]byte(`{"ok":true,"data":`), body...), '}'))
	}
}

func fail(c *gin.Context, status int, code, msg string) {
	c.AbortWithStatusJSON(status, gin.H{"ok": false, "error": gin.H{"code": code, "message": msg}})
}

func bearer(expected string) gin.HandlerFunc {
	return func(c *gin.Context) {
		got := strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer ")
		// An empty configured token must never match an empty header.
		if expected == "" || subtle.ConstantTimeCompare([]byte(got), []byte(expected)) != 1 {
			fail(c, http.StatusUnauthorized, "unauthorized", "Invalid or missing bearer token.")
			return
		}
		c.Next()
	}
}

func securityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Referrer-Policy", "no-referrer")
		c.Header("X-Frame-Options", "DENY")
		c.Header("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		c.Header("Cross-Origin-Resource-Policy", "cross-origin")
		c.Next()
	}
}

func cors(allowed []string) gin.HandlerFunc {
	set := map[string]bool{}
	for _, o := range allowed {
		set[o] = true
	}
	return func(c *gin.Context) {
		if o := c.GetHeader("Origin"); o != "" && set[o] {
			c.Header("Access-Control-Allow-Origin", o)
			c.Header("Vary", "Origin")
			c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type")
			c.Header("Access-Control-Allow-Methods", "GET, OPTIONS")
			c.Header("Access-Control-Max-Age", "600")
		}
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}


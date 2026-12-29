// Package htmxapi:
//
//	hx := htmxapi.New(htmxapi.Config{Router: r})
//	err := hx.Init()
//
// Routes: GET /js/htmx.min.js  GET /js/htmx.js  GET /js/config.json
// Custom: Config{Prefix: "/assets/js", AutoVary: true, Meta: map[string]any{"defaultSwap": "outerHTML"}}
package htmxapi

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"maps"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

//go:embed web/htmx.min.js
var web embed.FS

var defaultMeta = []byte(`{"mode":"same-origin"}`)

// Config [Public]: settings and dependencies.
type Config struct {
	Router      gin.IRouter    // nil -> no routes, helpers and template Funcs still work
	Prefix      string         // "/js" (default)
	CacheMaxAge time.Duration  // 7 * 24 * time.Hour (default), < 0 -> no-cache
	AutoVary    bool           // true -> sets Vary: HX-Request on every response
	Meta        map[string]any // htmx.config overrides, e.g. {"defaultSwap": "outerHTML"}
}

// Module [Public]: serves htmx 4 and provides Go and template helpers for hypermedia apps.
type Module struct {
	config Config
	script []byte
	etag   string
	meta   []byte
}

// New [Public]: creates the module.
func New(config Config) *Module {
	if config.Prefix == "" {
		config.Prefix = "/js"
	}
	if config.CacheMaxAge == 0 {
		config.CacheMaxAge = 7 * 24 * time.Hour
	}
	return &Module{config: config}
}

// Init [Public]: validates settings and mounts script and config routes.
func (m *Module) Init() error {
	c := &m.config
	if !strings.HasPrefix(c.Prefix, "/") {
		return fmt.Errorf("htmx-api: Prefix %q must start with /", c.Prefix)
	}
	if c.Prefix != "/" {
		c.Prefix = strings.TrimRight(c.Prefix, "/")
	}
	data, err := web.ReadFile("web/htmx.min.js")
	if err != nil {
		return fmt.Errorf("htmx-api: %w", err)
	}
	sum := sha256.Sum256(data)
	m.script = data
	m.etag = `"` + hex.EncodeToString(sum[:16]) + `"`

	meta := map[string]any{"mode": "same-origin"}
	maps.Copy(meta, c.Meta)
	encoded, err := json.Marshal(meta)
	if err != nil {
		return fmt.Errorf("htmx-api: Meta: %w", err)
	}
	m.meta = encoded

	if c.Router == nil {
		return nil
	}
	if c.AutoVary {
		c.Router.Use(m.Middleware())
	}
	c.Router.GET(m.ScriptPath(), m.handleScript)
	c.Router.GET(m.join("htmx.js"), m.handleScript)
	c.Router.GET(m.ConfigPath(), m.handleConfig)
	return nil
}

// ScriptPath [Public]: returns the URL path of htmx.min.js.
func (m *Module) ScriptPath() string { return m.join("htmx.min.js") }

// ConfigPath [Public]: returns the URL path of config.json.
func (m *Module) ConfigPath() string { return m.join("config.json") }

// ScriptTag [Public]: returns a defer script tag for htmx.min.js.
func (m *Module) ScriptTag() template.HTML {
	return template.HTML(`<script src="` + html.EscapeString(m.ScriptPath()) + `" defer></script>`)
}

// MetaTag [Public]: returns the htmx-config meta tag for the HTML head.
func (m *Module) MetaTag() template.HTML {
	meta := m.meta
	if len(meta) == 0 {
		meta = defaultMeta
	}
	return template.HTML(`<meta name="htmx-config" content="` + html.EscapeString(string(meta)) + `">`)
}

// MetaJSON [Public]: returns the encoded htmx.config JSON bytes.
func (m *Module) MetaJSON() []byte {
	if len(m.meta) == 0 {
		return append([]byte(nil), defaultMeta...)
	}
	out := make([]byte, len(m.meta))
	copy(out, m.meta)
	return out
}

// Middleware [Public]: adds Vary: HX-Request to responses.
func (m *Module) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		Vary(c)
		c.Next()
	}
}

// RequireHTMX [Public]: requires HX-Request: true, or redirects to fallback or returns 400.
func RequireHTMX(fallback ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if IsHTMX(c) {
			c.Next()
			return
		}
		if len(fallback) > 0 && fallback[0] != "" {
			c.Redirect(http.StatusFound, fallback[0])
			c.Abort()
			return
		}
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "htmx request required"})
	}
}

// handleScript [Route]: GET /js/htmx.min.js
func (m *Module) handleScript(c *gin.Context) {
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("ETag", m.etag)
	if m.config.CacheMaxAge > 0 {
		seconds := int(m.config.CacheMaxAge.Seconds())
		c.Header("Cache-Control", fmt.Sprintf("public, max-age=%d", seconds))
	} else {
		c.Header("Cache-Control", "no-cache")
	}
	if match := c.GetHeader("If-None-Match"); match != "" && match == m.etag {
		c.Status(http.StatusNotModified)
		return
	}
	c.Data(http.StatusOK, "text/javascript; charset=utf-8", m.script)
}

// handleConfig [Route]: GET /js/config.json
func (m *Module) handleConfig(c *gin.Context) {
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, "application/json; charset=utf-8", m.meta)
}

// join [Private]: appends a file name to the configured prefix.
func (m *Module) join(file string) string {
	if m.config.Prefix == "/" {
		return "/" + file
	}
	return m.config.Prefix + "/" + file
}

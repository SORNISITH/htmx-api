package htmxapi

import (
	"bytes"
	"encoding/json"
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestInitAndServe(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	m := New(Config{
		Router:   r,
		AutoVary: true,
		Meta:     map[string]any{"defaultSwap": "outerHTML"},
	})
	if err := m.Init(); err != nil {
		t.Fatal(err)
	}
	if m.ScriptPath() != "/js/htmx.min.js" || m.ConfigPath() != "/js/config.json" {
		t.Fatalf("unexpected paths: %s %s", m.ScriptPath(), m.ConfigPath())
	}

	for _, path := range []string{"/js/htmx.min.js", "/js/htmx.js"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != http.StatusOK || !strings.Contains(w.Header().Get("Content-Type"), "javascript") {
			t.Fatalf("%s: status=%d ct=%s", path, w.Code, w.Header().Get("Content-Type"))
		}
		if !strings.Contains(w.Body.String(), "4.0.2") {
			t.Fatalf("%s: expected htmx 4.0.2 script", path)
		}
		if w.Header().Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(w.Header().Get("Cache-Control"), "max-age=") {
			t.Fatalf("%s: headers=%v", path, w.Header())
		}
		if !strings.Contains(w.Header().Get("Vary"), "HX-Request") {
			t.Fatalf("%s: missing Vary: HX-Request", path)
		}
		etag := w.Header().Get("ETag")
		req304 := httptest.NewRequest("GET", path, nil)
		req304.Header.Set("If-None-Match", etag)
		w304 := httptest.NewRecorder()
		r.ServeHTTP(w304, req304)
		if w304.Code != http.StatusNotModified {
			t.Fatalf("%s: expected 304, got %d", path, w304.Code)
		}
	}

	wCfg := httptest.NewRecorder()
	r.ServeHTTP(wCfg, httptest.NewRequest("GET", "/js/config.json", nil))
	if wCfg.Code != http.StatusOK {
		t.Fatalf("config.json: status=%d", wCfg.Code)
	}
	var cfg map[string]any
	if err := json.Unmarshal(wCfg.Body.Bytes(), &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg["mode"] != "same-origin" || cfg["defaultSwap"] != "outerHTML" {
		t.Fatalf("unexpected config: %v", cfg)
	}
}

func TestConfigValidationAndPrefix(t *testing.T) {
	gin.SetMode(gin.TestMode)
	if err := New(Config{Prefix: "js"}).Init(); err == nil {
		t.Fatal("expected error for prefix without leading slash")
	}
	if err := New(Config{}).Init(); err != nil {
		t.Fatalf("zero config without router should succeed: %v", err)
	}
	r := gin.New()
	m := New(Config{Router: r, Prefix: "/assets/js/", CacheMaxAge: -time.Second})
	if err := m.Init(); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/assets/js/htmx.min.js", nil))
	if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("status=%d cc=%s", w.Code, w.Header().Get("Cache-Control"))
	}
}

func TestRequestAndResponseHelpers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/items", func(c *gin.Context) {
		info := Request(c)
		if !info.IsHTMX || !info.Boosted || info.Target != "div#list" || info.Source != "button#btn" {
			t.Fatalf("unexpected RequestInfo: %+v", info)
		}
		Render(c, func(g *gin.Context) {
			g.String(http.StatusOK, "full")
		}, func(g *gin.Context) {
			Fragment(g, http.StatusOK, "partial")
		})
	})
	r.GET("/noswap", func(c *gin.Context) { NoSwap(c) })
	r.POST("/go", func(c *gin.Context) {
		PushURL(c, "/next")
		ReplaceURL(c, "/replaced")
		Retarget(c, "#other")
		Reswap(c, "outerHTML")
		Reselect(c, "#inner")
		Trigger(c, "saved", " ", "notified")
		Redirect(c, "/done")
	})
	r.POST("/detail", func(c *gin.Context) {
		if err := TriggerDetail(c, map[string]any{"toast": map[string]string{"msg": "ok"}}); err != nil {
			t.Fatal(err)
		}
		if err := Location(c, LocationOptions{Path: "/dash", Target: "#main", Transition: true}); err != nil {
			t.Fatal(err)
		}
		Refresh(c)
		c.Status(http.StatusOK)
	})
	r.GET("/only-htmx", RequireHTMX("/home"), func(c *gin.Context) {
		c.String(http.StatusOK, "ok")
	})
	r.GET("/only-htmx-400", RequireHTMX(), func(c *gin.Context) {
		c.String(http.StatusOK, "ok")
	})

	req := httptest.NewRequest("GET", "/items", nil)
	req.Header.Set("HX-Request", "true")
	req.Header.Set("HX-Request-Type", "partial")
	req.Header.Set("HX-Boosted", "true")
	req.Header.Set("HX-Target", "div#list")
	req.Header.Set("HX-Source", "button#btn")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Body.String() != "partial" || !strings.Contains(w.Header().Get("Vary"), "HX-Request") {
		t.Fatalf("got %q vary=%q", w.Body.String(), w.Header().Get("Vary"))
	}

	reqFull := httptest.NewRequest("GET", "/items", nil)
	reqFull.Header.Set("HX-Request", "true")
	reqFull.Header.Set("HX-Request-Type", "full")
	reqFull.Header.Set("HX-Boosted", "true")
	reqFull.Header.Set("HX-Target", "div#list")
	reqFull.Header.Set("HX-Source", "button#btn")
	wFull := httptest.NewRecorder()
	r.ServeHTTP(wFull, reqFull)
	if wFull.Body.String() != "full" {
		t.Fatalf("HX-Request-Type=full expected full, got %q", wFull.Body.String())
	}

	reqRestore := httptest.NewRequest("GET", "/items", nil)
	reqRestore.Header.Set("HX-Request", "true")
	reqRestore.Header.Set("HX-Boosted", "true")
	reqRestore.Header.Set("HX-History-Restore-Request", "true")
	reqRestore.Header.Set("HX-Target", "div#list")
	reqRestore.Header.Set("HX-Source", "button#btn")
	wRestore := httptest.NewRecorder()
	r.ServeHTTP(wRestore, reqRestore)
	if wRestore.Body.String() != "full" {
		t.Fatalf("history restore expected full, got %q", wRestore.Body.String())
	}

	wNoSwap := httptest.NewRecorder()
	r.ServeHTTP(wNoSwap, httptest.NewRequest("GET", "/noswap", nil))
	if wNoSwap.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", wNoSwap.Code)
	}

	reqGo := httptest.NewRequest("POST", "/go", nil)
	reqGo.Header.Set("HX-Request", "true")
	wGo := httptest.NewRecorder()
	r.ServeHTTP(wGo, reqGo)
	if wGo.Code != http.StatusOK || wGo.Header().Get("HX-Redirect") != "/done" || wGo.Header().Get("HX-Trigger") != "saved, notified" {
		t.Fatalf("headers=%v", wGo.Header())
	}

	wGoPlain := httptest.NewRecorder()
	r.ServeHTTP(wGoPlain, httptest.NewRequest("POST", "/go", nil))
	if wGoPlain.Code != http.StatusFound || wGoPlain.Header().Get("Location") != "/done" {
		t.Fatalf("plain redirect status=%d headers=%v", wGoPlain.Code, wGoPlain.Header())
	}

	wDetail := httptest.NewRecorder()
	r.ServeHTTP(wDetail, httptest.NewRequest("POST", "/detail", nil))
	if wDetail.Header().Get("HX-Refresh") != "true" || !strings.Contains(wDetail.Header().Get("HX-Location"), `"/dash"`) || !strings.Contains(wDetail.Header().Get("HX-Trigger"), `"toast"`) {
		t.Fatalf("detail headers=%v", wDetail.Header())
	}

	wReq1 := httptest.NewRecorder()
	r.ServeHTTP(wReq1, httptest.NewRequest("GET", "/only-htmx", nil))
	if wReq1.Code != http.StatusFound || wReq1.Header().Get("Location") != "/home" {
		t.Fatalf("RequireHTMX fallback got %d", wReq1.Code)
	}
	wReq2 := httptest.NewRecorder()
	r.ServeHTTP(wReq2, httptest.NewRequest("GET", "/only-htmx-400", nil))
	if wReq2.Code != http.StatusBadRequest {
		t.Fatalf("RequireHTMX 400 got %d", wReq2.Code)
	}
}

func TestTemplatesPartialsAndOOB(t *testing.T) {
	m := New(Config{Prefix: "/assets", Meta: map[string]any{"transitions": true}})
	if err := m.Init(); err != nil {
		t.Fatal(err)
	}
	tmpl := template.Must(template.New("page").Funcs(m.Funcs()).Parse(
		`{{hxMeta}}{{hxScript}}<button {{hxPost "/save" "#box"}} {{hxSwap "outerHTML"}} {{hxConfirm "Sure?"}}>Save</button>`,
	))
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, nil); err != nil {
		t.Fatal(err)
	}
	got := buf.String()
	for _, want := range []string{
		`<meta name="htmx-config"`,
		`<script src="/assets/htmx.min.js" defer></script>`,
		`hx-post="/save" hx-target="#box"`,
		`hx-swap="outerHTML"`,
		`hx-confirm="Sure?"`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %s", want, got)
		}
	}

	partial := string(Partial("#messages", "beforeend", "<span>hi</span>"))
	if partial != `<hx-partial hx-target="#messages" hx-swap="beforeend"><span>hi</span></hx-partial>` {
		t.Fatalf("unexpected Partial: %s", partial)
	}
	oob := string(OOB(`bad"id`, "", "<span>1</span>"))
	if !strings.Contains(oob, `id="bad&#34;id" hx-swap-oob="true"`) {
		t.Fatalf("unexpected OOB: %s", oob)
	}

	tmplAll := template.Must(template.New("all").Funcs(Funcs()).Parse(
		`<a {{hxGet "/a" "#x"}} {{hxPut "/b"}} {{hxPatch "/c"}} {{hxDelete "/d"}} {{hxQuery "/q" "#res"}} {{hxAction "/act"}} {{hxMethod "POST"}} {{hxBoost true}} {{hxConfig "timeout:5s"}} {{hxStatus "422" "target:#err"}} {{hxSelectOOB "#nav"}} {{hxPreserve}} {{hxTrigger "click"}} {{hxInclude "#f"}} {{hxVals .}} {{hxHeaders .}}>go</a>`,
	))
	var allBuf bytes.Buffer
	if err := tmplAll.Execute(&allBuf, map[string]int{"page": 2}); err != nil {
		t.Fatal(err)
	}
	allOut := allBuf.String()
	for _, want := range []string{
		`hx-get="/a" hx-target="#x"`,
		`hx-put="/b"`,
		`hx-patch="/c"`,
		`hx-delete="/d"`,
		`hx-query="/q" hx-target="#res"`,
		`hx-action="/act"`,
		`hx-method="POST"`,
		`hx-boost:inherited="true"`,
		`hx-config="timeout:5s"`,
		`hx-status:422="target:#err"`,
		`hx-select-oob="#nav"`,
		`hx-preserve`,
		`hx-trigger="click"`,
		`hx-include="#f"`,
		`hx-vals="{&#34;page&#34;:2}"`,
		`hx-headers="{&#34;page&#34;:2}"`,
	} {
		if !strings.Contains(allOut, want) {
			t.Fatalf("missing %q in %s", want, allOut)
		}
	}

	if _, err := hxStatus("bad!", "swap:none"); err == nil {
		t.Fatal("expected error for invalid hxStatus code")
	}

	r := gin.New()
	r.GET("/vary", func(c *gin.Context) {
		c.Writer.Header().Add("Vary", "Accept-Encoding")
		c.Writer.Header().Add("Vary", "Origin")
		Vary(c)
		Vary(c)
		c.Status(http.StatusOK)
	})
	wVary := httptest.NewRecorder()
	r.ServeHTTP(wVary, httptest.NewRequest("GET", "/vary", nil))
	if gotVary := wVary.Header().Get("Vary"); gotVary != "Accept-Encoding, Origin, HX-Request" {
		t.Fatalf("unexpected Vary: %q", gotVary)
	}
}

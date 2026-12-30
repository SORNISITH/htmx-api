package main

import (
	"bytes"
	"fmt"
	"html"
	"html/template"
	"log"
	"net/http"
	"strings"
	"sync/atomic"

	htmxapi "github.com/SORNISITH/htmx-api"
	themeui "github.com/SORNISITH/theme-ui"
	"github.com/gin-gonic/gin"
)

// main [Private]: starts the htmx-api example server.
func main() {
	r, err := newRouter()
	if err != nil {
		log.Fatal(err)
	}
	log.Println("open http://127.0.0.1:8080")
	log.Fatal(r.Run("127.0.0.1:8080"))
}

// newRouter [Private]: mounts plain HTML routes showing each htmx and htmx-api behavior.
func newRouter() (*gin.Engine, error) {
	r := gin.Default()
	if err := themeui.New(themeui.Config{Router: r, Pick: func(c *gin.Context) themeui.Theme {
		name, _ := c.Cookie("theme")
		theme, _ := themeui.Find(name)
		return theme
	}}).Init(); err != nil {
		return nil, err
	}
	hx := htmxapi.New(htmxapi.Config{
		Router:   r,
		AutoVary: true,
	})
	if err := hx.Init(); err != nil {
		return nil, err
	}

	var count atomic.Int64
	page := template.Must(template.New("home").Funcs(hx.Funcs()).Parse(homeHTML))
	pageTwo := template.Must(template.New("two").Parse(pageTwoHTML))

	renderHome := func(c *gin.Context, notice string) {
		var buf bytes.Buffer
		name, _ := c.Cookie("theme")
		theme, _ := themeui.Find(name)
		err := page.Execute(&buf, gin.H{
			"Count":       count.Load(),
			"Notice":      notice,
			"Themes":      themeui.Themes,
			"Theme":       theme,
			"DemoVals":    map[string]any{"draft": true},
			"DemoHeaders": map[string]string{"X-Demo": "htmx4"},
		})
		if err != nil {
			c.String(http.StatusInternalServerError, err.Error())
			return
		}
		c.Data(http.StatusOK, "text/html; charset=utf-8", buf.Bytes())
	}

	// Swap whole page (browser / hx-boost) vs swap part of page (htmx target).
	r.GET("/", func(c *gin.Context) {
		if name, set := c.GetQuery("theme"); set && c.GetHeader("HX-Request") != "true" {
			if theme, ok := themeui.Find(name); ok {
				c.SetCookie("theme", theme.Name, 0, "/", "", false, true)
			} else {
				c.SetCookie("theme", "", -1, "/", "", false, true)
			}
			c.Redirect(http.StatusSeeOther, "/")
			return
		}
		notice := ""
		if from := c.Query("from"); from != "" {
			notice = "Loaded via " + from
		}
		htmxapi.Render(c, func(g *gin.Context) {
			renderHome(g, notice)
		}, func(g *gin.Context) {
			n := count.Add(1)
			htmxapi.Fragment(g, http.StatusOK,
				fmt.Sprintf(`<p>Swapped ONLY this part of the page (#%d). Full HTML was skipped (<code>HX-Request-Type: partial</code>).</p>`, n)+
					logPartial(g, "htmxapi.Render -> partial fragment"))
		})
	})

	r.GET("/page-two", func(c *gin.Context) {
		htmxapi.Render(c, func(g *gin.Context) {
			name, _ := g.Cookie("theme")
			theme, _ := themeui.Find(name)
			var buf bytes.Buffer
			if err := pageTwo.Execute(&buf, gin.H{"Themes": themeui.Themes, "Theme": theme}); err != nil {
				g.String(http.StatusInternalServerError, err.Error())
				return
			}
			g.Data(http.StatusOK, "text/html; charset=utf-8", buf.Bytes())
		}, func(g *gin.Context) {
			htmxapi.Fragment(g, http.StatusOK,
				`<!doctype html><html><body><h1>Page Two (swapped whole body via hx-boost)</h1><p>Only body was swapped by htmx without full browser reload.</p><p><a href="/" hx-boost="true">Back to Page One</a></p></body></html>`)
		})
	})

	// Swap modes: innerHTML, outerHTML, beforeend, afterbegin, delete.
	r.GET("/swap/inner", htmxapi.RequireHTMX("/"), func(c *gin.Context) {
		n := count.Add(1)
		htmxapi.Fragment(c, http.StatusOK,
			fmt.Sprintf(`Replaced inner content (#%d).`, n)+logPartial(c, `hx-swap="innerHTML"`))
	})

	r.GET("/swap/outer", htmxapi.RequireHTMX("/"), func(c *gin.Context) {
		n := count.Add(1)
		htmxapi.Fragment(c, http.StatusOK,
			fmt.Sprintf(`<div id="outer-box"><b>Replaced the whole #outer-box element (#%d).</b> <button hx-get="/swap/outer" hx-target="#outer-box" hx-swap="outerHTML">Swap outerHTML again</button></div>`, n)+
				logPartial(c, `hx-swap="outerHTML"`))
	})

	r.POST("/swap/append", htmxapi.RequireHTMX("/"), func(c *gin.Context) {
		n := count.Add(1)
		htmxapi.Fragment(c, http.StatusOK,
			fmt.Sprintf(`<li>Appended item #%d <button hx-delete="/swap/item" hx-target="closest li" hx-swap="outerHTML swapEmpty:true">Remove</button></li>`, n)+
				logPartial(c, `hx-swap="beforeend"`))
	})

	r.DELETE("/swap/item", htmxapi.RequireHTMX("/"), func(c *gin.Context) {
		htmxapi.Fragment(c, http.StatusOK, logPartial(c, `hx-swap="outerHTML swapEmpty:true" (removed row)`))
	})

	// Swap multiple parts at once: <hx-partial> + hx-swap-oob.
	r.POST("/demo/multi", htmxapi.RequireHTMX("/"), func(c *gin.Context) {
		n := count.Add(1)
		body := fmt.Sprintf(`<p>Main box updated (#%d).</p>`, n) +
			string(htmxapi.Partial("#partial-badge", "innerHTML", fmt.Sprintf("%d", n))) +
			string(htmxapi.OOB("oob-box", "innerHTML", fmt.Sprintf("OOB box also updated (#%d).", n))) +
			logPartial(c, "htmxapi.Partial + htmxapi.OOB")
		htmxapi.Fragment(c, http.StatusOK, body)
	})

	// Server overrides: Retarget, Reswap, Reselect.
	r.POST("/demo/retarget", htmxapi.RequireHTMX("/"), func(c *gin.Context) {
		htmxapi.Retarget(c, "#override-box")
		htmxapi.Reswap(c, "innerHTML")
		htmxapi.Fragment(c, http.StatusOK,
			`<p>Server sent <code>HX-Retarget: #override-box</code> so it swapped here instead.</p>`+
				logPartial(c, "htmxapi.Retarget + htmxapi.Reswap"))
	})

	r.GET("/demo/reselect", htmxapi.RequireHTMX("/"), func(c *gin.Context) {
		htmxapi.Reselect(c, "#pick-me")
		htmxapi.Fragment(c, http.StatusOK,
			`<div><p>Ignored text</p><p id="pick-me">Only #pick-me was kept by <code>HX-Reselect</code>.</p></div>`+
				logPartial(c, "htmxapi.Reselect"))
	})

	// URL & navigation: PushURL, ReplaceURL, Redirect, Location.
	r.POST("/demo/push-url", htmxapi.RequireHTMX("/"), func(c *gin.Context) {
		htmxapi.PushURL(c, "/items/42")
		htmxapi.Fragment(c, http.StatusOK,
			`<p>URL changed to <code>/items/42</code> without reloading.</p>`+logPartial(c, "htmxapi.PushURL"))
	})

	r.POST("/demo/replace-url", htmxapi.RequireHTMX("/"), func(c *gin.Context) {
		htmxapi.ReplaceURL(c, "/")
		htmxapi.Fragment(c, http.StatusOK,
			`<p>URL replaced back to <code>/</code>.</p>`+logPartial(c, "htmxapi.ReplaceURL"))
	})

	r.GET("/items/:id", func(c *gin.Context) {
		renderHome(c, "Direct page load at "+html.EscapeString(c.Request.URL.Path))
	})

	r.POST("/demo/redirect", func(c *gin.Context) {
		htmxapi.Redirect(c, "/?from=htmxapi.Redirect")
	})

	r.POST("/demo/location", htmxapi.RequireHTMX("/"), func(c *gin.Context) {
		_ = htmxapi.Location(c, htmxapi.LocationOptions{
			Path:   "/?from=htmxapi.Location",
			Target: "body",
		})
		c.Status(http.StatusOK)
	})

	// Events, status codes, NoSwap, RequireHTMX, hxAction/hxMethod/hxVals/hxHeaders.
	r.POST("/demo/trigger", htmxapi.RequireHTMX("/"), func(c *gin.Context) {
		_ = htmxapi.TriggerDetail(c, map[string]any{"demo:ping": map[string]string{"from": "server"}})
		htmxapi.Fragment(c, http.StatusOK,
			`<p>Fired <code>HX-Trigger: demo:ping</code>.</p>`+logPartial(c, "htmxapi.TriggerDetail"))
	})

	r.GET("/demo/ping-listener", func(c *gin.Context) {
		n := count.Add(1)
		htmxapi.Fragment(c, http.StatusOK, fmt.Sprintf(`Listener received <code>demo:ping</code> (#%d).`, n))
	})

	r.POST("/demo/status", htmxapi.RequireHTMX("/"), func(c *gin.Context) {
		val := strings.TrimSpace(c.PostForm("code"))
		if val == "" {
			htmxapi.Fragment(c, http.StatusUnprocessableEntity,
				`<p><b>422 error</b> swapped into <code>#status-err</code> via <code>hx-status:422</code>.</p>`+
					logPartial(c, "422 + hx-status:422"))
			return
		}
		htmxapi.Fragment(c, http.StatusOK,
			fmt.Sprintf(`<p>200 OK: %s</p>`, html.EscapeString(val))+
				string(htmxapi.Partial("#status-err", "innerHTML", ""))+
				logPartial(c, "200 OK"))
	})

	r.POST("/demo/noswap", htmxapi.RequireHTMX("/"), func(c *gin.Context) {
		htmxapi.Trigger(c, "demo:ping")
		htmxapi.NoSwap(c)
	})

	r.GET("/demo/only-htmx", htmxapi.RequireHTMX(), func(c *gin.Context) {
		htmxapi.Fragment(c, http.StatusOK,
			`<p>Allowed because <code>HX-Request: true</code> was sent.</p>`+logPartial(c, "htmxapi.RequireHTMX"))
	})

	r.POST("/demo/action", htmxapi.RequireHTMX("/"), func(c *gin.Context) {
		htmxapi.Fragment(c, http.StatusOK,
			fmt.Sprintf(`<p>Got draft=%s, header X-Demo=%s</p>`,
				html.EscapeString(c.PostForm("draft")), html.EscapeString(c.GetHeader("X-Demo")))+
				logPartial(c, "hxAction + hxMethod + hxVals + hxHeaders"))
	})

	return r, nil
}

// logPartial [Private]: returns an <hx-partial> updating #log with the parsed htmx request info.
func logPartial(c *gin.Context, action string) string {
	info := htmxapi.Request(c)
	return string(htmxapi.Partial("#log", "innerHTML", fmt.Sprintf(
		"Action: %s\nHX-Request: %v | HX-Request-Type: %q | HX-Boosted: %v\nHX-Source: %q | HX-Target: %q | HX-Current-URL: %q",
		html.EscapeString(action), info.IsHTMX, info.RequestType, info.Boosted, info.Source, info.Target, info.CurrentURL,
	)))
}

const pageTwoHTML = `<!doctype html>
<html lang="en">
<head><meta charset="utf-8"><title>Page Two</title>
<style>body{margin:0;padding:1rem;font:16px/1.5 var(--nz-font,system-ui,sans-serif);background:var(--nz-bg,#f2f2f2);color:var(--nz-text,#222)}a{color:var(--nz-primary,#1f5fa8)}select{font:inherit;padding:.3rem;border:1px solid var(--nz-line,#ccc);background:var(--nz-panel,#fff);color:var(--nz-text,#222);border-radius:var(--nz-round,0)}</style></head>
<body>
  <div style="display:flex;justify-content:flex-end"><label>Theme <select onchange="location='/?theme='+this.value"><option value="">Default</option>{{range .Themes}}<option value="{{.Name}}" {{if eq .Name $.Theme.Name}}selected{{end}}>{{.Name}}</option>{{end}}</select></label></div>
  <h1>Page Two</h1>
  <p>Full page load (non-htmx).</p>
  <p><a href="/">Back</a></p>
</body>
</html>
`

const homeHTML = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <title>htmx-api Example</title>
  {{hxMeta}}
  {{hxScript}}
  <style>
  body{margin:0;padding:1rem;font:16px/1.5 var(--nz-font,system-ui,sans-serif);background:var(--nz-bg,#f2f2f2);color:var(--nz-text,#222)}
  main{max-width:52rem;margin:auto}
  .bar{display:flex;justify-content:flex-end}
  button,input,select{font:inherit;padding:.4rem .6rem;border:1px solid var(--nz-line,#ccc);background:var(--nz-panel,#fff);color:var(--nz-text,#222);border-radius:var(--nz-round,0)}
  button{background:var(--nz-primary,#1f5fa8);color:var(--nz-on-primary,#fff);border-color:var(--nz-primary,#1f5fa8);cursor:pointer}
  a{color:var(--nz-primary,#1f5fa8)}
  fieldset,pre{border:var(--nz-border,1px solid #ccc);border-radius:var(--nz-round,0);background:var(--nz-panel,#fff)}
  pre{padding:.6rem;white-space:pre-wrap}
  </style>
</head>
<body>
<main>
  <div class="bar">
    <label>Theme <select onchange="location='/?theme='+this.value"><option value="">Default</option>{{range .Themes}}<option value="{{.Name}}" {{if eq .Name $.Theme.Name}}selected{{end}}>{{.Name}}</option>{{end}}</select></label>
  </div>
  <h1>htmx-api Example (htmx 4.0.2)</h1>
  <p>Serving <a href="/js/htmx.min.js">/js/htmx.min.js</a> and <a href="/js/config.json">/js/config.json</a>.</p>
  {{if .Notice}}<p><b>{{.Notice}}</b></p>{{end}}

  <fieldset>
    <legend>Last Request Info (<code>htmxapi.Request(c)</code>)</legend>
    <pre id="log">Click any button below to see what htmx sent and what htmx-api did.</pre>
  </fieldset>
  <br>

  <h2>1. Swap part of a page vs swap whole page</h2>
  <p>
    <button id="btn-part" {{hxGet "/" "#part-out"}}>Swap ONLY #part-out (partial)</button>
    <a href="/page-two" {{hxBoost}}>Swap whole body to Page Two (hx-boost)</a>
    <a href="/page-two">Normal browser link to Page Two</a>
  </p>
  <div id="part-out">[#part-out]</div>
  <hr>

  <h2>2. Swap modes (innerHTML, outerHTML, beforeend, remove)</h2>
  <p>
    <button {{hxGet "/swap/inner" "#inner-box"}} {{hxSwap "innerHTML"}}>Swap innerHTML</button>
    <button {{hxGet "/swap/outer" "#outer-box"}} {{hxSwap "outerHTML"}}>Swap outerHTML</button>
    <button {{hxPost "/swap/append" "#list"}} {{hxSwap "beforeend"}}>Append item (beforeend)</button>
  </p>
  <div id="inner-box">[#inner-box]</div>
  <div id="outer-box">[#outer-box]</div>
  <ul id="list"></ul>
  <hr>

  <h2>3. Swap multiple parts at once (&lt;hx-partial&gt; + hx-swap-oob)</h2>
  <p>
    <button {{hxPost "/demo/multi" "#multi-out"}}>Update main + badge + OOB</button>
    Badge (#partial-badge): <b id="partial-badge">{{.Count}}</b>
  </p>
  <div id="multi-out">[#multi-out]</div>
  <div id="oob-box">[#oob-box]</div>
  <hr>

  <h2>4. Server overrides target / swap / select</h2>
  <p>
    <button {{hxPost "/demo/retarget" "#origin-box"}}>Retarget + Reswap (server moves swap to #override-box)</button>
    <button {{hxGet "/demo/reselect" "#origin-box"}}>Reselect (server keeps only #pick-me)</button>
  </p>
  <div id="origin-box">[#origin-box]</div>
  <div id="override-box">[#override-box]</div>
  <hr>

  <h2>5. URL &amp; Navigation (PushURL, ReplaceURL, Redirect, Location)</h2>
  <p>
    <button {{hxPost "/demo/push-url" "#nav-out"}}>PushURL (/items/42)</button>
    <button {{hxPost "/demo/replace-url" "#nav-out"}}>ReplaceURL (/)</button>
    <button {{hxPost "/demo/redirect"}}>Redirect</button>
    <button {{hxPost "/demo/location"}}>Location (client-side)</button>
  </p>
  <div id="nav-out">[#nav-out]</div>
  <hr>

  <h2>6. Events, Status 422, NoSwap (204), RequireHTMX, hxAction</h2>
  <p>
    <button {{hxPost "/demo/trigger" "#event-out"}}>Fire HX-Trigger</button>
    <button {{hxPost "/demo/noswap" "#event-out"}}>NoSwap (204)</button>
  </p>
  <div id="event-out">[#event-out]</div>
  <div id="ping-out" {{hxGet "/demo/ping-listener" "#ping-out"}} {{hxTrigger "demo:ping from:body"}}>[waiting for demo:ping]</div>

  <form {{hxPost "/demo/status" "#status-out"}} {{hxStatus "422" "target:#status-err"}}>
    <input name="code" placeholder="empty = 422, text = 200">
    <button type="submit">Test hx-status:422</button>
  </form>
  <div id="status-err"></div>
  <div id="status-out">[#status-out]</div>

  <p>
    <button {{hxGet "/demo/only-htmx" "#guard-out"}}>Call RequireHTMX via htmx</button>
    <a href="/demo/only-htmx" target="_blank">Open RequireHTMX directly (400 JSON)</a>
    <button {{hxAction "/demo/action"}} {{hxMethod "POST"}} {{hxTarget "#guard-out"}} {{hxVals .DemoVals}} {{hxHeaders .DemoHeaders}}>Test hxAction + hxVals + hxHeaders</button>
  </p>
  <div id="guard-out">[#guard-out]</div>
</main>
</body>
</html>
`

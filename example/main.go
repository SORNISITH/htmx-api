package main

import (
	"bytes"
	_ "embed"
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

//go:embed index.html
var homeHTML string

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
<style>body{margin:0;padding:1rem;font:16px/1.5 var(--nz-font,system-ui,sans-serif);background:var(--nz-bg,#f2f2f2);color:var(--nz-text,#222)}a{color:var(--nz-primary,#1f5fa8)}</style></head>
<body>
  <h1>Page Two</h1>
  <p>Full page load (non-htmx).</p>
  <p><a href="/">Back</a></p>
</body>
</html>
`

# htmx-api: htmx 4 server and helpers for Gin

**[Example](https://sornisith.github.io/example/htmx-api)**

Serves self-hosted htmx 4.0.2 and provides Gin request/response helpers and `html/template` functions. Works with `guard-api` CSP `Scripts: []string{"'self'"}` without a CDN or inline scripts.

## Configuration

```go
hx := htmxapi.New(htmxapi.Config{Router: r})
err := hx.Init()
```

Run the interactive example:

```bash
cd example && go run .
```

### Config

| Field | Type | Default |
| --- | --- | --- |
| `Router` | `gin.IRouter` | none; `nil` skips routes, helpers still work |
| `Prefix` | `string` | `"/js"` |
| `CacheMaxAge` | `time.Duration` | `7 * 24 * time.Hour`; `< 0` disables public cache |
| `AutoVary` | `bool` | `false`; `true` sets `Vary: HX-Request` on every route |
| `Meta` | `map[string]any` | `{"mode": "same-origin"}` merged with your values |

## Custom

```go
hx := htmxapi.New(htmxapi.Config{
	Router:   r,
	Prefix:   "/assets/js",
	AutoVary: true,
	Meta:     map[string]any{"defaultSwap": "outerHTML", "transitions": true},
})
err := hx.Init()

page := template.New("page.html").Funcs(hx.Funcs())
```

```html
<head>
  {{hxMeta}}
  {{hxScript}}
</head>
<button {{hxPost "/notes" "#notes"}} {{hxSwap "beforeend"}} {{hxConfig "timeout:5s"}}>Add</button>
```

```go
r.GET("/notes", func(c *gin.Context) {
	htmxapi.Render(c, fullPageHandler, func(g *gin.Context) {
		htmxapi.Fragment(g, 200, "<li>Saved</li>")
	})
})

r.POST("/notes", htmxapi.RequireHTMX("/notes"), func(c *gin.Context) {
	htmxapi.Trigger(c, "notes:changed")
	htmxapi.PushURL(c, "/notes")
	htmxapi.Fragment(c, 200, "<li>New</li>"+string(htmxapi.Partial("#count", "innerHTML", "1")))
})
```

## API

- `htmxapi.New(config Config) *Module`, `(m *Module) Init() error`
- `(m *Module) ScriptPath() string`, `(m *Module) ConfigPath() string`
- `(m *Module) ScriptTag() template.HTML`, `(m *Module) MetaTag() template.HTML`, `(m *Module) MetaJSON() []byte`
- `(m *Module) Funcs() template.FuncMap`, `htmxapi.Funcs(prefix ...string) template.FuncMap`
- `(m *Module) Middleware() gin.HandlerFunc`, `htmxapi.RequireHTMX(fallback ...string) gin.HandlerFunc`
- `htmxapi.Request(c) RequestInfo`, `IsHTMX(c) bool`, `IsBoosted(c) bool`, `IsHistoryRestore(c) bool`, `RequestType(c) string`, `WantPartial(c) bool`
- `htmxapi.Vary(c)`, `Render(c, full, partial)`, `Fragment(c, status, body)`, `NoSwap(c)`
- `htmxapi.Partial(target, swap, innerHTML) template.HTML`, `OOB(id, swap, innerHTML) template.HTML`
- `htmxapi.Redirect(c, url)`, `Location(c, target) error`, `Refresh(c)`, `PushURL(c, url)`, `ReplaceURL(c, url)`
- `htmxapi.Retarget(c, selector)`, `Reswap(c, strategy)`, `Reselect(c, selector)`
- `htmxapi.Trigger(c, events...)`, `TriggerDetail(c, map)`

## Endpoints

| Method | Path | Returns |
| --- | --- | --- |
| `GET` | `/js/htmx.min.js` | Embedded htmx 4.0.2 script (`ETag`, `Cache-Control`, `nosniff`) |
| `GET` | `/js/htmx.js` | Same embedded htmx script |
| `GET` | `/js/config.json` | Active `htmx.config` JSON |

## Limits

- `mode` defaults to `"same-origin"` in `Meta`; set `Meta: map[string]any{"mode": "cors"}` if cross-origin requests are needed.
- `Fragment`, `Partial`, and `OOB` write raw HTML strings; escape untrusted user input with `html.EscapeString` or `html/template`.

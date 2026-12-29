package htmxapi

import (
	"encoding/json"
	"html"
	"html/template"
	"net/http"
	"slices"
	"strings"

	"github.com/gin-gonic/gin"
)

// RequestInfo [Public]: standard HX-* headers sent by htmx 4 on a request.
type RequestInfo struct {
	IsHTMX         bool
	RequestType    string // "partial" or "full"
	Boosted        bool
	HistoryRestore bool
	CurrentURL     string
	Source         string
	Target         string
}

// LocationOptions [Public]: JSON options for the HX-Location response header.
type LocationOptions struct {
	Path       string            `json:"path"`
	Source     string            `json:"source,omitempty"`
	Target     string            `json:"target,omitempty"`
	Swap       string            `json:"swap,omitempty"`
	Select     string            `json:"select,omitempty"`
	SelectOOB  string            `json:"selectOOB,omitempty"`
	Transition bool              `json:"transition,omitempty"`
	Push       string            `json:"push,omitempty"`
	Replace    string            `json:"replace,omitempty"`
	Values     map[string]any    `json:"values,omitempty"`
	Headers    map[string]string `json:"headers,omitempty"`
}

// Request [Public]: reads all standard htmx 4 request headers from Gin context.
func Request(c *gin.Context) RequestInfo {
	return RequestInfo{
		IsHTMX:         c.GetHeader("HX-Request") == "true",
		RequestType:    c.GetHeader("HX-Request-Type"),
		Boosted:        c.GetHeader("HX-Boosted") == "true",
		HistoryRestore: c.GetHeader("HX-History-Restore-Request") == "true",
		CurrentURL:     c.GetHeader("HX-Current-URL"),
		Source:         c.GetHeader("HX-Source"),
		Target:         c.GetHeader("HX-Target"),
	}
}

// IsHTMX [Public]: reports whether HX-Request is true.
func IsHTMX(c *gin.Context) bool { return c.GetHeader("HX-Request") == "true" }

// IsBoosted [Public]: reports whether HX-Boosted is true.
func IsBoosted(c *gin.Context) bool { return c.GetHeader("HX-Boosted") == "true" }

// IsHistoryRestore [Public]: reports whether HX-History-Restore-Request is true.
func IsHistoryRestore(c *gin.Context) bool {
	return c.GetHeader("HX-History-Restore-Request") == "true"
}

// RequestType [Public]: returns HX-Request-Type ("partial" or "full").
func RequestType(c *gin.Context) string { return c.GetHeader("HX-Request-Type") }

// WantPartial [Public]: reports whether the caller expects an HTML fragment instead of a full page.
func WantPartial(c *gin.Context) bool {
	return IsHTMX(c) && !IsHistoryRestore(c) && RequestType(c) != "full"
}

// Vary [Public]: adds HX-Request to the Vary response header once.
func Vary(c *gin.Context) {
	cur := c.Writer.Header().Values("Vary")
	for _, item := range cur {
		for _, part := range strings.Split(item, ",") {
			if strings.EqualFold(strings.TrimSpace(part), "HX-Request") {
				return
			}
		}
	}
	if len(cur) == 0 {
		c.Header("Vary", "HX-Request")
		return
	}
	c.Header("Vary", strings.Join(cur, ", ")+", HX-Request")
}

// Redirect [Public]: sends HX-Redirect with 200 for htmx requests or 302 for browser requests.
func Redirect(c *gin.Context, url string) {
	if IsHTMX(c) {
		c.Header("HX-Redirect", url)
		c.Status(http.StatusOK)
		return
	}
	c.Redirect(http.StatusFound, url)
}

// Location [Public]: sets HX-Location from a URL path or LocationOptions.
func Location(c *gin.Context, target any) error {
	switch v := target.(type) {
	case string:
		c.Header("HX-Location", v)
		return nil
	default:
		data, err := json.Marshal(v)
		if err != nil {
			return err
		}
		c.Header("HX-Location", string(data))
		return nil
	}
}

// Refresh [Public]: instructs htmx to perform a full page reload.
func Refresh(c *gin.Context) { c.Header("HX-Refresh", "true") }

// PushURL [Public]: sets HX-Push-Url (use "false" to prevent pushing).
func PushURL(c *gin.Context, url string) { c.Header("HX-Push-Url", url) }

// ReplaceURL [Public]: sets HX-Replace-Url (use "false" to prevent replacing).
func ReplaceURL(c *gin.Context, url string) { c.Header("HX-Replace-Url", url) }

// Retarget [Public]: sets HX-Retarget to change the swap target CSS selector.
func Retarget(c *gin.Context, selector string) { c.Header("HX-Retarget", selector) }

// Reswap [Public]: sets HX-Reswap to override the swap strategy.
func Reswap(c *gin.Context, strategy string) { c.Header("HX-Reswap", strategy) }

// Reselect [Public]: sets HX-Reselect to select a subset of the response HTML.
func Reselect(c *gin.Context, selector string) { c.Header("HX-Reselect", selector) }

// Trigger [Public]: sets HX-Trigger with one or more client-side event names.
func Trigger(c *gin.Context, events ...string) {
	clean := slices.DeleteFunc(slices.Clone(events), func(s string) bool { return strings.TrimSpace(s) == "" })
	if len(clean) > 0 {
		c.Header("HX-Trigger", strings.Join(clean, ", "))
	}
}

// TriggerDetail [Public]: sets HX-Trigger with a JSON map of event names to detail payloads.
func TriggerDetail(c *gin.Context, events map[string]any) error {
	if len(events) == 0 {
		return nil
	}
	data, err := json.Marshal(events)
	if err != nil {
		return err
	}
	c.Header("HX-Trigger", string(data))
	return nil
}

// NoSwap [Public]: responds with 204 No Content so htmx skips swapping.
func NoSwap(c *gin.Context) { c.Status(http.StatusNoContent) }

// Render [Public]: sets Vary: HX-Request and invokes partial for partial htmx requests or full otherwise.
func Render(c *gin.Context, full, partial func(*gin.Context)) {
	Vary(c)
	if WantPartial(c) && partial != nil {
		partial(c)
		return
	}
	if full != nil {
		full(c)
	}
}

// Fragment [Public]: sets Vary: HX-Request and writes an HTML fragment response.
func Fragment(c *gin.Context, status int, body string) {
	Vary(c)
	c.Data(status, "text/html; charset=utf-8", []byte(body))
}

// Partial [Public]: wraps innerHTML in an htmx 4 <hx-partial> tag for multi-target updates.
func Partial(target, swap, innerHTML string) template.HTML {
	attrs := ""
	if target != "" {
		attrs += ` hx-target="` + html.EscapeString(target) + `"`
	}
	if swap != "" {
		attrs += ` hx-swap="` + html.EscapeString(swap) + `"`
	}
	return template.HTML(`<hx-partial` + attrs + `>` + innerHTML + `</hx-partial>`)
}

// OOB [Public]: wraps innerHTML in a div with id and hx-swap-oob for out-of-band swaps.
func OOB(id, swap, innerHTML string) template.HTML {
	if swap == "" {
		swap = "true"
	}
	return template.HTML(`<div id="` + html.EscapeString(id) + `" hx-swap-oob="` + html.EscapeString(swap) + `">` + innerHTML + `</div>`)
}

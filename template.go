package htmxapi

import (
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"regexp"
)

var validStatusPattern = regexp.MustCompile(`^[0-9xX]{3}$`)

// Funcs [Public]: returns html/template helpers bound to this module's ScriptPath and MetaTag.
func (m *Module) Funcs() template.FuncMap {
	funcs := Funcs(m.config.Prefix)
	funcs["hxScript"] = func() template.HTML { return m.ScriptTag() }
	funcs["hxMeta"] = func() template.HTML { return m.MetaTag() }
	return funcs
}

// Funcs [Public]: returns html/template helpers for htmx 4 attributes and tags.
func Funcs(prefix ...string) template.FuncMap {
	p := "/js"
	if len(prefix) > 0 && prefix[0] != "" {
		p = prefix[0]
	}
	mod := New(Config{Prefix: p})
	return template.FuncMap{
		"hxScript":     func() template.HTML { return mod.ScriptTag() },
		"hxMeta":       func() template.HTML { return mod.MetaTag() },
		"hxGet":        func(url string, target ...string) template.HTMLAttr { return methodAttr("hx-get", url, target...) },
		"hxPost":       func(url string, target ...string) template.HTMLAttr { return methodAttr("hx-post", url, target...) },
		"hxPut":        func(url string, target ...string) template.HTMLAttr { return methodAttr("hx-put", url, target...) },
		"hxPatch":      func(url string, target ...string) template.HTMLAttr { return methodAttr("hx-patch", url, target...) },
		"hxDelete":     func(url string, target ...string) template.HTMLAttr { return methodAttr("hx-delete", url, target...) },
		"hxQuery":      func(url string, target ...string) template.HTMLAttr { return methodAttr("hx-query", url, target...) },
		"hxAction":     func(url string) template.HTMLAttr { return attr("hx-action", url) },
		"hxMethod":     func(method string) template.HTMLAttr { return attr("hx-method", method) },
		"hxTarget":     func(sel string) template.HTMLAttr { return attr("hx-target", sel) },
		"hxSwap":       func(mode string) template.HTMLAttr { return attr("hx-swap", mode) },
		"hxTrigger":    func(expr string) template.HTMLAttr { return attr("hx-trigger", expr) },
		"hxPushURL":    func(val string) template.HTMLAttr { return attr("hx-push-url", val) },
		"hxReplaceURL": func(val string) template.HTMLAttr { return attr("hx-replace-url", val) },
		"hxIndicator":  func(sel string) template.HTMLAttr { return attr("hx-indicator", sel) },
		"hxConfirm":    func(msg string) template.HTMLAttr { return attr("hx-confirm", msg) },
		"hxSelect":     func(sel string) template.HTMLAttr { return attr("hx-select", sel) },
		"hxSelectOOB":  func(sel string) template.HTMLAttr { return attr("hx-select-oob", sel) },
		"hxSwapOOB":    func(mode string) template.HTMLAttr { return attr("hx-swap-oob", mode) },
		"hxInclude":    func(sel string) template.HTMLAttr { return attr("hx-include", sel) },
		"hxSync":       func(rule string) template.HTMLAttr { return attr("hx-sync", rule) },
		"hxConfig":     func(opts string) template.HTMLAttr { return attr("hx-config", opts) },
		"hxStatus":     hxStatus,
		"hxPreserve":   func() template.HTMLAttr { return `hx-preserve` },
		"hxBoost":      hxBoost,
		"hxVals":       hxVals,
		"hxHeaders":    hxHeaders,
	}
}

// methodAttr [Private]: formats hx-{method} and optional hx-target attributes.
func methodAttr(name, url string, target ...string) template.HTMLAttr {
	out := attr(name, url)
	if len(target) > 0 && target[0] != "" {
		out += " " + attr("hx-target", target[0])
	}
	return out
}

// attr [Private]: returns one escaped HTML attribute.
func attr(name, value string) template.HTMLAttr {
	return template.HTMLAttr(name + `="` + html.EscapeString(value) + `"`)
}

// hxBoost [Private]: returns hx-boost="true" or hx-boost:inherited="true".
func hxBoost(inherited ...bool) template.HTMLAttr {
	if len(inherited) > 0 && inherited[0] {
		return `hx-boost:inherited="true"`
	}
	return `hx-boost="true"`
}

// hxStatus [Private]: returns an hx-status:<code>="<expr>" attribute for htmx 4 status rules.
func hxStatus(code, expr string) (template.HTMLAttr, error) {
	if !validStatusPattern.MatchString(code) {
		return "", fmt.Errorf("htmx-api: invalid status pattern %q", code)
	}
	return attr("hx-status:"+code, expr), nil
}

// hxVals [Private]: encodes a value as JSON inside hx-vals="...".
func hxVals(v any) (template.HTMLAttr, error) {
	return jsonAttr("hx-vals", v)
}

// hxHeaders [Private]: encodes a value as JSON inside hx-headers="...".
func hxHeaders(v any) (template.HTMLAttr, error) {
	return jsonAttr("hx-headers", v)
}

// jsonAttr [Private]: encodes a value as JSON inside an HTML attribute.
func jsonAttr(name string, v any) (template.HTMLAttr, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return attr(name, string(data)), nil
}

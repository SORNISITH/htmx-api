package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestExampleShowcase(t *testing.T) {
	r, err := newRouter()
	if err != nil {
		t.Fatal(err)
	}

	// Browser GET / serves full HTML page.
	wHome := httptest.NewRecorder()
	r.ServeHTTP(wHome, httptest.NewRequest("GET", "/", nil))
	if wHome.Code != http.StatusOK || !strings.Contains(wHome.Body.String(), "<!doctype html>") {
		t.Fatalf("full page status=%d", wHome.Code)
	}

	// Partial GET / serves fragment + <hx-partial> log.
	reqPart := httptest.NewRequest("GET", "/", nil)
	reqPart.Header.Set("HX-Request", "true")
	reqPart.Header.Set("HX-Request-Type", "partial")
	wPart := httptest.NewRecorder()
	r.ServeHTTP(wPart, reqPart)
	if wPart.Code != http.StatusOK || strings.Contains(wPart.Body.String(), "<!doctype html>") || !strings.Contains(wPart.Body.String(), `<hx-partial hx-target="#log"`) {
		t.Fatalf("partial render status=%d body=%s", wPart.Code, wPart.Body.String())
	}

	// Multi-target response includes <hx-partial> and hx-swap-oob.
	reqMulti := httptest.NewRequest("POST", "/demo/multi", nil)
	reqMulti.Header.Set("HX-Request", "true")
	wMulti := httptest.NewRecorder()
	r.ServeHTTP(wMulti, reqMulti)
	if wMulti.Code != http.StatusOK || !strings.Contains(wMulti.Body.String(), `hx-swap-oob="innerHTML"`) || !strings.Contains(wMulti.Body.String(), `<hx-partial hx-target="#partial-badge"`) {
		t.Fatalf("multi status=%d body=%s", wMulti.Code, wMulti.Body.String())
	}

	// Retarget + Reswap headers.
	reqRetarget := httptest.NewRequest("POST", "/demo/retarget", nil)
	reqRetarget.Header.Set("HX-Request", "true")
	wRetarget := httptest.NewRecorder()
	r.ServeHTTP(wRetarget, reqRetarget)
	if wRetarget.Header().Get("HX-Retarget") != "#override-box" || wRetarget.Header().Get("HX-Reswap") != "innerHTML" {
		t.Fatalf("retarget headers=%v", wRetarget.Header())
	}

	// RequireHTMX rejects direct browser request with 400.
	wGuard := httptest.NewRecorder()
	r.ServeHTTP(wGuard, httptest.NewRequest("GET", "/demo/only-htmx", nil))
	if wGuard.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", wGuard.Code)
	}
}

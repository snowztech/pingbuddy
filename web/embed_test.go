package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandler(t *testing.T) {
	h := Handler()
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w
	}

	if w := get("/"); w.Code == http.StatusNotFound {
		t.Skip("dashboard not built; run make web")
	}
	for _, path := range []string{"/", "/monitors/3", "/settings"} {
		if w := get(path); w.Code != 200 || !strings.Contains(w.Body.String(), `<div id="root">`) {
			t.Errorf("%s: got %d, want the app's index.html", path, w.Code)
		}
	}
	if w := get("/logo-dark.svg"); w.Code != 200 || !strings.Contains(w.Body.String(), "<svg") {
		t.Errorf("logo: got %d, want the file", w.Code)
	}
}

func TestStatusSite(t *testing.T) {
	h := StatusSite()
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w
	}
	if w := get("/"); w.Code == http.StatusNotFound {
		t.Skip("dashboard not built; run make web")
	}
	if w := get("/"); !strings.Contains(w.Body.String(), `name="pingbuddy-page"`) {
		t.Error("/: want the app told to show the status page")
	}
	if w := get("/settings"); w.Code != http.StatusNotFound {
		t.Errorf("/settings: got %d, want 404 on a status domain", w.Code)
	}
	if w := get("/logo-dark.svg"); w.Code != 200 {
		t.Errorf("logo: got %d, want the file", w.Code)
	}
}

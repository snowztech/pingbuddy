package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"v0.2.0", "v0.1.0", true},
		{"v0.10.0", "v0.9.3", true},
		{"v1.0.0", "v0.99.99", true},
		{"v0.1.0", "v0.1.0", false},
		{"v0.1.0", "v0.2.0", false},
		{"v0.2.0", "dev", false},
		{"", "v0.1.0", false},
		{"v0.2.0", "v0.1.0-rc.1", true},
	} {
		if got := newer(c.a, c.b); got != c.want {
			t.Errorf("newer(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestUpdateNotice(t *testing.T) {
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"tag_name":"v0.2.0"}`)
	}))
	defer gh.Close()
	old := releasesURL
	releasesURL = gh.URL
	defer func() { releasesURL = old }()

	c, s := startServer(t)
	c.do("POST", "/api/setup", setupBody(c.setupCode, "me@example.com", "correct horse"), nil)
	s.version = "v0.1.0"
	s.checkRelease(t.Context())

	var me map[string]any
	c.do("GET", "/api/me", nil, &me)
	if me["update"] != "v0.2.0" || me["update_check"] != true {
		t.Fatalf("me = %v, want update v0.2.0", me)
	}
	c.do("PUT", "/api/me/update-check", map[string]bool{"check": false}, &me)
	if me["update"] != "" || me["update_check"] != false {
		t.Fatalf("after turning it off: me = %v, want no update", me)
	}
	s.checkRelease(t.Context())
	c.do("GET", "/api/me", nil, &me)
	if me["update"] != "" {
		t.Fatalf("checked while off: me = %v", me)
	}
}

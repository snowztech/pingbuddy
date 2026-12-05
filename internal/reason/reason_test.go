package reason

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestOf(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { time.Sleep(time.Second) }))
	defer slow.Close()
	untrusted := httptest.NewTLSServer(http.NotFoundHandler())
	defer untrusted.Close()

	// Only the slow server gets a short timeout; the others need room on a busy CI runner.
	cases := []struct {
		target  string
		timeout time.Duration
		want    string
	}{
		{"http://127.0.0.1:1", 5 * time.Second, "connection refused"},
		{slow.URL, 100 * time.Millisecond, "timed out"},
		{untrusted.URL, 5 * time.Second, "TLS certificate isn't trusted"},
		{strings.Replace(slow.URL, "http://", "https://", 1), 5 * time.Second, "it answers plain HTTP, try http:// instead"},
	}
	for _, c := range cases {
		_, err := (&http.Client{Timeout: c.timeout}).Get(c.target)
		if err == nil {
			t.Fatalf("%s: no error", c.target)
		}
		if got := Of(err); got != c.want {
			t.Errorf("%s: got %q, want %q (from %v)", c.target, got, c.want, err)
		}
	}

	// Built by hand, so the test doesn't depend on the machine's resolver.
	notFound := &url.Error{Op: "Get", URL: "http://nope.invalid", Err: &net.OpError{Op: "dial", Err: &net.DNSError{Err: "no such host", Name: "nope.invalid", IsNotFound: true}}}
	if got := Of(notFound); got != "domain not found" {
		t.Errorf("unknown domain: got %q", got)
	}
	if got := Of(fmt.Errorf("status 500")); got != "status 500" {
		t.Errorf("plain error: got %q", got)
	}
}

package reason

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestOf(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { time.Sleep(200 * time.Millisecond) }))
	defer slow.Close()
	bad := httptest.NewTLSServer(http.NotFoundHandler())
	defer bad.Close()

	cases := map[string]string{
		"http://127.0.0.1:1":  "connection refused",
		"http://nope.invalid": "domain not found",
		slow.URL:              "timed out",
		bad.URL:               "TLS certificate isn't trusted",
	}
	client := &http.Client{Timeout: 50 * time.Millisecond}
	for target, want := range cases {
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, target, nil)
		_, err := client.Do(req)
		if err == nil {
			t.Fatalf("%s: no error", target)
		}
		if got := Of(err); got != want {
			t.Errorf("%s: got %q, want %q (from %v)", target, got, want, err)
		}
	}
}

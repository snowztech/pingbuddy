package monitor

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/snowztech/pingbuddy/internal/notify"
	"github.com/snowztech/pingbuddy/internal/store"
)

func TestIsUp(t *testing.T) {
	health := store.Monitor{ExpectStatus: http.StatusOK, ExpectBody: "ok"}
	cases := []struct {
		name   string
		mon    store.Monitor
		status int
		body   string
		up     bool
	}{
		{"a page behind a login", store.Monitor{}, http.StatusForbidden, "", true},
		{"a health route with no content", store.Monitor{}, http.StatusNoContent, "", true},
		{"a page that errors", store.Monitor{}, http.StatusBadGateway, "", false},
		{"a page that is gone", store.Monitor{}, http.StatusNotFound, "", false},
		{"a health check that answers", health, http.StatusOK, "ok", true},
		{"an error page in front of a health check", health, http.StatusForbidden, "ok", false},
		{"a health check that says something else", health, http.StatusOK, "starting", false},
	}
	for _, c := range cases {
		if got := isUp(c.mon, c.status, []byte(c.body)); got != c.up {
			t.Errorf("%s: up = %v, want %v", c.name, got, c.up)
		}
	}
}

func TestCheckReadsTheBodyOnlyWhenAsked(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	}))
	defer site.Close()
	m := New(nil, nil, "test")

	up, _, _, err := m.check(context.Background(), store.Monitor{URL: site.URL, ExpectStatus: 200, ExpectBody: "ok"})
	if !up || err != nil {
		t.Fatalf("up = %v, err = %v, want up", up, err)
	}
	up, _, _, err = m.check(context.Background(), store.Monitor{URL: site.URL, ExpectBody: "healthy"})
	if up || err == nil {
		t.Fatalf("up = %v, want down with a reason when the expected text is missing", up)
	}
}

func TestASlowCheckIsNotClaimedTwice(t *testing.T) {
	db := openStore(t)
	db.AddMonitor(context.Background(), store.Monitor{URL: "https://example.com", IntervalMinutes: 1})

	now := time.Now()
	first, _ := db.ClaimDueMonitors(context.Background(), now)
	second, _ := db.ClaimDueMonitors(context.Background(), now.Add(30*time.Second))
	if len(first) != 1 || len(second) != 0 {
		t.Fatalf("claimed %d then %d, want 1 then 0", len(first), len(second))
	}
	again, _ := db.ClaimDueMonitors(context.Background(), now.Add(time.Minute))
	if len(again) != 1 {
		t.Fatalf("claimed %d after one interval, want 1", len(again))
	}
}

func TestAlertsOnlyWhenTheStatusChanges(t *testing.T) {
	healthy := true
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !healthy {
			w.WriteHeader(http.StatusBadGateway)
		}
	}))
	defer site.Close()

	db := openStore(t)
	var alerts []notify.Alert
	m := New(db, func(_ context.Context, a notify.Alert) { alerts = append(alerts, a) }, "test")
	db.AddMonitor(context.Background(), store.Monitor{URL: site.URL, IntervalMinutes: 1})

	now := time.Now()
	checkAt := func(minute int, up bool) {
		healthy = up
		due, err := db.ClaimDueMonitors(context.Background(), now.Add(time.Duration(minute)*time.Minute))
		if err != nil || len(due) != 1 {
			t.Fatalf("minute %d: claimed %d monitors, err %v", minute, len(due), err)
		}
		m.checkAndRecord(context.Background(), due[0])
	}

	checkAt(0, true)  // first check, no alert
	checkAt(1, true)  // still up
	checkAt(2, false) // down: alert
	checkAt(3, false) // still down, no second alert
	checkAt(4, true)  // back up: alert

	if len(alerts) != 2 || alerts[0].Up || !alerts[1].Up {
		t.Fatalf("got alerts %+v, want one down then one back up", alerts)
	}
	if alerts[0].Error != "status 502" {
		t.Errorf("down alert says %q, want the reason", alerts[0].Error)
	}
}

func openStore(t *testing.T) *store.Store {
	t.Helper()
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestCertWarning(t *testing.T) {
	now := time.Now()
	day := 24 * time.Hour
	cases := []struct {
		left time.Duration
		want int
	}{
		{60 * day, 0},
		{15 * day, 0},
		{14*day + time.Hour, 14},
		{9 * day, 14},
		{3*day + time.Hour, 3},
		{2 * time.Hour, 3},
	}
	for _, c := range cases {
		if got := certWarning(now.Add(c.left), now); got != c.want {
			t.Errorf("%v left: warning %d, want %d", c.left, got, c.want)
		}
	}
}

func TestCertWarnsOncePerStage(t *testing.T) {
	db := openStore(t)
	ctx := context.Background()
	id, _ := db.AddMonitor(ctx, store.Monitor{URL: "https://example.com", IntervalMinutes: 1})
	var sent []int
	m := New(db, func(_ context.Context, a notify.Alert) {
		sent = append(sent, int(a.CertExpires.Sub(a.At).Hours()/24))
	}, "test")

	day := 24 * time.Hour
	now := time.Now()
	// Each step is a check: how many days the certificate has left then.
	for i, left := range []int{20, 14, 13, 10, 3, 2, 1, 60, 14} { // 60: renewed
		claimed, err := db.ClaimDueMonitors(ctx, now.Add(time.Duration(i+1)*time.Hour))
		if err != nil || len(claimed) != 1 || claimed[0].ID != id {
			t.Fatalf("claim: %v %v", claimed, err)
		}
		m.watchCert(ctx, claimed[0], time.Now().Add(time.Duration(left)*day+time.Hour).Truncate(time.Second))
	}
	if want := []int{14, 3, 14}; !slices.Equal(sent, want) {
		t.Fatalf("warnings at %v days, want %v: once at 14, once at 3, and again at 14 after a renewal", sent, want)
	}
}

func TestCheckReadsTheCertificate(t *testing.T) {
	site := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer site.Close()
	m := New(nil, nil, "test")
	m.client = site.Client()

	up, _, cert, err := m.check(context.Background(), store.Monitor{URL: site.URL})
	if !up || err != nil || !cert.Equal(site.Certificate().NotAfter) {
		t.Fatalf("up %v, cert %v, err %v, want the server's certificate expiry %v", up, cert, err, site.Certificate().NotAfter)
	}
}

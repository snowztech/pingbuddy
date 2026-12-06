// Package monitor runs the uptime checks and alerts when a monitor goes down
// or comes back.
package monitor

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"github.com/snowztech/pingbuddy/internal/reason"
	"io"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/snowztech/pingbuddy/internal/notify"
	"github.com/snowztech/pingbuddy/internal/store"
)

const (
	tick         = 10 * time.Second
	maxParallel  = 10
	checkTimeout = 10 * time.Second
	attempts     = 3
	maxBody      = 64 << 10
)

type Monitor struct {
	store      *store.Store
	alert      func(ctx context.Context, a notify.Alert)
	userAgent  string
	client     *http.Client
	retryDelay time.Duration
}

func New(s *store.Store, alert func(context.Context, notify.Alert), userAgent string) *Monitor {
	return &Monitor{
		store:      s,
		alert:      alert,
		userAgent:  userAgent,
		client:     &http.Client{Timeout: checkTimeout},
		retryDelay: 5 * time.Second,
	}
}

// Run checks due monitors until ctx is done, then waits for checks in flight.
func (m *Monitor) Run(ctx context.Context) {
	var wg sync.WaitGroup
	slots := make(chan struct{}, maxParallel)
	ticker := time.NewTicker(tick)
	defer ticker.Stop()

	for {
		due, err := m.store.ClaimDueMonitors(ctx, time.Now())
		if err != nil && ctx.Err() == nil {
			log.Printf("monitor: %v", err)
		}
		for _, mon := range due {
			wg.Add(1)
			go func() {
				defer wg.Done()
				slots <- struct{}{}
				defer func() { <-slots }()
				m.checkAndRecord(ctx, mon)
			}()
		}

		select {
		case <-ctx.Done():
			wg.Wait()
			return
		case <-ticker.C:
		}
	}
}

func (m *Monitor) checkAndRecord(ctx context.Context, mon store.Monitor) {
	up, elapsed, cert, err := m.check(ctx, mon)
	if ctx.Err() != nil {
		return // shutting down, a cancelled request says nothing about the site
	}
	m.watchCert(ctx, mon, cert)
	c := store.Check{MonitorID: mon.ID, At: time.Now(), Up: up, ResponseMS: elapsed.Milliseconds()}
	if err != nil {
		c.Error = err.Error()
	}
	if err := m.store.RecordCheck(ctx, c); err != nil {
		log.Printf("monitor: record %s: %v", mon.URL, err)
		return
	}

	// The first check of a new monitor sets its status without an alert.
	if mon.Status == store.StatusPending || mon.Status == statusOf(up) {
		return
	}
	m.alert(ctx, notify.Alert{MonitorID: mon.ID, URL: mon.URL, Name: mon.Name, Up: up, Error: c.Error, At: c.At})
}

// check tries a monitor a few times before calling it down, so one dropped
// connection doesn't wake anyone up.
func (m *Monitor) check(ctx context.Context, mon store.Monitor) (up bool, elapsed time.Duration, cert time.Time, err error) {
	var lastErr error
	for i := range attempts {
		if i > 0 {
			select {
			case <-ctx.Done():
				return false, elapsed, cert, ctx.Err()
			case <-time.After(m.retryDelay):
			}
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, mon.URL, nil)
		if err != nil {
			return false, 0, cert, err
		}
		req.Header.Set("User-Agent", m.userAgent)

		start := time.Now()
		resp, err := m.client.Do(req)
		elapsed = time.Since(start)
		if err != nil {
			lastErr = errors.New(reason.Of(err))
			continue
		}
		var body []byte
		if mon.ExpectBody != "" {
			body, _ = io.ReadAll(io.LimitReader(resp.Body, maxBody))
		}
		resp.Body.Close()
		if resp.TLS != nil && len(resp.TLS.PeerCertificates) > 0 {
			cert = resp.TLS.PeerCertificates[0].NotAfter
		}

		if resp.StatusCode == http.StatusTooManyRequests {
			lastErr = fmt.Errorf("rate limited (429)")
			continue
		}
		if !isUp(mon, resp.StatusCode, body) {
			if mon.ExpectBody != "" && !bytes.Contains(body, []byte(mon.ExpectBody)) {
				return false, elapsed, cert, fmt.Errorf("status %d, and the page doesn't contain %q", resp.StatusCode, mon.ExpectBody)
			}
			return false, elapsed, cert, fmt.Errorf("status %d", resp.StatusCode)
		}
		return true, elapsed, cert, nil
	}
	return false, elapsed, cert, lastErr
}

// certWarnings are when a certificate that's about to expire gets a warning,
// in days before. Automatic certificates renew about 30 days ahead, so the
// first one means renewal is stuck, not that it's late.
var certWarnings = []int{14, 3}

// certWarning is the warning a certificate is at, or 0 when it has time.
func certWarning(expires, now time.Time) int {
	days := int(expires.Sub(now).Hours() / 24)
	warning := 0
	for _, w := range certWarnings {
		if days <= w {
			warning = w
		}
	}
	return warning
}

// watchCert saves when the certificate expires and sends a warning when it
// reaches a new one. A renewed certificate starts over.
func (m *Monitor) watchCert(ctx context.Context, mon store.Monitor, cert time.Time) {
	if cert.IsZero() {
		return // plain http, or the site didn't answer
	}
	warning := certWarning(cert, time.Now())
	if mon.CertExpires != nil && mon.CertExpires.Equal(cert.Truncate(time.Second)) && warning == mon.CertWarned {
		return
	}
	if err := m.store.SetCert(ctx, mon.ID, cert, warning); err != nil {
		log.Printf("monitor: save certificate of %s: %v", mon.URL, err)
		return
	}
	if warning != 0 && (mon.CertWarned == 0 || warning < mon.CertWarned) {
		m.alert(ctx, notify.Alert{MonitorID: mon.ID, URL: mon.URL, Name: mon.Name, Up: true, At: time.Now(), CertExpires: cert})
	}
}

func isUp(mon store.Monitor, status int, body []byte) bool {
	if mon.ExpectStatus != 0 {
		if status != mon.ExpectStatus {
			return false
		}
	} else if status >= 400 && status != http.StatusUnauthorized && status != http.StatusForbidden {
		// A page behind a login answers 401 or 403, and the site is still up.
		return false
	}
	return mon.ExpectBody == "" || bytes.Contains(body, []byte(mon.ExpectBody))
}

func statusOf(up bool) string {
	if up {
		return store.StatusUp
	}
	return store.StatusDown
}

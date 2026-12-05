package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/snowztech/pingbuddy/internal/api"
	"github.com/snowztech/pingbuddy/internal/jobs"
	"github.com/snowztech/pingbuddy/internal/monitor"
	"github.com/snowztech/pingbuddy/internal/notify"
	"github.com/snowztech/pingbuddy/internal/store"
	"github.com/snowztech/pingbuddy/web"
)

// Set at build time with -ldflags "-X main.version=v1.2.3".
var version = "dev"

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	dataDir := envOr("DATA_DIR", "data")
	if err := os.MkdirAll(dataDir, 0o750); err != nil {
		return err
	}
	db, err := store.Open(dataDir)
	if err != nil {
		return err
	}
	defer db.Close()

	smtpPort, _ := strconv.Atoi(envOr("SMTP_PORT", "587"))
	smtp := notify.SMTP{
		Host:     os.Getenv("SMTP_HOST"),
		Port:     smtpPort,
		Username: os.Getenv("SMTP_USERNAME"),
		Password: os.Getenv("SMTP_PASSWORD"),
		From:     os.Getenv("SMTP_FROM"),
	}
	userAgent := "PingBuddy/" + version + " (+https://github.com/snowztech/pingbuddy)"

	var wg sync.WaitGroup
	wg.Go(func() { monitor.New(db, alerter(db, smtp), userAgent).Run(ctx) })
	wg.Go(func() { jobs.New(db, userAgent).Run(ctx) })
	wg.Go(func() { prune(ctx, db) })

	srv := &http.Server{Addr: ":" + envOr("PORT", "8080"), Handler: routes(api.New(db, smtp).Handler())}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(shutdown)
	}()

	log.Printf("pingbuddy %s listening on %s, data in %s", version, srv.Addr, dataDir)
	err = srv.ListenAndServe()
	stop()
	wg.Wait()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// alerter sends an alert to the monitor's channels. One failing channel doesn't stop the others.
func alerter(db *store.Store, smtp notify.SMTP) func(context.Context, notify.Alert) {
	return func(ctx context.Context, a notify.Alert) {
		log.Printf("alert: %s", a.Title())
		channels, err := db.AlertChannels(ctx, a.MonitorID)
		if err != nil {
			log.Printf("alert: %v", err)
			return
		}
		for _, c := range channels {
			n, err := notify.New(c, smtp)
			if err == nil {
				err = n.Send(ctx, a)
			}
			if err != nil {
				log.Printf("alert: %s channel %d: %v", c.Kind, c.ID, err)
			}
		}
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// routes sends /api and /healthz to the API and everything else to the dashboard.
func routes(apiHandler http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/api/", apiHandler)
	mux.Handle("/healthz", apiHandler)
	mux.Handle("/", web.Handler())
	return mux
}

// prune deletes history older than the retention setting, now and every hour,
// so the database stays the size the user picked.
func prune(ctx context.Context, db *store.Store) {
	tick := time.NewTicker(time.Hour)
	defer tick.Stop()
	for {
		days, err := db.RetentionDays(ctx)
		if err == nil {
			var n int64
			n, err = db.Prune(ctx, time.Now().AddDate(0, 0, -days))
			if n > 0 {
				log.Printf("prune: removed %d rows older than %d days", n, days)
			}
		}
		if err != nil && ctx.Err() == nil {
			log.Printf("prune: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

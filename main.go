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

	"github.com/snowztech/pingbuddy/internal/jobs"
	"github.com/snowztech/pingbuddy/internal/monitor"
	"github.com/snowztech/pingbuddy/internal/notify"
	"github.com/snowztech/pingbuddy/internal/store"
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

	srv := &http.Server{Addr: ":" + envOr("PORT", "8080"), Handler: newServer()}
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

// alerter sends an alert to every channel. One failing channel doesn't stop the others.
func alerter(db *store.Store, smtp notify.SMTP) func(context.Context, notify.Alert) {
	return func(ctx context.Context, a notify.Alert) {
		log.Printf("alert: %s", a.Title())
		channels, err := db.Channels(ctx)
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

func newServer() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	})
	return mux
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

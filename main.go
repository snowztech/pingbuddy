package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/snowztech/pingbuddy/internal/api"
	"github.com/snowztech/pingbuddy/internal/jobs"
	"github.com/snowztech/pingbuddy/internal/monitor"
	"github.com/snowztech/pingbuddy/internal/notify"
	"github.com/snowztech/pingbuddy/internal/reason"
	"github.com/snowztech/pingbuddy/internal/store"
	"github.com/snowztech/pingbuddy/web"
)

// Set at build time with -ldflags "-X main.version=v1.2.3".
var version = "dev"

const usage = `PingBuddy watches your sites and runs your scheduled jobs.

Usage:
  pingbuddy                 start the server and dashboard
  pingbuddy backup <file>   write a copy of the database to file, safe while the server runs
  pingbuddy reset-password  set a new random password and sign out everywhere
  pingbuddy healthcheck     exit 0 when the running server is fine, for Docker
  pingbuddy version         print the version

Settings come from environment variables, see the README.
`

func main() {
	cmd := ""
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	var err error
	switch cmd {
	case "":
		err = run()
	case "backup":
		err = backup(os.Args[2:])
	case "reset-password":
		err = resetPassword()
	case "healthcheck":
		err = healthcheck()
	case "version", "--version", "-v":
		fmt.Println(version)
	case "help", "--help", "-h":
		fmt.Print(usage)
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "pingbuddy:", err)
		os.Exit(1)
	}
}

// backup copies the database for cron jobs and scripts, so nobody has to
// remember to click Download backup.
func backup(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: pingbuddy backup <file>")
	}
	out := args[0]
	if _, err := os.Stat(out); err == nil {
		return fmt.Errorf("%s already exists, pick a new name like pingbuddy-$(date +%%F).db", out)
	}
	db, err := openData()
	if err != nil {
		return err
	}
	defer db.Close()
	if err := db.Backup(context.Background(), out); err != nil {
		return err
	}
	fmt.Println("backed up to", out)
	return nil
}

// openData opens the database of a server that already ran, for the commands
// that work on it. A wrong DATA_DIR gets a hint, not a SQLite error.
func openData() (*store.Store, error) {
	dir := envOr("DATA_DIR", "data")
	if _, err := os.Stat(filepath.Join(dir, "pingbuddy.db")); err != nil {
		return nil, fmt.Errorf("no pingbuddy.db in %s, set DATA_DIR to the folder the server uses", dir)
	}
	return store.Open(dir)
}

func resetPassword() error {
	db, err := openData()
	if err != nil {
		return err
	}
	defer db.Close()
	email, password, err := api.ResetPassword(context.Background(), db)
	if errors.Is(err, store.ErrNotFound) {
		return errors.New("no account yet, open the dashboard to create one")
	}
	if err != nil {
		return err
	}
	fmt.Printf("New password for %s:\n\n  %s\n\nSign in with it, then pick your own in Settings. Every browser was signed out.\n", email, password)
	return nil
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log.SetOutput(io.MultiWriter(os.Stderr, api.Logs))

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
	mail := notify.Mail{
		From:         os.Getenv("EMAIL_FROM"),
		ResendAPIKey: os.Getenv("RESEND_API_KEY"),
		SMTPHost:     os.Getenv("SMTP_HOST"),
		SMTPPort:     smtpPort,
		SMTPUsername: os.Getenv("SMTP_USERNAME"),
		SMTPPassword: os.Getenv("SMTP_PASSWORD"),
	}
	if mail.Ready() && mail.From == "" {
		log.Print("email: set EMAIL_FROM, or email alerts and reset codes won't send")
	}
	userAgent := "PingBuddy/" + version + " (+https://github.com/snowztech/pingbuddy)"

	var wg sync.WaitGroup
	apiServer := api.New(db, mail, version)
	apiServer.Domain = strings.ToLower(strings.TrimSpace(os.Getenv("DOMAIN")))
	apiServer.DataDir = dataDir
	wg.Go(func() { apiServer.WatchReleases(ctx) })
	wg.Go(func() { monitor.New(db, alerter(db, apiServer.Mail), userAgent).Run(ctx) })
	runner := jobs.New(db, alerter(db, apiServer.Mail), userAgent)
	wg.Go(func() { runner.Run(ctx) })
	wg.Go(func() { prune(ctx, db) })

	handler := routes(apiServer, runner.Ping)

	servers := []*http.Server{{Addr: ":" + envOr("PORT", "8080"), Handler: handler}}
	where := "http://localhost" + servers[0].Addr
	if d := apiServer.Domain; d != "" {
		plain, secure := autoHTTPS(d, dataDir, db.IsStatusDomain, handler)
		servers, where = []*http.Server{plain, secure}, "https://"+d
		log.Printf("https: certificates for %s come from Let's Encrypt on the first visit, so its DNS must point at this server", d)
	}
	// Open every port before serving any, so a port that's taken stops
	// PingBuddy with a clear message instead of half starting.
	listeners := make([]net.Listener, len(servers))
	for i, s := range servers {
		if listeners[i], err = net.Listen("tcp", s.Addr); err != nil {
			for _, l := range listeners[:i] {
				l.Close()
			}
			stop()
			wg.Wait()
			return listenError(s.Addr, apiServer.Domain != "", err)
		}
	}
	errs := make(chan error, len(servers))
	for i, s := range servers {
		go func() {
			if s.TLSConfig != nil {
				errs <- s.ServeTLS(listeners[i], "", "")
			} else {
				errs <- s.Serve(listeners[i])
			}
		}()
	}

	log.Printf("pingbuddy %s running at %s, data in %s", version, where, dataDir)
	select {
	case <-ctx.Done():
	case err = <-errs:
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, s := range servers {
		s.Shutdown(shutdown)
	}
	stop()
	wg.Wait()
	if err == nil || errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// alerter sends an alert to the monitor's channels, or to every channel for a
// job. One failing channel doesn't stop the others.
func alerter(db *store.Store, mail func(context.Context) notify.Mail) func(context.Context, notify.Alert) {
	return func(ctx context.Context, a notify.Alert) {
		if a.Error != "" {
			log.Printf("alert: %s: %s", a.Title(), a.Error)
		} else {
			log.Printf("alert: %s", a.Title())
		}
		channels, err := db.AlertChannels(ctx, a.MonitorID)
		if a.Job {
			channels, err = db.Channels(ctx)
		}
		if err != nil {
			log.Printf("alert: %v", err)
			return
		}
		for _, c := range channels {
			n, err := notify.New(c, mail(ctx))
			if err == nil {
				err = n.Send(ctx, a)
			}
			if err != nil {
				log.Printf("alert: %s channel %d: %s", c.Kind, c.ID, reason.Of(err)) // not err itself, its URL can hold the webhook token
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

// routes sends /api and /healthz to the API, heartbeat pings to ping, and
// everything else to the dashboard. A status page's own domain only gets that
// page and its data.
func routes(srv *api.Server, ping http.HandlerFunc) http.Handler {
	apiHandler := srv.Handler()
	app := http.NewServeMux()
	app.HandleFunc("GET /ping/{token}", ping)
	app.HandleFunc("POST /ping/{token}", ping)
	app.Handle("/api/", apiHandler)
	app.Handle("/healthz", apiHandler)
	app.Handle("/.well-known/pingbuddy", apiHandler)
	app.Handle("/", web.Handler())

	site := http.NewServeMux()
	site.Handle("GET /api/status", apiHandler)
	site.Handle("GET /api/status/badge.svg", apiHandler)
	site.Handle("/.well-known/pingbuddy", apiHandler)
	site.Handle("/", web.StatusSite())
	return srv.StatusSite(site, app)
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

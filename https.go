package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/crypto/acme"
	"golang.org/x/crypto/acme/autocert"
)

// autoHTTPS serves PingBuddy on 443 with Let's Encrypt certificates, for the
// dashboard's domain and every status page domain. Port 80 answers Let's
// Encrypt and sends browsers to https.
func autoHTTPS(domain, dataDir string, isStatusDomain func(context.Context, string) (bool, error), h http.Handler) (plain, secure *http.Server) {
	m := &autocert.Manager{
		Prompt:     autocert.AcceptTOS,
		Cache:      autocert.DirCache(filepath.Join(dataDir, "certs")),
		HostPolicy: hostPolicy(domain, isStatusDomain),
	}
	// For trying it against Let's Encrypt staging or a local Pebble.
	if url := envOr("PINGBUDDY_ACME_URL", ""); url != "" {
		m.Client = &acme.Client{DirectoryURL: url}
	}
	// Pings and health checks keep working over http, so a crontab line or an
	// outside monitor written before HTTPS was on doesn't break.
	fallback := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/ping/") || r.URL.Path == "/healthz" {
			h.ServeHTTP(w, r)
			return
		}
		http.Redirect(w, r, "https://"+stripPort(r.Host)+r.URL.RequestURI(), http.StatusMovedPermanently)
	})
	plain = &http.Server{Addr: ":80", Handler: m.HTTPHandler(fallback)}
	secure = &http.Server{Addr: ":443", Handler: h, TLSConfig: m.TLSConfig(), ErrorLog: log.New(handshakeLog{}, "", 0)}
	return plain, secure
}

// handshakeLog drops the TLS handshake errors that bots scanning the server's
// IP cause all day, and keeps the ones about getting a certificate.
type handshakeLog struct{}

func (handshakeLog) Write(p []byte) (int, error) {
	if !isScannerNoise(string(p)) {
		log.Print(string(p))
	}
	return len(p), nil
}

func isScannerNoise(line string) bool {
	return strings.Contains(line, "TLS handshake error") &&
		(!strings.Contains(line, "acme") || strings.Contains(line, "missing server name"))
}

// hostPolicy only lets PingBuddy ask for certificates for domains it serves,
// so anyone pointing a domain at the server can't make it fetch one.
func hostPolicy(domain string, isStatusDomain func(context.Context, string) (bool, error)) autocert.HostPolicy {
	return func(ctx context.Context, host string) error {
		if host == domain {
			return nil
		}
		if ok, err := isStatusDomain(ctx, host); err != nil || !ok {
			return fmt.Errorf("%s isn't the dashboard or a status page domain", host)
		}
		return nil
	}
}

func stripPort(host string) string {
	if i := strings.LastIndexByte(host, ':'); i > 0 && !strings.Contains(host[i:], "]") {
		return host[:i]
	}
	return host
}

// listenError says what to do about the usual reasons a port won't open.
func listenError(addr string, autoHTTPS bool, err error) error {
	switch {
	case errors.Is(err, syscall.EADDRINUSE) && autoHTTPS:
		return fmt.Errorf("port %s is already in use, likely by another proxy. Remove DOMAIN and put PingBuddy behind that proxy, or stop it", strings.TrimPrefix(addr, ":"))
	case errors.Is(err, syscall.EADDRINUSE):
		return fmt.Errorf("port %s is already in use. Set PORT to a free one", strings.TrimPrefix(addr, ":"))
	case errors.Is(err, syscall.EACCES):
		return fmt.Errorf("no permission to use port %s. Run the install script again, or give the binary CAP_NET_BIND_SERVICE", strings.TrimPrefix(addr, ":"))
	}
	return err
}

// healthcheck asks the running server if it's fine, for Docker's HEALTHCHECK.
// It finds the port the same way the server picks it.
func healthcheck() error {
	port := envOr("PORT", "8080")
	if envOr("DOMAIN", "") != "" {
		port = "80"
	}
	resp, err := http.Get("http://127.0.0.1:" + port + "/healthz")
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthz answered %d", resp.StatusCode)
	}
	return nil
}

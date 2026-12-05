package main

import (
	"context"
	"testing"
)

func TestHostPolicy(t *testing.T) {
	statusDomains := func(_ context.Context, host string) (bool, error) { return host == "status.acme.com", nil }
	policy := hostPolicy("pingbuddy.example.com", statusDomains)
	for host, ok := range map[string]bool{
		"pingbuddy.example.com": true,
		"status.acme.com":       true,
		"evil.example.com":      false,
		"":                      false,
	} {
		if err := policy(context.Background(), host); (err == nil) != ok {
			t.Errorf("%q: err = %v, want allowed = %v", host, err, ok)
		}
	}
}

func TestScannerNoise(t *testing.T) {
	noise := []string{
		"http: TLS handshake error from 34.34.233.173:61924: acme/autocert: missing server name",
		"http: TLS handshake error from 34.34.233.173:33451: 31.97.158.3 isn't the dashboard or a status page domain",
		`http: TLS handshake error from 34.34.233.173:2690: tls: client requested unsupported application protocols (["http/0.9" "h2c"])`,
		"http: TLS handshake error from 34.34.233.173:33583: tls: no cipher suite supported by both client and server",
	}
	for _, line := range noise {
		if !isScannerNoise(line) {
			t.Errorf("kept %q", line)
		}
	}
	kept := []string{
		`http: TLS handshake error from 1.2.3.4:5: acme/autocert: unable to authorize "pingbuddy.acme.com"; challenge "tls-alpn-01" failed with error: acme: authorization error`,
		"http: superfluous response.WriteHeader call",
	}
	for _, line := range kept {
		if isScannerNoise(line) {
			t.Errorf("dropped %q", line)
		}
	}
}

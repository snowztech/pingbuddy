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

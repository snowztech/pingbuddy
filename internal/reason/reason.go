// Package reason turns a failed HTTP request into a short reason a person can
// read at a glance, like "connection refused" instead of Go's full error chain.
package reason

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/url"
	"syscall"
)

func Of(err error) string {
	var dns *net.DNSError
	var expired x509.CertificateInvalidError
	var host x509.HostnameError
	var unknown x509.UnknownAuthorityError
	var cert *tls.CertificateVerificationError
	var timeout interface{ Timeout() bool }
	switch {
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &timeout) && timeout.Timeout():
		return "timed out"
	case errors.As(err, &dns) && dns.IsNotFound:
		return "domain not found"
	case errors.As(err, &dns):
		return "DNS lookup failed"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "connection refused"
	case errors.Is(err, syscall.ECONNRESET):
		return "connection reset"
	case errors.As(err, &expired) && expired.Reason == x509.Expired:
		return "TLS certificate expired"
	case errors.As(err, &host):
		return "TLS certificate is for another domain"
	case errors.As(err, &unknown):
		return "TLS certificate isn't trusted"
	case errors.As(err, &cert):
		return "invalid TLS certificate"
	}
	var u *url.Error
	if errors.As(err, &u) {
		return u.Err.Error()
	}
	return err.Error()
}

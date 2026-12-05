package api

import (
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/snowztech/pingbuddy/internal/reason"
	"github.com/snowztech/pingbuddy/internal/store"
)

// whoami answers a domain check. It says which PingBuddy this is, and whether
// the request came in on a status page's domain.
func (s *Server) whoami(w http.ResponseWriter, r *http.Request) {
	ok, _ := s.store.IsStatusDomain(r.Context(), Host(r))
	where := "dashboard"
	if ok {
		where = "status"
	}
	w.Write([]byte(s.instance + " " + where))
}

type domainCheck struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}

// checkDomain tells someone setting up a status page domain what's left to
// do, in the order they'd hit it: DNS, then the proxy, then HTTPS.
func (s *Server) checkDomain(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	pages, err := s.store.StatusPages(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	for _, p := range pages {
		if p.ID != id {
			continue
		}
		if p.Domain == "" {
			writeError(w, errBadInput("save a domain first"))
			return
		}
		writeJSON(w, http.StatusOK, s.probe(r.Context(), p.Domain))
		return
	}
	writeError(w, store.ErrNotFound)
}

// Long enough for PingBuddy to get a certificate on the first https visit.
var probeClient = &http.Client{Timeout: 30 * time.Second}

func (s *Server) probe(ctx context.Context, domain string) domainCheck {
	if addrs, err := net.DefaultResolver.LookupHost(ctx, domain); err != nil || len(addrs) == 0 {
		return domainCheck{Message: domain + " has no DNS record yet. Add the record below. A new one can take a few minutes to show up."}
	}
	var lastErr error
	for _, scheme := range []string{"https", "http"} {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, scheme+"://"+domain+"/.well-known/pingbuddy", nil)
		if err != nil {
			return domainCheck{Message: "That domain can't be checked."}
		}
		resp, err := probeClient.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 200))
		resp.Body.Close()
		switch got := string(body); {
		case got == s.instance+" status" && scheme == "https":
			return domainCheck{OK: true, Message: "All set. Visitors see this page at https://" + domain + "."}
		case got == s.instance+" status" && s.Domain != "":
			return domainCheck{Message: "It works over http, but HTTPS failed. See PingBuddy's log for why the certificate didn't come."}
		case got == s.instance+" status":
			return domainCheck{Message: "It works, but only over http. Turn on HTTPS for " + domain + " in your proxy."}
		case got == s.instance+" dashboard":
			return domainCheck{Message: "Your proxy reaches PingBuddy but drops the domain name. With nginx, add proxy_set_header Host $host; to its config."}
		case strings.HasSuffix(got, " status") || strings.HasSuffix(got, " dashboard"):
			return domainCheck{Message: domain + " reaches a different PingBuddy. Point it at this server."}
		}
	}
	if lastErr != nil && s.Domain != "" {
		return domainCheck{Message: domain + " doesn't reach PingBuddy yet: " + reason.Of(lastErr) + ". Check the DNS record points here. PingBuddy's log says more if the certificate failed."}
	}
	if lastErr != nil {
		return domainCheck{Message: domain + " doesn't reach PingBuddy yet: " + reason.Of(lastErr) + ". Check the DNS record points here, and add the domain to your proxy."}
	}
	return domainCheck{Message: domain + " reaches a server, but not PingBuddy. Add the domain to your proxy."}
}

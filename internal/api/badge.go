package api

import (
	"fmt"
	"html"
	"net/http"
	"strconv"
	"time"

	"github.com/snowztech/pingbuddy/internal/store"
)

// statusBadge draws a status page's state as a small SVG for READMEs. It only
// shows what the page itself already shows.
func (s *Server) statusBadge(w http.ResponseWriter, r *http.Request) {
	page, err := s.store.PublicStatusPage(r.Context(), r.PathValue("slug"), Host(r), time.Now())
	if err != nil {
		writeError(w, err)
		return
	}
	msg, color := badgeState(page)
	w.Header().Set("Content-Type", "image/svg+xml")
	// GitHub proxies README images and keeps them as long as this says, so
	// keep it short or a fixed outage stays red.
	w.Header().Set("Cache-Control", "public, max-age=60")
	w.Write([]byte(badgeSVG("status", msg, color)))
}

func badgeState(page store.StatusPage) (msg, color string) {
	down, up := 0, 0
	for _, m := range page.Monitors {
		switch m.Status {
		case "down":
			down++
		case "up":
			up++
		}
	}
	switch {
	case down > 0:
		return strconv.Itoa(down) + " down", "#d73a49"
	case up > 0:
		return "up", "#2ea44f"
	}
	return "unknown", "#9f9f9f"
}

// badgeSVG draws a flat two-part badge. Widths are a guess at 11px Verdana;
// textLength makes the text fit the guess.
func badgeSVG(label, msg, color string) string {
	lw, mw := len(label)*7+10, len(msg)*7+10
	w := lw + mw
	label, msg = html.EscapeString(label), html.EscapeString(msg)
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="%[1]d" height="20" role="img" aria-label="%[4]s: %[5]s">`+
		`<title>%[4]s: %[5]s</title>`+
		`<clipPath id="r"><rect width="%[1]d" height="20" rx="3"/></clipPath>`+
		`<g clip-path="url(#r)"><rect width="%[2]d" height="20" fill="#555"/><rect x="%[2]d" width="%[3]d" height="20" fill="%[6]s"/></g>`+
		`<g fill="#fff" font-family="Verdana,Geneva,DejaVu Sans,sans-serif" font-size="11">`+
		`<text x="5" y="14" textLength="%[7]d">%[4]s</text>`+
		`<text x="%[8]d" y="14" textLength="%[9]d">%[5]s</text></g></svg>`,
		w, lw, mw, label, msg, color, lw-10, lw+5, mw-10)
}

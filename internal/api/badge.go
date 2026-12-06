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

// badgeMark is the PingBuddy mark without its tile, in white, for the badge's
// label. Same paths as web/public/logo-*.svg.
const badgeMark = `<svg x="6" y="4" width="12" height="12" viewBox="58 58 140 140">` +
	`<g fill="none" stroke="#fff" stroke-width="16" stroke-linecap="round" stroke-linejoin="round">` +
	`<path d="M128 66 A62 62 0 1 1 106.8 186.3"/>` +
	`<path d="M80.5 167.9 A62 62 0 0 1 77.8 164.4"/><path d="M66.6 136.6 A62 62 0 0 1 66.2 132.3"/>` +
	`<path d="M71.4 102.8 A62 62 0 0 1 73.3 98.9"/><path d="M93.3 76.6 A62 62 0 0 1 97.0 74.3"/>` +
	`<path d="M128 160V98M101 125L128 98L155 125"/></g></svg>`

// badgeSVG draws a flat two-part badge, with the mark before the label.
// Widths are a guess at 11px Verdana; textLength makes the text fit the guess.
func badgeSVG(label, msg, color string) string {
	const markW = 16 // the mark and the space after it
	lw, mw := len(label)*7+10+markW, len(msg)*7+10
	w := lw + mw
	label, msg = html.EscapeString(label), html.EscapeString(msg)
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="%[1]d" height="20" role="img" aria-label="%[4]s: %[5]s">`+
		`<title>%[4]s: %[5]s</title>`+
		`<clipPath id="r"><rect width="%[1]d" height="20" rx="3"/></clipPath>`+
		`<g clip-path="url(#r)"><rect width="%[2]d" height="20" fill="#555"/><rect x="%[2]d" width="%[3]d" height="20" fill="%[6]s"/></g>`+
		badgeMark+
		`<g fill="#fff" font-family="Verdana,Geneva,DejaVu Sans,sans-serif" font-size="11">`+
		`<text x="%[10]d" y="14" textLength="%[7]d">%[4]s</text>`+
		`<text x="%[8]d" y="14" textLength="%[9]d">%[5]s</text></g></svg>`,
		w, lw, mw, label, msg, color, lw-10-markW, lw+5, mw-10, 5+markW)
}

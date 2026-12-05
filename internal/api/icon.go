package api

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

// icons remembers each host's icon for a day, "" when it has none, so a
// dashboard full of monitors doesn't fetch every homepage on each visit.
// ponytail: in-memory, lost on restart; fine for a few hundred hosts.
var icons sync.Map // host -> cachedIcon

type cachedIcon struct {
	url string
	at  time.Time
}

var linkTag = regexp.MustCompile(`(?is)<link\b[^>]*>`)
var attr = regexp.MustCompile(`(?is)\b(rel|href)\s*=\s*["']([^"']*)["']`)

// siteIcon redirects to a site's icon, so the dashboard shows the one the
// site declares in its HTML, not only /favicon.ico.
func (s *Server) siteIcon(w http.ResponseWriter, r *http.Request) {
	host := r.PathValue("host")
	if c, ok := icons.Load(host); ok && time.Since(c.(cachedIcon).at) < 24*time.Hour {
		redirectIcon(w, r, c.(cachedIcon).url)
		return
	}
	found := findIcon(r.Context(), host)
	icons.Store(host, cachedIcon{found, time.Now()})
	redirectIcon(w, r, found)
}

func redirectIcon(w http.ResponseWriter, r *http.Request, u string) {
	if u == "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=86400")
	http.Redirect(w, r, u, http.StatusFound)
}

// findIcon tries the host, then its parent domain, since api.example.com
// often has no icon while example.com does.
func findIcon(ctx context.Context, host string) string {
	hosts := []string{host}
	if labels := strings.Split(host, "."); len(labels) > 2 {
		hosts = append(hosts, strings.Join(labels[1:], "."))
	}
	for _, h := range hosts {
		if u := iconOf(ctx, "https://"+h+"/"); u != "" {
			return u
		}
	}
	return ""
}

func iconOf(ctx context.Context, page string) string {
	if resp, err := get(ctx, page); err == nil {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
		resp.Body.Close()
		if href := iconHref(string(body)); href != "" && resp.StatusCode < 400 {
			if u, err := resp.Request.URL.Parse(href); err == nil && (u.Scheme == "https" || u.Scheme == "http") {
				return u.String()
			}
		}
	}
	base, _ := url.Parse(page)
	ico := base.JoinPath("favicon.ico").String()
	if resp, err := get(ctx, ico); err == nil {
		resp.Body.Close()
		if resp.StatusCode < 300 && strings.HasPrefix(resp.Header.Get("Content-Type"), "image/") {
			return ico
		}
	}
	return ""
}

// iconHref returns the href of the first <link rel="icon"> in a page, or of
// an apple-touch-icon when that's all there is.
func iconHref(page string) string {
	touch := ""
	for _, tag := range linkTag.FindAllString(page, -1) {
		var rel, href string
		for _, m := range attr.FindAllStringSubmatch(tag, -1) {
			if strings.EqualFold(m[1], "rel") {
				rel = strings.ToLower(m[2])
			} else {
				href = m[2]
			}
		}
		if href == "" {
			continue
		}
		for _, r := range strings.Fields(rel) {
			switch r {
			case "icon":
				return href
			case "apple-touch-icon":
				if touch == "" {
					touch = href
				}
			}
		}
	}
	return touch
}

// userAgent is what PingBuddy calls itself when it looks at a site. Some,
// like Wikipedia, refuse Go's default.
var userAgent = "PingBuddy (+https://github.com/snowztech/pingbuddy)"

func get(ctx context.Context, u string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	return healthClient.Do(req)
}

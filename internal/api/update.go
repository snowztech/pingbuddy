package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

var releasesURL = "https://api.github.com/repos/snowztech/pingbuddy/releases/latest"

var releaseClient = &http.Client{Timeout: 10 * time.Second}

// WatchReleases asks GitHub once a day for the latest release, so Settings can
// say when an update is out. GitHub sees the server's address, nothing else.
func (s *Server) WatchReleases(ctx context.Context) {
	if _, ok := semver(s.version); !ok {
		return // a build from source has no release to compare with
	}
	for {
		s.checkRelease(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(24 * time.Hour):
		}
	}
}

func (s *Server) checkRelease(ctx context.Context) {
	if on, err := s.store.UpdateCheck(ctx); err != nil || !on {
		return
	}
	if err := s.fetchRelease(ctx); err != nil {
		log.Printf("update check: %v", err)
	}
}

func (s *Server) fetchRelease(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, releasesURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := releaseClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var release struct {
		Tag string `json:"tag_name"`
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil // no release yet
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&release) != nil {
		return fmt.Errorf("GitHub answered %d", resp.StatusCode)
	}
	s.latest.Store(release.Tag)
	return nil
}

// checkNow asks GitHub right away, whether or not the daily check is on, and
// answers like /api/me so the dashboard shows the notice when there's one.
func (s *Server) checkNow(w http.ResponseWriter, r *http.Request) {
	if _, ok := semver(s.version); !ok {
		writeError(w, errBadInput("this PingBuddy was built from source, so it has no release to compare with"))
		return
	}
	if err := s.fetchRelease(r.Context()); err != nil {
		log.Printf("update check: %v", err)
		writeError(w, errBadInput("couldn't reach GitHub, try again in a minute"))
		return
	}
	s.me(w, r)
}

// update is the newer version to tell about, or empty.
func (s *Server) update() string {
	latest, _ := s.latest.Load().(string)
	if newer(latest, s.version) {
		return latest
	}
	return ""
}

func (s *Server) setUpdateCheck(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Check bool `json:"check"`
	}
	if err := readJSON(w, r, &in); err != nil {
		writeError(w, err)
		return
	}
	if err := s.store.SetUpdateCheck(r.Context(), in.Check); err != nil {
		writeError(w, err)
		return
	}
	s.latest.Store("")
	if in.Check {
		s.checkRelease(r.Context())
	}
	s.me(w, r)
}

// updaterUnit is installed by install.sh next to the service. It watches for
// the request file and runs the install script as root, which the service
// itself can't do.
var updaterUnit = "/etc/systemd/system/pingbuddy-update.path"

const (
	updateRequest = "update-requested"
	updateFailed  = "update-failed"
)

func (s *Server) hasUpdater() bool {
	_, err := os.Stat(updaterUnit)
	return err == nil && s.DataDir != ""
}

// startUpdate asks the helper to install the latest release. The dashboard
// can't pick a version or a URL: the helper runs the same command as by hand.
func (s *Server) startUpdate(w http.ResponseWriter, r *http.Request) {
	latest := s.update()
	if latest == "" {
		writeError(w, errBadInput("you're already on the latest version"))
		return
	}
	if !s.hasUpdater() {
		writeError(w, errBadInput("this install can't update itself, run the command instead"))
		return
	}
	os.Remove(filepath.Join(s.DataDir, updateFailed))
	if err := os.WriteFile(filepath.Join(s.DataDir, updateRequest), []byte(latest+"\n"), 0o640); err != nil {
		writeError(w, err)
		return
	}
	log.Printf("update: updating to %s, asked from the dashboard", latest)
	w.WriteHeader(http.StatusNoContent)
}

// updateError is why the last update from the dashboard failed, from the
// helper's output: its last line, which the install script writes for people.
func (s *Server) updateError() string {
	if s.DataDir == "" {
		return ""
	}
	out, err := os.ReadFile(filepath.Join(s.DataDir, updateFailed))
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	msg := strings.TrimPrefix(lines[len(lines)-1], "pingbuddy: ")
	if msg == "" {
		return "The update stopped without saying why. Its log: journalctl -u pingbuddy-update."
	}
	return strings.ToUpper(msg[:1]) + strings.TrimSuffix(msg[1:], ".") + "."
}

// installKind tells the dashboard which update command to show: "docker",
// "script" for install.sh, or empty when it can't tell.
func installKind() string {
	if k := os.Getenv("PINGBUDDY_INSTALL"); k != "" {
		return k
	}
	if _, err := os.Stat("/etc/pingbuddy/pingbuddy.env"); err == nil {
		return "script"
	}
	return ""
}

// newer reports whether version a comes after b. Anything that isn't
// vX.Y.Z, like a dev build, is never newer and never outdated.
func newer(a, b string) bool {
	va, okA := semver(a)
	vb, okB := semver(b)
	if !okA || !okB {
		return false
	}
	for i := range va {
		if va[i] != vb[i] {
			return va[i] > vb[i]
		}
	}
	return false
}

func semver(v string) ([3]int, bool) {
	var out [3]int
	v, _, _ = strings.Cut(strings.TrimPrefix(v, "v"), "-")
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

package store

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestReopeningKeepsTheData(t *testing.T) {
	dir := t.TempDir()
	db, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	db.AddChannel(context.Background(), Channel{Kind: "discord", Target: "https://discord.com/api/webhooks/1"})
	db.Close()

	db, err = Open(dir)
	if err != nil {
		t.Fatalf("second open should skip migrations already applied: %v", err)
	}
	defer db.Close()
	channels, _ := db.Channels(context.Background())
	if len(channels) != 1 {
		t.Fatalf("got %d channels after reopening, want 1", len(channels))
	}
}

func TestRunsKeepOnlyTheLatest(t *testing.T) {
	db, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	id, _ := db.AddJob(ctx, Job{URL: "https://example.com/cron", Schedule: "* * * * *"})

	start := time.Unix(1_700_000_000, 0)
	for i := range keepRuns + 5 {
		if err := db.RecordRun(ctx, JobRun{JobID: id, At: start.Add(time.Duration(i) * time.Minute), OK: true}); err != nil {
			t.Fatal(err)
		}
	}
	runs, _ := db.Runs(ctx, id)
	if len(runs) != keepRuns {
		t.Fatalf("kept %d runs, want %d", len(runs), keepRuns)
	}
	if want := start.Add((keepRuns + 4) * time.Minute); !runs[0].At.Equal(want) {
		t.Fatalf("newest run is at %v, want %v", runs[0].At, want)
	}
}

func TestAlertChannels(t *testing.T) {
	db, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := t.Context()

	discord, _ := db.AddChannel(ctx, Channel{Kind: "discord", Target: "https://discord.com/api/webhooks/1"})
	email, _ := db.AddChannel(ctx, Channel{Kind: "email", Target: "me@example.com"})
	all, _ := db.AddMonitor(ctx, Monitor{URL: "https://a.example", IntervalMinutes: 5, AlertAll: true})
	picked, _ := db.AddMonitor(ctx, Monitor{URL: "https://b.example", IntervalMinutes: 5, Channels: []int64{email, 999}})

	ids := func(monitor int64) []int64 {
		t.Helper()
		list, err := db.AlertChannels(ctx, monitor)
		if err != nil {
			t.Fatal(err)
		}
		out := []int64{}
		for _, c := range list {
			out = append(out, c.ID)
		}
		return out
	}
	same := func(got, want []int64) bool { return fmt.Sprint(got) == fmt.Sprint(want) }

	if got := ids(picked); !same(got, []int64{email}) {
		t.Fatalf("picked monitor alerts %v, want only email (the unknown id is skipped)", got)
	}

	// A channel added later reaches "all" monitors, not the ones that picked.
	slack, _ := db.AddChannel(ctx, Channel{Kind: "slack", Target: "https://hooks.slack.com/x"})
	if got := ids(all); !same(got, []int64{discord, email, slack}) {
		t.Fatalf("all monitor alerts %v, want every channel", got)
	}
	if got := ids(picked); !same(got, []int64{email}) {
		t.Fatalf("picked monitor alerts %v after a new channel, want still only email", got)
	}

	db.DeleteChannel(ctx, email)
	if got := ids(picked); len(got) != 0 {
		t.Fatalf("picked monitor alerts %v after its channel was deleted, want none", got)
	}
	m, _ := db.GetMonitor(ctx, picked, time.Now())
	if m.AlertAll || len(m.Channels) != 0 {
		t.Fatalf("monitor %+v, want alert_all off and no channels left", m)
	}
}

func TestRetentionPruneAndBackup(t *testing.T) {
	dir := t.TempDir()
	db, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := t.Context()

	if days, _ := db.RetentionDays(ctx); days != DefaultRetentionDays {
		t.Fatalf("retention %d, want the default %d", days, DefaultRetentionDays)
	}
	db.SetRetentionDays(ctx, 30)
	db.SetRetentionDays(ctx, 7)
	if days, _ := db.RetentionDays(ctx); days != 7 {
		t.Fatalf("retention %d after setting it twice, want 7", days)
	}

	now := time.Now()
	id, _ := db.AddMonitor(ctx, Monitor{URL: "https://a.example", IntervalMinutes: 5, AlertAll: true})
	db.RecordCheck(ctx, Check{MonitorID: id, At: now.AddDate(0, 0, -10), Up: true})
	db.RecordCheck(ctx, Check{MonitorID: id, At: now, Up: true})

	if n, err := db.Prune(ctx, now.AddDate(0, 0, -7)); err != nil || n != 1 {
		t.Fatalf("prune removed %d (%v), want the one old check", n, err)
	}
	st, err := db.Stats(ctx)
	if err != nil || st.Checks != 1 || st.SizeBytes == 0 || st.OldestCheck == nil {
		t.Fatalf("stats %+v (%v), want one check, a size and an oldest check", st, err)
	}

	backup := filepath.Join(t.TempDir(), "copy")
	if err := os.MkdirAll(backup, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := db.Backup(ctx, filepath.Join(backup, "pingbuddy.db")); err != nil {
		t.Fatal(err)
	}
	restored, err := Open(backup)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	if st, _ := restored.Stats(ctx); st.Checks != 1 {
		t.Fatalf("backup has %d checks, want 1", st.Checks)
	}
	if days, _ := restored.RetentionDays(ctx); days != 7 {
		t.Fatalf("backup keeps retention %d, want 7", days)
	}

	other, _ := db.AddMonitor(ctx, Monitor{URL: "https://b.example", IntervalMinutes: 5, AlertAll: true})
	db.RecordCheck(ctx, Check{MonitorID: other, At: now, Up: true})
	if err := db.ClearHistory(ctx, id); err != nil {
		t.Fatal(err)
	}
	if st, _ := db.Stats(ctx); st.Checks != 1 {
		t.Fatalf("%d checks after clearing one monitor, want the other monitor's 1", st.Checks)
	}
	if err := db.ClearHistory(ctx, 0); err != nil {
		t.Fatal(err)
	}
	if st, _ := db.Stats(ctx); st.Checks != 0 || st.OldestCheck != nil {
		t.Fatalf("stats %+v after clearing everything, want no checks", st)
	}
	if list, _ := db.Monitors(ctx, now); len(list) != 2 {
		t.Fatalf("%d monitors after clearing history, want both kept", len(list))
	}
}

func TestMonitorNameShowsOnStatusPages(t *testing.T) {
	db, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, now := t.Context(), time.Now()
	named, err := db.AddMonitor(ctx, Monitor{URL: "https://relay.farol.sh/healthz", Name: "Farol relay", IntervalMinutes: 5, AlertAll: true})
	if err != nil {
		t.Fatal(err)
	}
	plain, err := db.AddMonitor(ctx, Monitor{URL: "https://example.com", IntervalMinutes: 5, AlertAll: true})
	if err != nil {
		t.Fatal(err)
	}
	if m, _ := db.GetMonitor(ctx, named, now); m.Name != "Farol relay" {
		t.Fatalf("name = %q", m.Name)
	}
	if _, err := db.AddStatusPage(ctx, StatusPageConfig{Slug: "s", Title: "S", Monitors: []PageMonitor{
		{MonitorID: named}, {MonitorID: plain},
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddStatusPage(ctx, StatusPageConfig{Slug: "own", Title: "Own", Monitors: []PageMonitor{{MonitorID: named, Name: "Relay"}}}); err != nil {
		t.Fatal(err)
	}
	page, err := db.PublicStatusPage(ctx, "s", "", now)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range page.Monitors {
		got = append(got, m.Name)
	}
	if want := []string{"Farol relay", "example.com"}; !slices.Equal(got, want) {
		t.Fatalf("names = %v, want the monitor's name, then the address", got)
	}
	own, err := db.PublicStatusPage(ctx, "own", "", now)
	if err != nil {
		t.Fatal(err)
	}
	if own.Monitors[0].Name != "Relay" {
		t.Fatalf("a name set on the page should win, got %q", own.Monitors[0].Name)
	}
}

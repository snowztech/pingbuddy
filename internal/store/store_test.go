package store

import (
	"context"
	"fmt"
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

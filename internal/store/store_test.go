package store

import (
	"context"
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

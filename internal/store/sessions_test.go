package store

import (
	"context"
	"strconv"
	"testing"
	"time"
)

func TestSessions(t *testing.T) {
	ctx := context.Background()
	s := openStore(t)
	v, _, err := s.RecordImport(ctx, "Serve", Version{AppID: "dev.john.serve", Version: "1.0.0", ContentHash: "h",
		Source: SourceFolder, SourcePath: "/src", ImportedAt: time.Now(), SetupStatus: SetupReady})
	if err != nil {
		t.Fatal(err)
	}
	t0 := time.UnixMilli(1_700_000_000_000)
	processStart := time.UnixMicro(1_699_999_999_123_456)

	first, err := s.StartSession(ctx, Session{AppID: v.AppID, VersionID: v.ID, PID: 42, Port: 5173,
		StartedAt: t0, ProcessStartedAt: processStart, LogPath: "/logs/a.log"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.EndSession(ctx, first, t0.Add(10*time.Minute), nil, EndStopped, ""); err != nil {
		t.Fatal(err)
	}
	second, err := s.StartSession(ctx, Session{AppID: v.AppID, VersionID: v.ID, PID: 43, StartedAt: t0.Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}

	open, err := s.OpenSessions(ctx)
	if err != nil || len(open) != 1 || open[0].ID != second || open[0].PID != 43 {
		t.Fatalf("OpenSessions() = %+v, %v; want only the second launch", open, err)
	}

	// The open launch counts up to now.
	times, err := s.PlayTimes(ctx, t0.Add(time.Hour+5*time.Minute))
	if err != nil || times[v.AppID] != 15*time.Minute {
		t.Errorf("PlayTimes() = %v, %v; want 15m", times, err)
	}

	code := 1
	if err := s.EndSession(ctx, second, t0.Add(2*time.Hour), &code, EndCrashed, "Error: boom"); err != nil {
		t.Fatal(err)
	}
	last, err := s.LastSessions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := last[v.AppID]
	if got.ID != second || got.EndReason != EndCrashed || got.ExitCode == nil || *got.ExitCode != 1 || got.StderrTail != "Error: boom" {
		t.Errorf("last session = %+v, want the crashed second launch", got)
	}

	all, err := s.sessions(ctx, "WHERE id = "+strconv.FormatInt(first, 10))
	if err != nil || len(all) != 1 || !all[0].ProcessStartedAt.Equal(processStart) || all[0].LogPath != "/logs/a.log" {
		t.Errorf("first session = %+v, %v; want its process start time and log kept", all, err)
	}
}

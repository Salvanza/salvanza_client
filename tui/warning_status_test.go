package tui

import (
	"testing"
	"time"
)

// A run that stored its snapshot but could not read some files is a warning:
// its own count and amber colour, not a failure.
func TestReportStatsCountsWarningsApart(t *testing.T) {
	now := time.Now()
	hist := []HistoryEntry{
		{Name: "A", Status: "warning", At: now.Add(-1 * time.Hour), Message: "2 files could not be read"},
		{Name: "A", Status: "failed", At: now.Add(-2 * time.Hour), Message: "boom"},
		{Name: "A", Status: "success", At: now.Add(-3 * time.Hour)},
	}
	stats, failures := reportStats(hist, 0, now)
	if len(stats) != 1 {
		t.Fatalf("stats = %+v", stats)
	}
	s := stats[0]
	if s.Runs != 3 || s.OK != 1 || s.Warn != 1 || s.Fail != 1 {
		t.Errorf("runs %d ok %d warn %d fail %d, want 3 1 1 1", s.Runs, s.OK, s.Warn, s.Fail)
	}
	if len(failures) != 1 || failures[0].Status != "failed" {
		t.Errorf("a warning is not in the failures: %+v", failures)
	}
	if s.Last.Status != "warning" {
		t.Errorf("last = %q, want warning", s.Last.Status)
	}
}

func TestWarningStatusWordAndColour(t *testing.T) {
	if got := statusWord("warning"); got != "Warning" {
		t.Errorf("statusWord = %q", got)
	}
	if statusColour("warning") != colWarn {
		t.Error("a warning is amber")
	}
	if statusColour("warning") == colErr || statusColour("warning") == colOK {
		t.Error("a warning is neither red nor green")
	}
}

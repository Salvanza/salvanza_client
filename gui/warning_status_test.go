package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A folder backup that stored its snapshot but could not read some files is
// "warning" (completed with warnings), not failed. A folder left out of the
// snapshot, or a chunk that failed, still is.
func TestFolderOutcome(t *testing.T) {
	for _, tc := range []struct {
		name       string
		failed     uint64
		dirsFailed bool
		readErrors int
		excluded   int
		want       BackupOutcome
	}{
		{"clean", 0, false, 0, 0, OutcomeVerifiedSuccess},
		{"only policy exclusions", 0, false, 0, 3, OutcomeSuccessWithExclusions},
		{"unreadable files", 0, false, 2, 0, OutcomeWarning},
		{"unreadable files and exclusions", 0, false, 2, 3, OutcomeWarning},
		{"a folder left out", 0, true, 0, 0, OutcomePartial},
		{"a folder left out and unreadable files", 0, true, 2, 0, OutcomePartial},
		{"a chunk failed", 1, false, 0, 0, OutcomeFailed},
		{"a chunk failed beside unreadable files", 1, false, 4, 0, OutcomeFailed},
	} {
		if got := folderOutcome(tc.failed, tc.dirsFailed, tc.readErrors, tc.excluded); got != tc.want {
			t.Errorf("%s: folderOutcome = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestBackupStatusWarningStoresTheSnapshot(t *testing.T) {
	for outcome, want := range map[BackupOutcome]struct{ success, warning bool }{
		OutcomeVerifiedSuccess:       {true, false},
		OutcomeSuccessWithExclusions: {true, false},
		OutcomeWarning:               {true, true},
		OutcomePartial:               {false, false},
		OutcomeFailed:                {false, false},
	} {
		s := &BackupStatus{Outcome: outcome}
		if s.Success() != want.success || s.Warning() != want.warning {
			t.Errorf("%s: Success %v Warning %v, want %v %v", outcome, s.Success(), s.Warning(), want.success, want.warning)
		}
	}
	var none *BackupStatus
	if none.Success() || none.Warning() {
		t.Error("a nil status is neither a success nor a warning")
	}
}

// What writes the history status reads the completion's own parameters, as
// the service sends them (numbers come back from JSON as float64).
func TestRunIsWarning(t *testing.T) {
	var viaJSON msgParams
	if err := json.Unmarshal([]byte(`{"unreadable": 3, "skipped": 5}`), &viaJSON); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		success bool
		key     MessageKey
		params  msgParams
		want    bool
	}{
		{"clean folder backup", true, MsgBackupCompleted, msgParams{"skipped": 0, "unreadable": 0}, false},
		{"skipped by design only", true, MsgBackupCompleted, msgParams{"skipped": 4, "unreadable": 0}, false},
		{"unreadable files", true, MsgBackupCompleted, msgParams{"skipped": 4, "unreadable": 2}, true},
		{"unreadable files as the service sends them", true, MsgBackupCompleted, viaJSON, true},
		{"older run with no count", true, MsgBackupCompleted, msgParams{"skipped": 4}, false},
		{"no parameters", true, MsgBackupCompleted, nil, false},
		{"machine backup with unreadable sectors", true, MsgMachineBackupUnreadable, msgParams{"bad": "4 KB"}, true},
		{"machine backup, clean", true, MsgMachineBackupCompletedStats, msgParams{}, false},
		{"a failed run is never a warning", false, MsgBackupCompleted, msgParams{"unreadable": 2}, false},
	} {
		if got := runIsWarning(tc.success, tc.key, tc.params); got != tc.want {
			t.Errorf("%s: runIsWarning = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// A warning is a finished run: it is not "last run failed", and it counts as
// the set's last good run, so a retry meant for failures does not start for it.
func TestWarningIsNotAFailureForRetriesAndTheTray(t *testing.T) {
	jobs := []ScheduledJob{{ID: "docs", Name: "Documents"}}
	hist := []JobHistory{
		{JobID: "docs", Status: "warning", Timestamp: "2026-12-10T03:00:00Z"},
		{JobID: "docs", Status: "failed", Timestamp: "2026-12-09T03:00:00Z"},
	}
	failed, ended := lastRunOutcome(jobs, hist)
	if failed || ended != "2026-12-10T03:00:00Z" {
		t.Errorf("lastRunOutcome: failed %v, ended %q; a warning is not a failure", failed, ended)
	}
	if got := lastGoodRun(hist, "docs"); got.IsZero() || got.Format("2006-01-02") != "2026-12-10" {
		t.Errorf("lastGoodRun = %v, want the warning run of 2026-12-10", got)
	}
	if got := lastGoodRun(hist[1:], "docs"); !got.IsZero() {
		t.Errorf("lastGoodRun of a failed run only = %v, want none", got)
	}
}

func TestNotificationTarget(t *testing.T) {
	both := ScheduledJob{EmailOnSuccess: true, EmailOnSuccessTo: "ok@example.com", EmailOnFailure: true, EmailOnFailureTo: "bad@example.com"}
	onlyFail := ScheduledJob{EmailOnFailure: true, EmailOnFailureTo: "bad@example.com"}
	onlyOK := ScheduledJob{EmailOnSuccess: true, EmailOnSuccessTo: "ok@example.com"}
	for _, tc := range []struct {
		name            string
		job             ScheduledJob
		success, warn   bool
		wantTo, wantSay string
		wantOn          bool
	}{
		{"success", both, true, false, "ok@example.com", "completed", true},
		{"failure", both, false, false, "bad@example.com", "FAILED", true},
		{"warning goes to the completion address", both, true, true, "ok@example.com", "completed with warnings", true},
		{"warning, only the failure address is set", onlyFail, true, true, "bad@example.com", "completed with warnings", true},
		{"warning, only the completion address is set", onlyOK, true, true, "ok@example.com", "completed with warnings", true},
		{"warning, nothing set", ScheduledJob{}, true, true, "", "completed with warnings", false},
	} {
		to, on, say := notificationTarget(tc.job, tc.success, tc.warn)
		if to != tc.wantTo || on != tc.wantOn || say != tc.wantSay {
			t.Errorf("%s: got (%q, %v, %q), want (%q, %v, %q)", tc.name, to, on, say, tc.wantTo, tc.wantOn, tc.wantSay)
		}
	}
}

// The history file keeps no list of statuses: runs saved by an earlier
// version (failed with unreadable files, success, cancelled) load as they were
// beside a new warning.
func TestHistoryLoadsOldEntriesBesideAWarning(t *testing.T) {
	useTempConfigDir(t)
	histPath, err := getJobHistoryPath()
	if err != nil {
		t.Fatal(err)
	}
	old := `[
	  {"id":"4","name":"Docs","jobId":"d1","timestamp":"2026-12-09T02:00:00Z","status":"warning","message":"Backup completed in 1m","message_key":"logBackupCompleted","message_params":{"skipped":2,"unreadable":2}},
	  {"id":"3","name":"Docs","jobId":"d1","timestamp":"2026-12-08T02:00:00Z","status":"failed","message":"Backup completed in 1m\n2 files/folders could not be read","message_key":"logBackupCompleted","message_params":{"skipped":2,"unreadable":2}},
	  {"id":"2","name":"Docs","jobId":"d1","timestamp":"2026-12-07T02:00:00Z","status":"success","message":"Backup completed"},
	  {"id":"1","name":"Docs","timestamp":"2026-12-06T02:00:00Z","status":"cancelled","message":"Backup cancelled by user"}
	]`
	if err := os.MkdirAll(filepath.Dir(histPath), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(histPath, []byte(old), 0600); err != nil {
		t.Fatal(err)
	}
	a := &App{}
	got, err := a.GetJobHistory()
	if err != nil {
		t.Fatal(err)
	}
	var statuses []string
	for _, h := range got {
		statuses = append(statuses, h.Status)
	}
	if strings.Join(statuses, ",") != "warning,failed,success,cancelled" {
		t.Fatalf("statuses = %v", statuses)
	}
	if paramUint(got[0].MessageParams, "unreadable") != 2 {
		t.Errorf("the warning entry lost its counts: %+v", got[0].MessageParams)
	}
	// A new entry goes on top.
	if err := a.appendJobHistory(JobHistory{ID: "5", Name: "Docs", JobID: "d1", Timestamp: "2026-12-10T02:00:00Z", Status: "warning"}); err != nil {
		t.Fatal(err)
	}
	again, err := a.GetJobHistory()
	if err != nil || len(again) != 5 || again[0].Status != "warning" || again[1].ID != "4" {
		t.Fatalf("after append: %v, %+v", err, again)
	}
}

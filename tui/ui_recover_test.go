package tui

import (
	"os"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

// TestMain lets the test program stand in for salvanza-svc (SALVANZA_FAKE_SVC),
// so the real process handling of runTool is tested without the service.
func TestMain(m *testing.M) {
	if os.Getenv("SALVANZA_FAKE_SVC") == "1" {
		_, _ = os.Stdout.WriteString("first line\r\n\r\n 50%  halfway\n")
		_, _ = os.Stderr.WriteString("args: " + strings.Join(os.Args[1:], " ") + "\n")
		if os.Getenv("SALVANZA_FAKE_FAIL") == "1" {
			_, _ = os.Stderr.WriteString("Roll back: the safety folder is not writable\n")
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestRunToolStreamsBothOutputsAndReportsFailure(t *testing.T) {
	t.Setenv("SALVANZA_FAKE_SVC", "1")
	var got []string
	err := runTool(os.Args[0], []string{"-undelete", "Docs set", "-dry-run"}, func(s string) { got = append(got, s) })
	if err != nil {
		t.Fatal(err)
	}
	all := strings.Join(got, "|")
	for _, want := range []string{"first line", "50%  halfway", "args: -undelete Docs set -dry-run"} {
		if !strings.Contains(all, want) {
			t.Errorf("output lacks %q: %q", want, all)
		}
	}
	if strings.Contains(all, "\r") {
		t.Errorf("a carriage return was kept: %q", all)
	}

	t.Setenv("SALVANZA_FAKE_FAIL", "1")
	err = runTool(os.Args[0], []string{"-rollback", "x"}, func(string) {})
	if err == nil || !strings.Contains(err.Error(), "safety folder is not writable") {
		t.Errorf("a failure should carry the program's last line: %v", err)
	}
}

func TestFindServiceProgramHonoursTheVariable(t *testing.T) {
	t.Setenv("SALVANZA_SVC", os.Args[0])
	p, err := findServiceProgram()
	if err != nil || p != os.Args[0] {
		t.Errorf("got %q %v", p, err)
	}
}

func TestUndeleteFromTheBackupSets(t *testing.T) {
	h := newHarness(t, 130, 44)
	h.typ('2')
	h.waitFor("Backup Sets")
	h.typ('u')
	h.waitFor("Also look in the backups")
	// Look: the dry run lists the files and does not restore
	h.key(tcell.KeyTab, 0)
	h.key(tcell.KeyTab, 0)
	h.key(tcell.KeyTab, 0)
	h.key(tcell.KeyEnter, 0)
	h.waitFor("budget-2026.xlsx")
	h.waitFor("finished.")
	if strings.Contains(h.screen(), "Restored 2 files") {
		t.Errorf("the look must not restore:\n%s", h.screen())
	}
	h.key(tcell.KeyEscape, 0)
	h.waitFor("Backup Sets")

	// Restore
	h.typ('u')
	h.waitFor("Also look in the backups")
	for i := 0; i < 4; i++ {
		h.key(tcell.KeyTab, 0)
	}
	h.key(tcell.KeyEnter, 0)
	h.waitFor("Restored 2 files")
	h.key(tcell.KeyEscape, 0)
}

func TestEarlierRollBacksUndoAndDeleteCopies(t *testing.T) {
	h := newHarness(t, 130, 44)
	h.typ('2')
	h.waitFor("Backup Sets")
	open := func() {
		h.typ('k')
		h.waitFor("Back to the backup at or before")
		for i := 0; i < 6; i++ { // fields, Preview, Roll back, Earlier roll backs
			h.key(tcell.KeyTab, 0)
		}
		h.key(tcell.KeyEnter, 0)
		h.waitFor("Earlier roll backs of")
		h.waitFor("replace")
	}
	open()
	h.typ('u')
	h.waitFor("Undo the roll back of")
	h.key(tcell.KeyEnter, 0) // Yes
	h.waitFor("7 restored files removed")
	h.key(tcell.KeyEscape, 0)
	h.waitFor("Backup Sets")

	open()
	h.typ('d')
	h.waitFor("Delete the safety copies")
	h.key(tcell.KeyEnter, 0)
	h.waitFor("can no longer be undone.")
	h.key(tcell.KeyEscape, 0)
}

func TestRollbackRecordsAreParsedFromTheToolOutput(t *testing.T) {
	recs, err := rollbackRecords(newDemoBackend(), "any")
	if err != nil || len(recs) != 3 {
		t.Fatalf("%+v %v", recs, err)
	}
	if r := recs[0]; r.Policy != "replace" || r.Moved != 5 || r.Removed != 1 || r.Restored != 7 || r.Bytes != 3565158 ||
		r.RestoredMissing != 2 || r.Replaced != 5 || r.NotRestored != 1 || r.NothingChanged {
		t.Errorf("first record: %+v", r)
	}
	if recs[1].Status != "undone" {
		t.Errorf("second record: %+v", recs[1])
	}
	if r := recs[2]; !r.NothingChanged || r.NotRestored != 2 {
		t.Errorf("third record: %+v", r)
	}
}

// A roll back that changed nothing: Undo says why, and asks nothing.
func TestRollbackThatChangedNothingHasNoUndo(t *testing.T) {
	h := newHarness(t, 150, 44)
	h.typ('2')
	h.waitFor("Backup Sets")
	h.typ('k')
	h.waitFor("Back to the backup at or before")
	for i := 0; i < 6; i++ {
		h.key(tcell.KeyTab, 0)
	}
	h.key(tcell.KeyEnter, 0)
	h.waitFor("Earlier roll backs of")
	h.waitFor("nothing to undo")
	h.key(tcell.KeyDown, 0)
	h.key(tcell.KeyDown, 0)
	h.waitFor("u undo: not available")
	h.typ('u')
	h.waitFor("Nothing to undo: this roll back changed no files.")
	if strings.Contains(h.screen(), "Undo the roll back of") {
		t.Fatalf("it must not ask:\n%s", h.screen())
	}
}

// lineBackend is the demo whose set tool prints these lines.
type lineBackend struct {
	*demoBackend
	lines []string
}

func (b lineBackend) RunSetTool(args []string, line func(string)) error {
	for _, l := range b.lines {
		line(l)
	}
	return nil
}

// A service from before the ROLLBACKINFO line: the counts come from the
// ROLLBACK line, nothing is "not restored" nor "changed nothing".
func TestRollbackRecordsOfAnOlderService(t *testing.T) {
	recs, err := rollbackRecords(lineBackend{newDemoBackend(), []string{"ROLLBACK\t2026-11-08T14:30:00Z\tdone\treplace\t5\t1\t7\t3565158", "1 earlier roll back of \"Documents\""}}, "any")
	if err != nil || len(recs) != 1 {
		t.Fatalf("%+v %v", recs, err)
	}
	if r := recs[0]; r.Restored != 7 || r.RestoredMissing != 2 || r.Replaced != 5 || r.NotRestored != 0 || r.NothingChanged {
		t.Errorf("%+v", r)
	}
	// A ROLLBACKINFO line of another record changes nothing.
	recs, _ = rollbackRecords(lineBackend{newDemoBackend(), []string{"ROLLBACK\t2026-11-08T14:30:00Z\tdone\tmissing\t0\t0\t0\t0", "ROLLBACKINFO\t2026-11-01T00:00:00Z\t0\t0\t3\t1"}}, "any")
	if len(recs) != 1 || recs[0].NothingChanged || recs[0].NotRestored != 0 {
		t.Errorf("%+v", recs)
	}
}

// What an older text window reads of these lines (its parser took only
// ROLLBACK lines of exactly 8 fields): every record, as before.
func TestRollbackLinesForAnOlderTextWindow(t *testing.T) {
	n := 0
	_ = newDemoBackend().RunSetTool([]string{"-list-rollbacks", "any"}, func(l string) {
		if f := strings.Split(l, "\t"); len(f) == 8 && f[0] == "ROLLBACK" {
			n++
		}
	})
	if n != 3 {
		t.Errorf("an older text window would read %d records, want 3", n)
	}
}

func TestRollBackPreviewsThenWaitsForY(t *testing.T) {
	h := newHarness(t, 130, 44)
	h.typ('2')
	h.waitFor("Backup Sets")
	h.typ('k')
	h.waitFor("Back to the backup at or before")
	// fields: at, policy, back up first, verify; buttons Preview, Roll back
	for i := 0; i < 5; i++ {
		h.key(tcell.KeyTab, 0)
	}
	h.key(tcell.KeyEnter, 0) // Roll back
	h.waitFor("changed since: 5 files")
	h.waitFor("Press y to go ahead")
	if strings.Contains(h.screen(), "Rolled back 7 files") {
		t.Fatalf("it must wait for y before it changes anything:\n%s", h.screen())
	}
	h.typ('y')
	h.waitFor("Rolled back 7 files")
	h.waitFor("finished.")
	h.key(tcell.KeyEscape, 0)
	h.waitFor("Backup Sets")

	// Esc at the question cancels
	h.typ('k')
	h.waitFor("Back to the backup at or before")
	for i := 0; i < 5; i++ {
		h.key(tcell.KeyTab, 0)
	}
	h.key(tcell.KeyEnter, 0)
	h.waitFor("Press y to go ahead")
	h.key(tcell.KeyEscape, 0)
	h.waitFor("Backup Sets")
}

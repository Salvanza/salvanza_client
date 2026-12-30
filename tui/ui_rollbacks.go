package tui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// RollbackRecord is an earlier roll back of a Backup Set that left a safety
// folder, as `salvanza-svc -list-rollbacks` prints it.
type RollbackRecord struct {
	Created, Status, Policy  string
	Moved, Removed, Restored int // as the ROLLBACK line has them: set aside, removed, restored
	Bytes                    int64
	// From the ROLLBACKINFO line, each file counted once as the roll back's
	// summary does: restored that were missing, replaced, not restored, and
	// whether it changed nothing (so has nothing to undo). An older service
	// prints no such line: the first two come from the ROLLBACK line, the
	// rest are 0 and false.
	RestoredMissing, Replaced, NotRestored int
	NothingChanged                         bool
}

// nothingToUndo is why the roll back has no Undo.
const nothingToUndo = "Nothing to undo: this roll back changed no files."

// rollbackRecords lists a set's earlier roll backs (newest first) through the
// service program: a ROLLBACK line each, of 8 fields, and from a newer
// service a ROLLBACKINFO line after it.
func rollbackRecords(be Backend, setID string) ([]RollbackRecord, error) {
	var out []RollbackRecord
	n := func(s string) int { v, _ := strconv.Atoi(s); return v }
	err := be.RunSetTool([]string{"-list-rollbacks", setID}, func(l string) {
		f := strings.Split(l, "\t")
		switch {
		case len(f) == 8 && f[0] == "ROLLBACK":
			b, _ := strconv.ParseInt(f[7], 10, 64)
			r := RollbackRecord{Created: f[1], Status: f[2], Policy: f[3], Moved: n(f[4]), Removed: n(f[5]), Restored: n(f[6]), Bytes: b}
			r.RestoredMissing, r.Replaced = max(0, r.Restored-r.Moved), r.Moved
			out = append(out, r)
		case len(f) >= 6 && f[0] == "ROLLBACKINFO":
			// The record it follows (the same time).
			if i := len(out) - 1; i >= 0 && out[i].Created == f[1] {
				out[i].RestoredMissing, out[i].Replaced, out[i].NotRestored = n(f[2]), n(f[3]), n(f[4])
				out[i].NothingChanged = f[5] == "1"
			}
		}
	})
	return out, err
}

func (r RollbackRecord) when() string {
	if t, err := time.Parse(time.RFC3339, r.Created); err == nil {
		return t.Local().Format("2006-01-02 15:04")
	}
	return r.Created
}

// rollbackList is the list of a set's earlier roll backs, with Undo (u) and
// deleting the safety copies (d).
func (a *App) rollbackList(s Set) {
	tbl := tview.NewTable().SetSelectable(true, false).SetFixed(1, 0)
	tbl.SetBorder(true).SetTitle(" Earlier roll backs of " + s.Name + " ").SetBackgroundColor(colPanel)
	foot := tview.NewTextView().SetDynamicColors(true)
	keys := " " + tag(colDim) + "u undo the selected roll back   d delete its safety copies (it can no longer be undone)   Esc back"
	foot.SetText(keys)
	var recs []RollbackRecord
	fill := func(list []RollbackRecord, err error) {
		recs = list
		tbl.Clear()
		for i, h := range []string{"Rolled back", "State", "Policy", "Restored", "Replaced", "Removed", "Not restored", "Kept", "Undo"} {
			tbl.SetCell(0, i, tview.NewTableCell(h).SetTextColor(colHead).SetSelectable(false))
		}
		if err != nil {
			tbl.SetCell(1, 0, tview.NewTableCell(describeErr(err)).SetTextColor(colErr))
			return
		}
		if len(list) == 0 {
			tbl.SetCell(1, 0, tview.NewTableCell("no earlier roll backs with a safety folder").SetTextColor(colDim).SetSelectable(false))
			return
		}
		for i, r := range list {
			state := r.Status
			if state == "" {
				state = "kept"
			}
			undo := ""
			if r.NothingChanged && r.Status != "undone" {
				undo = "nothing to undo"
			}
			for c, v := range []string{r.when(), state, r.Policy, strconv.Itoa(r.RestoredMissing), strconv.Itoa(r.Replaced), strconv.Itoa(r.Removed), strconv.Itoa(r.NotRestored), human(float64(r.Bytes)), undo} {
				col := colText
				if c == 8 {
					col = colDim
				}
				tbl.SetCell(i+1, c, tview.NewTableCell(v).SetTextColor(col))
			}
		}
		selectTop(tbl)
	}
	load := func() {
		go func() {
			list, err := rollbackRecords(a.be, s.ID)
			a.app.QueueUpdateDraw(func() { fill(list, err) })
		}()
	}
	closeList := func() { a.closeModal("rollbacks") }
	selected := func() (RollbackRecord, bool) {
		row, _ := tbl.GetSelection()
		if row < 1 || row > len(recs) {
			return RollbackRecord{}, false
		}
		return recs[row-1], true
	}
	// A roll back that changed nothing: u stays in the keys, with why it
	// does nothing for this one.
	tbl.SetSelectionChangedFunc(func(int, int) {
		if r, ok := selected(); ok && r.NothingChanged && r.Status != "undone" {
			foot.SetText(" " + tag(colDim) + "u undo: not available (" + nothingToUndo + ")   d delete its safety copies   Esc back")
			return
		}
		foot.SetText(keys)
	})
	// after: reload the list when the output window of the action is closed
	act := func(flag string, ask string) {
		r, ok := selected()
		if !ok {
			return
		}
		a.confirm(fmt.Sprintf(ask, r.when()), func() {
			a.closeModal("rollbacks")
			a.toolOutput(strings.TrimPrefix(flag, "-")+": "+s.Name, []string{flag, s.ID, "-created", r.Created}, nil)
		})
	}
	tbl.SetInputCapture(func(ev *tcell.EventKey) *tcell.EventKey {
		switch {
		case ev.Key() == tcell.KeyEscape:
			closeList()
			return nil
		case ev.Key() == tcell.KeyRune && ev.Rune() == 'u':
			if r, ok := selected(); ok && r.NothingChanged && r.Status != "undone" {
				a.infoBox(nothingToUndo)
				return nil
			}
			act("-undo-rollback", "Undo the roll back of %s? The files it restored are deleted and the files it put aside go back.")
			return nil
		case ev.Key() == tcell.KeyRune && ev.Rune() == 'd':
			act("-delete-rollback-copies", "Delete the safety copies of the roll back of %s? It can no longer be undone.")
			return nil
		}
		return ev
	})
	flex := tview.NewFlex().SetDirection(tview.FlexRow).AddItem(tbl, 0, 1, true).AddItem(foot, 1, 0, false)
	a.modal = true
	a.pages.AddPage("rollbacks", flex, true, false)
	a.pages.SwitchToPage("rollbacks")
	a.app.SetFocus(tbl)
	fill(nil, nil)
	load()
}

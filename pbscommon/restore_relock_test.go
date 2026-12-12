package pbscommon

import (
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
)

// What relockOS sets on a folder at the end of a restore: the flags the
// extraction cleared, unless the folder is protected again by then (the
// backup's own flags, applied meanwhile, win).
func TestRelockFlags(t *testing.T) {
	const prot = uint64(UFImmutable | UFAppend | SFImmutable)
	cases := []struct {
		name         string
		cur, cleared uint64
		want         uint64
		ok           bool
	}{
		{"nothing cleared", UFNodump, 0, UFNodump, false},
		{"cleared, the backup sets none", 0, UFImmutable, UFImmutable, true},
		{"cleared, the backup sets other flags", UFNodump, UFImmutable, UFNodump | UFImmutable, true},
		{"the backup protects it its own way", UFAppend, UFImmutable, UFAppend, false},
		{"the backup protects it the same way", UFImmutable, UFImmutable, UFImmutable, false},
		{"root's and the user's", 0, UFImmutable | SFImmutable, UFImmutable | SFImmutable, true},
	}
	for _, c := range cases {
		want, ok := relockFlags(c.cur, c.cleared, prot)
		if want != c.want || ok != c.ok {
			t.Errorf("%s: relockFlags(%x, %x) = %x, %v; want %x, %v", c.name, c.cur, c.cleared, want, ok, c.want, c.ok)
		}
	}
}

// The Solaris protective attributes pass through unlockOS and relockOS as
// bits, in the order of solProtectAttrs.
func TestSolProtectMask(t *testing.T) {
	m := solProtectMask(map[string]bool{"immutable": true, "nounlink": true, "hidden": true, "appendonly": false})
	if m != 0b110 {
		t.Errorf("mask %b, want 110", m)
	}
	if got := solProtectNames(m); !reflect.DeepEqual(got, []string{"immutable", "nounlink"}) {
		t.Errorf("names %v", got)
	}
	if got := solProtectNames(0); got != nil {
		t.Errorf("names of 0: %v", got)
	}
}

// fakeFlags stands in for a system's flags: unlockOS and relockOS on a map.
type fakeFlags struct {
	mu      sync.Mutex
	flags   map[string]uint64
	unlocks int
}

const fakeProtect = uint64(UFImmutable | UFAppend)

func (f *fakeFlags) install(t *testing.T) {
	t.Helper()
	oldU, oldR := unlockOS, relockOS
	t.Cleanup(func() { unlockOS, relockOS = oldU, oldR })
	unlockOS = func(p string) (uint64, bool) {
		f.mu.Lock()
		defer f.mu.Unlock()
		c := f.flags[p] & fakeProtect
		if c == 0 {
			return 0, false
		}
		f.unlocks++
		f.flags[p] &^= c
		return c, true
	}
	relockOS = func(p string, cleared uint64) string {
		f.mu.Lock()
		defer f.mu.Unlock()
		want, ok := relockFlags(f.flags[p], cleared, fakeProtect)
		if !ok {
			return ""
		}
		f.flags[p] = want
		return "uchg"
	}
}

func (f *fakeFlags) get(p string) uint64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.flags[p]
}

// The extraction's record of folders it opened: each folder is cleared once
// however many workers write into it at the same time, a folder with nothing
// to clear is not recorded, and the end of a successful extraction hands the
// folders to its list.
func TestFlagUnlocksOnce(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	f := &fakeFlags{flags: map[string]uint64{a: UFImmutable | UFNodump}}
	f.install(t)
	var pr PXARReader
	var wg sync.WaitGroup
	opened := make([]bool, 16)
	for i := range opened {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			opened[i] = pr.flagUnlocks.open(a + string(filepath.Separator))
		}(i)
	}
	wg.Wait()
	for i, o := range opened {
		if !o {
			t.Errorf("worker %d: folder not opened", i)
		}
	}
	if f.unlocks != 1 || f.get(a) != UFNodump {
		t.Errorf("%d unlocks, flags %x; want 1 and nodump left", f.unlocks, f.get(a))
	}
	if pr.flagUnlocks.open(b) {
		t.Error("a folder with nothing to clear was opened")
	}
	l := NewExtractedList()
	pr.settleFlagUnlocks(l, nil)
	if !reflect.DeepEqual(l.relocks, map[string]uint64{a: UFImmutable}) {
		t.Errorf("list holds %v", l.relocks)
	}
	if pr.flagUnlocks.cleared != nil {
		t.Errorf("the reader still holds %v", pr.flagUnlocks.cleared)
	}
	if f.get(a) != UFNodump {
		t.Errorf("relocked before the end of the restore: %x", f.get(a))
	}
}

// At the end of the restore each folder gets its protection back, unless the
// backup's flags protect it by then; a second call does nothing; a path that
// is no longer a folder is left alone.
func TestRelockFolderFlags(t *testing.T) {
	dir := t.TempDir()
	plain, own, gone := filepath.Join(dir, "plain"), filepath.Join(dir, "own"), filepath.Join(dir, "gone")
	for _, p := range []string{plain, own} {
		if err := os.Mkdir(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(gone, nil, 0o644); err != nil { // a file now
		t.Fatal(err)
	}
	f := &fakeFlags{flags: map[string]uint64{}}
	f.install(t)
	l1, l2 := NewExtractedList(), NewExtractedList()
	l1.relocks = map[string]uint64{plain: UFImmutable, gone: UFImmutable}
	// own: the backup's flags (append only) were applied meanwhile.
	l2.relocks = map[string]uint64{own: UFImmutable}
	f.flags[own] = UFAppend
	set := RestoredSet{l1, FileSlice{{Path: plain, IsDir: true}}, l2}
	lines := RelockFolderFlags(set)
	if len(lines) != 1 || f.get(plain) != UFImmutable {
		t.Errorf("lines %q, plain %x; want one line and plain immutable again", lines, f.get(plain))
	}
	if f.get(own) != UFAppend {
		t.Errorf("own: %x, want the backup's append only", f.get(own))
	}
	if f.get(gone) != 0 {
		t.Errorf("a file in a folder's place got flags: %x", f.get(gone))
	}
	if again := RelockFolderFlags(set); len(again) != 0 {
		t.Errorf("second call: %q", again)
	}
}

// A failed extraction puts the protection back at once; a list closed before
// the end of the restore puts back what it holds.
func TestRelockFolderFlagsEarly(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	for _, p := range []string{a, b} {
		if err := os.Mkdir(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	f := &fakeFlags{flags: map[string]uint64{a: UFImmutable, b: UFAppend}}
	f.install(t)
	var pr PXARReader
	if !pr.flagUnlocks.open(a) {
		t.Fatal("not opened")
	}
	l := NewExtractedList()
	pr.settleFlagUnlocks(l, os.ErrClosed)
	if f.get(a) != UFImmutable || l.relocks != nil {
		t.Errorf("after a failed extraction: flags %x, list holds %v", f.get(a), l.relocks)
	}
	if !pr.flagUnlocks.open(b) {
		t.Fatal("not opened")
	}
	pr.settleFlagUnlocks(l, nil)
	if f.get(b) != 0 {
		t.Fatalf("relocked too early: %x", f.get(b))
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	if f.get(b) != UFAppend {
		t.Errorf("after Close: %x, want append only again", f.get(b))
	}
}

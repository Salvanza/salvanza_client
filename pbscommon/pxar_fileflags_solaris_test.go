//go:build solaris

package pbscommon

import (
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The Solaris side of TestFileFlags (pxar_fileflags_bsdsol_test.go), and a
// check of the attribute list's layout against the system's own.

func init() { ffCheckHere = solFFCheck }

func ffCases() []ffCase {
	return []ffCase{
		{name: "plain"},
		{name: "hidden", set: []string{"hidden", "system"}},
		{name: "readonly", set: []string{"readonly"}},
		{name: "d-hidden", dir: true, set: []string{"hidden"}},
		{name: "immutable", set: []string{"immutable"}, root: true},
		{name: "appendonly", set: []string{"appendonly", "nounlink"}, root: true},
		{name: "nodump", set: []string{"nodump"}, root: true},
		{name: "d-immutable", dir: true, set: []string{"immutable"}, root: true},
	}
}

func ffSet(path string, names []string) ([]byte, error) {
	for _, n := range names {
		if out, err := exec.Command("chmod", "S+v"+n, path).CombinedOutput(); err != nil {
			return out, err
		}
	}
	return nil, nil
}

func ffLsArgs() []string { return []string{"-/v"} }

// For TestFolderProtectionRelock (restore_relock_unix_test.go): a folder
// protected with immutable, and nounlink for the backup's own protection.

const ffProtectName, ffBackupProtectName = "immutable", "nounlink"

func ffProtect(path string) ([]byte, error) { return ffSet(path, []string{ffProtectName}) }

func ffBackupProtect(path string) ([]byte, error) { return ffSet(path, []string{ffBackupProtectName}) }

// ffProtection names path's protective attributes, "" when it has none.
func ffProtection(path string) (string, error) {
	cur, ok, err := solReadSysAttrs(path)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("no system attributes on %s's file system", path)
	}
	return strings.Join(solProtectNames(solProtectMask(cur.Bools)), ","), nil
}

func ffRecordedNames(e FileMetaEntry) []string { return e.SolAttrs }

// ffLsNames reads the attributes ls -/v lists in braces ("{archive,
// nohidden,...}"); an attribute not set is listed with "no" before it.
func ffLsNames(line string) []string {
	i, j := strings.Index(line, "{"), strings.LastIndex(line, "}")
	if i < 0 || j < i {
		return nil
	}
	return strings.Split(line[i+1:j], ",")
}

// solFFCheck compares path's attributes and creation time with what a
// restore here puts back of the recorded ones.
func solFFCheck(path string, e FileMetaEntry, root bool) (bool, error) {
	cur, ok, err := solReadSysAttrs(path)
	if err != nil {
		return false, err
	}
	if !ok {
		return false, fmt.Errorf("no system attributes on the restored file's file system")
	}
	set, left := SolAttrChanges(e.SolAttrs, cur.Bools, root)
	if len(set) > 0 {
		return false, fmt.Errorf("attributes %v, want %v: %s missing", cur.Set(), e.SolAttrs, solChangeNames(set))
	}
	if e.Created > 0 && len(cur.Crtime) == 2 {
		want := CreatedToUnixNano(e.Created, e.CreatedNs)
		if got := int64(cur.Crtime[0])*1e9 + int64(cur.Crtime[1]); got != want {
			return false, fmt.Errorf("creation time %d, want %d", got, want)
		}
	}
	return len(left) > 0, nil
}

// TestSolSysAttrsLayout reads the system's own list of a file's attributes
// raw (logged, for the record), decodes it, writes it back raw onto another
// file and reads that back: the system takes its own list as it gave it.
// Then a list made by EncodeSolSysAttrs (one attribute, and crtime) must
// change exactly that.
func TestSolSysAttrsLayout(t *testing.T) {
	dir := ffTempDir(t)
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	for _, p := range []string{a, b} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := ffSet(a, []string{"hidden", "system"}); err != nil {
		t.Skipf("chmod S+v not possible here (%v: %s)", err, out)
	}
	f, err := solSysAttrOpen(a, false)
	if err != nil {
		if solSysAttrsUnsupported(err) {
			t.Skipf("no system attributes on %s: %v", dir, err)
		}
		t.Fatal(err)
	}
	raw, err := io.ReadAll(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%s of a (%d bytes):\n%s", solAttrRW, len(raw), hex.Dump(raw))
	got, err := DecodeSolSysAttrs(raw)
	if err != nil {
		t.Fatalf("decoding the system's list: %v", err)
	}
	t.Logf("decoded: %v, crtime %v", got.Bools, got.Crtime)
	if !got.Bools["hidden"] || !got.Bools["system"] || got.Bools["readonly"] || len(got.Crtime) != 2 {
		t.Errorf("decoded %+v", got)
	}

	// The raw list onto b, as root: it holds every attribute of the view,
	// root's too.
	if os.Geteuid() == 0 {
		w, err := solSysAttrOpen(b, true)
		if err != nil {
			t.Fatal(err)
		}
		_, werr := w.Write(raw)
		w.Close()
		if werr != nil {
			t.Errorf("writing the raw list back: %v", werr)
		} else if gb, _, err := solReadSysAttrs(b); err != nil || !gb.Bools["hidden"] || !gb.Bools["system"] || len(gb.Crtime) != 2 || len(got.Crtime) != 2 || gb.Crtime[0] != got.Crtime[0] || gb.Crtime[1] != got.Crtime[1] {
			t.Errorf("after a raw copy: %+v %v", gb, err)
		}
	}

	// Our own list: readonly on, hidden off, a crtime of 2020-01-02.
	c := filepath.Join(dir, "c")
	if err := os.WriteFile(c, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ffSet(c, []string{"hidden"}); err != nil {
		t.Fatal(err)
	}
	if err := solWriteSysAttrs(c, map[string]bool{"readonly": true, "hidden": false}, []uint64{1577923200, 123456789}); err != nil {
		t.Fatalf("writing our list: %v", err)
	}
	gc, _, err := solReadSysAttrs(c)
	if err != nil || !gc.Bools["readonly"] || gc.Bools["hidden"] || len(gc.Crtime) != 2 || gc.Crtime[0] != 1577923200 || gc.Crtime[1] != 123456789 {
		t.Errorf("after our list: %+v %v", gc, err)
	}
	ls, _ := exec.Command("ls", "-/v", dir).CombinedOutput()
	t.Logf("ls -/v:\n%s", ls)
	if l := ffLsLine(string(ls), "c"); !strings.Contains(l, "readonly") || !strings.Contains(l, "nohidden") {
		t.Errorf("ls shows %q", l)
	}
	// Root's attributes: as root they are set, otherwise the system refuses.
	err = solWriteSysAttrs(c, map[string]bool{"immutable": true}, nil)
	if os.Geteuid() == 0 && err != nil {
		t.Errorf("immutable as root: %v", err)
	}
	if os.Geteuid() != 0 && err == nil {
		t.Errorf("immutable set by uid %d", os.Geteuid())
	}
	t.Logf("immutable as uid %d: %v", os.Geteuid(), err)
	if err == nil {
		cleared, ok := solUnlock(c)
		if !ok || cleared != solProtectMask(map[string]bool{"immutable": true}) {
			t.Errorf("solUnlock cleared %b, %v; want immutable", cleared, ok)
		}
		// Put back, then left alone once it is protected again.
		if what := solRelock(c, cleared); what != "immutable" {
			t.Errorf("solRelock set %q, want immutable", what)
		}
		if what := solRelock(c, cleared); what != "" {
			t.Errorf("solRelock on a protected file set %q", what)
		}
		if _, ok := solUnlock(c); !ok {
			t.Error("solUnlock did not clear immutable again")
		}
	}
}

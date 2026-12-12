//go:build freebsd || netbsd

package pbscommon

import (
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// The FreeBSD and NetBSD side of TestFileFlags (pxar_fileflags_bsdsol_test.go).

func init() { ffCheckHere = bsdFFCheck }

func ffCases() []ffCase {
	cs := []ffCase{
		{name: "plain"},
		{name: "nodump", set: []string{"nodump"}},
		{name: "uchg", set: []string{"uchg"}},
		{name: "uappnd", set: []string{"uappnd"}},
		{name: "d-opaque", dir: true, set: []string{"opaque", "nodump"}},
		{name: "d-uchg", dir: true, set: []string{"uchg"}},
	}
	if runtime.GOOS == "freebsd" {
		cs = append(cs, ffCase{name: "uhidden", set: []string{"uhidden"}}, ffCase{name: "uunlnk", set: []string{"uunlnk"}})
	}
	// Above securelevel 0 nothing clears schg and sappnd: the test could not
	// clean up after itself (NetBSD runs at 1 by default).
	if lvl, err := unix.SysctlUint32("kern.securelevel"); err == nil && int32(lvl) > 0 {
		return cs
	}
	cs = append(cs,
		ffCase{name: "schg", set: []string{"schg"}, root: true},
		ffCase{name: "sappnd", set: []string{"sappnd", "arch"}, root: true},
		ffCase{name: "d-schg", dir: true, set: []string{"schg"}, root: true},
	)
	if runtime.GOOS == "freebsd" {
		cs = append(cs, ffCase{name: "sunlnk", set: []string{"sunlnk"}, root: true})
	}
	return cs
}

func ffSet(path string, names []string) ([]byte, error) {
	return exec.Command("chflags", strings.Join(names, ","), path).CombinedOutput()
}

func ffLsArgs() []string { return []string{"-lo"} }

func ffRecordedNames(e FileMetaEntry) []string {
	if e.FlagsOS != runtime.GOOS {
		return nil
	}
	return strings.Split(BSDFlagNames(e.Flags), ",")
}

// ffLsNames reads the flags column of an ls -lo line (after the group).
func ffLsNames(line string) []string {
	f := strings.Fields(line)
	if len(f) < 5 {
		return nil
	}
	var out []string
	for _, n := range strings.Split(f[4], ",") {
		if n == "hidden" {
			n = "uhidden"
		}
		out = append(out, n)
	}
	return out
}

// bsdFFCheck compares path's flags with what a restore here puts back of
// the recorded ones.
func bsdFFCheck(path string, e FileMetaEntry, root bool) (bool, error) {
	var st unix.Stat_t
	if err := unix.Lstat(path, &st); err != nil {
		return false, err
	}
	here := runtime.GOOS
	apply, left := BSDRestorableFlags(here, e.Flags, root)
	handled := bsdUserFlags[here]
	if root {
		handled |= bsdRootFlags[here]
	}
	if got := uint32(st.Flags) & handled; got != apply {
		return false, fmt.Errorf("flags %q, want %q (recorded %q on %s)", BSDFlagNames(got), BSDFlagNames(apply), BSDFlagNames(e.Flags), e.FlagsOS)
	}
	return bsdFlagsAnyRestorable(left)&^UFArchive != 0, nil
}

// The unit test of the flag lists against this system's own tool: each
// name chflags takes sets the bit BSDFlagNames gives it.
func TestBSDFlagNamesMatchChflags(t *testing.T) {
	dir := ffTempDir(t)
	p := dir + "/f"
	if err := exec.Command("touch", p).Run(); err != nil {
		t.Fatal(err)
	}
	for _, n := range strings.Split(BSDFlagNames(bsdUserFlags[runtime.GOOS]), ",") {
		// chflags adds to what is set (ZFS sets uarch on a new file).
		if out, err := ffSet(p, []string{"0"}); err != nil {
			t.Fatalf("chflags 0: %v: %s", err, out)
		}
		if out, err := ffSet(p, []string{n}); err != nil {
			t.Logf("%s: not settable here (%v: %s)", n, err, out)
			continue
		}
		var st unix.Stat_t
		if err := unix.Lstat(p, &st); err != nil {
			t.Fatal(err)
		}
		if got := BSDFlagNames(uint32(st.Flags)); got != n {
			t.Errorf("chflags %s gave %s", n, got)
		}
	}
	if out, err := ffSet(p, []string{"0"}); err != nil {
		t.Fatalf("chflags 0: %v: %s", err, out)
	}
}

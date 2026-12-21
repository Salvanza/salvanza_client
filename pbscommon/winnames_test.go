package pbscommon

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestWindowsNameFor(t *testing.T) {
	for _, c := range []struct {
		in, want, exact string
	}{
		{"plain.txt", "plain.txt", "plain.txt"},
		{"a:b", "a_b", "a_b"},
		{`a\b`, "a_b", "a_b"},
		{`*?"<>|`, "______", "______"},
		{"tab\there\x01", "tab_here_", "tab_here_"},
		{"trail.", "trail_", "trail."},
		{"trail ", "trail_", "trail "},
		{"trail..", "trail._", "trail.."},
		{"con.txt", "con_.txt", "con.txt"},
		{"CON", "CON_", "CON"},
		{"aux", "aux_", "aux"},
		{"nul.log", "nul_.log", "nul.log"},
		{"com1.data", "com1_.data", "com1.data"},
		{"lpt9", "lpt9_", "lpt9"},
		{"aux..", "aux_._", "aux.."},
		{"nul.", "nul_", "nul."},
		{"com1 .log", "com1 _.log", "com1 .log"},
		{"console.txt", "console.txt", "console.txt"},
		{"com10", "com10", "com10"},
		{"café:ü", "café_ü", "café_ü"},
		{"\xff\xfe:", "\xff\xfe_", "\xff\xfe_"}, // not UTF-8: the other bytes stay
	} {
		if got := windowsNameFor(c.in, false); got != c.want {
			t.Errorf("windowsNameFor(%q) = %q, want %q", c.in, got, c.want)
		}
		if got := windowsNameFor(c.in, true); got != c.exact {
			t.Errorf("windowsNameFor(%q, keepExact) = %q, want %q", c.in, got, c.exact)
		}
		// What it gives is never changed again.
		if got := windowsNameFor(c.want, false); got != c.want {
			t.Errorf("windowsNameFor(%q) changes it again: %q", c.want, got)
		}
	}
}

func TestNumberedName(t *testing.T) {
	for in, want := range map[string]string{
		"a_b.txt":    "a_b (2).txt",
		"a_b":        "a_b (2)",
		".bashrc":    ".bashrc (2)",
		"x.tar.gz":   "x.tar (2).gz",
		"con_.txt":   "con_ (2).txt",
		"folder_":    "folder_ (2)",
		"trail._":    "trail (2)._",
		"no.dot.end": "no.dot (2).end",
	} {
		if got := numberedName(in, 2); got != want {
			t.Errorf("numberedName(%q, 2) = %q, want %q", in, got, want)
		}
	}
}

// testWinNames is a winNames as an extraction on Windows starts it, with the
// names of the archive's folders given, and the changes it reports.
func testWinNames(keepExact bool, archive map[string][]string) (*winNames, *[]NameChange) {
	var told []NameChange
	w := &winNames{}
	w.begin(true, keepExact, func(parent, name string) bool {
		for _, n := range archive[parent] {
			if n == name {
				return true
			}
		}
		return false
	}, func(a, p string) { told = append(told, NameChange{a, p}) })
	return w, &told
}

// at is a path below dest with the system's separator.
func at(dest string, names ...string) string {
	return dest + string(filepath.Separator) + strings.Join(names, string(filepath.Separator))
}

func TestWinNamesPath(t *testing.T) {
	dest := filepath.Join(string(filepath.Separator)+"dest", "here")
	w, told := testWinNames(false, map[string][]string{"x": {"a_b", "a:b", "a*b", "a_b (2)", "keep"}})
	for _, c := range []struct{ archive, full, want string }{
		{"x", at(dest, "x"), at(dest, "x")},
		{"x/keep", at(dest, "x", "keep"), at(dest, "x", "keep")},
		// a_b and a_b (2) are other entries': the next free one.
		{"x/a:b", at(dest, "x", "a:b"), at(dest, "x", "a_b (3)")},
		{"x/a*b", at(dest, "x", "a*b"), at(dest, "x", "a_b (4)")},
		{"x/a_b", at(dest, "x", "a_b"), at(dest, "x", "a_b")},
		// A folder renamed keeps what is below it.
		{"x/d:ir", at(dest, "x", "d:ir"), at(dest, "x", "d_ir")},
		{"x/d:ir/f.txt", at(dest, "x", "d:ir", "f.txt"), at(dest, "x", "d_ir", "f.txt")},
		{"x/d:ir/con.txt", at(dest, "x", "d:ir", "con.txt"), at(dest, "x", "d_ir", "con_.txt")},
		{"x/d:ir/sub./trail.", at(dest, "x", "d:ir", "sub.", "trail."), at(dest, "x", "d_ir", "sub_", "trail_")},
		// A backslash makes two names of one in a joined path.
		{`x/b\s`, at(dest, "x", "b", "s"), at(dest, "x", "b_s")},
		{`x/b\s/in`, at(dest, "x", "b", "s", "in"), at(dest, "x", "b_s", "in")},
		// Two names that differ in case are one on Windows.
		{"x/C:d.txt", at(dest, "x", "C:d.txt"), at(dest, "x", "C_d.txt")},
		{"x/c*D.txt", at(dest, "x", "c*D.txt"), at(dest, "x", "c_D (2).txt")},
	} {
		got := w.path(c.archive, c.full)
		if got != c.want {
			t.Errorf("path(%q, %q) = %q, want %q", c.archive, c.full, got, c.want)
		}
		// Asked again, with the path it gave (a rewriter of an overwrite
		// choice, then the extraction): the same.
		if again := w.path(c.archive, got); again != c.want {
			t.Errorf("path(%q, %q) again = %q, want %q", c.archive, got, again, c.want)
		}
		if again := w.path(c.archive, c.full); again != c.want {
			t.Errorf("path(%q, %q) twice = %q, want %q", c.archive, c.full, again, c.want)
		}
	}
	want := []NameChange{
		{"x/a:b", at(dest, "x", "a_b (3)")},
		{"x/a*b", at(dest, "x", "a_b (4)")},
		{"x/d:ir", at(dest, "x", "d_ir")},
		{"x/d:ir/con.txt", at(dest, "x", "d_ir", "con_.txt")},
		{"x/d:ir/sub.", at(dest, "x", "d_ir", "sub_")},
		{"x/d:ir/sub./trail.", at(dest, "x", "d_ir", "sub_", "trail_")},
		{`x/b\s`, at(dest, "x", "b_s")},
		{"x/C:d.txt", at(dest, "x", "C_d.txt")},
		{"x/c*D.txt", at(dest, "x", "c_D (2).txt")},
	}
	if len(*told) != len(want) {
		t.Fatalf("told %d changes, want %d: %+v", len(*told), len(want), *told)
	}
	for i := range want {
		if (*told)[i] != want[i] {
			t.Errorf("change %d: %+v, want %+v", i, (*told)[i], want[i])
		}
	}
	if got := strings.Join(w.diskNames("x/d:ir/sub./trail."), "/"); got != "x/d_ir/sub_/trail_" {
		t.Errorf("diskNames: %q", got)
	}
}

// Only the names that come from the archive change: a destination folder
// that ends in a dot, or names of the archive a flat restore leaves out.
func TestWinNamesOnlyTheArchivesNames(t *testing.T) {
	w, told := testWinNames(false, nil)
	dest := at(string(filepath.Separator)+"data.", "con")
	if got := w.path("f:1", at(dest, "f:1")); got != at(dest, "f_1") {
		t.Errorf("below a destination that ends in a dot: %q", got)
	}
	// A flat restore: the folder above is not there, nor given a name.
	if got := w.path("up:per/file.txt", at(dest, "file.txt")); got != at(dest, "file.txt") {
		t.Errorf("flat: %q", got)
	}
	if got := w.path("up:per/f*", at(dest, "f*")); got != at(dest, "f_") {
		t.Errorf("flat, renamed: %q", got)
	}
	// The folder above was not given a name: another one with that name gets it.
	if got := w.path("up*per", at(dest, "up*per")); got != at(dest, "up_per") {
		t.Errorf("after a flat restore: %q", got)
	}
	if len(*told) != 3 {
		t.Errorf("told %+v", *told)
	}
	// The top of the archive, and a relative path.
	if got := w.path("", dest); got != dest {
		t.Errorf("top: %q", got)
	}
	if got := w.path("re:l", "re:l"); got != "re_l" {
		t.Errorf("relative: %q", got)
	}
}

// An archive made on Windows keeps its names that end in a dot or space and
// its device names; nothing changes when the names are not changed at all.
func TestWinNamesExactAndOff(t *testing.T) {
	w, told := testWinNames(true, nil)
	for _, n := range []string{"con.txt", "trail.", "aux", "sp "} {
		if got := w.path(n, at("D:", n)); got != at("D:", n) {
			t.Errorf("made on Windows: %q became %q", n, got)
		}
	}
	if got := w.path("a:b", at("D:", "a:b")); got != at("D:", "a_b") {
		t.Errorf("made on Windows, a colon: %q", got)
	}
	if len(*told) != 1 {
		t.Errorf("told %+v", *told)
	}
	var off winNames
	if got := off.path("a:b", at("D:", "a:b")); got != at("D:", "a:b") {
		t.Errorf("off: %q", got)
	}
	if got := strings.Join(off.diskNames("a:b/c"), "/"); got != "a:b/c" {
		t.Errorf("off: diskNames %q", got)
	}
}

func TestCutNames(t *testing.T) {
	for _, c := range []struct {
		path  string
		parts []string
		rest  string
		sep   bool
		ok    bool
	}{
		{`C:\a\b`, []string{"b"}, `C:\a`, true, true},
		{`C:\a\b`, []string{"a", "b"}, `C:`, true, true},
		{`C:\a\b`, []string{"x"}, "", false, false},
		{`b`, []string{"b"}, "", false, true},
		{`C:`, []string{"C:"}, "", false, false},
		{`\\?\C:\a`, []string{"a"}, `\\?\C:`, true, true},
		{`\\?\C:\a`, []string{"C:", "a"}, "", false, false},
		{`\\?\x`, []string{"x"}, "", false, false},
		{`/a/b`, []string{"b"}, `/a`, true, true},
		{`/b`, []string{"b"}, ``, true, true},
	} {
		rest, sep, ok := cutNames(c.path, c.parts)
		if rest != c.rest || sep != c.sep || ok != c.ok {
			t.Errorf("cutNames(%q, %q) = %q %v %v, want %q %v %v", c.path, c.parts, rest, sep, ok, c.rest, c.sep, c.ok)
		}
	}
}

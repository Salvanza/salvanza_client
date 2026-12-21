package pbscommon

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// withFoldCase runs f with the system's case rule set to fold.
func withFoldCase(t *testing.T, fold bool, f func()) {
	t.Helper()
	old := excludeFoldsCaseOS
	excludeFoldsCaseOS = fold
	defer func() { excludeFoldsCaseOS = old }()
	f()
}

// On Linux names are case sensitive, so the patterns are too (as the
// official client's): unticking folder Case leaves folder case in the
// backup. On Windows and macOS, and for a Windows backup folder anywhere,
// case is ignored as before.
func TestExcludeCaseFollowsOS(t *testing.T) {
	type tc struct {
		root, rel string
		isDir     bool
		patterns  []string
		want      bool
	}
	linux := []tc{
		{"/srv/q", "Case", true, []string{"/srv/q/Case"}, true},
		{"/srv/q", "case", true, []string{"/srv/q/Case"}, false},
		{"/srv/q", "case/l.txt", false, []string{"/srv/q/Case"}, false},
		{"/srv/q", "Case/U.txt", false, []string{"/srv/q/Case"}, true},
		{"/srv/q", "a.txt", false, []string{"*.TXT"}, false},
		{"/srv/q", "a.TXT", false, []string{"*.TXT"}, true},
		{"/srv/q", "Logs/x.tmp", false, []string{"logs/*.tmp"}, false},
		{"/srv/q", "logs/x.tmp", false, []string{"logs/*.tmp"}, true},
		{"/srv/q", "node_modules", true, []string{"Node_Modules"}, false},
		// A Windows backup folder keeps Windows' rule wherever it is read.
		{`C:\q`, "case", true, []string{`C:\q\Case`}, true},
		{`\\nas\share`, "Music", true, []string{`\\nas\share\music`}, true},
	}
	withFoldCase(t, false, func() {
		for _, c := range linux {
			base := c.rel[strings.LastIndex(c.rel, "/")+1:]
			if got := isExcluded(c.rel, base, c.root, c.patterns, c.isDir); got != c.want {
				t.Errorf("case sensitive: %s under %s with %q = %v, want %v", c.rel, c.root, c.patterns, got, c.want)
			}
		}
		if got := relExcludePath("/srv/Q", "/srv/Q/Case"); got != "Case" {
			t.Errorf("relExcludePath keeps case on Linux: got %q", got)
		}
		if got := relExcludePath("/srv/Q", "/srv/q/Case"); got != "/srv/q/Case" {
			t.Errorf("relExcludePath: /srv/q is not under /srv/Q on Linux, got %q", got)
		}
	})
	withFoldCase(t, true, func() {
		for _, c := range []tc{
			{"/Users/a", "case", true, []string{"/Users/a/Case"}, true},
			{"/Users/a", "a.txt", false, []string{"*.TXT"}, true},
			{"/Users/a", "Logs/x.tmp", false, []string{"logs/*.tmp"}, true},
		} {
			base := c.rel[strings.LastIndex(c.rel, "/")+1:]
			if got := isExcluded(c.rel, base, c.root, c.patterns, c.isDir); got != c.want {
				t.Errorf("case ignored: %s under %s with %q = %v, want %v", c.rel, c.root, c.patterns, got, c.want)
			}
		}
	})
}

// escapeRuleName writes a name as the folder tree does in a lone-file rule:
// [ * and ? each in a class of its own, so they match only themselves.
func escapeRuleName(name string) string {
	var b strings.Builder
	for _, r := range name {
		if r == '[' || r == '*' || r == '?' {
			b.WriteString("[" + string(r) + "]")
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// A lone-file rule for a name holding [ * or ? matches that file only, not
// the others its name would match as a wildcard (x_1_.txt for x[1].txt).
func TestExcludeEscapedLoneFileRule(t *testing.T) {
	if got := escapeRuleName("x[1]*?.txt"); got != "x[[]1][*][?].txt" {
		t.Fatalf("escapeRuleName = %q", got)
	}
	for _, c := range []struct {
		name, root, sep string
		pick            string   // the file ticked, below the root
		kept, left      []string // relative to the root, / separated
	}{
		{
			name: "posix", root: "/", sep: "/", pick: "q/wild/x[1].txt",
			kept: []string{"q", "q/wild", "q/wild/x[1].txt"},
			left: []string{"q/wild/x_1_.txt", "q/wild/x1.txt", "q/wild/plain.txt", "q/other"},
		},
		{
			name: "posix star and question mark", root: "/", sep: "/", pick: "q/wi*ld/a?b[c].txt",
			kept: []string{"q", "q/wi*ld", "q/wi*ld/a?b[c].txt"},
			left: []string{"q/wiXld", "q/wi*ld/aXb[c].txt", "q/wi*ld/a?bc.txt", "q/wi*ld/a?b[c]Xtxt"},
		},
		{
			name: "windows", root: `C:\`, sep: `\`, pick: "q/wild/x[1].txt",
			kept: []string{"q", "q/wild", "q/wild/x[1].txt", "Q/Wild/X[1].TXT"},
			left: []string{"q/wild/x_1_.txt", "q/wild/plain.txt"},
		},
	} {
		parts := strings.Split(c.pick, "/")
		escaped := make([]string, len(parts))
		for i, p := range parts {
			escaped[i] = escapeRuleName(p)
		}
		top := c.root
		file := top + strings.Join(escaped, c.sep)
		rules := loneFileRules(top, c.sep, file)
		check := func(list []string, want bool) {
			for _, e := range list {
				base := e[strings.LastIndex(e, "/")+1:]
				isDir := !strings.Contains(base, ".") // the test's folders have no dot
				if got := isExcluded(e, base, c.root, rules, isDir); got != want {
					t.Errorf("%s: %s left out = %v, want %v (rules %q)", c.name, e, got, want, rules)
				}
			}
		}
		check(c.kept, false)
		check(c.left, true)
	}

	// The official client's patterns read the escaped name the same way.
	p, err := parsePxPattern("/q/wild/x[[]1].txt", false)
	if err != nil {
		t.Fatal(err)
	}
	if !p.matches([]byte("/q/wild/x[1].txt"), false) || p.matches([]byte("/q/wild/x_1_.txt"), false) {
		t.Errorf("official pattern: escaped name does not match only itself")
	}
}

// A real walk: folder Case unticked under a ticked folder keeps its sibling
// case on Linux, and a lone file x[1].txt brings no other file with it.
func TestExcludeCaseAndEscapedWalk(t *testing.T) {
	top := t.TempDir()
	files := map[string]string{
		"wild/x[1].txt":  "pick",
		"wild/x_1_.txt":  "sibling",
		"wild/plain.txt": "p",
		"other/o.txt":    "o",
	}
	caseSensitive := !excludeFoldsCaseOS
	if caseSensitive {
		files["q/Case/U.txt"] = "U"
		files["q/case/l.txt"] = "l"
	}
	writeWalkTree(t, top, files)
	sep := string(filepath.Separator)

	listing := func(root string, list []string) []string {
		paths, _ := archiveListing(t, &PXARArchive{ExcludeList: list, ExcludeRoot: root}, root)
		var out []string
		for _, p := range paths {
			if p != PxarExcludeCLIName {
				out = append(out, p)
			}
		}
		return out
	}

	pick := filepath.Join(top, "wild", escapeRuleName("x[1].txt"))
	rules := loneFileRules(top+sep, sep, pick)
	if got, want := listing(top, rules), []string{"wild", "wild/x[1].txt"}; !reflect.DeepEqual(got, want) {
		t.Errorf("lone file x[1].txt: got %q, want %q (rules %q)", got, want, rules)
	}

	if caseSensitive {
		q := filepath.Join(top, "q")
		got := listing(q, []string{filepath.Join(q, "Case")})
		if want := []string{"case", "case/l.txt"}; !reflect.DeepEqual(got, want) {
			t.Errorf("Case unticked under q: got %q, want %q", got, want)
		}
	}
}

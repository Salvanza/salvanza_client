package pbscommon

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// The rules the GUI folder tree writes for a file ticked on its own (see
// "Lone files" in gui/frontend/src/components/treeSelection.js): the top of
// the path is the backup folder, and per level everything is left out, then
// the next folder on the path is brought back, ending with the file.
func loneFileRules(top, sep string, files ...string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(l string) {
		if !seen[l] {
			seen[l] = true
			out = append(out, l)
		}
	}
	under := func(dir, name string) string {
		if strings.HasSuffix(dir, sep) {
			return dir + name
		}
		return dir + sep + name
	}
	for _, f := range files {
		parts := strings.Split(strings.Trim(f[len(top):], sep), sep)
		add(under(top, "*"))
		cur := top
		for i, name := range parts {
			cur = under(cur, name)
			add("!" + cur)
			if i < len(parts)-1 {
				add(under(cur, "*"))
			}
		}
	}
	return out
}

func TestLoneFileRulesShape(t *testing.T) {
	got := loneFileRules(`C:\`, `\`, `C:\wr\data\Empty folder\dropped-test.txt`)
	want := []string{`C:\*`, `!C:\wr`, `C:\wr\*`, `!C:\wr\data`, `C:\wr\data\*`,
		`!C:\wr\data\Empty folder`, `C:\wr\data\Empty folder\*`, `!C:\wr\data\Empty folder\dropped-test.txt`}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("rules %q, want %q", got, want)
	}
}

// The rules anchored to a drive root ("C:\") and to "/" keep exactly the path
// and the file: with the root as named and through a snapshot of it.
func TestLoneFileExcludeAnchoredAtTop(t *testing.T) {
	for _, c := range []struct {
		name, root, walkRoot, sep string
		file                      string
		kept, left                []string // relative to the root; a trailing / marks a folder
	}{
		{
			name: "windows drive root", root: `C:\`, walkRoot: `C:\`, sep: `\`,
			file: `C:\wr\data\Empty folder\dropped-test.txt`,
			kept: []string{"wr/", "wr/data/", "wr/data/Empty folder/", "wr/data/Empty folder/dropped-test.txt"},
			left: []string{"Windows/", "wr/other/", "wr/top.txt", "wr/data/x.txt", "wr/data/sub/",
				"wr/data/Empty folder/new.txt", "wr/data/Empty folder/newdir/", "pagefile.sys", "wr.txt"},
		},
		{
			name: "windows drive root through a shadow copy", root: `C:\`, walkRoot: `\\?\GLOBALROOT\Device\HarddiskVolumeShadowCopy7\`, sep: `\`,
			file: `C:\wr\data\Empty folder\dropped-test.txt`,
			kept: []string{"wr/", "wr/data/", "wr/data/Empty folder/", "wr/data/Empty folder/dropped-test.txt"},
			left: []string{"Users/", "wr/other/", "wr/data/Empty folder/new.txt"},
		},
		{
			name: "posix root", root: "/", walkRoot: "/", sep: "/",
			file: "/srv/a/b/deep.txt",
			kept: []string{"srv/", "srv/a/", "srv/a/b/", "srv/a/b/deep.txt"},
			left: []string{"etc/", "srv/x/", "srv/a/y.txt", "srv/a/b/new.txt", "srv/a/b/c/", "srv.txt"},
		},
		{
			name: "posix root through a snapshot", root: "/", walkRoot: "/tmp/.snap/1", sep: "/",
			file: "/srv/a/b/deep.txt",
			kept: []string{"srv/", "srv/a/", "srv/a/b/", "srv/a/b/deep.txt"},
			left: []string{"home/", "srv/a/b/new.txt"},
		},
	} {
		rules := loneFileRules(c.root, c.sep, c.file)
		for _, set := range []struct {
			list []string
			want bool
		}{{c.kept, false}, {c.left, true}} {
			for _, e := range set.list {
				isDir := strings.HasSuffix(e, "/")
				rel := strings.TrimSuffix(e, "/")
				// The walk makes the entry relative to where it walks.
				full := strings.TrimSuffix(strings.ReplaceAll(c.walkRoot, `\`, "/"), "/") + "/" + rel
				walkRel := relExcludePath(c.walkRoot, full)
				wantRel := rel
				if excludeFoldsCase(c.walkRoot) {
					wantRel = strings.ToLower(rel)
				}
				if walkRel != wantRel {
					t.Fatalf("%s: relExcludePath(%q, %q) = %q", c.name, c.walkRoot, full, walkRel)
				}
				base := rel[strings.LastIndex(rel, "/")+1:]
				if got := isExcluded(walkRel, base, c.root, rules, isDir); got != set.want {
					t.Errorf("%s: %s left out = %v, want %v", c.name, e, got, set.want)
				}
			}
		}
	}
}

// relExcludePath turns the absolute rules into rules relative to the top.
func TestLoneFileRulesRelativeToTop(t *testing.T) {
	for _, c := range []struct{ root, pat, want string }{
		{`C:\`, `C:\*`, "*"},
		{`C:\`, `C:\wr\data\*`, "wr/data/*"},
		{`C:\`, `c:/WR`, "wr"},
		{"/", "/*", "*"},
		{"/", "/srv/a/*", "srv/a/*"},
		{`\\nas\music\`, `\\nas\music\*`, "*"},
		// Another backup folder leaves them absolute, so they match nothing there.
		{`C:\Users\Mick`, `C:\*`, "c:/*"},
		{"/home/mick", "/*", "/*"},
	} {
		if got := relExcludePath(c.root, c.pat); got != c.want {
			t.Errorf("relExcludePath(%q, %q) = %q, want %q", c.root, c.pat, got, c.want)
		}
	}
}

// A real walk of a tree standing in for a drive: two lone files in different
// parts of it, a folder of the same tree ticked as a whole (its own backup
// folder, with the same exclusion list), and files added afterwards to the
// folders on the paths.
func TestLoneFileWalk(t *testing.T) {
	top := t.TempDir()
	writeWalkTree(t, top, map[string]string{
		"top.txt":                    "t",
		"wr/top.txt":                 "t",
		"wr/data/x.txt":              "x",
		"wr/data/sub/y.txt":          "y",
		"wr/data/Empty folder/f.txt": "pick",
		"wr/data/Empty folder/g.txt": "sibling",
		"wr/other/z.txt":             "z",
		"music/a/song.flac":          "pick2",
		"music/a/other.flac":         "o",
		"music/b/c.flac":             "c",
		"full/one.txt":               "1",
		"full/deep/two.txt":          "2",
		"full/skip/three.txt":        "3",
	})
	sep := string(filepath.Separator)
	f1 := filepath.Join(top, "wr", "data", "Empty folder", "f.txt")
	f2 := filepath.Join(top, "music", "a", "song.flac")
	rules := loneFileRules(top+sep, sep, f1, f2)
	// The folder tree's own exclude for a subfolder unticked under "full".
	list := append(append([]string{}, rules...), filepath.Join(top, "full", "skip"))

	// The archive also holds the patterns themselves, as .pxarexclude-cli at
	// its top (as the official client records them): not a backed-up file.
	listing := func(root string) []string {
		paths, _ := archiveListing(t, &PXARArchive{ExcludeList: list, ExcludeRoot: root}, root)
		var out []string
		for _, p := range paths {
			if p != PxarExcludeCLIName {
				out = append(out, p)
			}
		}
		return out
	}
	got := listing(top)
	want := []string{"music", "music/a", "music/a/song.flac", "wr", "wr/data", "wr/data/Empty folder", "wr/data/Empty folder/f.txt"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("archive of the top:\n got %q\nwant %q", got, want)
	}

	// The folder ticked as a whole is its own backup folder: the lone-file
	// rules do not touch it, the unticked subfolder stays out.
	full := filepath.Join(top, "full")
	gotFull := listing(full)
	if want := []string{"deep", "deep/two.txt", "one.txt"}; !reflect.DeepEqual(gotFull, want) {
		t.Errorf("archive of the ticked folder: got %q, want %q", gotFull, want)
	}

	// Files and folders added later to the folders on the paths stay out.
	writeWalkTree(t, top, map[string]string{
		"new.txt":                      "n",
		"wr/new.txt":                   "n",
		"wr/data/Empty folder/new.txt": "n",
		"wr/data/Empty folder/newdir/": "",
		"music/a/new.flac":             "n",
	})
	again := listing(top)
	if !reflect.DeepEqual(again, want) {
		t.Errorf("after adding files:\n got %q\nwant %q", again, want)
	}

	// The folders on the path are real folder entries with their own rights.
	if err := os.Chmod(filepath.Join(top, "wr", "data"), 0o750); err != nil {
		t.Fatal(err)
	}
	_, data := archiveListing(t, &PXARArchive{ExcludeList: list, ExcludeRoot: top}, top)
	es, err := NewPXARReader(data).ListEntries()
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range es {
		if e.Path == "wr/data" {
			if !e.IsDir {
				t.Errorf("wr/data is not a folder entry")
			}
			if filepath.Separator == '/' && e.Mode&0o777 != 0o750 {
				t.Errorf("wr/data mode %o, want 750", e.Mode&0o777)
			}
		}
	}
}

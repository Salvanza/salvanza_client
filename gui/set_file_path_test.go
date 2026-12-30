package main

import "testing"

// A file under a set's folder is shown with one kind of separator, the
// system's, and with one separator after a drive's root or /.
func TestSetFilePath(t *testing.T) {
	for _, c := range []struct{ folder, rel, want string }{
		{`G:\Projects`, "Alpha/file1.txt", `G:\Projects\Alpha\file1.txt`},
		{`G:\Projects\`, "Alpha/file1.txt", `G:\Projects\Alpha\file1.txt`},
		{`G:\`, "Third/file4.txt", `G:\Third\file4.txt`},
		{`G:`, "Third/file4.txt", `G:\Third\file4.txt`},
		{`g:/Data`, "a.txt", `g:\Data\a.txt`},
		{`\\srv\share`, "Docs/a.txt", `\\srv\share\Docs\a.txt`},
		{`\\srv\share\`, "a.txt", `\\srv\share\a.txt`},
		{`\\?\C:\`, "x/y.txt", `\\?\C:\x\y.txt`},
		{"/home/ann", "Docs/a.txt", "/home/ann/Docs/a.txt"},
		{"/home/ann/", "Docs/a.txt", "/home/ann/Docs/a.txt"},
		{"/", "etc/hosts", "/etc/hosts"},
		{"/data", "/b.txt", "/data/b.txt"},
		{`/home/ann/odd\name`, "a.txt", `/home/ann/odd\name/a.txt`},
		{`G:\Projects`, "", `G:\Projects`},
		{"/", "", "/"},
	} {
		if got := setFilePath(c.folder, c.rel); got != c.want {
			t.Errorf("setFilePath(%q, %q) = %q, want %q", c.folder, c.rel, got, c.want)
		}
	}
}

package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// A path from the web page must be a plain full path: nothing relative (it
// would be taken from the service's own folder), no "..", no control
// character, and on Windows no device path or stream.
func TestActorWebPath(t *testing.T) {
	good := []string{"/srv/restore", "/srv/a b/c", "/"}
	bad := []string{"", "restore", "./restore", "/srv/../etc", "/srv/x/..", "/srv/a\x00b", "/srv/a\nb", "..", `/srv/a\..\b`}
	if runtime.GOOS == "windows" {
		good = []string{`D:\Restore`, `C:\`, `D:/Restore`}
		bad = append(bad, `D:Restore`, `\Restore`, `\\?\C:\x`, `\\.\PhysicalDrive0`, `/\?\C:\x`, `\/.\PhysicalDrive0`, `//?/C:/x`,
			`C:\x:stream`, `C:\a\..\Windows`, "/srv/restore",
			// Network shares with no saved login (webShareLogin nil): the
			// service would sign in to that server as the computer.
			`\\nas\share\Restore`, `\\nas\share`, `//nas/share/Restore`, `\/nas\share`, `\\192.168.0.5\c$`)
	}
	for _, p := range good {
		if err := checkWebPath(p); err != nil {
			t.Errorf("%q refused: %v", p, err)
		}
		if err := webActor("admin").mayWrite(p); err != nil {
			t.Errorf("%q: mayWrite %v", p, err)
		}
	}
	for _, p := range bad {
		if err := checkWebPath(p); err == nil {
			t.Errorf("%q accepted", p)
		}
		if err := webActor("admin").mayWrite(p); err == nil {
			t.Errorf("%q: mayWrite accepted", p)
		}
		if err := webActor("admin").mayRead(p); err == nil {
			t.Errorf("%q: mayRead accepted", p)
		}
	}
	// The app's own user: its own rights, nothing more checked here.
	if err := appActor.mayWrite("relative"); err != nil {
		t.Errorf("app: %v", err)
	}
	// An undelete to where the files were: the set's folders, from the
	// settings, not the page.
	if err := webActor("admin").mayWriteSet(ScheduledJob{BackupDirs: []string{"relative"}}, ""); err != nil {
		t.Errorf("set folders: %v", err)
	}
	if err := webActor("admin").mayWriteSet(ScheduledJob{}, "relative"); err == nil {
		t.Error("a relative destination accepted")
	}
}

// The folder browser's New folder: one name, made in an existing folder,
// never over one that exists; a web request's folder must be a full path.
func TestCreateFolder(t *testing.T) {
	a := &App{}
	dir := t.TempDir()
	e, err := a.createFolderFor(webActor("admin"), dir, "Restored files")
	if err != nil {
		t.Fatal(err)
	}
	if e.Path != filepath.Join(dir, "Restored files") || !e.IsDir || e.Name != "Restored files" {
		t.Errorf("entry %+v", e)
	}
	if fi, err := os.Stat(e.Path); err != nil || !fi.IsDir() {
		t.Fatalf("not made: %v", err)
	}
	if _, err := a.CreateFolder(dir, "Restored files"); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("made twice: %v", err)
	}
	for _, name := range []string{"", ".", "..", "a/b", "../x", strings.Repeat("x", 256)} {
		if _, err := a.createFolderFor(webActor("admin"), dir, name); err == nil {
			t.Errorf("name %q accepted", name)
		}
	}
	// The names follow the system browsed, as its own file browser does.
	winBad := []string{" ", `a\b`, "x:y", "a*b", "q?", "trail.", "trail ", "CON", "nul.txt", "com1", "LPT9.log", "a\x01b", `a"b`, "a<b", "a|b"}
	for _, name := range append([]string{"", ".", "..", "a/b"}, winBad...) {
		if err := checkFolderNameOn("windows", name); err == nil {
			t.Errorf("windows: name %q accepted", name)
		}
	}
	if err := checkFolderNameOn("windows", "a:b"); err == nil || err.Error() != `a file name can't contain any of the following characters: \ / : * ? " < > |` {
		t.Errorf("windows wording: %v", err)
	}
	for _, name := range []string{"", ".", "..", "a/b", "a\x00b"} {
		for _, goos := range []string{"linux", "darwin"} {
			if err := checkFolderNameOn(goos, name); err == nil {
				t.Errorf("%s: name %q accepted", goos, name)
			}
		}
	}
	if err := checkFolderNameOn("darwin", "x:y"); err == nil {
		t.Error("darwin: a colon accepted")
	}
	for _, name := range winBad {
		if err := checkFolderNameOn("linux", name); err != nil {
			t.Errorf("linux: name %q refused: %v", name, err)
		}
	}
	for _, name := range []string{"COM10", "console", "a.b", "Ünïcode", "x y", ".hidden"} {
		for _, goos := range []string{"windows", "linux", "darwin"} {
			if err := checkFolderNameOn(goos, name); err != nil {
				t.Errorf("%s: name %q refused: %v", goos, name, err)
			}
		}
	}
	if _, err := a.createFolderFor(webActor("admin"), "relative", "x"); err == nil {
		t.Error("relative folder accepted")
	}
	if _, err := a.createFolderFor(webActor("admin"), filepath.Join(dir, "missing"), "x"); err == nil {
		t.Error("made in a folder that does not exist")
	}
	file := filepath.Join(dir, "file.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := a.createFolderFor(webActor("admin"), file, "x"); err == nil {
		t.Error("made under a file")
	}
	sep := string(filepath.Separator)
	if _, err := a.createFolderFor(webActor("admin"), dir+sep+"Restored files"+sep+"..", "y"); err == nil {
		t.Error("a folder with .. accepted from the web")
	}
}

// The folder browser's rename (F2): a folder only, in its own folder, never
// over another entry, never a drive or the system's root; a web request's
// folder must be a full path and its caller an administrator.
func TestRenameFolder(t *testing.T) {
	a := &App{}
	dir := t.TempDir()
	admin := webActor("admin")
	made, err := a.createFolderFor(admin, dir, "New folder")
	if err != nil || !made.Made {
		t.Fatalf("new folder %+v %v", made, err)
	}
	from := made.Path
	e, err := a.renameFolderFor(admin, from, "Restored")
	if err != nil || e.Path != filepath.Join(dir, "Restored") || e.Name != "Restored" || !e.IsDir {
		t.Fatalf("rename %+v %v", e, err)
	}
	if _, err := os.Stat(from); !os.IsNotExist(err) {
		t.Errorf("the old name is still there: %v", err)
	}
	// Its own name in other capitals: allowed (Windows and macOS keep one
	// entry; Linux makes the rename).
	if _, err := a.renameFolderFor(admin, e.Path, "RESTORED"); err != nil {
		t.Errorf("case only rename: %v", err)
	}
	cur := filepath.Join(dir, "RESTORED")
	if err := os.Mkdir(filepath.Join(dir, "taken"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := a.renameFolderFor(admin, cur, "taken"); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("renamed over a folder: %v", err)
	}
	file := filepath.Join(dir, "f.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := a.renameFolderFor(admin, cur, "f.txt"); err == nil {
		t.Error("renamed over a file")
	}
	// The checks further on, for paths on the record as if made here.
	a.made.add(file)
	a.made.add(filepath.Join(dir, "missing"))
	if _, err := a.renameFolderFor(admin, file, "g.txt"); err == nil || !strings.Contains(err.Error(), "is not a folder") {
		t.Errorf("a file renamed: %v", err)
	}
	if _, err := a.renameFolderFor(admin, filepath.Join(dir, "missing"), "x"); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Errorf("a missing folder: %v", err)
	}
	for _, name := range []string{"", ".", "..", "a/b"} {
		if _, err := a.renameFolderFor(admin, cur, name); err == nil {
			t.Errorf("name %q accepted", name)
		}
	}
	if _, err := a.renameFolderFor(admin, "relative", "x"); err == nil {
		t.Error("a relative folder renamed")
	}
	root := filepath.VolumeName(dir) + string(filepath.Separator)
	if _, err := a.renameFolderFor(admin, root, "x"); err == nil {
		t.Error("the root renamed")
	}
	who := webActor("alice")
	who.Admin = false
	if _, err := a.renameFolderFor(who, cur, "y"); !errors.Is(err, errWebNeedsAdmin) {
		t.Errorf("not an administrator: %v", err)
	}
	if _, err := os.Stat(cur); err != nil {
		t.Errorf("the folder moved: %v", err)
	}
}

// A path that cannot be listed says why in plain words: nothing there, or a
// file there. Hidden entries are marked, never left out.
func TestListDirectoryPlainErrorsAndHidden(t *testing.T) {
	a := &App{}
	dir := t.TempDir()
	if _, err := a.listDirectoryFor(webActor("admin"), filepath.Join(dir, "no-such-folder")); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Errorf("missing: %v", err)
	}
	file := filepath.Join(dir, "x.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := a.listDirectoryFor(webActor("admin"), file); err == nil || !strings.Contains(err.Error(), "is not a folder") {
		t.Errorf("a file: %v", err)
	}
	if err := os.Mkdir(filepath.Join(dir, ".dot"), 0o755); err != nil {
		t.Fatal(err)
	}
	list, err := a.listDirectoryFor(webActor("admin"), dir)
	if err != nil || len(list) != 2 {
		t.Fatalf("listing %v %v", list, err)
	}
	for _, e := range list {
		want := e.Name == ".dot" && runtime.GOOS != "windows"
		if e.Hidden != want {
			t.Errorf("%s hidden %v", e.Name, e.Hidden)
		}
	}
	if runtime.GOOS == "windows" {
		return
	}
	if p, ok := xdgUserDir("# x\nXDG_DESKTOP_DIR=\"$HOME/Bureau\"\n", "XDG_DESKTOP_DIR", "/home/a"); !ok || p != "/home/a/Bureau" {
		t.Errorf("xdg %q %v", p, ok)
	}
	if p, ok := xdgUserDir("XDG_DOWNLOAD_DIR=\"$HOME/\"\n", "XDG_DOWNLOAD_DIR", "/home/a"); !ok || p != "" {
		t.Errorf("xdg off %q %v", p, ok)
	}
	if _, ok := xdgUserDir("XDG_MUSIC_DIR=\"$HOME/Music\"\n", "XDG_DESKTOP_DIR", "/home/a"); ok {
		t.Error("xdg: a key not there found")
	}
}

// The folder browser lists folders by full path from the web; the places
// start it.
func TestListFolderPlaces(t *testing.T) {
	a := &App{}
	places, err := a.ListFolderPlaces()
	if err != nil || len(places) == 0 {
		t.Fatalf("places %v %v", places, err)
	}
	seen := map[string]bool{}
	for _, p := range places {
		if !p.IsDir || p.Path == "" || seen[p.Path] {
			t.Errorf("place %+v", p)
		}
		seen[p.Path] = true
	}
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	list, err := a.listDirectoryFor(webActor("admin"), dir)
	if err != nil || len(list) != 1 || list[0].Name != "sub" || !list[0].IsDir {
		t.Errorf("listing %v %v", list, err)
	}
	if _, err := a.listDirectoryFor(webActor("admin"), "sub"); err == nil {
		t.Error("relative listing from the web")
	}
	if _, err := a.listDirectoryFor(webActor("admin"), dir+string(filepath.Separator)+"sub"+string(filepath.Separator)+".."); err == nil {
		t.Error("listing with .. from the web")
	}
	if roots, err := a.listDirectoryFor(webActor("admin"), ""); err != nil || len(roots) == 0 {
		t.Errorf("roots %v %v", roots, err)
	}
}

package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"pbscommon"
)

// DirEntry is one row in the Explorer-style folder tree the frontend renders
// for directory-backup folder selection. Path is always the full path the
// frontend should pass back to a further ListDirectory call (to expand) or
// use directly as a backup root (when selected).
type DirEntry struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	IsDir bool   `json:"is_dir"`
	// NeedLogin is the server of a place on a network share whose server has
	// no saved login (the folder browser offers to save one); Note is a remark
	// on a place, or a place that cannot be used (Path "").
	NeedLogin string `json:"need_login,omitempty"`
	Note      string `json:"note,omitempty"`
	// Hidden: the system's file browser hides it unless asked to show
	// hidden items (a name starting with a dot on Linux and macOS, also the
	// hidden flag on macOS; the Hidden attribute on Windows). The folder
	// browser hides it by default; the backup tree shows it (it is backed up).
	Hidden bool `json:"hidden,omitempty"`
	// Place is the kind of a user folder among the folder browser's places
	// (home, desktop, documents, downloads), "" for any other entry.
	Place string `json:"place,omitempty"`
	// Made: a folder the folder browser made (its New folder), the only kind
	// it may rename (made_folders.go).
	Made bool `json:"made,omitempty"`
}

// errFolderMissing and errNotAFolder are a path that cannot be listed
// because nothing is there, or because a file is: the page puts them in
// the system's own words.
func errFolderMissing(path string) error { return fmt.Errorf("the folder %s does not exist", path) }

func errNotAFolder(path string) error { return fmt.Errorf("%s is not a folder", path) }

// plainListError is the error of a folder that cannot be listed, as
// errFolderMissing or errNotAFolder when it is one of those; nil otherwise.
// Not for a refusal on a share (shareIOError says why there).
func plainListError(path string, err error) error {
	if fi, serr := os.Stat(path); serr == nil && !fi.IsDir() {
		return errNotAFolder(path)
	}
	if errors.Is(err, fs.ErrNotExist) {
		if _, serr := os.Stat(path); errors.Is(serr, fs.ErrNotExist) {
			return errFolderMissing(path)
		}
	}
	return nil
}

// ListDirectory lists the immediate children of path for the tree-picker's
// lazy per-expand loading (never a full upfront drive scan — a C:\ with
// millions of files must stay instant to expand one level at a time).
//
// path == "" returns the tree ROOTS instead of a directory's children: the
// logical drives on Windows (C:\, D:\, ...), or "/" on other platforms. This
// lets the frontend bootstrap the tree with one call before anything has been
// expanded.
//
// Unreadable entries (permission-denied subfolders, broken junctions, etc.)
// are skipped rather than failing the whole listing — one bad child must not
// block browsing its siblings, mirroring the "skip and log" philosophy the
// backup path itself already uses for unreadable files.
func (a *App) ListDirectory(path string) ([]DirEntry, error) {
	return a.listDirectoryFor(appActor, path)
}

// listDirectoryFor is ListDirectory for who (actor.go).
func (a *App) listDirectoryFor(who actor, path string) ([]DirEntry, error) {
	if server, ok := shareServerRoot(path); ok {
		return a.listServerShares(server)
	}
	if path != "" {
		if err := who.mayRead(path); err != nil {
			return nil, err
		}
	}
	if path == "" {
		roots, err := listRoots()
		if err != nil {
			writeDebugLog(fmt.Sprintf("ListDirectory(roots): %v", err))
			return nil, err
		}
		return roots, nil
	}

	release, err := a.holdShares(path)
	if err != nil {
		return nil, err
	}
	defer release()
	entries, err := os.ReadDir(path)
	if err != nil {
		writeDebugLog(fmt.Sprintf("ListDirectory(%q): %v", path, err))
		if _, _, onShare := splitShare(path); !onShare {
			if plain := plainListError(path, err); plain != nil {
				return nil, plain
			}
		}
		return nil, mountAccessError(path, shareIOError(path, err))
	}

	// To the web page at most webListCap entries (the first by name, as
	// ReadDir sorts them), and a last row that says so: no link beyond is
	// looked through.
	total := len(entries)
	if who.Web && total > webListCap {
		entries = entries[:webListCap]
	}
	result := make([]DirEntry, 0, len(entries)+1)
	for _, e := range entries {
		name := e.Name()
		info, err := e.Info()
		isDir := e.IsDir()
		hidden := hiddenEntry(name, info, err)
		if who.Web && err == nil && pbscommon.IsLinkEntry(filepath.Join(path, name), info) {
			// From the web page a link or junction is looked through only
			// where a path typed there may lead (checkWebReach, which looks
			// at each part without following it): one that leads to another
			// computer is listed as a folder, unopened, and refused when
			// opened.
			p := filepath.Join(path, name)
			note := ""
			if checkWebReach(p) == nil {
				target, terr := os.Stat(p)
				if terr != nil {
					continue // a broken link, as below
				}
				isDir = target.IsDir()
			} else {
				isDir, note = true, "a link to another computer"
			}
			result = append(result, DirEntry{Name: name, Path: p, IsDir: isDir, Note: note, Hidden: hidden})
			continue
		}
		if err == nil && info.Mode()&os.ModeSymlink != 0 {
			// A symlink/junction: resolve whether the TARGET is a directory so
			// it renders (and is selectable) correctly rather than as a file.
			if target, terr := os.Stat(filepath.Join(path, name)); terr == nil {
				isDir = target.IsDir()
			} else {
				// Broken link target — skip it, same as any other unreadable entry.
				continue
			}
		}
		p := filepath.Join(path, name)
		result = append(result, DirEntry{
			Name:   name,
			Path:   p,
			IsDir:  isDir,
			Hidden: hidden,
			Made:   isDir && a.made.has(p),
		})
	}

	sort.Slice(result, func(i, j int) bool {
		if result[i].IsDir != result[j].IsDir {
			return result[i].IsDir // directories first
		}
		return strings.ToLower(result[i].Name) < strings.ToLower(result[j].Name)
	})
	if total > len(entries) {
		n := fmt.Sprintf("Showing the first %s of %s entries", groupThousands(webListCap), groupThousands(total))
		result = append(result, DirEntry{Name: n, Note: n + ": type the path of a folder further down to open it"})
	}

	return result, nil
}

// webListCap is the most entries of one folder listed to the web page.
var webListCap = 20000

// groupThousands writes n with a comma every three digits.
func groupThousands(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// ListFolderPlaces is where the folder browser starts: the drives on Windows
// (as ListDirectory("") has them), "/" and the mounted file systems on Linux
// (a disk, a network share, a container's volume), "/" and /Volumes/* on
// macOS. Each is a folder the browser can open.
func (a *App) ListFolderPlaces() ([]DirEntry, error) {
	return a.listFolderPlacesFor(appActor)
}

// listFolderPlacesFor is ListFolderPlaces for who: on Windows, for the
// account signed in to the web page, also the servers with a saved network
// share login and that account's own mapped drives (never another user's),
// each pointing at the share itself; on Linux a note when that account has
// desktop (gvfs) shares the service cannot use.
func (a *App) listFolderPlacesFor(who actor) ([]DirEntry, error) {
	roots, err := listRoots()
	if err != nil {
		return nil, err
	}
	if who.Web {
		// The service's own session: its drive letters only, not the mapped
		// drives of whoever's registry it reads (those come below, for who).
		roots = withoutMappedDriveRoots(roots)
	}
	seen := map[string]bool{}
	for _, r := range roots {
		seen[strings.ToLower(r.Path)] = true
	}
	for _, m := range mountPlaces() {
		p := m.At
		if seen[strings.ToLower(p)] {
			continue
		}
		if fi, err := os.Stat(p); err != nil || !fi.IsDir() {
			continue // gone, or a file bound in (a container's /etc/hosts)
		}
		seen[strings.ToLower(p)] = true
		e := DirEntry{Name: p, Path: p, IsDir: true}
		if m.Network {
			e.Name = fmt.Sprintf("%s (network share: %s)", p, m.Source)
		}
		roots = append(roots, e)
	}
	if who.Web {
		for _, e := range a.sharePlaces(who) {
			if e.Path != "" && seen[strings.ToLower(e.Path)] {
				continue
			}
			seen[strings.ToLower(e.Path)] = true
			roots = append(roots, e)
		}
	}
	// The user folders first, as the system's dialogs list them above the
	// drives: those of the account the service (or the app) runs as, that
	// exist and that who may open.
	var mine []DirEntry
	for _, e := range userPlacesFor(who) {
		if seen[strings.ToLower(e.Path)] || who.mayRead(e.Path) != nil {
			continue
		}
		seen[strings.ToLower(e.Path)] = true
		mine = append(mine, e)
	}
	return append(mine, roots...), nil
}

// userPlacesFor are the user folders of who, in the order the folder browser
// shows them: home, desktop, documents, downloads. For the app, those of the
// account it runs as (the desktop's user). For the web page, those of the
// account signed in there (accountUserFolders), never the service's own
// (SYSTEM's profile, root's home): none when that account is not one of this
// computer's (the web password, a directory sign-in) or cannot be found.
func userPlacesFor(who actor) []DirEntry {
	if who.Web {
		home, folders := accountUserFolders(who)
		if home == "" {
			return nil
		}
		return placesUnder(home, func(kind string) string { return folders[kind] })
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil
	}
	return placesUnder(home, func(kind string) string { return userFolder(home, kind) })
}

// placesUnder is home and the folders folder gives for desktop, documents
// and downloads, each only when it is a folder that can be opened, and none
// twice.
func placesUnder(home string, folder func(kind string) string) []DirEntry {
	var out []DirEntry
	seen := map[string]bool{}
	add := func(kind, p string) {
		if p == "" || !filepath.IsAbs(p) {
			return
		}
		p = filepath.Clean(p)
		key := p
		if foldsCase {
			key = strings.ToLower(p)
		}
		if seen[key] {
			return
		}
		if fi, err := os.Stat(p); err != nil || !fi.IsDir() {
			return
		}
		f, err := os.Open(p)
		if err != nil {
			return
		}
		f.Close()
		seen[key] = true
		out = append(out, DirEntry{Name: p, Path: p, IsDir: true, Place: kind})
	}
	add("home", home)
	for _, kind := range []string{"desktop", "documents", "downloads"} {
		add(kind, folder(kind))
	}
	return out
}

// accountUserFolders is the home folder of the web page's account who and
// its desktop, documents and downloads folders by kind (where known), or ""
// when who is not an account of this computer or cannot be found. A
// variable so tests can stand in for the system's look-up.
var accountUserFolders = systemAccountUserFolders

// defaultShellFolderName is the usual name in a Windows profile of the
// desktop, documents and downloads folders.
var defaultShellFolderName = map[string]string{"desktop": "Desktop", "documents": "Documents", "downloads": "Downloads"}

// expandShellFolder is a value of a Windows account's User Shell Folders key
// (such as "%USERPROFILE%\Desktop") with that account's profile for
// %USERPROFILE%; "" when it is empty or names any other variable, which only
// the account's own session could expand (the service's would give its own
// folders).
func expandShellFolder(raw, profile string) string {
	raw = strings.TrimSpace(raw)
	const v = "%USERPROFILE%"
	if len(raw) >= len(v) && strings.EqualFold(raw[:len(v)], v) {
		raw = profile + raw[len(v):]
	}
	if raw == "" || strings.Contains(raw, "%") {
		return ""
	}
	return raw
}

// xdgUserDir reads key from a user-dirs.dirs text (lines such as
// XDG_DESKTOP_DIR="$HOME/Desktop"), with home for $HOME. A folder set to
// home itself means the account has none (xdg-user-dirs' way to turn one
// off): "" and true. Not there: false.
func xdgUserDir(text, key, home string) (string, bool) {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") || !strings.HasPrefix(line, key+"=") {
			continue
		}
		v := strings.Trim(strings.TrimPrefix(line, key+"="), `"`)
		if strings.HasPrefix(v, "$HOME") {
			v = home + strings.TrimPrefix(v, "$HOME")
		}
		if !strings.HasPrefix(v, "/") {
			return "", false
		}
		v = path.Clean(v)
		if v == path.Clean(home) {
			return "", true
		}
		return v, true
	}
	return "", false
}

// sharePlaces are the network share places for account (signed in to the web
// page): the servers with a saved login (\\server, which lists its shares),
// account's own mapped drives ("Z: (\\server\share)", the share itself, marked
// when its server has no saved login), and notes on shares the service
// cannot use.
func (a *App) sharePlaces(who actor) []DirEntry {
	var out []DirEntry
	if useShareLogins && a.config != nil {
		for _, l := range a.ListShareLogins() {
			if a.savedShareLogin(l.Server) == nil {
				continue
			}
			out = append(out, DirEntry{Name: fmt.Sprintf(`\\%s (network share login: %s)`, l.Server, l.Username), Path: `\\` + l.Server, IsDir: true})
		}
	}
	for _, d := range accountMappedDrives(who.SID) {
		server, _, ok := splitShare(d.Remote)
		if !ok {
			continue
		}
		e := DirEntry{Name: fmt.Sprintf("%s: (%s)", d.Letter, d.Remote), Path: d.Remote, IsDir: true}
		if a.savedShareLogin(server) == nil {
			e.NeedLogin = server
		}
		out = append(out, e)
	}
	return append(out, accountShareNotes(who.Account)...)
}

// shareServerRoot reports a path that is a server on its own (\\server, no
// share), on Windows: the folder browser lists its shares.
func shareServerRoot(path string) (string, bool) {
	if runtime.GOOS != "windows" {
		return "", false
	}
	p := strings.TrimRight(strings.ReplaceAll(path, "/", `\`), `\`)
	if !strings.HasPrefix(p, `\\`) || len(p) < 3 {
		return "", false
	}
	server := p[2:]
	if server == "" || strings.ContainsAny(server, `\:*?"<>| `) || server == "." {
		return "", false
	}
	return server, true
}

// listServerShares lists the folder shares of server, connected with its
// saved login; a server without one is refused before anything reaches the
// network.
func (a *App) listServerShares(server string) ([]DirEntry, error) {
	login := a.savedShareLogin(server)
	if login == nil {
		return nil, fmt.Errorf("no network share login is saved for \\\\%s: %w", server, errWebShare)
	}
	ipc := `\\` + server + `\IPC$`
	if err := acquireShare(context.Background(), ipc, login, false); err != nil {
		return nil, fmt.Errorf("cannot connect to \\\\%s as %s: %w", server, login.Username, err)
	}
	defer releaseShare(ipc)
	names, err := serverShares(server)
	if err != nil {
		return nil, fmt.Errorf("cannot list the shares of \\\\%s: %w", server, err)
	}
	out := make([]DirEntry, 0, len(names))
	for _, n := range names {
		out = append(out, DirEntry{Name: n, Path: `\\` + server + `\` + n, IsDir: true})
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

// CreateFolder makes the folder name in parent (the folder browser's "New
// folder") and returns it. name is one folder's name, never a path.
func (a *App) CreateFolder(parent, name string) (DirEntry, error) {
	return a.createFolderFor(appActor, parent, name)
}

// createFolderFor is CreateFolder for who (actor.go).
func (a *App) createFolderFor(who actor, parent, name string) (DirEntry, error) {
	if err := who.mayChange(); err != nil {
		return DirEntry{}, err
	}
	if err := checkFolderName(name); err != nil {
		return DirEntry{}, err
	}
	if !filepath.IsAbs(parent) {
		return DirEntry{}, fmt.Errorf("%s is not a full path", quotePath(parent))
	}
	if err := who.mayWrite(parent); err != nil {
		return DirEntry{}, err
	}
	// The new folder itself too: in a folder the service's own one is in, its
	// name may be that of the service's folder (checkServiceFolder).
	if err := who.mayWrite(filepath.Join(parent, name)); err != nil {
		return DirEntry{}, err
	}
	release, err := a.holdShares(parent)
	if err != nil {
		return DirEntry{}, err
	}
	defer release()
	fi, err := os.Stat(parent)
	if err != nil {
		return DirEntry{}, fmt.Errorf("cannot open %s: %w", parent, shareIOError(parent, err))
	}
	if !fi.IsDir() {
		return DirEntry{}, fmt.Errorf("%s is not a folder", parent)
	}
	// The plain path, as the checks above looked at it (os.Lstat and
	// finalPath are given the same form): what was checked is what is made.
	p := filepath.Join(parent, name)
	if err := os.Mkdir(p, 0o755); err != nil {
		if os.IsExist(err) {
			return DirEntry{}, fmt.Errorf("%s already exists", p)
		}
		return DirEntry{}, fmt.Errorf("cannot make the folder %s: %w", p, shareIOError(p, err))
	}
	a.made.add(p)
	writeDebugLog(fmt.Sprintf("CreateFolder: made %s", p))
	return DirEntry{Name: name, Path: p, IsDir: true, Made: true}, nil
}

// RenameFolder gives the folder at path the name name in the same folder
// (the folder browser's F2, and its New folder named in place) and returns
// it. name is one folder's name, never a path; only a folder is renamed.
func (a *App) RenameFolder(path, name string) (DirEntry, error) {
	return a.renameFolderFor(appActor, path, name)
}

// renameFolderFor is RenameFolder for who (actor.go). Only a folder this
// folder browser made (a.made) is renamed, never any other: the service runs
// as SYSTEM or root. Neither the folder nor its new name may be in the
// service's own folders, and no folder that holds one of them is renamed
// (that would move them).
func (a *App) renameFolderFor(who actor, path, name string) (DirEntry, error) {
	if err := who.mayChange(); err != nil {
		return DirEntry{}, err
	}
	if err := checkFolderName(name); err != nil {
		return DirEntry{}, err
	}
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return DirEntry{}, fmt.Errorf("%s is not a full path", quotePath(path))
	}
	parent := filepath.Dir(path)
	if parent == path || filepath.Base(path) == "" {
		return DirEntry{}, fmt.Errorf("%s is a drive or the system's root, which cannot be renamed", path)
	}
	if !a.made.has(path) {
		return DirEntry{}, errNotMadeHere
	}
	to := filepath.Join(parent, name)
	if err := who.mayWrite(path); err != nil {
		return DirEntry{}, err
	}
	if err := who.mayWrite(to); err != nil {
		return DirEntry{}, err
	}
	for _, f := range serviceOwnFolders() {
		if withinFolder(f, path) {
			return DirEntry{}, errServiceFolder(path, f)
		}
		if r, err := resolvedPath(path); err == nil && withinFolder(f, r) {
			return DirEntry{}, errServiceFolder(path, f)
		}
	}
	release, err := a.holdShares(parent)
	if err != nil {
		return DirEntry{}, err
	}
	defer release()
	fi, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return DirEntry{}, errFolderMissing(path)
		}
		return DirEntry{}, fmt.Errorf("cannot open %s: %w", path, shareIOError(path, err))
	}
	if !fi.IsDir() {
		if t, terr := os.Stat(path); fi.Mode()&os.ModeSymlink == 0 || terr != nil || !t.IsDir() {
			return DirEntry{}, errNotAFolder(path)
		}
	}
	if to == path {
		return DirEntry{Name: name, Path: to, IsDir: true, Made: true}, nil
	}
	// A name taken by another entry is refused (a rename would replace an
	// empty folder on Linux); the same folder with its name in other
	// capitals is no other entry where names ignore case.
	if ti, err := os.Lstat(to); err == nil && !os.SameFile(ti, fi) {
		return DirEntry{}, fmt.Errorf("%s already exists", to)
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return DirEntry{}, fmt.Errorf("cannot rename %s: %w", path, shareIOError(to, err))
	}
	if err := os.Rename(path, to); err != nil {
		return DirEntry{}, fmt.Errorf("cannot rename %s: %w", path, shareIOError(path, err))
	}
	a.made.renamed(path, to)
	writeDebugLog(fmt.Sprintf("RenameFolder: %s renamed to %s", path, to))
	return DirEntry{Name: name, Path: to, IsDir: true, Made: true}, nil
}

// checkFolderName accepts one folder's name as the system this runs on
// takes it (checkFolderNameOn).
func checkFolderName(name string) error { return checkFolderNameOn(runtime.GOOS, name) }

// errWindowsNameChars is Windows' own refusal of a name with a character it
// does not take.
var errWindowsNameChars = errors.New(`a file name can't contain any of the following characters: \ / : * ? " < > |`)

// checkFolderNameOn accepts one folder's name as the system goos takes it,
// as its own file browser does. Everywhere: not empty, "." or "..", at most
// 255 bytes, no "/" and no NUL. macOS: no ":" either (Finder shows a "/" for
// it). Windows: none of \ / : * ? " < > | or a control character, no space
// or dot at its end (Windows drops them), not a device name (CON, NUL,
// COM1...).
func checkFolderNameOn(goos, name string) error {
	win := goos == "windows"
	switch {
	case name == "" || (win && strings.TrimSpace(name) == ""):
		return errors.New("type a name for the folder")
	case name == "." || name == "..":
		return fmt.Errorf("%q cannot be a folder's name", name)
	case len(name) > 255:
		return errors.New("the name is longer than 255 bytes")
	}
	if !win {
		if strings.ContainsRune(name, 0) || strings.Contains(name, "/") || (goos == "darwin" && strings.Contains(name, ":")) {
			if goos == "darwin" {
				return errors.New(`a folder's name cannot contain "/" or ":"`)
			}
			return errors.New(`a folder's name cannot contain "/"`)
		}
		return nil
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f || strings.ContainsRune(`/\<>:"|?*`, r) {
			return errWindowsNameChars
		}
	}
	if strings.HasSuffix(name, " ") || strings.HasSuffix(name, ".") {
		return errors.New("a folder's name cannot end with a space or a dot")
	}
	base := strings.ToUpper(name)
	if i := strings.IndexByte(base, '.'); i >= 0 {
		base = base[:i]
	}
	base = strings.TrimRight(base, " ")
	switch base {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return fmt.Errorf("%q is a name Windows keeps for a device", name)
	}
	if len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '0' && base[3] <= '9' {
		return fmt.Errorf("%q is a name Windows keeps for a device", name)
	}
	return nil
}

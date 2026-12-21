//go:build service

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/salvanza/salvanza_client/gui/webui"
	"pbscommon"
)

// importDispatcher is a dispatcher with the page's import calls.
func importDispatcher(t *testing.T, r *webRig) *webui.Dispatcher {
	t.Helper()
	special := map[string]webui.CallFunc{}
	for _, name := range webOnlyCalls {
		special[name] = func([]json.RawMessage) (any, error) { return nil, errWebOnlyCaller }
	}
	names := append([]string{"ImportMasterPublicKey"}, webOnlyCalls...)
	d, err := webui.NewDispatcher(r.a, names, special)
	if err != nil {
		t.Fatal(err)
	}
	if err := webImportCalls(r.a, d); err != nil {
		t.Fatal(err)
	}
	return d
}

// A key file or a paper key's picture picked on the page is read only with
// the password typed again, and the read goes to the access log with the
// file and the fingerprint, never the key.
func TestWebImportKeyRead(t *testing.T) {
	r := newWebRig(t)
	saved := []func(*App, string) (KeyImport, error){webReadKeyFile, webReadKeyPicture}
	t.Cleanup(func() { webReadKeyFile, webReadKeyPicture = saved[0], saved[1] })
	var read []string
	fake := func(kind string) func(*App, string) (KeyImport, error) {
		return func(_ *App, path string) (KeyImport, error) {
			read = append(read, kind+" "+path)
			return KeyImport{KeyText: "secret-key-text", Fingerprint: "aa:bb"}, nil
		}
	}
	webReadKeyFile, webReadKeyPicture = fake("file"), fake("picture")
	d := importDispatcher(t, r)
	path := filepath.Join(r.dir, "key.json")
	if err := os.WriteFile(path, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	ev := webui.EventKeyChanged
	// Not a file: a folder, or one that is not there.
	for _, p := range []string{r.dir, filepath.Join(r.dir, "missing.json")} {
		if _, err := d.CallAs(r.right, "ReadImportKeyFileAt", args(t, p)); err == nil {
			t.Fatalf("%s read", p)
		}
	}
	if r.checks != 0 {
		t.Fatalf("the password was asked for no file (%d)", r.checks)
	}

	for _, name := range []string{"ReadImportKeyFileAt", "ReadImportKeyPictureAt"} {
		if _, err := d.CallAs(r.none, name, args(t, path)); !isConfirm(err, webWhyKeyRead) {
			t.Fatalf("%s without the password: %v", name, err)
		}
		if _, err := d.CallAs(r.wrong, name, args(t, path)); err == nil {
			t.Fatalf("%s with the password refused went ahead", name)
		}
		if _, err := d.CallAs(r.right, name, args(t, "  ")); err == nil {
			t.Fatalf("%s with no file went ahead", name)
		}
	}
	if len(read) != 0 || len(r.logged(ev)) != 0 {
		t.Fatalf("read %q, logged %q before the password", read, r.logged(ev))
	}
	out, err := d.CallAs(r.right, "ReadImportKeyFileAt", args(t, path))
	if err != nil {
		t.Fatal(err)
	}
	if ki, ok := out.(KeyImport); !ok || ki.KeyText != "secret-key-text" {
		t.Fatalf("read gave %#v", out)
	}
	if _, err := d.CallAs(r.right, "ReadImportKeyPictureAt", args(t, path)); err != nil {
		t.Fatal(err)
	}
	if want := []string{"file " + path, "picture " + path}; strings.Join(read, "|") != strings.Join(want, "|") {
		t.Fatalf("read %q", read)
	}
	l := r.logged(ev)
	if len(l) != 2 || !strings.Contains(l[0], "Encryption key file read for import") || !strings.Contains(l[1], "Paper key picture") || !strings.Contains(l[0], "aa:bb") {
		t.Fatalf("log %q", l)
	}
	for _, line := range r.lines {
		if strings.Contains(line, "secret-key-text") {
			t.Fatalf("the key is in the access log: %q", line)
		}
	}
}

// A real key file picked on the page is read by the service, and saved into
// its keys folder, checked there (not as the app's checked key: a key with
// a mistake in it is refused), once only.
func TestWebImportKeyEndToEnd(t *testing.T) {
	r := newWebRig(t)
	d := importDispatcher(t, r)
	enc, err := pbscommon.GenerateEncryptionKey()
	if err != nil {
		t.Fatal(err)
	}
	crypt, err := pbscommon.NewCryptConfig(enc)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(r.dir, "copy.json")
	if err := pbscommon.SaveKeyFile(path, crypt); err != nil {
		t.Fatal(err)
	}
	out, err := d.CallAs(r.right, "ReadImportKeyFileAt", args(t, path))
	if err != nil {
		t.Fatal(err)
	}
	ki := out.(KeyImport)
	if ki.Problem != "" || ki.Fingerprint != crypt.Fingerprint() || !ki.Checked {
		t.Fatalf("read %#v", ki)
	}
	if _, err := d.CallAs(r.right, "SaveImportedKey", args(t, strings.Replace(ki.KeyText, `"data": "`, `"data": "A`, 1), "")); err == nil {
		t.Fatal("a key with a mistake in it was saved")
	}
	if _, err := d.CallAs(r.none, "SaveImportedKey", args(t, ki.KeyText, "")); !isConfirm(err, webWhyKeyImport) {
		t.Fatalf("saved without the password: %v", err)
	}
	out, err = d.CallAs(r.right, "SaveImportedKey", args(t, ki.KeyText, ""))
	if err != nil {
		t.Fatal(err)
	}
	res := out.(ImportedKeyResult)
	dir, err := getConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	if res.AlreadyThere || res.Info.Fingerprint != crypt.Fingerprint() || filepath.Dir(res.Info.Path) != filepath.Join(dir, "keys") {
		t.Fatalf("saved %#v", res)
	}
	out, err = d.CallAs(r.right, "SaveImportedKey", args(t, ki.KeyText, ""))
	if err != nil || !out.(ImportedKeyResult).AlreadyThere {
		t.Fatalf("saved again: %#v, %v", out, err)
	}
	if l := r.logged(webui.EventKeyChanged); len(l) != 3 || !strings.Contains(l[1], "Encryption key imported") || !strings.Contains(l[2], "already in the keys folder") {
		t.Fatalf("log %q", l)
	}
}

// The page reads files on this computer only: a share, or a path in a
// device form, is refused before the password is asked.
func TestWebImportFileOnShare(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("network share paths are Windows paths")
	}
	r := newWebRig(t)
	d := importDispatcher(t, r)
	for _, p := range []string{`\\server\share\key.json`, `//server/share/key.json`, `\\?\C:\key.json`, `\\.\C:\key.json`} {
		for _, name := range []string{"ReadImportKeyFileAt", "ReadImportKeyPictureAt", "ImportMasterPublicKey", "ImportSettingsFile"} {
			if _, err := d.CallAs(r.right, name, args(t, p)); err == nil {
				t.Errorf("%s %s went ahead", name, p)
			}
		}
	}
	if r.checks != 0 {
		t.Fatalf("the password was asked %d times for a share", r.checks)
	}
}

// A settings file picked on the page is merged only with the password
// typed again; its Backup Sets are held to the page's rules for a set
// first, and their new commands go to the access log as a set saved from
// the page would.
func TestWebImportSettings(t *testing.T) {
	r := newWebRig(t)
	savedDisks := webPresentDisks
	t.Cleanup(func() { webPresentDisks = savedDisks })
	webPresentDisks = func() ([]PhysicalDiskInfo, error) {
		return []PhysicalDiskInfo{{DevicePath: "/dev/sda"}}, nil
	}
	d := importDispatcher(t, r)
	write := func(name string, b SettingsBundle) string {
		t.Helper()
		raw, err := json.Marshal(b)
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(r.dir, name)
		if err := os.WriteFile(p, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	data := filepath.Join(r.dir, "data")
	good := write("good.json", SettingsBundle{
		BundleVersion: 1,
		Config: &Config{PBSServers: map[string]*PBSServer{
			"imp": {ID: "imp", Name: "Imported", BaseURL: "https://pbs.example:8007", AuthID: "backup@pbs!t", Secret: "imported-token-secret", Datastore: "store"},
		}},
		ScheduledJobs: []ScheduledJob{
			{ID: "new1", Name: "New one", BackupID: "new1", BackupType: "directory", BackupDirs: []string{data}, ScheduleMode: "manual", RunAppBefore: "echo before"},
			{ID: "docs", Name: "Docs", BackupID: "webrestore-docs", BackupType: "directory", BackupDirs: []string{data}, ScheduleMode: "manual"},
		},
	})
	badDisk := write("disk.json", SettingsBundle{
		BundleVersion: 1,
		Config:        &Config{},
		ScheduledJobs: []ScheduledJob{{ID: "m1", Name: "Machine", BackupID: "m1", BackupType: "machine", DriveLetters: []string{"/srv/not-a-disk.img"}, ScheduleMode: "manual"}},
	})
	r.a.config.PBSServers = map[string]*PBSServer{
		"pbs1": {ID: "pbs1", Name: "Main", BaseURL: "https://pbs.example:8007", AuthID: "backup@pbs!t", Secret: "stored-token-secret", Datastore: "store"},
	}
	r.a.config.SMTPHost, r.a.config.SMTPPort, r.a.config.SMTPUsername, r.a.config.SMTPPassword = "mail.example", "587", "me", "stored-mail-secret"
	moved := write("moved.json", SettingsBundle{BundleVersion: 1, Config: &Config{PBSServers: map[string]*PBSServer{
		"pbs1": {ID: "pbs1", Name: "Main", BaseURL: "https://elsewhere.example:8007", AuthID: "backup@pbs!t", Datastore: "store"},
	}}})
	otherUser := write("user.json", SettingsBundle{BundleVersion: 1, Config: &Config{PBSServers: map[string]*PBSServer{
		"pbs1": {ID: "pbs1", Name: "Main", BaseURL: "https://pbs.example:8007", AuthID: "other@pbs!t", Datastore: "store"},
	}}})
	keyOutside := write("keyfile.json", SettingsBundle{BundleVersion: 1, Config: &Config{PBSServers: map[string]*PBSServer{
		"new": {ID: "new", Name: "New", BaseURL: "https://pbs.example:8007", AuthID: "backup@pbs!t", Secret: "s", Datastore: "store", EncryptionKeyFile: filepath.Join(r.dir, "k.json")},
	}}})
	mail := write("mail.json", SettingsBundle{BundleVersion: 1, Config: &Config{SMTPHost: "mail.elsewhere", SMTPPort: "587", SMTPUsername: "me"}})
	for _, p := range []string{moved, otherUser, keyOutside, mail} {
		if _, err := d.CallAs(r.right, "ImportSettingsFile", args(t, p)); err == nil {
			t.Fatalf("%s imported", p)
		}
	}
	if s := r.a.config.PBSServers["pbs1"]; s.BaseURL != "https://pbs.example:8007" || r.a.config.SMTPHost != "mail.example" {
		t.Fatal("a refused file changed the settings")
	}
	notSettings := filepath.Join(r.dir, "notes.json")
	if err := os.WriteFile(notSettings, []byte(`{"hello":1}`), 0o600); err != nil {
		t.Fatal(err)
	}

	// A folder that is not a full path here: a share with no saved login
	// (on Linux, \\server\share is no full path at all), and a relative one.
	shareNoLogin := write("share.json", SettingsBundle{BundleVersion: 1, Config: &Config{},
		ScheduledJobs: []ScheduledJob{{ID: "s1", Name: "Share", BackupID: "s1", BackupType: "directory", BackupDirs: []string{`\\nas-nologin\share\docs`}, ScheduleMode: "manual"}}})
	relative := write("relative.json", SettingsBundle{BundleVersion: 1, Config: &Config{},
		ScheduledJobs: []ScheduledJob{{ID: "r1", Name: "Relative", BackupID: "r1", BackupType: "directory", BackupDirs: []string{"docs"}, ScheduleMode: "manual"}}})
	for _, p := range []string{badDisk, notSettings, filepath.Join(r.dir, "missing.json"), shareNoLogin, relative} {
		if _, err := d.CallAs(r.right, "ImportSettingsFile", args(t, p)); err == nil {
			t.Fatalf("%s imported", p)
		}
	}
	if r.checks != 0 {
		t.Fatalf("the password was asked for a file refused (%d)", r.checks)
	}
	if _, err := d.CallAs(r.none, "ImportSettingsFile", args(t, good)); !isConfirm(err, webWhySettingsImport) {
		t.Fatalf("import without the password: %v", err)
	}
	if _, err := d.CallAs(r.wrong, "ImportSettingsFile", args(t, good)); err == nil {
		t.Fatal("import with the password refused went ahead")
	}
	if r.a.config.PBSServers["imp"] != nil || len(r.logged(webui.EventSettingsImported)) != 0 {
		t.Fatal("merged or logged before the password")
	}
	out, err := d.CallAs(r.right, "ImportSettingsFile", args(t, good))
	if err != nil {
		t.Fatal(err)
	}
	if s, _ := out.(string); !strings.Contains(s, "1 PBS server") || !strings.Contains(s, "2 job") {
		t.Fatalf("import said %#v", out)
	}
	if r.a.config.PBSServers["imp"] == nil {
		t.Fatal("the server was not merged")
	}
	jobs, err := r.a.GetScheduledJobs()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, j := range jobs {
		found = found || (j.ID == "new1" && j.RunAppBefore == "echo before")
	}
	if !found {
		t.Fatalf("the new set was not merged: %#v", jobs)
	}
	if l := r.logged(webui.EventSettingsImported); len(l) != 1 || !strings.Contains(l[0], "good.json") {
		t.Fatalf("log %q", l)
	}
	// The new set's commands are logged; Docs, whose commands did not
	// change, is not.
	if l := r.logged(webui.EventCommands); len(l) != 1 || !strings.Contains(l[0], "New one") || !strings.Contains(l[0], "echo before") {
		t.Fatalf("commands log %q", l)
	}
	for _, line := range r.lines {
		if strings.Contains(line, "imported-token-secret") {
			t.Fatalf("a secret is in the access log: %q", line)
		}
	}
}

// A share login in the settings file counts for the file's own sets only
// with its user name and password, for the same server (capitals aside).
func TestWebFileHasShareLogin(t *testing.T) {
	cfg := &Config{ShareLogins: map[string]*ShareLogin{
		"nas":   {Server: "NAS", Username: "backup", Password: "pw"},
		"nopw":  {Server: "nopw", Username: "backup"},
		"nouse": {Server: "nouse", Password: "pw"},
		"bad":   {Server: "bad name", Username: "u", Password: "pw"},
	}}
	for server, want := range map[string]bool{"nas": true, "Nas": true, "nopw": false, "nouse": false, "bad name": false, "other": false, "nas.example.lan": false} {
		if got := webFileHasShareLogin(cfg, server); got != want {
			t.Errorf("%s: %v, want %v", server, got, want)
		}
	}
	if webFileHasShareLogin(nil, "nas") {
		t.Error("no config gave a login")
	}
}

// Windows: a set on a share imported from the page needs its server's login
// saved here or in the same file; with it in the file both are imported,
// the login first.
func TestWebImportSetWithShareLoginInFile(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("network share paths are Windows paths")
	}
	r := newWebRig(t)
	d := importDispatcher(t, r)
	oldW := webShareLoginNow()
	t.Cleanup(func() { setWebShareLogin(oldW) })
	setWebShareLogin(r.a.shareLoginUser)
	set := ScheduledJob{ID: "nas1", Name: "NAS docs", BackupID: "nas1", BackupType: "directory", BackupDirs: []string{`\\nas\docs\work`}, ScheduleMode: "manual"}
	write := func(name string, b SettingsBundle) string {
		raw, _ := json.Marshal(b)
		p := filepath.Join(r.dir, name)
		if err := os.WriteFile(p, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	without := write("no-login.json", SettingsBundle{BundleVersion: 1, Config: &Config{}, ScheduledJobs: []ScheduledJob{set}})
	noPass := write("no-pass.json", SettingsBundle{BundleVersion: 1, Config: &Config{ShareLogins: map[string]*ShareLogin{
		"nas": {Server: "nas", Username: "backup"},
	}}, ScheduledJobs: []ScheduledJob{set}})
	with := write("with-login.json", SettingsBundle{BundleVersion: 1, Config: &Config{ShareLogins: map[string]*ShareLogin{
		"nas": {Server: "nas", Username: "backup", Password: "share-secret"},
	}}, ScheduledJobs: []ScheduledJob{set}})
	badForm := set
	badForm.BackupDirs = []string{`\\nas\IPC$\x`}
	ipc := write("ipc.json", SettingsBundle{BundleVersion: 1, Config: &Config{ShareLogins: map[string]*ShareLogin{
		"nas": {Server: "nas", Username: "backup", Password: "share-secret"},
	}}, ScheduledJobs: []ScheduledJob{badForm}})
	if _, err := d.CallAs(r.right, "ImportSettingsFile", args(t, ipc)); err == nil {
		t.Fatal("a share path of the wrong form was taken with the login in the file")
	}
	for _, p := range []string{without, noPass} {
		if _, err := d.CallAs(r.right, "ImportSettingsFile", args(t, p)); err == nil || !strings.Contains(err.Error(), "no network share login") {
			t.Fatalf("%s: %v", p, err)
		}
	}
	if r.checks != 0 {
		t.Fatalf("the password was asked for a file refused (%d)", r.checks)
	}
	if _, err := d.CallAs(r.right, "ImportSettingsFile", args(t, with)); err != nil {
		t.Fatal(err)
	}
	if u, ok := r.a.shareLoginUser("NAS"); !ok || u != "backup" {
		t.Fatalf("the login was not saved: %q %v", u, ok)
	}
	jobs, _ := r.a.GetScheduledJobs()
	found := false
	for _, j := range jobs {
		found = found || j.ID == "nas1"
	}
	if !found {
		t.Fatal("the set was not imported")
	}
	for _, line := range r.lines {
		if strings.Contains(line, "share-secret") {
			t.Fatalf("the share password is in the access log: %q", line)
		}
	}
}

// The page's import calls are on its list.
func TestWebImportCallsOnTheList(t *testing.T) {
	on := map[string]bool{}
	for _, n := range webCallNames {
		on[n] = true
	}
	for _, name := range append([]string{"ImportMasterPublicKey"}, webOnlyCalls...) {
		if !on[name] {
			t.Errorf("%s is not on the web page's list", name)
		}
	}
}

//go:build service

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/salvanza/salvanza_client/gui/webui"
)

// Files on this computer read from the web page, picked in its folder
// browser: a key file or a picture of a paper key to import, a master public
// key, and a settings export to import. The app opens these with the
// computer's own file dialog; the page names the file instead, so each path
// is held to the page's rule first (webFileArg).

const (
	webWhyKeyRead        = "Reading a key file or a paper key's picture on this computer shows the encryption key to this page."
	webWhyKeyImport      = "A key file saved in the keys folder can be set for a backup server, and decides who can read the backups made with it."
	webWhySettingsImport = "Imported settings can add or change backup servers and their logins, network share logins, and Backup Sets, with the commands they run as Local System or root."
	// webSettingsImportMax is the largest settings file the page imports.
	webSettingsImportMax = 16 << 20
)

// webOnlyCalls are the page's calls the service's App has no method for:
// CallerFuncs, with a stand-in in the dispatcher that only says so.
// (SaveImportedKey is the app's: the service stores a key the app checked,
// StoreImportedKey; from the page it checks the key itself.)
var webOnlyCalls = []string{"ReadImportKeyFileAt", "ReadImportKeyPictureAt", "ImportSettingsFile", "SaveImportedKey", "CreateMasterKeyForWeb"}

var errWebOnlyCaller = errors.New("this call needs the account signed in")

// errWebFileOnShare: the page reads a file on this computer only. A share
// would be read as the computer itself, or with a saved login the page has
// no reason to use for this.
var errWebFileOnShare = errors.New("Pick a file on this computer: the web page does not read a file on a network share.")

// webFileArg reads the path of a file the page picked, refused on a network
// share or through a link that leads to one.
func webFileArg(args []json.RawMessage) (string, error) {
	var path string
	if err := webArgs(args, &path); err != nil {
		return "", err
	}
	return webLocalFile(path)
}

// webLocalFile is webFileArg for a path given in another form.
func webLocalFile(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", errors.New("Pick a file.")
	}
	if looksRemote(path) {
		return "", errWebFileOnShare
	}
	if err := checkWebPath(path); err != nil {
		return "", err
	}
	if err := checkWebReach(path); err != nil {
		return "", err
	}
	// A plain file only: a pipe would hold the call for ever, and a device
	// (CON on Windows, /dev and /proc entries elsewhere) is no file to import.
	st, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !st.Mode().IsRegular() {
		return "", fmt.Errorf("%s is not a file", quotePath(path))
	}
	return path, nil
}

// webReadKeyFile and webReadKeyPicture read a key for import (variables for
// the tests).
var (
	webReadKeyFile    = func(_ *App, path string) (KeyImport, error) { return readKeyImportFile(path) }
	webReadKeyPicture = func(a *App, path string) (KeyImport, error) { return a.ReadImportKeyPicture(path) }
)

// webImportCalls makes the page's import calls CallerFuncs of d, each for
// administrators only.
func webImportCalls(a *App, d *webui.Dispatcher) error {
	readKey := func(read func(*App, string) (KeyImport, error), verb string) webui.CallerFunc {
		return func(c *webui.Caller, args []json.RawMessage) (any, error) {
			path, err := webFileArg(args)
			if err != nil {
				return nil, err
			}
			if err := c.ConfirmFor(webWhyKeyRead); err != nil {
				return nil, err
			}
			ki, err := read(a, path)
			if err != nil {
				return nil, err
			}
			if ki.KeyText != "" {
				c.Log(webui.EventKeyChanged, verb, "file", path, "fingerprint", ki.Fingerprint)
			}
			return ki, nil
		}
	}
	calls := map[string]webui.CallerFunc{
		"ReadImportKeyFileAt":    readKey(webReadKeyFile, "Encryption key file read for import"),
		"ReadImportKeyPictureAt": readKey(webReadKeyPicture, "Paper key picture read for import"),
		// The key imported goes into the keys folder, never over a file, with
		// the password again, as Generate.
		"SaveImportedKey": func(c *webui.Caller, args []json.RawMessage) (any, error) {
			var text, passphrase string
			if err := webArgs(args, &text, &passphrase); err != nil {
				return nil, err
			}
			out, _, _, err := prepareImportedKey(text, passphrase)
			if err != nil {
				return nil, err
			}
			if err := c.ConfirmFor(webWhyKeyImport); err != nil {
				return nil, err
			}
			res, err := a.storeKeyFromApp(out)
			if err != nil {
				return nil, err
			}
			verb := "Encryption key imported"
			if res.AlreadyThere {
				verb = "Encryption key imported (already in the keys folder)"
			}
			c.Log(webui.EventKeyChanged, verb, "file", res.Info.Path, "fingerprint", res.Info.Fingerprint)
			return res, nil
		},
		// A master public key's copy goes into the keys folder, with the
		// password again, as the other key files.
		"ImportMasterPublicKey": func(c *webui.Caller, args []json.RawMessage) (any, error) {
			path, err := webFileArg(args)
			if err != nil {
				return nil, err
			}
			if err := c.ConfirmFor(webWhyKeyImport); err != nil {
				return nil, err
			}
			info, err := a.ImportMasterPublicKey(path)
			if err != nil {
				return nil, err
			}
			c.Log(webui.EventKeyChanged, "Master public key imported", "file", path, "copy", info.Path, "fingerprint", info.Fingerprint)
			return info, nil
		},
		"ImportSettingsFile": func(c *webui.Caller, args []json.RawMessage) (any, error) {
			path, err := webFileArg(args)
			if err != nil {
				return nil, err
			}
			return webImportSettings(a, c, path)
		},
	}
	for name, f := range calls {
		inner := f
		if err := d.SetCallerFunc(name, func(c *webui.Caller, args []json.RawMessage) (any, error) {
			if err := webAdminGeneral(c); err != nil {
				return nil, err
			}
			return inner(c, args)
		}); err != nil {
			return err
		}
	}
	return nil
}

// webCheckImportedConfig holds an imported file's backup servers and mail
// server to the rules of the same change made on the page: a server or mail
// server without its secret keeps the stored one only for the same address,
// certificate and account (the merge keeps it otherwise, which would send it
// to another server), and a server's key files are taken from the service's
// own folder only (webCheckKeyFiles).
func webCheckImportedConfig(a *App, in *Config) error {
	cur := a.configNow()
	for id, s := range in.PBSServers {
		name := s.Name
		if name == "" {
			name = id
		}
		if s.Secret == "" && s.Password == "" && cur != nil {
			if old, err := cur.GetPBSServer(id); err == nil && old != nil && (old.Secret != "" || old.Password != "") {
				if old.AuthID != s.AuthID || old.Username != s.Username || !storedSecretMayFollow(old, s) {
					return fmt.Errorf("backup server %q in the file: its token or password is left out, and the one stored here is only kept for the same address, certificate and account; export the file with the passwords, or change the server here first", name)
				}
			}
		}
		if err := webCheckKeyFiles(a, s.EncryptionKeyFile, s.MasterPubkeyFile); err != nil {
			return fmt.Errorf("backup server %q in the file: %w", name, err)
		}
	}
	if in.SMTPHost != "" && in.SMTPPassword == "" && cur != nil && cur.SMTPPassword != "" &&
		(!strings.EqualFold(strings.TrimSpace(in.SMTPHost), strings.TrimSpace(cur.SMTPHost)) ||
			strings.TrimSpace(in.SMTPPort) != strings.TrimSpace(cur.SMTPPort) || in.SMTPUsername != cur.SMTPUsername) {
		return errors.New("the mail server in the file has no password, and the one stored here is only kept for the same mail server, port and user; export the file with the passwords")
	}
	return nil
}

// webFileHasShareLogin reports whether the settings file's config has a
// network share login for server that the import saves: a valid server
// name, a user name and its password.
func webFileHasShareLogin(cfg *Config, server string) bool {
	if cfg == nil || !validShareServer(server) {
		return false
	}
	for _, l := range cfg.ShareLogins {
		if l != nil && l.Username != "" && l.Password != "" && validShareServer(strings.TrimSpace(l.Server)) && shareKey(l.Server) == shareKey(server) {
			return true
		}
	}
	return false
}

// webImportSettings imports the settings file at path, as Import Settings in
// the app. Its Backup Sets are held to the rules of a set saved from the
// page first (folders on a share only with a saved login, no links to one,
// disks of this computer only); then the password is asked again, and the
// import and each set's new or changed commands go to the access log.
func webImportSettings(a *App, c *webui.Caller, path string) (any, error) {
	raw, err := readLimited(path, webSettingsImportMax)
	if err != nil {
		return nil, err
	}
	bundle, err := parseSettingsBundle(raw)
	if err != nil {
		return nil, err
	}
	if err := webCheckImportedConfig(a, bundle.Config); err != nil {
		return nil, err
	}
	stored, err := a.GetScheduledJobs()
	if err != nil {
		return nil, fmt.Errorf("cannot read the Backup Sets: %w", err)
	}
	byID := map[string]*ScheduledJob{}
	for i := range stored {
		byID[stored[i].ID] = &stored[i]
	}
	var changes []webJobChange
	for _, job := range bundle.ScheduledJobs {
		ch := webJobChange{job: job, verb: "imported, new", oldDirs: map[string]bool{}, oldDisks: map[string]bool{}}
		if old := byID[job.ID]; old != nil {
			ch.verb = "imported, replacing the set with its ID"
			ch.oldBefore, ch.oldAfter = old.RunAppBefore, old.RunAppAfter
			for _, d := range old.BackupDirs {
				ch.oldDirs[strings.ToLower(d)] = true
			}
			for _, d := range old.DriveLetters {
				ch.oldDisks[canonicalDevicePath(d)] = true
			}
		}
		ch.commands = job.RunAppBefore != ch.oldBefore || job.RunAppAfter != ch.oldAfter
		for _, d := range job.BackupDirs {
			if ch.oldDirs[strings.ToLower(d)] {
				continue
			}
			inFile := func(server string) bool { return webFileHasShareLogin(bundle.Config, server) }
			// Every new folder's form, as for a path typed in the page: on
			// Linux a \\server\share path is not a full path, so it is
			// refused there too, not only shares without a login on Windows.
			if err := checkWebPathAlso(d, inFile); err != nil {
				return nil, fmt.Errorf("Backup Set %q, folder to back up: %w", job.Name, err)
			}
			// A share's own path whose server's login comes in the same file:
			// the import saves the login before the sets, so the set never
			// reaches the share without it. (For a share's own path the
			// reach check is only that a login is saved; checkWebPath above
			// has taken the path's form.)
			if server, _, ok := splitShare(d); ok && strings.HasPrefix(d, `\\`) && webFileHasShareLogin(bundle.Config, server) {
				continue
			}
			if err := checkWebReach(d); err != nil {
				return nil, fmt.Errorf("Backup Set %q, folder to back up: %w", job.Name, err)
			}
		}
		if err := webCheckSetDisks(ch); err != nil {
			return nil, fmt.Errorf("Backup Set %q: %w", job.Name, err)
		}
		changes = append(changes, ch)
	}
	if err := c.ConfirmFor(webWhySettingsImport); err != nil {
		return nil, err
	}
	summary, err := a.importSettingsData(raw)
	if err != nil {
		return nil, err
	}
	c.Log(webui.EventSettingsImported, "Settings imported", "file", path, "result", summary)
	for _, ch := range changes {
		if !ch.commands {
			continue
		}
		c.Log(webui.EventCommands, fmt.Sprintf("Backup Set %s (%s, %s)", ch.job.Name, ch.job.ID, ch.verb),
			"before", ch.job.RunAppBefore, "after", ch.job.RunAppAfter,
			"was_before", ch.oldBefore, "was_after", ch.oldAfter)
		writeDebugLog(fmt.Sprintf("Web interface: Backup Set %q (%s): commands to run before or after it imported by %s from %s (web-access.log has them)", ch.job.Name, ch.job.ID, c.Account, c.IP))
	}
	return summary, nil
}

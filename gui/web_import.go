//go:build service

package main

import (
	"encoding/json"
	"errors"
	"fmt"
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
	webWhySettingsImport = "Imported settings can add or change backup servers and their logins, network share logins, and Backup Sets, with the commands they run as Local System or root."
	// webSettingsImportMax is the largest settings file the page imports.
	webSettingsImportMax = 16 << 20
)

// webOnlyCalls are the page's calls the service's App has no method for:
// CallerFuncs, with a stand-in in the dispatcher that only says so.
// (SaveImportedKey is the app's: the service stores a key the app checked,
// StoreImportedKey; from the page it checks the key itself.)
var webOnlyCalls = []string{"ReadImportKeyFileAt", "ReadImportKeyPictureAt", "ImportSettingsFile", "SaveImportedKey"}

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
		// The key imported goes into the keys folder, never over a file; no
		// server uses it until one is saved with it (the password again).
		"SaveImportedKey": func(c *webui.Caller, args []json.RawMessage) (any, error) {
			var text, passphrase string
			if err := webArgs(args, &text, &passphrase); err != nil {
				return nil, err
			}
			out, _, _, err := prepareImportedKey(text, passphrase)
			if err != nil {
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
		// A master public key is public; its copy goes into the keys folder,
		// and a server uses it once saved with it (the password again).
		"ImportMasterPublicKey": func(c *webui.Caller, args []json.RawMessage) (any, error) {
			path, err := webFileArg(args)
			if err != nil {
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
			if looksRemote(d) {
				if err := checkWebPath(d); err != nil {
					return nil, fmt.Errorf("Backup Set %q, folder to back up: %w", job.Name, err)
				}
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

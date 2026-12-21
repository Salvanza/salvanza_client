//go:build service

package main

// The web page's changes to the Proxmox Backup Servers and to the
// encryption keys. Each needs the password typed again
// (webui.Caller.ConfirmFor) and is written to the access log with who, from
// where, and the server's name, address and user, or the key's file: never
// a password, an API token's secret, a key or its passphrase.

import (
	"encoding/json"
	"fmt"
	"strings"

	"security"

	"github.com/salvanza/salvanza_client/gui/webui"
)

// What the calls change; tests put stand-ins here.
var (
	webAddServer     = (*App).AddPBSServer
	webUpdateServer  = (*App).UpdatePBSServer
	webDeleteServer  = (*App).DeletePBSServer
	webDefaultServer = (*App).SetDefaultPBSServer
	webPinServer     = (*App).PinPBSServerFingerprint
	webKeyCall       = func(a *App, name string, args []json.RawMessage) (any, error) { return apiCalls[name](a, args) }
)

// Why the password is asked again, shown in the page's password box.
const (
	webWhyServerAdd       = "A backup server receives the backups of this computer, and its login is used for every backup and restore on it."
	webWhyServerChange    = "Changing a backup server changes where backups go and which login and encryption key they use."
	webWhyServerDelete    = "Backup Sets on a removed backup server cannot run or be restored until it is added again."
	webWhyServerDefault   = "New Backup Sets and restores use the default backup server."
	webWhyServerPin       = "The pinned certificate decides which server the backups trust as this backup server."
	webWhyKeyGenerate     = "A new encryption key decides who can read the backups made with it."
	webWhyKeyRestrict     = "This changes who may read the encryption key file on this computer."
	webWhyKeyPaper        = "A paper key shows the encryption key itself, which reads every backup made with it."
	webWhyKeyCopy         = "A copy of the encryption key file reads every backup made with it, wherever the copy is kept."
	webWhySettingsSecrets = "The export file holds every backup server password and token, the remembered key passphrases and the mail password in plain text."
)

// webServerKeyCalls are the page's server and key changes, and its settings
// export, as CallerFuncs.
var webServerKeyCalls = []string{
	"AddPBSServer", "UpdatePBSServer", "DeletePBSServer", "SetDefaultPBSServer", "PinPBSServerFingerprint",
	"GenerateEncryptionKeyFile", "RestrictEncryptionKeyFileAccess", "EncryptionPaperKey", "EncryptionKeyFileData",
	"ExportSettingsForAPI",
}

// webExportSettings builds the export file (a variable for the tests).
var webExportSettings = func(a *App, includeSecrets bool) ([]byte, error) {
	return a.buildSettingsExport(includeSecrets)
}

// webSettingsExport is Export Settings on the page: the file's name, as the
// app's save dialog offers it, and its bytes for the browser's download.
type webSettingsExport struct {
	Name string `json:"name"`
	Data []byte `json:"data"`
}

// webServerCalls makes the page's server and key changes CallerFuncs of d.
func webServerCalls(a *App, d *webui.Dispatcher) error {
	calls := map[string]webui.CallerFunc{
		"AddPBSServer": func(c *webui.Caller, args []json.RawMessage) (any, error) {
			pbs, err := webNewServerArg(a, args)
			if err != nil {
				return nil, err
			}
			if err := c.ConfirmFor(webWhyServerAdd); err != nil {
				return nil, err
			}
			if err := webAddServer(a, pbs); err != nil {
				return nil, err
			}
			c.Log(webui.EventServerChanged, "Backup server added", webServerFields(pbs)...)
			return nil, nil
		},
		"UpdatePBSServer": func(c *webui.Caller, args []json.RawMessage) (any, error) {
			pbs, err := webServerArg(a, args)
			if err != nil {
				return nil, err
			}
			if err := c.ConfirmFor(webWhyServerChange); err != nil {
				return nil, err
			}
			if err := webUpdateServer(a, pbs); err != nil {
				return nil, err
			}
			c.Log(webui.EventServerChanged, "Backup server changed", webServerFields(pbs)...)
			return nil, nil
		},
		"DeletePBSServer": func(c *webui.Caller, args []json.RawMessage) (any, error) {
			var id string
			if err := webArgs(args, &id); err != nil {
				return nil, err
			}
			fields := webStoredServerFields(a, id)
			if err := c.ConfirmFor(webWhyServerDelete); err != nil {
				return nil, err
			}
			if err := webDeleteServer(a, id); err != nil {
				return nil, err
			}
			c.Log(webui.EventServerChanged, "Backup server removed", fields...)
			return nil, nil
		},
		"SetDefaultPBSServer": func(c *webui.Caller, args []json.RawMessage) (any, error) {
			var id string
			if err := webArgs(args, &id); err != nil {
				return nil, err
			}
			if err := c.ConfirmFor(webWhyServerDefault); err != nil {
				return nil, err
			}
			if err := webDefaultServer(a, id); err != nil {
				return nil, err
			}
			c.Log(webui.EventServerChanged, "Default backup server set", webStoredServerFields(a, id)...)
			return nil, nil
		},
		"PinPBSServerFingerprint": func(c *webui.Caller, args []json.RawMessage) (any, error) {
			var id, fp string
			if err := webArgs(args, &id, &fp); err != nil {
				return nil, err
			}
			if err := c.ConfirmFor(webWhyServerPin); err != nil {
				return nil, err
			}
			if err := webPinServer(a, id, fp); err != nil {
				return nil, err
			}
			c.Log(webui.EventServerChanged, "Backup server certificate pinned",
				append(webStoredServerFields(a, id), "fingerprint", fp)...)
			return nil, nil
		},
		// Export Settings: without the passwords and tokens as the app's is,
		// an administrator's; with them, the password again too, as the file
		// then holds every one of them in plain text.
		"ExportSettingsForAPI": func(c *webui.Caller, args []json.RawMessage) (any, error) {
			var includeSecrets bool
			if err := webArgs(args, &includeSecrets); err != nil {
				return nil, err
			}
			if includeSecrets {
				if err := c.ConfirmFor(webWhySettingsSecrets); err != nil {
					return nil, err
				}
			}
			data, err := webExportSettings(a, includeSecrets)
			if err != nil {
				return nil, err
			}
			secrets := "left out"
			if includeSecrets {
				secrets = "included"
			}
			c.Log(webui.EventSettingsExported, "Settings exported", "passwords", secrets)
			return webSettingsExport{Name: settingsExportName(), Data: data}, nil
		},
	}
	for name, why := range map[string]string{
		"GenerateEncryptionKeyFile":       webWhyKeyGenerate,
		"RestrictEncryptionKeyFileAccess": webWhyKeyRestrict,
		"EncryptionPaperKey":              webWhyKeyPaper,
		"EncryptionKeyFileData":           webWhyKeyCopy,
	} {
		name, why := name, why
		calls[name] = func(c *webui.Caller, args []json.RawMessage) (any, error) {
			var path string
			if err := webArgs(args, &path); err != nil {
				return nil, err
			}
			if err := c.ConfirmFor(why); err != nil {
				return nil, err
			}
			out, err := webKeyCall(a, name, args)
			if err != nil {
				return nil, err
			}
			c.Log(webui.EventKeyChanged, webKeyVerb[name], "file", path)
			return out, nil
		}
	}
	for _, name := range webServerKeyCalls {
		f, ok := calls[name]
		if !ok {
			return fmt.Errorf("web interface: no call for %s", name)
		}
		// A change of the settings or of a key file, a key shown or the
		// settings exported: an administrator's only, before the password is
		// asked again.
		inner := f
		f = func(c *webui.Caller, args []json.RawMessage) (any, error) {
			if err := webAdminGeneral(c); err != nil {
				return nil, err
			}
			return inner(c, args)
		}
		if err := d.SetCallerFunc(name, f); err != nil {
			return err
		}
	}
	return nil
}

var webKeyVerb = map[string]string{
	"GenerateEncryptionKeyFile":       "Encryption key made",
	"RestrictEncryptionKeyFileAccess": "Encryption key file locked down to administrators",
	"EncryptionPaperKey":              "Encryption key shown as a paper key",
	"EncryptionKeyFileData":           "Encryption key copy downloaded",
}

// webNewServerArg reads a new server from the page.
func webNewServerArg(a *App, args []json.RawMessage) (*PBSServer, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("takes 1 argument, %d given", len(args))
	}
	var pbs PBSServer
	if err := json.Unmarshal(args[0], &pbs); err != nil {
		return nil, fmt.Errorf("argument 1: %w", err)
	}
	if err := webCheckKeyFiles(a, pbs.EncryptionKeyFile, pbs.MasterPubkeyFile); err != nil {
		return nil, err
	}
	return &pbs, nil
}

// webCheckKeyFiles holds the encryption key file and the master public key
// file a server form from the page names to the service's own folder, as the
// key calls are (serviceKeyArg): checking a server's settings opens them as
// the service, and one on a network share would reach that server as the
// computer itself. The path is followed through its links (checkWebReach,
// which reaches no other computer) and must still lead into that folder
// (resolvedPath): a link or junction there to somewhere else is refused. A
// file the settings already use (for any server) is taken as it is: it was
// chosen on this computer. No file is opened here; the service refuses a key
// file that is a link when it reads one (serviceKeyFileCheck).
func webCheckKeyFiles(a *App, files ...string) error {
	dir, err := getConfigDir()
	if err != nil {
		return err
	}
	for _, f := range files {
		f = strings.TrimSpace(f)
		if f == "" || webKeyFileInUse(a, f) {
			continue
		}
		notIn := fmt.Errorf("from the web page a key file is only taken from the service's own folder %s: %s is not in it", dir, quotePath(f))
		if checkWebPath(f) != nil || !pathWithin(f, dir) {
			return notIn
		}
		// Spelled in the folder: it must also lead there.
		leads := fmt.Errorf("from the web page a key file is only taken from the service's own folder %s: %s is in that folder but leads outside it through a symbolic link or junction", dir, quotePath(f))
		if err := checkWebReach(f); err != nil {
			return fmt.Errorf("%w (%w)", leads, err)
		}
		if !keyFileStaysIn(f, dir) {
			return leads
		}
	}
	return nil
}

// webKeyFileInUse reports whether the settings use f already, as a server's
// encryption key or master public key.
func webKeyFileInUse(a *App, f string) bool {
	if a == nil {
		return false
	}
	cfg := a.configNow()
	if cfg == nil {
		return false
	}
	used := []string{cfg.EncryptionKeyFile, cfg.MasterPubkeyFile}
	// A copy: another request may add or remove a server meanwhile.
	for _, s := range cfg.serversSnapshot() {
		if s != nil {
			used = append(used, s.EncryptionKeyFile, s.MasterPubkeyFile)
		}
	}
	for _, u := range used {
		if u != "" && u == f {
			return true
		}
	}
	return false
}

// webServerFields are the access log's fields for a server: its id, name,
// address (without any user or password in it), datastore and user, and
// its encryption key's file. Never a secret.
func webServerFields(pbs *PBSServer) []string {
	if pbs == nil {
		return nil
	}
	user := pbs.AuthID
	if user == "" {
		user = pbs.Username
	}
	f := []string{"server", pbs.ID, "name", pbs.Name, "url", security.SanitizeURL(pbs.BaseURL), "datastore", pbs.Datastore, "user", user}
	if pbs.EncryptionKeyFile != "" {
		f = append(f, "key_file", pbs.EncryptionKeyFile)
	}
	return f
}

// webStoredServerFields are webServerFields of the stored server id (only
// its id when it is not known).
func webStoredServerFields(a *App, id string) []string {
	if cfg := a.configNow(); cfg != nil {
		if pbs, err := cfg.GetPBSServer(id); err == nil && pbs != nil {
			return webServerFields(pbs)
		}
	}
	return []string{"server", id}
}

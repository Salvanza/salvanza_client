//go:build !service

package main

import (
	"fmt"
	"os"
	"sync"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// The import dialog's file dialogs, camera and saving, in the app. Reading
// and checking a key (key_import_read.go) is shared with the service, which
// reads files picked on its web page.

// ReadImportKeyFile asks for a key file and reads it for import. An empty
// KeyImport (no key text, no problem) means the dialog was cancelled.
func (a *App) ReadImportKeyFile() (KeyImport, error) {
	path, err := a.OpenEncryptionKeyDialog()
	if err != nil || path == "" {
		return KeyImport{}, err
	}
	return readKeyImportFile(path)
}

// ChooseImportKeyPicture asks for a scan or photo of a paper key and returns
// its path, or "" when the dialog was cancelled. ReadImportKeyPicture then
// reads it, so the import dialog can say it is reading only once there is
// something to read.
func (a *App) ChooseImportKeyPicture() (string, error) {
	if a.ctx == nil {
		return "", fmt.Errorf("the window is not ready yet")
	}
	defaultDir, err := os.UserHomeDir()
	if err != nil || defaultDir == "" {
		defaultDir = os.TempDir()
	}
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:            "Choose a scan or photo of the paper key",
		DefaultDirectory: defaultDir,
		Filters: []runtime.FileFilter{
			{DisplayName: "Pictures (*.jpg, *.png, ...)", Pattern: "*.jpg;*.jpeg;*.png;*.gif;*.bmp;*.tif;*.tiff;*.webp;*.heic;*.heif"},
			{DisplayName: "All files (*.*)", Pattern: "*.*"},
		},
	})
	return path, err
}

// The camera is allowed (on Linux, see camera_linux.go) from PrepareCamera
// to CameraClosed, while the import dialog is open. Each PrepareCamera gets
// a number and camOpen holds the latest, so a PrepareCamera still waiting for
// the window when its dialog closed, or a close that arrives after the next
// dialog opened, changes nothing it should not. Tests swap the two funcs.
var (
	camMu         sync.Mutex
	camLast       int
	camOpen       int // the open dialog's number; 0: none
	cameraPrepare = prepareCamera
	cameraAllow   = allowCamera
)

// PrepareCamera is called by the import dialog when it opens, before it
// looks for or asks for the camera: on Linux the app's web view must be
// told to allow it. It returns the number to give CameraClosed when the
// dialog closes. A failure is only logged: the dialog then finds no camera.
func (a *App) PrepareCamera() int {
	camMu.Lock()
	camLast++
	id := camLast
	camOpen = id
	cameraAllow(false) // until this dialog's window is ready
	camMu.Unlock()
	if err := cameraPrepare(); err != nil {
		writeDebugLog(fmt.Sprintf("PrepareCamera: %v", err))
		return id
	}
	camMu.Lock()
	defer camMu.Unlock()
	if camOpen == id {
		cameraAllow(true)
	}
	return id
}

// CameraClosed is called by the import dialog when it closes, with the
// number PrepareCamera gave it.
func (a *App) CameraClosed(id int) {
	camMu.Lock()
	defer camMu.Unlock()
	if camOpen == id {
		camOpen = 0
		cameraAllow(false)
	}
}

// SaveImportedKey saves a key read for import into this computer's keys
// folder (see saveImportedKey) and returns the saved file's info.
func (a *App) SaveImportedKey(text, passphrase string) (ImportedKeyResult, error) {
	// With the service, the key goes into its keys folder: the app checks it
	// here (the passphrase never leaves the app) and the service stores it.
	if a.delegated() {
		out, _, _, err := prepareImportedKey(text, passphrase)
		if err != nil {
			return ImportedKeyResult{}, err
		}
		var res ImportedKeyResult
		err = a.apiClient.Call("StoreImportedKey", &res, out)
		return res, err
	}
	dir, err := keysFolder()
	if err != nil {
		return ImportedKeyResult{}, err
	}
	path, existed, err := saveImportedKey(dir, text, passphrase)
	if err != nil {
		return ImportedKeyResult{}, err
	}
	info := inspectKeyFile(path)
	writeDebugLog(fmt.Sprintf("SaveImportedKey: %s (fingerprint %s, already there: %v)", path, info.Fingerprint, existed))
	return ImportedKeyResult{Info: info, AlreadyThere: existed}, nil
}

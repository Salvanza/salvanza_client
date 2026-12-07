package main

import (
	"strings"

	wailswin "github.com/wailsapp/wails/v2/pkg/options/windows"
)

// webview2Messages starts from Wails' default messages, because Wails uses
// ours in place of its defaults, and changes only the two we need.
func webview2Messages() *wailswin.Messages {
	m := wailswin.DefaultMessages()
	m.InstallationRequired = webview2InstallRequiredText
	m.FailedToInstall = webview2FailedText
	return m
}

// The WebView2 pre-check (webview2_windows.go) runs before the window is
// created. Wails' own "Missing Requirements" box is English only, cannot work
// on Windows 7, 8 and 8.1 (the bootstrapper fails there) and leaves the app
// closing without a word. These are the pure parts: they hold no Windows calls.

// webview2PvInstalled reports whether a "pv" registry value names an installed
// runtime: present, and not empty or the "0.0.0.0" an uninstalled one leaves.
func webview2PvInstalled(pv string) bool {
	pv = strings.TrimSpace(pv)
	return pv != "" && pv != "0.0.0.0"
}

// webview2Action is what the pre-check does.
type webview2Action int

const (
	// webview2Continue: start the window as usual.
	webview2Continue webview2Action = iota
	// webview2BlockLegacy: Windows 7, 8 or 8.1 without the runtime. It cannot
	// be fetched automatically there: explain, offer the manual, and exit.
	webview2BlockLegacy
)

// decideWebview2 chooses the action from the Windows major version (6 is
// Windows Vista to 8.1) and whether the runtime is installed. A major version
// of 0 (not read) never blocks: the window starts as it did before.
func decideWebview2(major uint32, installed bool) webview2Action {
	if installed || major == 0 {
		return webview2Continue
	}
	if major <= 6 {
		return webview2BlockLegacy
	}
	// Windows 10 and later: Wails' own download runs; webview2FailedText is
	// what it shows if that fails.
	return webview2Continue
}

// webview2FailedText is shown by Wails when the installer runs but does not
// install correctly. A download error shows Wails' raw error instead, so
// webview2InstallRequiredText gives the offline route up front.
const webview2FailedText = "The Microsoft WebView2 Runtime could not be downloaded or installed (for example, there is no internet connection).\n\n" +
	"Install it yourself from Microsoft's WebView2 page: the Evergreen Standalone Installer works offline once it is copied to this computer. " +
	"The Salvanza manual (GUI, Installing WebView2) has the steps.\n\n" +
	"Backups keep running through the service."

// webview2InstallRequiredText replaces Wails' first "Missing Requirements"
// prompt on Windows 10 and later.
const webview2InstallRequiredText = "The app window needs the Microsoft WebView2 Runtime. " +
	"Press OK to download and install it now. This needs an internet connection and runs silently, so please wait.\n\n" +
	"With no internet, or if it fails, install it yourself from Microsoft's WebView2 page: the Evergreen Standalone Installer works offline once it is copied to this computer. " +
	"The Salvanza manual (GUI, Installing WebView2) has the steps.\n\n" +
	"Backups keep running through the service."

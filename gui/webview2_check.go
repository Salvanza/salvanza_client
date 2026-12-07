package main

import "strings"

// The WebView2 pre-check (webview2_windows.go) runs before the window is
// created. Wails' own "Missing Requirements" box is English only, cannot work
// on Windows 7, 8 and 8.1 (the bootstrapper fails there) and leaves the app
// closing without a word. These are the pure parts: they hold no Windows calls.

// webview2ClientID is the WebView2 Runtime's id under EdgeUpdate\Clients.
const webview2ClientID = "{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"

// webview2ManualURL is the manual's steps for installing WebView2 109 by hand.
const webview2ManualURL = "https://github.com/Salvanza/salvanza_client/blob/develop/docs/manual/GUI.md#installing-webview2-109-on-windows-7-8-and-81"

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
	// webview2AskDownload: Windows 10 or later without the runtime. Wails
	// offers its own download; say so first and point to the offline steps.
	webview2AskDownload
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
	return webview2AskDownload
}

const webview2Caption = "Salvanza"

const webview2LegacyText = "The app window needs the Microsoft WebView2 Runtime, version 109. " +
	"That is the last version for Windows 7, 8 and 8.1, and it cannot be downloaded automatically on this Windows.\n\n" +
	"Download it from the Microsoft Update Catalog on any computer and install it as an administrator. " +
	"The manual has the steps.\n\n" +
	"Backups keep running through the service. The text window (salvanza-cli tui) and the command line work without it.\n\n" +
	"Yes opens the manual with the steps. No closes this message."

const webview2DownloadText = "The app window needs the Microsoft WebView2 Runtime, which is not installed on this computer.\n\n" +
	"Salvanza will try to download and install it now. If that fails, the manual has the offline steps " +
	"(the Evergreen Standalone Installer from Microsoft's WebView2 page).\n\n" +
	"Backups keep running through the service. The text window (salvanza-cli tui) and the command line work without it.\n\n" +
	"Yes continues and downloads it. No opens the manual and closes the app."

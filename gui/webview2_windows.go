//go:build windows

package main

import (
	"fmt"
	"syscall"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// MessageBox flags and result (winuser.h), kept here as plain numbers.
const (
	mbOK          = 0x00000000
	mbYesNo       = 0x00000004
	mbIconWarning = 0x00000030
	idYes         = 6
)

// webview2ClientID is the WebView2 Runtime's id under EdgeUpdate\Clients.
const webview2ClientID = "{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"

// webview2ManualURL is the manual's steps for installing WebView2 109 by hand.
const webview2ManualURL = "https://github.com/Salvanza/salvanza_client/blob/develop/docs/manual/GUI.md#installing-webview2-109-on-windows-7-8-and-81"

const webview2Caption = "Salvanza"

const webview2LegacyText = "The app window needs the Microsoft WebView2 Runtime, version 109. " +
	"That is the last version for Windows 7, 8 and 8.1, and it cannot be downloaded automatically on this Windows.\n\n" +
	"Download it from the Microsoft Update Catalog on any computer and install it as an administrator. " +
	"The manual has the steps.\n\n" +
	"Backups keep running through the service. The text window (salvanza-cli tui) and the command line work without it.\n\n" +
	"Yes opens the manual with the steps. No closes this message."

// webview2Installed looks for the runtime's "pv" value in the three places an
// install leaves it (per machine on 64-bit and 32-bit, and per user).
func webview2Installed() bool {
	subKey := `Microsoft\EdgeUpdate\Clients\` + webview2ClientID
	places := []struct {
		root   registry.Key
		path   string
		access uint32
	}{
		{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\` + subKey, registry.QUERY_VALUE | registry.WOW64_64KEY},
		{registry.LOCAL_MACHINE, `SOFTWARE\` + subKey, registry.QUERY_VALUE | registry.WOW64_64KEY},
		{registry.CURRENT_USER, `Software\` + subKey, registry.QUERY_VALUE},
	}
	for _, p := range places {
		k, err := registry.OpenKey(p.root, p.path, p.access)
		if err != nil {
			continue
		}
		pv, _, err := k.GetStringValue("pv")
		k.Close()
		if err == nil && webview2PvInstalled(pv) {
			return true
		}
	}
	return false
}

// windowsMajorVersion is the NT major version from RtlGetVersion, which (unlike
// GetVersionEx) is not changed by compatibility shims. 0 if it cannot be read.
func windowsMajorVersion() uint32 {
	v := windows.RtlGetVersion()
	if v == nil {
		return 0
	}
	return v.MajorVersion
}

// openWebview2Manual opens the manual's steps in the default browser.
func openWebview2Manual() {
	verb, _ := syscall.UTF16PtrFromString("open")
	file, _ := syscall.UTF16PtrFromString(webview2ManualURL)
	if err := windows.ShellExecute(0, verb, file, nil, nil, windows.SW_NORMAL); err != nil {
		writeDebugLog(fmt.Sprintf("WebView2 check: could not open the manual: %v", err))
	}
}

// webview2Ask shows a Yes/No box and reports whether Yes was chosen.
func webview2Ask(text string, icon uint32) bool {
	t, _ := syscall.UTF16PtrFromString(text)
	c, _ := syscall.UTF16PtrFromString(webview2Caption)
	r, err := windows.MessageBox(0, t, c, mbYesNo|icon)
	if err != nil {
		writeDebugLog(fmt.Sprintf("WebView2 check: message box failed: %v", err))
		return false
	}
	return r == idYes
}

// webview2ExplainCrash runs when main recovers from a panic. With no network,
// Wails' WebView2 download (v2.13.0, internal/webview2runtime
// downloadBootstrapper) closes a nil response and panics after its "Missing
// Requirements" box, so the app closed without a word. If the runtime is
// still missing, say the download failed and where the offline steps are.
func webview2ExplainCrash() {
	if webview2Installed() {
		return
	}
	writeDebugLog("WebView2 check: the app stopped with the runtime still missing; showing the offline steps")
	t, _ := syscall.UTF16PtrFromString(webview2FailedText)
	c, _ := syscall.UTF16PtrFromString(webview2Caption)
	if _, err := windows.MessageBox(0, t, c, mbOK|mbIconWarning); err != nil {
		writeDebugLog(fmt.Sprintf("WebView2 check: message box failed: %v", err))
	}
}

// webview2Precheck runs before wails.Run. It returns true when the app must
// exit (exit code 0) without starting the window.
func webview2Precheck() bool {
	installed := webview2Installed()
	major := windowsMajorVersion()
	switch decideWebview2(major, installed) {
	case webview2BlockLegacy:
		writeDebugLog(fmt.Sprintf("WebView2 check: Windows %d.x without the runtime; showing the manual", major))
		if webview2Ask(webview2LegacyText, mbIconWarning) {
			openWebview2Manual()
		}
		return true
	}
	return false
}

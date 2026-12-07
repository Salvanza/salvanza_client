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
	mbYesNo           = 0x00000004
	mbIconWarning     = 0x00000030
	mbIconInformation = 0x00000040
	idYes             = 6
)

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
	case webview2AskDownload:
		writeDebugLog("WebView2 check: runtime missing; Wails will offer its download")
		if webview2Ask(webview2DownloadText, mbIconInformation) {
			return false
		}
		openWebview2Manual()
		return true
	}
	return false
}

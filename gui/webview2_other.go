//go:build !windows

package main

// webview2Precheck does nothing off Windows: WebView2 is a Windows runtime.
func webview2Precheck() bool { return false }

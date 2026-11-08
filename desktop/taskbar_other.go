//go:build !windows

package main

// separateTaskbarButton is only needed on Windows; on macOS each viewer
// process already has its own Dock icon.
func separateTaskbarButton(string) {}

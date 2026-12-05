//go:build !windows

package main

// recordInstalledVersion is only needed on Windows, where Settings > Apps
// shows the version the installer recorded; macOS reads it from Cubby.app.
func recordInstalledVersion(string) error { return nil }

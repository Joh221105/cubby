package main

import (
	"errors"

	"golang.org/x/sys/windows/registry"
)

// uninstallKey is where the installer records Cubby for Settings > Apps
// (wails_tools.nsh: UNINST_KEY_NAME is the company and product name). Cubby
// installs per user, so it's under HKCU.
const uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\John HuangCubby`

// recordInstalledVersion keeps Settings > Apps showing the version that runs.
// An update replaces only Cubby.exe, so the installer's DisplayVersion would
// otherwise stay at the first version installed. A copy Cubby didn't install
// (no key) is left alone.
func recordInstalledVersion(v string) error {
	key, err := registry.OpenKey(registry.CURRENT_USER, uninstallKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = key.Close() }()
	if current, _, err := key.GetStringValue("DisplayVersion"); err == nil && current == v {
		return nil
	}
	return key.SetStringValue("DisplayVersion", v)
}

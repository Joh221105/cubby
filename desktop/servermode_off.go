//go:build !server

package main

// serverMode is whether Cubby was built as a web server, without windows or
// dialogs, for UI checks in a browser.
const serverMode = false

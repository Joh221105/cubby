package main

import (
	"bufio"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// viewerFlag starts Cubby as a viewer: one app's web page in a window of its
// own, in a separate process.
//
// Apps can come from other people, and a page in one of Cubby's own windows
// could call Cubby's services (Wails doesn't check where a call comes from).
// A viewer is a separate process with no services at all, so an app's page
// can do nothing beyond what it could in a browser.
const viewerFlag = "--cubby-viewer"

// viewerArgs are the arguments that start a viewer of an app at url, titled
// title, with the app's icon file (or "") as its Dock or taskbar icon.
func viewerArgs(appID, url, title, icon string) []string {
	return []string{viewerFlag, appID, url, title, icon}
}

// runViewer runs a viewer until its window closes, Cubby asks it to quit, or
// Cubby itself goes away. It reads commands from stdin: "focus" brings the
// window to the front.
func runViewer(args []string) {
	if len(args) != 4 {
		os.Exit(2)
	}
	appID, url, title, icon := args[0], args[1], args[2], args[3]

	separateTaskbarButton(appID)
	app := application.New(application.Options{
		Name: title,
		// The app's own icon in the Dock or taskbar. It must be set here:
		// App.SetIcon does nothing until the app is running.
		Icon:   windowIcon(icon),
		Assets: application.AssetOptions{Handler: http.NotFoundHandler()}, // the window loads the app's own server
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  title,
		Width:  1280,
		Height: 820,
		URL:    url,
	})
	window.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) {
		app.Quit() // Windows keeps an app running with no windows; quit with the last one
	})

	go followCommands(app, window)
	go quitWithParent(app)
	if err := app.Run(); err != nil {
		os.Exit(1)
	}
}

// followCommands handles Cubby's commands on stdin. When Cubby goes away,
// stdin closes and the viewer quits.
func followCommands(app *application.App, window *application.WebviewWindow) {
	lines := bufio.NewScanner(os.Stdin)
	for lines.Scan() {
		if strings.TrimSpace(lines.Text()) == "focus" {
			window.Show()
			window.UnMinimise()
			window.Focus()
		}
	}
	app.Quit()
}

// quitWithParent quits if Cubby exits without closing stdin cleanly, which
// on macOS shows as the viewer being re-parented to launchd. (On Windows the
// viewer is in Cubby's Job Object, which ends it with Cubby.)
func quitWithParent(app *application.App) {
	parent := os.Getppid()
	for range time.Tick(time.Second) {
		if os.Getppid() != parent {
			app.Quit()
			return
		}
	}
}

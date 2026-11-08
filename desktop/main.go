// Command Cubby is the desktop app: a Wails window over the same core
// packages as the cubby CLI. The UI never runs commands or touches files
// itself; it only calls the services registered here.
package main

import (
	"embed"
	"log"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// assets is the built frontend (frontend/dist), compiled into the binary.
//
//go:embed all:frontend/dist
var assets embed.FS

func main() {
	if len(os.Args) > 1 && os.Args[1] == viewerFlag {
		runViewer(os.Args[2:])
		return
	}

	library := &LibraryService{}
	gh := &GitHubService{library: library}
	app := application.New(application.Options{
		Name:        "Cubby",
		Description: "A launcher for your own local-first apps",
		// Services start in order: GitHub needs the open library.
		Services: []application.Service{
			application.NewServiceWithOptions(library, application.ServiceOptions{Route: appFilesRoute}),
			application.NewService(gh),
		},
		// Opening a cubby:// link while Cubby runs starts a second copy
		// (on Windows), which hands the link over and quits.
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "dev.john.cubby",
			OnSecondInstanceLaunch: func(data application.SecondInstanceData) {
				for _, arg := range data.Args {
					gh.openInstallLink(arg)
				}
			},
		},
		ShouldQuit: library.confirmQuit,
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:          "Cubby",
		EnableFileDrop: true, // drop an app folder on the library to add it
		Width:          1100,
		Height:         720,
		MinWidth:       720,
		MinHeight:      480,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 48,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		URL: "/",
	})
	window.OnWindowEvent(events.Common.WindowFilesDropped, func(e *application.WindowEvent) {
		library.importDropped(e.Context().DroppedFiles())
	})
	gh.window = window
	app.Event.OnApplicationEvent(events.Common.ApplicationLaunchedWithUrl, func(e *application.ApplicationEvent) {
		gh.openInstallLink(e.Context().URL())
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

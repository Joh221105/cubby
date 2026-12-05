// Command Cubby is the desktop app: a Wails window over the same core
// packages as the cubby CLI. The UI never runs commands or touches files
// itself; it only calls the services registered here.
package main

import (
	"context"
	"embed"
	"fmt"
	"log"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/Joh221105/cubby/internal/bundle"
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
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		// The release workflow checks the version self-update compares.
		fmt.Println(version)
		return
	}

	library := &LibraryService{}
	app := application.New(appOptions(library))
	// What Cubby is opened with can arrive as soon as it runs, so this comes
	// before anything that can fail.
	app.Event.OnApplicationEvent(events.Common.ApplicationLaunchedWithUrl, func(e *application.ApplicationEvent) {
		library.openArg(e.Context().URL())
	})
	app.Event.OnApplicationEvent(events.Common.ApplicationOpenedWithFile, func(e *application.ApplicationEvent) {
		library.openArg(e.Context().Filename())
	})

	if err := library.openLibrary(context.Background()); err != nil {
		reportOpenError(errorHostOf(app), err, library.takeOpenRequests)
		return
	}
	app.RegisterService(application.NewServiceWithOptions(library, application.ServiceOptions{Route: appFilesRoute}))
	app.RegisterService(application.NewService(&GitHubService{library: library}))
	app.RegisterService(application.NewService(&SelfUpdateService{library: library}))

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
	library.window = window

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

// appOptions are the options Cubby's window and everything it loads run with.
func appOptions(library *LibraryService) application.Options {
	return application.Options{
		Name:        "Cubby",
		Description: "A launcher for your own local-first apps",
		// Opening a cubby:// link or a .cubby file while Cubby runs starts a
		// second copy (on Windows), which hands it over and quits.
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "dev.john.cubby",
			OnSecondInstanceLaunch: func(data application.SecondInstanceData) {
				for _, arg := range data.Args {
					library.openArg(arg)
				}
			},
		},
		// Windows reports a .cubby file Cubby was started with (both platforms
		// report it as an event; see main).
		FileAssociations: []string{bundle.Ext},
		ShouldQuit:       library.confirmQuit,
		Assets: application.AssetOptions{
			Handler:    application.AssetFileServerFS(assets),
			Middleware: withContentSecurityPolicy,
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	}
}

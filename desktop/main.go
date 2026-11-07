// Command Cubby is the desktop app: a Wails window over the same core
// packages as the cubby CLI. The UI never runs commands or touches files
// itself; it only calls the services registered here.
package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// assets is the built frontend (frontend/dist), compiled into the binary.
//
//go:embed all:frontend/dist
var assets embed.FS

func main() {
	library := &LibraryService{}
	app := application.New(application.Options{
		Name:        "Cubby",
		Description: "A launcher for your own local-first apps",
		Services: []application.Service{
			application.NewService(library),
		},
		ShouldQuit: library.confirmQuit,
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     "Cubby",
		Width:     1100,
		Height:    720,
		MinWidth:  720,
		MinHeight: 480,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 48,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		URL: "/",
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

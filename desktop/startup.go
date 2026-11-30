package main

import (
	"errors"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/Joh221105/cubby/internal/library"
)

// reportOpenError says why the library couldn't be opened, in a dialog, and
// quits. It runs app, which has no windows or services yet, to show it.
func reportOpenError(app *application.App, err error) {
	title, message := openProblem(err)
	if !serverMode { // there are no dialogs to show in server mode
		app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
			dialog := app.Dialog.Error().SetTitle(title).SetMessage(message)
			// Windows message boxes only have an OK button.
			dialog.SetDefaultButton(dialog.AddButton("OK").OnClick(app.Quit))
			dialog.Show()
		})
		if runErr := app.Run(); runErr != nil {
			log.Print(runErr)
		}
	}
	if !errors.Is(err, library.ErrInUse) { // which is nothing to report as a failure
		log.Fatal(err)
	}
	log.Print(err)
}

// openProblem is what to tell the user when the library can't be opened.
func openProblem(err error) (title, message string) {
	if errors.Is(err, library.ErrInUse) {
		return "Cubby's library is in use",
			"Something else is changing it, most likely a cubby command in a terminal that's still setting up an app. " +
				"Wait for it to finish, then open Cubby again."
	}
	return "Cubby couldn't open its library", err.Error()
}

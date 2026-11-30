package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/Joh221105/cubby/internal/library"
)

// errorHost shows an error without Cubby's window: the Wails app, or a fake
// in tests. In server mode, which has no dialogs, only exit is set.
type errorHost struct {
	onStart func(func())                                  // runs a function once run has started
	show    func(title, message string, onDismiss func()) // shows a dialog
	run     func() error                                  // runs until quit
	quit    func()
	exit    func(code int)
}

// askedFor is how long the OS is given to say what Cubby was opened with: a
// link or a file arrives as an event of its own, shortly after the start.
const askedFor = 500 * time.Millisecond

func errorHostOf(app *application.App) errorHost {
	if serverMode {
		return errorHost{exit: os.Exit}
	}
	return errorHost{
		onStart: func(start func()) {
			app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
				time.Sleep(askedFor)
				start()
			})
		},
		show: func(title, message string, onDismiss func()) {
			dialog := app.Dialog.Error().SetTitle(title).SetMessage(message)
			// Windows message boxes only have an OK button.
			dialog.SetDefaultButton(dialog.AddButton("OK").OnClick(onDismiss))
			dialog.Show()
		},
		run:  app.Run,
		quit: app.Quit,
		exit: os.Exit,
	}
}

// reportOpenError says why the library couldn't be opened, along with what
// Cubby was opened with, and exits. A library in use is a normal exit if the
// user has been told; anything else is a failure. It's logged first, because
// on macOS quitting an app ends the process there and then, with code 0.
func reportOpenError(host errorHost, err error, asked func() []OpenRequest) {
	log.Print(err)
	if host.show == nil {
		host.exit(1)
		return
	}
	host.onStart(func() {
		title, message := openProblem(err, asked())
		host.show(title, message, func() {
			if errors.Is(err, library.ErrInUse) {
				host.quit()
			} else {
				host.exit(1)
			}
		})
	})
	if runErr := host.run(); runErr != nil {
		log.Print(runErr)
		host.exit(1)
		return
	}
	if !errors.Is(err, library.ErrInUse) {
		host.exit(1)
		return
	}
	host.exit(0)
}

// openProblem is what to tell the user when the library can't be opened, and
// so what they asked for can't be installed.
func openProblem(err error, asked []OpenRequest) (title, message string) {
	title, message = "Cubby couldn't open its library", err.Error()
	if errors.Is(err, library.ErrInUse) {
		title = "Cubby's library is in use"
		message = "Something else is changing it, most likely a cubby command in a terminal that's still setting up an app. " +
			"Wait for it to finish, then open Cubby again."
	}
	if len(asked) == 0 {
		return title, message
	}
	names := make([]string, 0, len(asked))
	for _, r := range asked {
		names = append(names, r.name())
	}
	verb := "wasn't"
	if len(names) > 1 {
		verb = "weren't"
	}
	return title, fmt.Sprintf("%s\n\n%s %s installed. Open it again once Cubby is running.", message, strings.Join(names, ", "), verb)
}

// name is the request as the user knows it: a repository, or a file's name.
func (r OpenRequest) name() string {
	if r.Kind == openFile {
		return filepath.Base(r.Target)
	}
	return r.Target
}

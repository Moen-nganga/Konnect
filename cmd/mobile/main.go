package main

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"

	"github.com/Moen-nganga/konnect/internal/mobile/client"
	"github.com/Moen-nganga/konnect/internal/mobile/ui"
)

func main() {
	a := app.NewWithID("com.moen.konnect")
	w := a.NewWindow("Konnect")
	w.Resize(fyne.NewSize(420, 800))

	var showConnect func(message string)

	showRemote := func(c *client.Client) {
		screen := ui.NewRemoteScreen(w, c, func(reason string) {
			showConnect(reason)
		})
		w.SetContent(screen.Content())
		screen.Start()
	}

	showConnect = func(message string) {
		screen := ui.NewConnectScreen(a.Preferences(), showRemote)
		if message != "" {
			screen.SetStatus(message)
		}
		w.SetContent(screen.Content())
	}

	showConnect("")
	w.ShowAndRun()
}
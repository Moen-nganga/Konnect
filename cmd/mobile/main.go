package main

import (
	"image/color"
	"log"
	"os"
	"path/filepath"
	"runtime"

	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"github.com/Moen-nganga/konnect/internal/mobile/ui"
)

func main() {
	go func() {
		w := new(app.Window)
		w.Option(app.Title("Konnect"), app.Size(unit.Dp(420), unit.Dp(800)))
		if err := run(w); err != nil {
			log.Println(err)
			os.Exit(1)
		}
		os.Exit(0)
	}()
	app.Main()
}

func run(w *app.Window) error {
	th := material.NewTheme()
	dir := dataDir()

	var (
		ops     op.Ops
		connect *ui.ConnectScreen
		remote  *ui.RemoteScreen
	)

	showConnect := func(message string) {
		remote = nil
		connect = ui.NewConnectScreen(w, th, dir)
		if message != "" {
			connect.SetStatus(message)
		}
	}
	showConnect("")

	for {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
			if remote != nil {
				remote.Close()
			}
			return e.Err
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			paint.Fill(gtx.Ops, color.NRGBA{R: 255, G: 255, B: 255, A: 255})

			if remote == nil {
				if c := connect.TakeClient(); c != nil {
					remote = ui.NewRemoteScreen(w, th, c)
					remote.Start()
				}
			} else if reason, ended := remote.Ended(); ended {
				showConnect(reason)
			}

			layout.Inset{Top: topInset()}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if remote != nil {
					return remote.Layout(gtx)
				}
				return connect.Layout(gtx)
			})
			e.Frame(gtx.Ops)
		}
	}
}

func topInset() unit.Dp {
	if runtime.GOOS == "android" {
		return unit.Dp(28)
	}
	return 0
}

func dataDir() string {
	if dir, err := app.DataDir(); err == nil && dir != "" {
		return filepath.Join(dir, "konnect")
	}
	if dir, err := os.UserConfigDir(); err == nil {
		return filepath.Join(dir, "konnect-phone")
	}
	return "konnect-phone"
}
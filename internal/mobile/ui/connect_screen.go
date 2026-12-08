package ui

import (
	"context"
	"errors"
	"image/color"
	"strings"
	"sync"
	"time"

	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/Moen-nganga/konnect/internal/mobile/client"
)

const (
	deviceName   = "phone"
	connectLimit = 20 * time.Second
)

type ConnectScreen struct {
	win     *app.Window
	th      *material.Theme
	dataDir string

	server     widget.Editor
	code       widget.Editor
	pairBtn    widget.Clickable
	connectBtn widget.Clickable
	forgetBtn  widget.Clickable

	mu       sync.Mutex
	status   string
	busy     bool
	hasSaved bool
	saved    client.Credentials
	ready    *client.Client
}

func NewConnectScreen(win *app.Window, th *material.Theme, dataDir string) *ConnectScreen {
	s := &ConnectScreen{win: win, th: th, dataDir: dataDir}
	s.server.SingleLine = true
	s.code.SingleLine = true

	if creds, err := client.LoadCredentials(dataDir); err == nil {
		s.saved = creds
		s.hasSaved = true
		s.server.SetText(creds.Server)
	}
	return s
}

func (s *ConnectScreen) SetStatus(msg string) {
	s.mu.Lock()
	s.status = msg
	s.mu.Unlock()
}

func (s *ConnectScreen) TakeClient() *client.Client {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.ready
	s.ready = nil
	return c
}

func (s *ConnectScreen) snapshot() (string, bool, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status, s.busy, s.hasSaved
}

func (s *ConnectScreen) update(fn func()) {
	s.mu.Lock()
	fn()
	s.mu.Unlock()
	s.win.Invalidate()
}

func (s *ConnectScreen) fail(msg string) {
	s.update(func() {
		s.busy = false
		s.status = msg
	})
}

func (s *ConnectScreen) pair() {
	server := strings.TrimSpace(s.server.Text())
	code := strings.TrimSpace(s.code.Text())
	if server == "" || code == "" {
		s.SetStatus("Enter the server address and the pairing code.")
		return
	}

	s.update(func() {
		s.busy = true
		s.status = "Pairing..."
	})

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), connectLimit)
		defer cancel()

		creds, err := client.Pair(ctx, server, code, deviceName)
		if err != nil {
			s.fail(err.Error())
			return
		}
		_ = client.SaveCredentials(s.dataDir, creds)
		s.update(func() {
			s.saved = creds
			s.hasSaved = true
			s.status = "Paired. Connecting..."
		})
		s.open(ctx, creds)
	}()
}

func (s *ConnectScreen) connectSaved() {
	s.mu.Lock()
	creds := s.saved
	s.busy = true
	s.status = "Connecting..."
	s.mu.Unlock()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), connectLimit)
		defer cancel()
		s.open(ctx, creds)
	}()
}

func (s *ConnectScreen) open(ctx context.Context, creds client.Credentials) {
	c, err := client.Connect(ctx, creds, deviceName)
	if err != nil {
		if errors.Is(err, client.ErrUnauthorized) {
			_ = client.ClearCredentials(s.dataDir)
			s.update(func() {
				s.hasSaved = false
				s.busy = false
				s.status = "This phone is no longer paired. Enter a new pairing code."
			})
			return
		}
		s.fail(err.Error())
		return
	}

	s.update(func() {
		s.busy = false
		s.status = ""
		s.ready = c
	})
}

func (s *ConnectScreen) forget() {
	_ = client.ClearCredentials(s.dataDir)
	s.update(func() {
		s.hasSaved = false
		s.status = "Forgotten. Pair again with a new code."
	})
}

func (s *ConnectScreen) Layout(gtx layout.Context) layout.Dimensions {
	pairClicked := s.pairBtn.Clicked(gtx)
	connectClicked := s.connectBtn.Clicked(gtx)
	forgetClicked := s.forgetBtn.Clicked(gtx)

	status, busy, hasSaved := s.snapshot()
	if !busy {
		switch {
		case pairClicked:
			s.pair()
		case connectClicked && hasSaved:
			s.connectSaved()
		case forgetClicked && hasSaved:
			s.forget()
		}
	}

	gap := layout.Spacer{Height: unit.Dp(10)}.Layout

	children := []layout.FlexChild{
		layout.Rigid(material.H5(s.th, "Konnect").Layout),
		layout.Rigid(gap),
		layout.Rigid(material.Body2(s.th, "Server address").Layout),
		layout.Rigid(s.editorBox(&s.server, "192.168.1.10:8080")),
		layout.Rigid(gap),
		layout.Rigid(material.Body2(s.th, "Pairing code").Layout),
		layout.Rigid(s.editorBox(&s.code, "K7MQ-X2PA")),
		layout.Rigid(gap),
		layout.Rigid(material.Button(s.th, &s.pairBtn, "Pair and connect").Layout),
	}
	if hasSaved {
		children = append(children,
			layout.Rigid(gap),
			layout.Rigid(material.Button(s.th, &s.connectBtn, "Connect to saved PC").Layout),
			layout.Rigid(gap),
			layout.Rigid(material.Button(s.th, &s.forgetBtn, "Forget this PC").Layout),
		)
	}
	children = append(children,
		layout.Rigid(gap),
		layout.Rigid(material.Body1(s.th, status).Layout),
	)

	return layout.UniformInset(unit.Dp(16)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (s *ConnectScreen) editorBox(ed *widget.Editor, hint string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		border := widget.Border{
			Color:        color.NRGBA{R: 120, G: 120, B: 120, A: 255},
			CornerRadius: unit.Dp(4),
			Width:        unit.Dp(1),
		}
		return border.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(unit.Dp(8)).Layout(gtx, material.Editor(s.th, ed, hint).Layout)
		})
	}
}
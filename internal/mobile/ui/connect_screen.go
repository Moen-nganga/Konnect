package ui

import (
	"context"
	"errors"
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
	menu    *Menu

	server     widget.Editor
	code       widget.Editor
	pairBtn    widget.Clickable
	connectBtn widget.Clickable
	forgetBtn  widget.Clickable
	scroll     widget.List

	mu       sync.Mutex
	status   string
	busy     bool
	hasSaved bool
	saved    client.Credentials
	ready    *client.Client
}

func NewConnectScreen(win *app.Window, th *material.Theme, dataDir string) *ConnectScreen {
	s := &ConnectScreen{win: win, th: th, dataDir: dataDir, menu: NewMenu(th)}
	s.server.SingleLine = true
	s.code.SingleLine = true
	s.scroll.Axis = layout.Vertical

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
	s.menu.handleBack(gtx)
	if dims, ok := s.menu.LayoutPage(gtx); ok {
		return dims
	}

	pairClicked := s.pairBtn.Clicked(gtx)
	connectClicked := s.connectBtn.Clicked(gtx)
	forgetClicked := s.forgetBtn.Clicked(gtx)

	status, busy, hasSaved := s.snapshot()
	if !busy && !s.menu.open {
		switch {
		case pairClicked:
			s.pair()
		case connectClicked && hasSaved:
			s.connectSaved()
		case forgetClicked && hasSaved:
			s.forget()
		}
	}

	size := gtx.Constraints.Max
	layout.UniformInset(unit.Dp(16)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(s.menu.Button),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return material.List(s.th, &s.scroll).Layout(gtx, 1, func(gtx layout.Context, _ int) layout.Dimensions {
					return s.content(gtx, status, hasSaved)
				})
			}),
		)
	})
	s.menu.LayoutDrawer(gtx)

	return layout.Dimensions{Size: size}
}

func (s *ConnectScreen) content(gtx layout.Context, status string, hasSaved bool) layout.Dimensions {
	title := material.H4(s.th, "Konnect")
	subtitle := material.Body1(s.th, "Control your PC from anywhere")
	subtitle.Color = colorMuted

	statusLabel := material.Body2(s.th, status)
	statusLabel.Color = colorMuted

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		gap(12),
		layout.Rigid(title.Layout),
		layout.Rigid(subtitle.Layout),
		gap(28),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return s.card(gtx, hasSaved)
		}),
		gap(16),
		layout.Rigid(statusLabel.Layout),
		gap(24),
	)
}

func (s *ConnectScreen) card(gtx layout.Context, hasSaved bool) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X

	return panel(gtx, colorSurface, colorBorder, unit.Dp(20), unit.Dp(1), func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.UniformInset(unit.Dp(20)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{
				layout.Rigid(caption(s.th, "SERVER ADDRESS")),
				gap(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return styledEditor(gtx, s.th, &s.server, "192.168.1.10:8080")
				}),
				gap(18),
				layout.Rigid(caption(s.th, "PAIRING CODE")),
				gap(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return styledEditor(gtx, s.th, &s.code, "K7MQ-X2PA")
				}),
				gap(22),
				layout.Rigid(fill(primaryButton(s.th, &s.pairBtn, "Pair and connect").Layout)),
			}
			if hasSaved {
				children = append(children,
					gap(14),
					layout.Rigid(fill(secondaryButton(s.th, &s.connectBtn, "Connect to saved PC").Layout)),
					gap(10),
					layout.Rigid(fill(secondaryButton(s.th, &s.forgetBtn, "Forget this PC").Layout)),
				)
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	})
}
package ui

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"gioui.org/app"
	"gioui.org/io/key"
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

	name       widget.Editor
	password   widget.Editor
	showPass   widget.Bool
	pairBtn    widget.Clickable
	connectBtn widget.Clickable
	forgetBtn  widget.Clickable
	scroll     widget.List

	server   string
	mu       sync.Mutex
	status   string
	busy     bool
	hasSaved bool
	saved    client.Credentials
	ready    *client.Client
}

func NewConnectScreen(win *app.Window, th *material.Theme, dataDir string) *ConnectScreen {
	s := &ConnectScreen{win: win, th: th, dataDir: dataDir, menu: NewMenu(th), server: client.LoadServer(dataDir)}
	s.menu.SetServerHandlers(s.currentServer, s.applyServer)
	s.name.SingleLine = true
	s.password.SingleLine = true
	s.password.Mask = '\u2022'
	s.password.InputHint = key.HintPassword
	s.scroll.Axis = layout.Vertical

	if creds, err := client.LoadCredentials(dataDir); err == nil {
		if creds.Server == s.server {
			s.saved = creds
			s.hasSaved = true
			s.name.SetText(creds.Name)
		} else {
			_ = client.ClearCredentials(dataDir)
		}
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

func (s *ConnectScreen) signIn() {
	name := strings.TrimSpace(s.name.Text())
	password := s.password.Text()
	if name == "" || password == "" {
		s.SetStatus("Enter your PC name and your password.")
		return
	}

	server := s.server

	s.update(func() {
		s.busy = true
		s.status = "Signing in..."
	})

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), connectLimit)
		defer cancel()

		creds, err := client.Login(ctx, server, name, password, deviceName)
		if err != nil {
			s.fail(err.Error())
			return
		}
		_ = client.SaveCredentials(s.dataDir, creds)
		s.update(func() {
			s.saved = creds
			s.hasSaved = true
			s.status = "Signed in. Connecting..."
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
				s.status = "Your sign-in has expired. Enter your PC name and password again."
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
		s.status = "Forgotten. Sign in again with your PC name and password."
	})
}

func (s *ConnectScreen) Layout(gtx layout.Context) layout.Dimensions {
	s.menu.handleBack(gtx)
	if dims, ok := s.menu.LayoutPage(gtx); ok {
		return dims
	}

	signInClicked := s.pairBtn.Clicked(gtx)
	connectClicked := s.connectBtn.Clicked(gtx)
	forgetClicked := s.forgetBtn.Clicked(gtx)

	if s.showPass.Value {
		s.password.Mask = 0
	} else {
		s.password.Mask = '\u2022'
	}

	status, busy, hasSaved := s.snapshot()
	if !busy && !s.menu.open {
		switch {
		case signInClicked:
			s.signIn()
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
		gap(6),
		layout.Rigid(caption(s.th, "Server: "+s.server)),
		gap(22),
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
				layout.Rigid(caption(s.th, "PC NAME")),
				gap(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return styledEditor(gtx, s.th, &s.name, "my-pc")
				}),
				gap(18),
				layout.Rigid(caption(s.th, "PASSWORD")),
				gap(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return styledEditor(gtx, s.th, &s.password, "Password")
				}),
				gap(10),
				layout.Rigid(material.CheckBox(s.th, &s.showPass, "Show password").Layout),
				gap(16),
				layout.Rigid(fill(primaryButton(s.th, &s.pairBtn, "Sign in").Layout)),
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

func (s *ConnectScreen) currentServer() string {
	return s.server
}

func (s *ConnectScreen) applyServer(input string) (string, error) {
	input = strings.TrimRight(strings.TrimSpace(input), "/")

	if input == "" || input == client.DefaultServer {
		input = client.DefaultServer
		if err := client.ClearServer(s.dataDir); err != nil {
			return "", err
		}
	} else {
		if err := client.ValidateServer(input); err != nil {
			return "", err
		}
		if err := client.SaveServer(s.dataDir, input); err != nil {
			return "", err
		}
	}

	if input != s.server {
		s.server = input
		_ = client.ClearCredentials(s.dataDir)
		s.update(func() {
			s.hasSaved = false
			s.status = ""
		})
	}
	return input, nil
}
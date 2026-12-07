package ui

import (
	"context"
	"errors"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/Moen-nganga/konnect/internal/mobile/client"
)

const (
	prefServer   = "server"
	prefToken    = "token"
	prefAgent    = "agent_id"
	prefDevice   = "device_id"
	deviceName   = "phone"
	connectLimit = 20 * time.Second
)

type ConnectScreen struct {
	prefs       fyne.Preferences
	onConnected func(*client.Client)
	server      *widget.Entry
	code        *widget.Entry
	status      *widget.Label
	pairBtn     *widget.Button
	connectBtn  *widget.Button
	forgetBtn   *widget.Button
	content     fyne.CanvasObject
}

func NewConnectScreen(prefs fyne.Preferences, onConnected func(*client.Client)) *ConnectScreen {
	s := &ConnectScreen{prefs: prefs, onConnected: onConnected}

	s.server = widget.NewEntry()
	s.server.SetPlaceHolder("192.168.1.10:8080")
	s.server.SetText(prefs.String(prefServer))

	s.code = widget.NewEntry()
	s.code.SetPlaceHolder("Pairing code, e.g. K7MQ-X2PA")

	s.status = widget.NewLabel("")
	s.status.Wrapping = fyne.TextWrapWord

	s.pairBtn = widget.NewButton("Pair and connect", s.pair)
	s.pairBtn.Importance = widget.HighImportance
	s.connectBtn = widget.NewButton("Connect to saved PC", s.connectSaved)
	s.forgetBtn = widget.NewButton("Forget this PC", s.forget)
	s.refreshSaved()

	title := widget.NewLabelWithStyle("Konnect", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	form := container.NewVBox(
		title,
		widget.NewLabel("Server address"),
		s.server,
		widget.NewLabel("Pairing code"),
		s.code,
		s.pairBtn,
		widget.NewSeparator(),
		s.connectBtn,
		s.forgetBtn,
		s.status,
	)
	s.content = container.NewVScroll(container.NewPadded(form))
	return s
}

func (s *ConnectScreen) Content() fyne.CanvasObject {
	return s.content
}

func (s *ConnectScreen) SetStatus(msg string) {
	s.status.SetText(msg)
}

func (s *ConnectScreen) hasSaved() bool {
	return s.prefs.String(prefToken) != "" && s.prefs.String(prefServer) != ""
}

func (s *ConnectScreen) refreshSaved() {
	if s.hasSaved() {
		s.connectBtn.Show()
		s.forgetBtn.Show()
		return
	}
	s.connectBtn.Hide()
	s.forgetBtn.Hide()
}

func (s *ConnectScreen) setBusy(busy bool) {
	if busy {
		s.pairBtn.Disable()
		s.connectBtn.Disable()
		s.forgetBtn.Disable()
		return
	}
	s.pairBtn.Enable()
	s.connectBtn.Enable()
	s.forgetBtn.Enable()
}

func (s *ConnectScreen) fail(msg string) {
	fyne.Do(func() {
		s.setBusy(false)
		s.refreshSaved()
		s.status.SetText(msg)
	})
}

func (s *ConnectScreen) save(creds client.Credentials) {
	s.prefs.SetString(prefServer, creds.Server)
	s.prefs.SetString(prefToken, creds.Token)
	s.prefs.SetString(prefAgent, creds.AgentID)
	s.prefs.SetString(prefDevice, creds.DeviceID)
}

func (s *ConnectScreen) clearSaved() {
	s.prefs.RemoveValue(prefToken)
	s.prefs.RemoveValue(prefAgent)
	s.prefs.RemoveValue(prefDevice)
}

func (s *ConnectScreen) forget() {
	s.clearSaved()
	s.refreshSaved()
	s.status.SetText("Forgotten. Pair again with a new code.")
}

func (s *ConnectScreen) pair() {
	server := strings.TrimSpace(s.server.Text)
	code := strings.TrimSpace(s.code.Text)
	if server == "" || code == "" {
		s.status.SetText("Enter the server address and the pairing code.")
		return
	}

	s.setBusy(true)
	s.status.SetText("Pairing...")

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), connectLimit)
		defer cancel()

		creds, err := client.Pair(ctx, server, code, deviceName)
		if err != nil {
			s.fail(err.Error())
			return
		}
		fyne.Do(func() {
			s.save(creds)
			s.code.SetText("")
			s.status.SetText("Paired. Connecting...")
		})
		s.open(ctx, creds)
	}()
}

func (s *ConnectScreen) connectSaved() {
	creds := client.Credentials{
		Server:   s.prefs.String(prefServer),
		Token:    s.prefs.String(prefToken),
		AgentID:  s.prefs.String(prefAgent),
		DeviceID: s.prefs.String(prefDevice),
	}
	s.setBusy(true)
	s.status.SetText("Connecting...")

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
			fyne.Do(s.clearSaved)
			s.fail("This phone is no longer paired. Enter a new pairing code.")
			return
		}
		s.fail(err.Error())
		return
	}

	fyne.Do(func() {
		s.setBusy(false)
		s.status.SetText("")
		s.onConnected(c)
	})
}
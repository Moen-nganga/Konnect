package ui

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"sync"
	"sync/atomic"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	"github.com/Moen-nganga/konnect/internal/mobile/client"
	"github.com/Moen-nganga/konnect/internal/mobile/gestures"
	"github.com/Moen-nganga/konnect/internal/protocol"
)

type RemoteScreen struct {
	client    *client.Client
	onEnd     func(reason string)
	image     *canvas.Image
	pad       *gestures.Touchpad
	keyboard  *Keyboard
	status    *widget.Label
	content   fyne.CanvasObject
	latest    atomic.Pointer[image.Image]
	scheduled atomic.Bool
	stopped   atomic.Bool
	quit      chan struct{}
	once      sync.Once
}

func NewRemoteScreen(win fyne.Window, c *client.Client, onEnd func(reason string)) *RemoteScreen {
	r := &RemoteScreen{
		client: c,
		onEnd:  onEnd,
		quit:   make(chan struct{}),
	}

	r.image = canvas.NewImageFromImage(image.NewRGBA(image.Rect(0, 0, 1, 1)))
	r.image.FillMode = canvas.ImageFillContain
	r.image.ScaleMode = canvas.ImageScaleFastest

	r.pad = gestures.New(c.Post)
	r.keyboard = NewKeyboard(win.Canvas(), c.Post)

	r.status = widget.NewLabel("")
	r.status.Truncation = fyne.TextTruncateEllipsis

	keyboardBtn := widget.NewButton("Keyboard", func() { r.keyboard.Toggle() })
	dragCheck := widget.NewCheck("Drag", func(on bool) { r.pad.SetDragMode(on) })
	endBtn := widget.NewButton("End session", func() { go r.client.End() })

	toolbar := container.NewHBox(keyboardBtn, dragCheck, layout.NewSpacer(), r.status, endBtn)
	stack := container.NewStack(canvas.NewRectangle(color.Black), r.image, r.pad)

	r.content = container.NewBorder(toolbar, r.keyboard.Bar(), nil, nil, stack)
	return r
}

func (r *RemoteScreen) Content() fyne.CanvasObject {
	return r.content
}

func (r *RemoteScreen) Start() {
	go r.frameLoop()
	go r.watch()
}

func (r *RemoteScreen) frameLoop() {
	frames := r.client.Frames()
	notices := r.client.Notices()
	done := r.client.Done()

	for {
		select {
		case <-done:
			return
		case <-r.quit:
			return
		case frame := <-frames:
			r.handleFrame(frame)
		case msg := <-notices:
			fyne.Do(func() { r.status.SetText(msg) })
		}
	}
}

func (r *RemoteScreen) handleFrame(frame protocol.Frame) {
	if frame.Format != protocol.FrameJPEG {
		return
	}
	img, err := jpeg.Decode(bytes.NewReader(frame.Data))
	if err != nil {
		return
	}
	r.showFrame(img)
}

func (r *RemoteScreen) showFrame(img image.Image) {
	r.latest.Store(&img)
	if !r.scheduled.CompareAndSwap(false, true) {
		return
	}
	fyne.Do(func() {
		r.scheduled.Store(false)
		if r.stopped.Load() {
			return
		}
		if p := r.latest.Load(); p != nil {
			r.image.Image = *p
			r.image.Refresh()
		}
	})
}

func (r *RemoteScreen) watch() {
	select {
	case <-r.client.Done():
	case <-r.quit:
		return
	}

	reason := "Session ended."
	if err := r.client.Err(); err != nil && !errors.Is(err, client.ErrEnded) {
		reason = "Disconnected: " + err.Error()
	}
	r.finish(reason)
}

func (r *RemoteScreen) finish(reason string) {
	r.once.Do(func() {
		r.stopped.Store(true)
		close(r.quit)
		r.pad.Close()
		fyne.Do(func() {
			r.keyboard.Hide()
			r.onEnd(reason)
		})
	})
}
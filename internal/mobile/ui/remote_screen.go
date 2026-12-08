package ui

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"math"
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

const (
	minZoom    = 1.0
	maxZoom    = 6.0
	buttonZoom = 1.25
	cursorW    = 14
	cursorH    = 22
)

type viewport struct {
	image  *canvas.Image
	cursor *canvas.Image
	zoom   float64
	cx     float64
	cy     float64
	aspect float64
}

func newViewport() *viewport {
	img := canvas.NewImageFromImage(image.NewRGBA(image.Rect(0, 0, 1, 1)))
	img.FillMode = canvas.ImageFillStretch
	img.ScaleMode = canvas.ImageScaleFastest

	cur := canvas.NewImageFromImage(arrowImage())
	cur.FillMode = canvas.ImageFillStretch
	cur.ScaleMode = canvas.ImageScaleSmooth
	cur.Hide()

	return &viewport{image: img, cursor: cur, zoom: minZoom, cx: 0.5, cy: 0.5, aspect: 16.0 / 9.0}
}

func (v *viewport) Layout(_ []fyne.CanvasObject, size fyne.Size) {
	viewW, viewH := float64(size.Width), float64(size.Height)
	if viewW <= 0 || viewH <= 0 {
		return
	}

	boxW, boxH := viewW*v.zoom, viewH*v.zoom
	picW, picH := fitAspect(boxW, boxH, v.aspect)
	picX, picY := (boxW-picW)/2, (boxH-picH)/2

	curX := picX + v.cx*picW
	curY := picY + v.cy*picH

	offX := clampRange(viewW/2-curX, viewW-boxW, 0)
	offY := clampRange(viewH/2-curY, viewH-boxH, 0)

	v.image.Move(fyne.NewPos(float32(picX+offX), float32(picY+offY)))
	v.image.Resize(fyne.NewSize(float32(picW), float32(picH)))
	v.cursor.Move(fyne.NewPos(float32(curX+offX), float32(curY+offY)))
	v.cursor.Resize(fyne.NewSize(cursorW, cursorH))
}

func (v *viewport) MinSize(_ []fyne.CanvasObject) fyne.Size {
	return fyne.NewSize(100, 100)
}

type RemoteScreen struct {
	client          *client.Client
	onEnd           func(reason string)
	vp              *viewport
	view            *fyne.Container
	pad             *gestures.Touchpad
	keyboard        *Keyboard
	status          *widget.Label
	content         fyne.CanvasObject
	latestFrame     atomic.Pointer[image.Image]
	frameScheduled  atomic.Bool
	latestCursor    atomic.Pointer[protocol.CursorPosition]
	cursorScheduled atomic.Bool
	stopped         atomic.Bool
	quit            chan struct{}
	once            sync.Once
}

func NewRemoteScreen(win fyne.Window, c *client.Client, onEnd func(reason string)) *RemoteScreen {
	r := &RemoteScreen{
		client: c,
		onEnd:  onEnd,
		quit:   make(chan struct{}),
		vp:     newViewport(),
	}
	r.view = container.New(r.vp, r.vp.image, r.vp.cursor)

	r.pad = gestures.New(c.Post)
	r.pad.SetZoomHandler(r.zoomBy)
	r.keyboard = NewKeyboard(win.Canvas(), c.Post)

	r.status = widget.NewLabel("")
	r.status.Truncation = fyne.TextTruncateEllipsis

	keyboardBtn := widget.NewButton("Keyboard", func() { r.keyboard.Toggle() })
	dragCheck := widget.NewCheck("Drag", func(on bool) { r.pad.SetDragMode(on) })
	zoomOut := widget.NewButton("-", func() { r.zoomBy(1 / buttonZoom) })
	zoomIn := widget.NewButton("+", func() { r.zoomBy(buttonZoom) })
	endBtn := widget.NewButton("End", func() { go r.client.End() })

	toolbar := container.NewHBox(keyboardBtn, dragCheck, zoomOut, zoomIn, layout.NewSpacer(), r.status, endBtn)
	stack := container.NewStack(canvas.NewRectangle(color.Black), r.view, r.pad)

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

func (r *RemoteScreen) zoomBy(factor float64) {
	r.vp.zoom = clampRange(r.vp.zoom*factor, minZoom, maxZoom)
	r.relayout()
}

func (r *RemoteScreen) relayout() {
	r.vp.Layout(nil, r.view.Size())
}

func (r *RemoteScreen) frameLoop() {
	frames := r.client.Frames()
	cursors := r.client.Cursors()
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
		case pos := <-cursors:
			r.showCursor(pos)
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
	r.latestFrame.Store(&img)
	if !r.frameScheduled.CompareAndSwap(false, true) {
		return
	}
	fyne.Do(func() {
		r.frameScheduled.Store(false)
		if r.stopped.Load() {
			return
		}
		p := r.latestFrame.Load()
		if p == nil {
			return
		}
		bounds := (*p).Bounds()
		if bounds.Dy() > 0 {
			aspect := float64(bounds.Dx()) / float64(bounds.Dy())
			if aspect != r.vp.aspect {
				r.vp.aspect = aspect
				r.relayout()
			}
		}
		r.vp.image.Image = *p
		r.vp.image.Refresh()
	})
}

func (r *RemoteScreen) showCursor(pos protocol.CursorPosition) {
	r.latestCursor.Store(&pos)
	if !r.cursorScheduled.CompareAndSwap(false, true) {
		return
	}
	fyne.Do(func() {
		r.cursorScheduled.Store(false)
		if r.stopped.Load() {
			return
		}
		p := r.latestCursor.Load()
		if p == nil {
			return
		}
		r.vp.cx, r.vp.cy = p.X, p.Y
		if !r.vp.cursor.Visible() {
			r.vp.cursor.Show()
		}
		r.relayout()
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

func fitAspect(boxW, boxH, aspect float64) (float64, float64) {
	if aspect <= 0 || boxH <= 0 {
		return boxW, boxH
	}
	if boxW/boxH > aspect {
		return boxH * aspect, boxH
	}
	return boxW, boxW / aspect
}

func clampRange(v, lo, hi float64) float64 {
	if lo > hi {
		lo, hi = hi, lo
	}
	return math.Max(lo, math.Min(hi, v))
}

func arrowImage() image.Image {
	const scale = 3
	points := [][2]float64{{0, 0}, {0, 16}, {4, 12}, {7, 18}, {9, 17}, {6, 11}, {11, 11}}
	w, h := 12*scale, 19*scale
	img := image.NewNRGBA(image.Rect(0, 0, w, h))

	inside := func(x, y int) bool {
		if x < 0 || y < 0 || x >= w || y >= h {
			return false
		}
		return pointInPolygon((float64(x)+0.5)/scale, (float64(y)+0.5)/scale, points)
	}

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if !inside(x, y) {
				continue
			}
			edge := !inside(x-2, y) || !inside(x+2, y) || !inside(x, y-2) || !inside(x, y+2)
			if edge {
				img.SetNRGBA(x, y, color.NRGBA{A: 255})
			} else {
				img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
			}
		}
	}
	return img
}

func pointInPolygon(x, y float64, poly [][2]float64) bool {
	in := false
	j := len(poly) - 1
	for i := range poly {
		xi, yi := poly[i][0], poly[i][1]
		xj, yj := poly[j][0], poly[j][1]
		if (yi > y) != (yj > y) && x < (xj-xi)*(y-yi)/(yj-yi)+xi {
			in = !in
		}
		j = i
	}
	return in
}
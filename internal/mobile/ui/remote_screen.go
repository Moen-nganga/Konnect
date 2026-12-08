package ui

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"sync"

	"gioui.org/app"
	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/Moen-nganga/konnect/internal/mobile/client"
	"github.com/Moen-nganga/konnect/internal/mobile/gestures"
	"github.com/Moen-nganga/konnect/internal/protocol"
)

const (
	maxZoom       = 6.0
	slopDp        = 10
	wheelZoomRate = 0.002
)

type RemoteScreen struct {
	win    *app.Window
	th     *material.Theme
	client *client.Client

	keyboard    *Keyboard
	keyboardBtn widget.Clickable
	endBtn      widget.Clickable
	touchTag    int
	rec         *gestures.Recognizer

	mu        sync.Mutex
	pending   image.Image
	notice    string
	ended     bool
	endReason string

	imgOp  paint.ImageOp
	imgW   int
	imgH   int
	hasImg bool

	zoom     float32
	ox       float32
	oy       float32
	areaW    float32
	areaH    float32
	dragging bool
}

func NewRemoteScreen(win *app.Window, th *material.Theme, c *client.Client) *RemoteScreen {
	r := &RemoteScreen{
		win:    win,
		th:     th,
		client: c,
		zoom:   1,
	}
	r.keyboard = NewKeyboard(th, c.Post)
	return r
}

func (r *RemoteScreen) Start() {
	go r.pump()
	go r.watch()
}

func (r *RemoteScreen) Close() {
	go r.client.End()
}

func (r *RemoteScreen) Ended() (string, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.endReason, r.ended
}

func (r *RemoteScreen) pump() {
	frames := r.client.Frames()
	notices := r.client.Notices()
	done := r.client.Done()

	for {
		select {
		case <-done:
			return
		case frame := <-frames:
			if frame.Format != protocol.FrameJPEG {
				continue
			}
			img, err := jpeg.Decode(bytes.NewReader(frame.Data))
			if err != nil {
				continue
			}
			r.mu.Lock()
			r.pending = img
			r.mu.Unlock()
			r.win.Invalidate()
		case msg := <-notices:
			r.mu.Lock()
			r.notice = msg
			r.mu.Unlock()
			r.win.Invalidate()
		}
	}
}

func (r *RemoteScreen) watch() {
	<-r.client.Done()

	reason := "Session ended."
	if err := r.client.Err(); err != nil && !errors.Is(err, client.ErrEnded) {
		reason = "Disconnected: " + err.Error()
	}

	r.mu.Lock()
	r.ended = true
	r.endReason = reason
	r.mu.Unlock()
	r.win.Invalidate()
}

func (r *RemoteScreen) Layout(gtx layout.Context) layout.Dimensions {
	if r.rec == nil {
		r.rec = gestures.New(r, float32(gtx.Dp(unit.Dp(slopDp))))
	}
	if r.keyboardBtn.Clicked(gtx) {
		r.keyboard.Toggle(gtx)
		r.rec.Reset()
	}
	if r.endBtn.Clicked(gtx) {
		go r.client.End()
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(r.layoutToolbar),
		layout.Flexed(1, r.layoutTouch),
		layout.Rigid(r.keyboard.Layout),
	)
}

func (r *RemoteScreen) layoutToolbar(gtx layout.Context) layout.Dimensions {
	r.mu.Lock()
	notice := r.notice
	r.mu.Unlock()

	return layout.UniformInset(unit.Dp(4)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(material.Button(r.th, &r.keyboardBtn, "Keyboard").Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: unit.Dp(8), Right: unit.Dp(8)}.Layout(gtx, material.Body2(r.th, notice).Layout)
			}),
			layout.Rigid(material.Button(r.th, &r.endBtn, "End").Layout),
		)
	})
}

func (r *RemoteScreen) layoutTouch(gtx layout.Context) layout.Dimensions {
	size := gtx.Constraints.Max
	r.areaW, r.areaH = float32(size.X), float32(size.Y)

	area := clip.Rect{Max: size}.Push(gtx.Ops)
	paint.Fill(gtx.Ops, color.NRGBA{A: 255})
	event.Op(gtx.Ops, &r.touchTag)

	r.handlePointers(gtx)
	r.uploadFrame()
	r.clampView()
	r.drawFrame(gtx)
	area.Pop()

	return layout.Dimensions{Size: size}
}

func (r *RemoteScreen) handlePointers(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target:  &r.touchTag,
			Kinds:   pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel | pointer.Scroll,
			ScrollY: pointer.ScrollRange{Min: -1000, Max: 1000},
		})
		if !ok {
			return
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		r.dispatch(pe)
	}
}

func (r *RemoteScreen) dispatch(pe pointer.Event) {
	ge := gestures.Event{
		ID: int(pe.PointerID),
		X:  pe.Position.X,
		Y:  pe.Position.Y,
		At: pe.Time,
	}

	switch pe.Kind {
	case pointer.Press:
		ge.Kind = gestures.Press
		r.rec.Process(ge)
	case pointer.Drag:
		ge.Kind = gestures.Move
		r.rec.Process(ge)
	case pointer.Release:
		ge.Kind = gestures.Release
		r.rec.Process(ge)
	case pointer.Cancel:
		ge.Kind = gestures.Cancel
		r.rec.Process(ge)
	case pointer.Scroll:
		if pe.Modifiers.Contain(key.ModCtrl) {
			factor := float32(math.Exp(float64(-pe.Scroll.Y) * wheelZoomRate))
			r.Zoom(pe.Position.X, pe.Position.Y, factor)
			return
		}
		r.Scroll(pe.Position.X, pe.Position.Y, 0, -pe.Scroll.Y)
	}
}

func (r *RemoteScreen) uploadFrame() {
	r.mu.Lock()
	img := r.pending
	r.pending = nil
	r.mu.Unlock()

	if img == nil {
		return
	}
	bounds := img.Bounds()
	if bounds.Dx() == 0 || bounds.Dy() == 0 {
		return
	}
	r.imgOp = paint.NewImageOp(img)
	r.imgW, r.imgH = bounds.Dx(), bounds.Dy()
	r.hasImg = true
}

func (r *RemoteScreen) drawFrame(gtx layout.Context) {
	if !r.hasImg {
		return
	}
	s := r.scale()
	aff := f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(s, s)).Offset(f32.Pt(r.ox, r.oy))

	transform := op.Affine(aff).Push(gtx.Ops)
	frame := clip.Rect{Max: image.Pt(r.imgW, r.imgH)}.Push(gtx.Ops)
	r.imgOp.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	frame.Pop()
	transform.Pop()
}

func (r *RemoteScreen) scale() float32 {
	if !r.hasImg || r.imgW == 0 || r.imgH == 0 {
		return 1
	}
	fit := min(r.areaW/float32(r.imgW), r.areaH/float32(r.imgH))
	return fit * r.zoom
}

func (r *RemoteScreen) clampView() {
	if !r.hasImg {
		return
	}
	s := r.scale()
	r.ox = clampAxis(r.ox, float32(r.imgW)*s, r.areaW)
	r.oy = clampAxis(r.oy, float32(r.imgH)*s, r.areaH)
}

func clampAxis(offset, content, view float32) float32 {
	if content <= view {
		return (view - content) / 2
	}
	return max(view-content, min(0, offset))
}

func (r *RemoteScreen) fraction(x, y float32, clampToEdge bool) (float64, float64, bool) {
	if !r.hasImg {
		return 0, 0, false
	}
	s := r.scale()
	fx := (x - r.ox) / (float32(r.imgW) * s)
	fy := (y - r.oy) / (float32(r.imgH) * s)

	if clampToEdge {
		return float64(min(max(fx, 0), 1)), float64(min(max(fy, 0), 1)), true
	}
	if fx < 0 || fx > 1 || fy < 0 || fy > 1 {
		return 0, 0, false
	}
	return float64(fx), float64(fy), true
}

func (r *RemoteScreen) Tap(x, y float32, right bool) {
	fx, fy, ok := r.fraction(x, y, false)
	if !ok {
		return
	}
	button := protocol.TouchLeft
	if right {
		button = protocol.TouchRight
	}
	r.client.Post(protocol.TypeTouchTap, protocol.TouchTap{X: fx, Y: fy, Button: button})
}

func (r *RemoteScreen) DragStart(x, y float32) {
	fx, fy, ok := r.fraction(x, y, true)
	if !ok {
		return
	}
	r.dragging = true
	r.client.Post(protocol.TypeTouchDrag, protocol.TouchDrag{Phase: protocol.PhaseStart, X: fx, Y: fy})
}

func (r *RemoteScreen) DragMove(x, y float32) {
	if !r.dragging {
		return
	}
	fx, fy, ok := r.fraction(x, y, true)
	if !ok {
		return
	}
	r.client.Post(protocol.TypeTouchDrag, protocol.TouchDrag{Phase: protocol.PhaseMove, X: fx, Y: fy})
}

func (r *RemoteScreen) DragEnd(x, y float32) {
	if !r.dragging {
		return
	}
	r.dragging = false
	fx, fy, ok := r.fraction(x, y, true)
	if !ok {
		return
	}
	r.client.Post(protocol.TypeTouchDrag, protocol.TouchDrag{Phase: protocol.PhaseEnd, X: fx, Y: fy})
}

func (r *RemoteScreen) Scroll(x, y, dx, dy float32) {
	fx, fy, ok := r.fraction(x, y, true)
	if !ok {
		return
	}
	s := r.scale()
	w, h := float32(r.imgW)*s, float32(r.imgH)*s
	if w <= 0 || h <= 0 {
		return
	}
	r.client.Post(protocol.TypeTouchScroll, protocol.TouchScroll{
		X:  fx,
		Y:  fy,
		DX: clampDelta(float64(dx / w)),
		DY: clampDelta(float64(dy / h)),
	})
}

func (r *RemoteScreen) Zoom(cx, cy, factor float32) {
	newZoom := min(max(r.zoom*factor, 1), maxZoom)
	f := newZoom / r.zoom
	r.zoom = newZoom
	r.ox = cx - (cx-r.ox)*f
	r.oy = cy - (cy-r.oy)*f
	r.clampView()
}

func (r *RemoteScreen) Pan(dx, dy float32) {
	r.ox += dx
	r.oy += dy
	r.clampView()
}

func clampDelta(v float64) float64 {
	return math.Max(-1, math.Min(1, v))
}
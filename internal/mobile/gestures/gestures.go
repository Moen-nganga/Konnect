package gestures

import (
	"image/color"
	"math"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/widget"

	"github.com/Moen-nganga/konnect/internal/protocol"
)

type Emit func(t protocol.MessageType, payload any)

type zone int

const (
	zoneMove zone = iota
	zoneScroll
)

const (
	flushInterval         = 25 * time.Millisecond
	stripWidth    float32 = 56
	minPadSize    float32 = 120
	wheelDivisor          = 400.0
)

type Touchpad struct {
	widget.BaseWidget
	emit      Emit
	stop      chan struct{}
	closeOnce sync.Once

	mu         sync.Mutex
	dragMode   bool
	dragging   bool
	dragActive bool
	zone       zone
	moveDX     float64
	moveDY     float64
	scrollDX   float64
	scrollDY   float64
}

func New(emit Emit) *Touchpad {
	t := &Touchpad{
		emit: emit,
		stop: make(chan struct{}),
	}
	t.ExtendBaseWidget(t)
	go t.loop()
	return t
}

func (t *Touchpad) Close() {
	t.closeOnce.Do(func() { close(t.stop) })
}

func (t *Touchpad) SetDragMode(on bool) {
	t.mu.Lock()
	t.dragMode = on
	t.mu.Unlock()
}

func (t *Touchpad) Tapped(*fyne.PointEvent) {
	t.emit(protocol.TypeTap, protocol.Tap{Fingers: 1, Count: 1})
}

func (t *Touchpad) TappedSecondary(*fyne.PointEvent) {
	t.emit(protocol.TypeTap, protocol.Tap{Fingers: 2, Count: 1})
}

func (t *Touchpad) Dragged(ev *fyne.DragEvent) {
	width := float64(t.Size().Width)
	if width <= 0 {
		return
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	if !t.dragging {
		t.dragging = true
		t.zone = zoneMove
		if ev.Position.X >= t.Size().Width-stripWidth {
			t.zone = zoneScroll
		}
		if t.zone == zoneMove && t.dragMode {
			t.dragActive = true
			t.emit(protocol.TypeDrag, protocol.Drag{Phase: protocol.PhaseStart})
		}
	}

	dx := float64(ev.Dragged.DX) / width
	dy := float64(ev.Dragged.DY) / width

	if t.zone == zoneScroll {
		t.scrollDY += dy
		return
	}
	t.moveDX += dx
	t.moveDY += dy
}

func (t *Touchpad) DragEnd() {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.flushLocked()
	if t.dragActive {
		t.emit(protocol.TypeDrag, protocol.Drag{Phase: protocol.PhaseEnd})
		t.dragActive = false
	}
	t.dragging = false
}

func (t *Touchpad) Scrolled(ev *fyne.ScrollEvent) {
	dx := clamp(float64(ev.Scrolled.DX) / wheelDivisor)
	dy := clamp(float64(ev.Scrolled.DY) / wheelDivisor)
	if dx == 0 && dy == 0 {
		return
	}
	t.emit(protocol.TypeScroll, protocol.Scroll{DX: dx, DY: dy})
}

func (t *Touchpad) loop() {
	ticker := time.NewTicker(flushInterval)
	defer ticker.Stop()
	for {
		select {
		case <-t.stop:
			return
		case <-ticker.C:
			t.mu.Lock()
			t.flushLocked()
			t.mu.Unlock()
		}
	}
}

func (t *Touchpad) flushLocked() {
	if t.moveDX != 0 || t.moveDY != 0 {
		dx, dy := clamp(t.moveDX), clamp(t.moveDY)
		t.moveDX, t.moveDY = 0, 0
		if t.dragActive {
			t.emit(protocol.TypeDrag, protocol.Drag{Phase: protocol.PhaseMove, DX: dx, DY: dy})
		} else {
			t.emit(protocol.TypePointerMove, protocol.PointerMove{DX: dx, DY: dy})
		}
	}
	if t.scrollDX != 0 || t.scrollDY != 0 {
		dx, dy := clamp(t.scrollDX), clamp(t.scrollDY)
		t.scrollDX, t.scrollDY = 0, 0
		t.emit(protocol.TypeScroll, protocol.Scroll{DX: dx, DY: dy})
	}
}

func (t *Touchpad) CreateRenderer() fyne.WidgetRenderer {
	strip := canvas.NewRectangle(color.NRGBA{R: 255, G: 255, B: 255, A: 28})
	return &renderer{strip: strip}
}

type renderer struct {
	strip *canvas.Rectangle
}

func (r *renderer) Layout(size fyne.Size) {
	r.strip.Move(fyne.NewPos(size.Width-stripWidth, 0))
	r.strip.Resize(fyne.NewSize(stripWidth, size.Height))
}

func (r *renderer) MinSize() fyne.Size {
	return fyne.NewSize(minPadSize, minPadSize)
}

func (r *renderer) Refresh() {
	r.strip.Refresh()
}

func (r *renderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.strip}
}

func (r *renderer) Destroy() {}

func clamp(v float64) float64 {
	return math.Max(-1, math.Min(1, v))
}
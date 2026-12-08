package gestures

import (
	"math"
	"time"
)

const (
	longPress       = 450 * time.Millisecond
	doubleTapWindow = 350 * time.Millisecond
	twoFingerTapMax = 300 * time.Millisecond
)

type Kind int

const (
	Press Kind = iota
	Move
	Release
	Cancel
)

type Event struct {
	ID   int
	Kind Kind
	X    float32
	Y    float32
	At   time.Duration
}

type Handler interface {
	Tap(x, y float32, right bool)
	DragStart(x, y float32)
	DragMove(x, y float32)
	DragEnd(x, y float32)
	Scroll(x, y, dx, dy float32)
	Zoom(cx, cy, factor float32)
	Pan(dx, dy float32)
}

type mode int

const (
	modeIdle mode = iota
	modePending
	modeScroll
	modeDrag
	modeMulti
)

type point struct {
	x float32
	y float32
}

type multiState struct {
	ids       [2]int
	dist      float32
	mid       point
	startDist float32
	startMid  point
	startAt   time.Duration
	moved     bool
}

type Recognizer struct {
	handler  Handler
	slop     float32
	mode     mode
	pointers map[int]point
	primary  int
	start    point
	last     point
	startAt  time.Duration
	tapAt    time.Duration
	tapPos   point
	hasTap   bool
	multi    multiState
}

func New(handler Handler, slop float32) *Recognizer {
	return &Recognizer{
		handler:  handler,
		slop:     slop,
		pointers: make(map[int]point),
	}
}

func (r *Recognizer) Reset() {
	if r.mode == modeDrag {
		r.handler.DragEnd(r.last.x, r.last.y)
	}
	r.mode = modeIdle
	clear(r.pointers)
}

func (r *Recognizer) Process(e Event) {
	switch e.Kind {
	case Press:
		r.press(e)
	case Move:
		r.move(e)
	case Release, Cancel:
		r.release(e)
	}
}

func (r *Recognizer) press(e Event) {
	r.pointers[e.ID] = point{e.X, e.Y}
	switch len(r.pointers) {
	case 1:
		r.mode = modePending
		r.primary = e.ID
		r.start = point{e.X, e.Y}
		r.last = r.start
		r.startAt = e.At
	case 2:
		r.beginMulti(e.At)
	}
}

func (r *Recognizer) beginMulti(at time.Duration) {
	if r.mode == modeDrag {
		r.handler.DragEnd(r.last.x, r.last.y)
	}
	r.mode = modeMulti

	i := 0
	for id := range r.pointers {
		if i < 2 {
			r.multi.ids[i] = id
			i++
		}
	}
	p0 := r.pointers[r.multi.ids[0]]
	p1 := r.pointers[r.multi.ids[1]]
	r.multi.dist = distance(p0, p1)
	r.multi.mid = midpoint(p0, p1)
	r.multi.startDist = r.multi.dist
	r.multi.startMid = r.multi.mid
	r.multi.startAt = at
	r.multi.moved = false
}

func (r *Recognizer) move(e Event) {
	if _, ok := r.pointers[e.ID]; !ok {
		return
	}
	p := point{e.X, e.Y}
	r.pointers[e.ID] = p

	switch r.mode {
	case modePending:
		if e.ID != r.primary || distance(r.start, p) <= r.slop {
			return
		}
		if e.At-r.startAt >= longPress {
			r.mode = modeDrag
			r.handler.DragStart(r.start.x, r.start.y)
			r.handler.DragMove(p.x, p.y)
		} else {
			r.mode = modeScroll
			r.handler.Scroll(p.x, p.y, p.x-r.start.x, p.y-r.start.y)
		}
		r.last = p
	case modeScroll:
		if e.ID != r.primary {
			return
		}
		r.handler.Scroll(p.x, p.y, p.x-r.last.x, p.y-r.last.y)
		r.last = p
	case modeDrag:
		if e.ID != r.primary {
			return
		}
		r.handler.DragMove(p.x, p.y)
		r.last = p
	case modeMulti:
		r.updateMulti()
	}
}

func (r *Recognizer) updateMulti() {
	p0, ok0 := r.pointers[r.multi.ids[0]]
	p1, ok1 := r.pointers[r.multi.ids[1]]
	if !ok0 || !ok1 {
		return
	}

	dist := distance(p0, p1)
	mid := midpoint(p0, p1)

	if dist > 0 && r.multi.dist > 0 && dist != r.multi.dist {
		r.handler.Zoom(mid.x, mid.y, dist/r.multi.dist)
	}
	if mid.x != r.multi.mid.x || mid.y != r.multi.mid.y {
		r.handler.Pan(mid.x-r.multi.mid.x, mid.y-r.multi.mid.y)
	}

	if absf(dist-r.multi.startDist) > r.slop || distance(mid, r.multi.startMid) > r.slop {
		r.multi.moved = true
	}
	r.multi.dist = dist
	r.multi.mid = mid
}

func (r *Recognizer) release(e Event) {
	p, ok := r.pointers[e.ID]
	if !ok {
		return
	}
	delete(r.pointers, e.ID)
	cancelled := e.Kind == Cancel

	switch r.mode {
	case modePending:
		if e.ID == r.primary && !cancelled {
			r.finishTap(p, e.At)
		}
	case modeDrag:
		if e.ID == r.primary {
			r.handler.DragEnd(p.x, p.y)
		}
	case modeMulti:
		if len(r.pointers) == 0 && !cancelled && !r.multi.moved && e.At-r.multi.startAt < twoFingerTapMax {
			r.handler.Tap(r.multi.startMid.x, r.multi.startMid.y, true)
		}
	}

	if len(r.pointers) == 0 {
		r.mode = modeIdle
	}
}

func (r *Recognizer) finishTap(p point, at time.Duration) {
	right := at-r.startAt >= longPress
	x, y := p.x, p.y

	if right {
		r.hasTap = false
	} else {
		if r.hasTap && at-r.tapAt <= doubleTapWindow && distance(r.tapPos, p) <= r.slop*2 {
			x, y = r.tapPos.x, r.tapPos.y
		}
		r.tapAt = at
		r.tapPos = point{x, y}
		r.hasTap = true
	}
	r.handler.Tap(x, y, right)
}

func distance(a, b point) float32 {
	return float32(math.Hypot(float64(a.x-b.x), float64(a.y-b.y)))
}

func midpoint(a, b point) point {
	return point{(a.x + b.x) / 2, (a.y + b.y) / 2}
}

func absf(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
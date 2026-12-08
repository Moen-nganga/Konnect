package input

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"

	"github.com/go-vgo/robotgo"

	"github.com/Moen-nganga/konnect/internal/protocol"
)

const (
	DefaultSensitivity  = 1.5
	DefaultAcceleration = 0.6
	DefaultScrollSpeed  = 15.0
	DefaultPinchSpeed   = 20.0
	accelerationCap     = 40.0
)

var (
	ErrNotInputMessage = errors.New("input: not an input message")
	ErrKeyboardBusy    = errors.New("input: keyboard queue is full")
)

const keyQueueSize = 1024

type Config struct {
	Sensitivity   float64
	Acceleration  float64
	ScrollSpeed   float64
	PinchSpeed    float64
	NaturalScroll bool
}

func (c Config) withDefaults() Config {
	if c.Sensitivity <= 0 {
		c.Sensitivity = DefaultSensitivity
	}
	if c.Acceleration <= 0 {
		c.Acceleration = DefaultAcceleration
	}
	if c.ScrollSpeed <= 0 {
		c.ScrollSpeed = DefaultScrollSpeed
	}
	if c.PinchSpeed <= 0 {
		c.PinchSpeed = DefaultPinchSpeed
	}
	return c
}

type Injector struct {
	cfg        Config
	mu         sync.Mutex
	screenW    int
	screenH    int
	moveRemX   float64
	moveRemY   float64
	scrollRemX float64
	scrollRemY float64
	pinchRem   float64
	lastScale  float64
	dragging   bool
	held       map[string][]interface{}
	kmu        sync.Mutex
	keys       chan keyJob
}

func New(cfg Config) *Injector {
	i := &Injector{
		cfg:  cfg.withDefaults(),
		held: make(map[string][]interface{}),
		keys: make(chan keyJob, keyQueueSize),
	}
	robotgo.MouseSleep = 0
	robotgo.KeySleep = 0
	i.Refresh()
	go i.keyLoop()
	return i
}

func (i *Injector) Refresh() {
	w, h := robotgo.GetScreenSize()
	i.mu.Lock()
	i.screenW = w
	i.screenH = h
	i.mu.Unlock()
}

func (i *Injector) Handle(env protocol.Envelope) error {
	switch env.Type {
	case protocol.TypeKey:
		var k protocol.Key
		if err := env.Decode(&k); err != nil {
			return err
		}
		return i.enqueue(keyJob{key: &k})
	case protocol.TypeText:
		var t protocol.Text
		if err := env.Decode(&t); err != nil {
			return err
		}
		return i.enqueue(keyJob{text: t.Text})
	}
	return i.handlePointer(env)
}

func (i *Injector) handlePointer(env protocol.Envelope) error {
	i.mu.Lock()
	defer i.mu.Unlock()

	switch env.Type {
	case protocol.TypePointerMove:
		var m protocol.PointerMove
		if err := env.Decode(&m); err != nil {
			return err
		}
		i.move(m.DX, m.DY)
		return nil
	case protocol.TypeTap:
		var t protocol.Tap
		if err := env.Decode(&t); err != nil {
			return err
		}
		i.tap(t)
		return nil
	case protocol.TypeDrag:
		var d protocol.Drag
		if err := env.Decode(&d); err != nil {
			return err
		}
		return i.drag(d)
	case protocol.TypeScroll:
		var s protocol.Scroll
		if err := env.Decode(&s); err != nil {
			return err
		}
		i.scroll(s.DX, s.DY)
		return nil
	case protocol.TypePinch:
		var p protocol.Pinch
		if err := env.Decode(&p); err != nil {
			return err
		}
		return i.pinch(p)
	case protocol.TypeSwipe:
		var s protocol.Swipe
		if err := env.Decode(&s); err != nil {
			return err
		}
		return i.swipe(s)
	case protocol.TypeTouchTap:
		var t protocol.TouchTap
		if err := env.Decode(&t); err != nil {
			return err
		}
		i.touchTap(t)
		return nil
	case protocol.TypeTouchDrag:
		var d protocol.TouchDrag
		if err := env.Decode(&d); err != nil {
			return err
		}
		return i.touchDrag(d)
	case protocol.TypeTouchScroll:
		var s protocol.TouchScroll
		if err := env.Decode(&s); err != nil {
			return err
		}
		i.moveTo(s.X, s.Y)
		i.scroll(s.DX, s.DY)
		return nil
	default:
		return ErrNotInputMessage
	}
}

func (i *Injector) Release() error {
	i.mu.Lock()
	defer i.mu.Unlock()

	var errs []error
	if i.dragging {
		if err := robotgo.Toggle("left", "up"); err != nil {
			errs = append(errs, err)
		}
		i.dragging = false
	}
drain:
	for {
		select {
		case <-i.keys:
		default:
			break drain
		}
	}
	i.kmu.Lock()
	for name, mods := range i.held {
		args := append([]interface{}{"up"}, mods...)
		if err := robotgo.KeyToggle(name, args...); err != nil {
			errs = append(errs, err)
		}
		delete(i.held, name)
	}
	i.kmu.Unlock()
	i.moveRemX, i.moveRemY = 0, 0
	i.scrollRemX, i.scrollRemY = 0, 0
	i.pinchRem, i.lastScale = 0, 0
	return errors.Join(errs...)
}

func (i *Injector) move(dx, dy float64) {
	base := float64(i.screenW) * i.cfg.Sensitivity
	px := dx * base
	py := dy * base

	speed := math.Hypot(px, py)
	gain := 1 + i.cfg.Acceleration*math.Min(speed, accelerationCap)/accelerationCap
	px *= gain
	py *= gain

	ix := take(&i.moveRemX, px)
	iy := take(&i.moveRemY, py)
	if ix != 0 || iy != 0 {
		robotgo.MoveRelative(ix, iy)
	}
}

func (i *Injector) tap(t protocol.Tap) {
	button := "left"
	switch t.Fingers {
	case 2:
		button = "right"
	case 3:
		button = "center"
	}
	robotgo.Click(button, t.Count == 2)
}

func (i *Injector) drag(d protocol.Drag) error {
	switch d.Phase {
	case protocol.PhaseStart:
		if i.dragging {
			return nil
		}
		if err := robotgo.Toggle("left", "down"); err != nil {
			return err
		}
		i.dragging = true
	case protocol.PhaseMove:
		if i.dragging {
			i.move(d.DX, d.DY)
		}
	case protocol.PhaseEnd:
		if !i.dragging {
			return nil
		}
		i.dragging = false
		return robotgo.Toggle("left", "up")
	}
	return nil
}

func (i *Injector) scroll(dx, dy float64) {
	if i.cfg.NaturalScroll {
		dx, dy = -dx, -dy
	}
	sx := take(&i.scrollRemX, dx*i.cfg.ScrollSpeed)
	sy := take(&i.scrollRemY, dy*i.cfg.ScrollSpeed)
	if sx != 0 || sy != 0 {
		robotgo.Scroll(sx, sy)
	}
}

func (i *Injector) pinch(p protocol.Pinch) error {
	switch p.Phase {
	case protocol.PhaseStart:
		i.lastScale = p.Scale
		i.pinchRem = 0
		return nil
	case protocol.PhaseEnd:
		i.lastScale = 0
		i.pinchRem = 0
		return nil
	}

	if i.lastScale == 0 {
		i.lastScale = p.Scale
		return nil
	}
	delta := p.Scale - i.lastScale
	i.lastScale = p.Scale

	steps := take(&i.pinchRem, delta*i.cfg.PinchSpeed)
	if steps == 0 {
		return nil
	}
	if err := robotgo.KeyToggle("ctrl", "down"); err != nil {
		return err
	}
	robotgo.Scroll(0, steps)
	return robotgo.KeyToggle("ctrl", "up")
}

func (i *Injector) swipe(s protocol.Swipe) error {
	switch s.Direction {
	case protocol.SwipeUp:
		return robotgo.KeyTap("tab", "cmd")
	case protocol.SwipeDown:
		return robotgo.KeyTap("d", "cmd")
	}

	if s.Fingers == 4 {
		if s.Direction == protocol.SwipeLeft {
			return robotgo.KeyTap("left", "cmd", "ctrl")
		}
		return robotgo.KeyTap("right", "cmd", "ctrl")
	}

	if s.Direction == protocol.SwipeLeft {
		return robotgo.KeyTap("tab", "alt", "shift")
	}
	return robotgo.KeyTap("tab", "alt")
}

func (i *Injector) key(k protocol.Key) error {
	name := normalizeKey(k.Key)
	mods := make([]interface{}, 0, len(k.Modifiers))
	for _, m := range k.Modifiers {
		mods = append(mods, modifierName(m))
	}

	switch k.Action {
	case protocol.KeyPress:
		return robotgo.KeyTap(name, mods...)
	case protocol.KeyDown:
		args := append([]interface{}{"down"}, mods...)
		if err := robotgo.KeyToggle(name, args...); err != nil {
			return err
		}
		i.held[name] = mods
		return nil
	case protocol.KeyUp:
		args := append([]interface{}{"up"}, mods...)
		delete(i.held, name)
		return robotgo.KeyToggle(name, args...)
	}
	return fmt.Errorf("input: unsupported key action %q", k.Action)
}

var keyAliases = map[string]string{
	"escape":     "esc",
	"arrowup":    "up",
	"arrowdown":  "down",
	"arrowleft":  "left",
	"arrowright": "right",
	"return":     "enter",
	"del":        "delete",
	"pgup":       "pageup",
	"pgdn":       "pagedown",
	" ":          "space",
	"win":        "cmd",
	"meta":       "cmd",
}

func normalizeKey(key string) string {
	if key == " " {
		return "space"
	}
	lower := strings.ToLower(key)
	if alias, ok := keyAliases[lower]; ok {
		return alias
	}
	return lower
}

func modifierName(m protocol.Modifier) string {
	if m == protocol.ModMeta {
		return "cmd"
	}
	return string(m)
}

func take(rem *float64, delta float64) int {
	total := *rem + delta
	whole := math.Trunc(total)
	*rem = total - whole
	return int(whole)
}

func (i *Injector) moveTo(x, y float64) {
	if i.screenW <= 0 || i.screenH <= 0 {
		return
	}
	robotgo.Move(
		int(math.Round(x*float64(i.screenW-1))),
		int(math.Round(y*float64(i.screenH-1))),
	)
}

func (i *Injector) touchTap(t protocol.TouchTap) {
	i.moveTo(t.X, t.Y)
	button := "left"
	if t.Button == protocol.TouchRight {
		button = "right"
	}
	robotgo.Click(button, false)
}

func (i *Injector) touchDrag(d protocol.TouchDrag) error {
	switch d.Phase {
	case protocol.PhaseStart:
		i.moveTo(d.X, d.Y)
		if i.dragging {
			return nil
		}
		if err := robotgo.Toggle("left", "down"); err != nil {
			return err
		}
		i.dragging = true
	case protocol.PhaseMove:
		if i.dragging {
			i.moveTo(d.X, d.Y)
		}
	case protocol.PhaseEnd:
		if !i.dragging {
			return nil
		}
		i.moveTo(d.X, d.Y)
		i.dragging = false
		return robotgo.Toggle("left", "up")
	}
	return nil
}

type keyJob struct {
	text string
	key  *protocol.Key
}

func (i *Injector) enqueue(job keyJob) error {
	select {
	case i.keys <- job:
		return nil
	default:
		return ErrKeyboardBusy
	}
}

func (i *Injector) keyLoop() {
	for job := range i.keys {
		var text strings.Builder
		current := job

		for {
			if current.key == nil {
				text.WriteString(current.text)
			} else {
				i.typeText(&text)
				i.kmu.Lock()
				_ = i.key(*current.key)
				i.kmu.Unlock()
			}

			select {
			case next := <-i.keys:
				current = next
				continue
			default:
			}
			break
		}
		i.typeText(&text)
	}
}

func (i *Injector) typeText(text *strings.Builder) {
	if text.Len() == 0 {
		return
	}
	i.kmu.Lock()
	robotgo.Type(text.String())
	i.kmu.Unlock()
	text.Reset()
}
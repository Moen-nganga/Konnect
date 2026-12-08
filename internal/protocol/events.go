package protocol

import (
	"fmt"
	"math"
)

type Phase string

const (
	PhaseStart Phase = "start"
	PhaseMove  Phase = "move"
	PhaseEnd   Phase = "end"
)

func (p Phase) valid() bool {
	return p == PhaseStart || p == PhaseMove || p == PhaseEnd
}

type SwipeDirection string

const (
	SwipeUp    SwipeDirection = "up"
	SwipeDown  SwipeDirection = "down"
	SwipeLeft  SwipeDirection = "left"
	SwipeRight SwipeDirection = "right"
)

type KeyAction string

const (
	KeyDown  KeyAction = "down"
	KeyUp    KeyAction = "up"
	KeyPress KeyAction = "press"
)

type Modifier string

const (
	ModShift Modifier = "shift"
	ModCtrl  Modifier = "ctrl"
	ModAlt   Modifier = "alt"
	ModMeta  Modifier = "meta"
)

func validDelta(values ...float64) error {
	for _, v := range values {
		if math.IsNaN(v) || math.IsInf(v, 0) || v < -1 || v > 1 {
			return fmt.Errorf("%w: delta must be between -1 and 1", ErrInvalidMessage)
		}
	}
	return nil
}

type PointerMove struct {
	DX float64 `json:"dx"`
	DY float64 `json:"dy"`
}

func (m PointerMove) Validate() error {
	return validDelta(m.DX, m.DY)
}

type Tap struct {
	Fingers int `json:"fingers"`
	Count   int `json:"count"`
}

func (t Tap) Validate() error {
	if t.Fingers < 1 || t.Fingers > 3 {
		return fmt.Errorf("%w: tap fingers must be 1 to 3", ErrInvalidMessage)
	}
	if t.Count < 1 || t.Count > 2 {
		return fmt.Errorf("%w: tap count must be 1 or 2", ErrInvalidMessage)
	}
	return nil
}

type Drag struct {
	Phase Phase   `json:"phase"`
	DX    float64 `json:"dx"`
	DY    float64 `json:"dy"`
}

func (d Drag) Validate() error {
	if !d.Phase.valid() {
		return fmt.Errorf("%w: unknown drag phase %q", ErrInvalidMessage, d.Phase)
	}
	return validDelta(d.DX, d.DY)
}

type Scroll struct {
	DX float64 `json:"dx"`
	DY float64 `json:"dy"`
}

func (s Scroll) Validate() error {
	return validDelta(s.DX, s.DY)
}

type Pinch struct {
	Phase Phase   `json:"phase"`
	Scale float64 `json:"scale"`
}

func (p Pinch) Validate() error {
	if !p.Phase.valid() {
		return fmt.Errorf("%w: unknown pinch phase %q", ErrInvalidMessage, p.Phase)
	}
	if math.IsNaN(p.Scale) || math.IsInf(p.Scale, 0) || p.Scale <= 0 {
		return fmt.Errorf("%w: pinch scale must be positive", ErrInvalidMessage)
	}
	return nil
}

type Swipe struct {
	Fingers   int            `json:"fingers"`
	Direction SwipeDirection `json:"direction"`
}

func (s Swipe) Validate() error {
	if s.Fingers < 3 || s.Fingers > 4 {
		return fmt.Errorf("%w: swipe fingers must be 3 or 4", ErrInvalidMessage)
	}
	switch s.Direction {
	case SwipeUp, SwipeDown, SwipeLeft, SwipeRight:
	default:
		return fmt.Errorf("%w: unknown swipe direction %q", ErrInvalidMessage, s.Direction)
	}
	return nil
}

type Key struct {
	Key       string     `json:"key"`
	Action    KeyAction  `json:"action"`
	Modifiers []Modifier `json:"modifiers,omitempty"`
}

func (k Key) Validate() error {
	if k.Key == "" {
		return fmt.Errorf("%w: missing key", ErrInvalidMessage)
	}
	switch k.Action {
	case KeyDown, KeyUp, KeyPress:
	default:
		return fmt.Errorf("%w: unknown key action %q", ErrInvalidMessage, k.Action)
	}
	for _, m := range k.Modifiers {
		switch m {
		case ModShift, ModCtrl, ModAlt, ModMeta:
		default:
			return fmt.Errorf("%w: unknown modifier %q", ErrInvalidMessage, m)
		}
	}
	return nil
}

type Text struct {
	Text string `json:"text"`
}

func (t Text) Validate() error {
	if t.Text == "" {
		return fmt.Errorf("%w: empty text", ErrInvalidMessage)
	}
	return nil
}

type TouchButton string

const (
	TouchLeft  TouchButton = "left"
	TouchRight TouchButton = "right"
)

func validUnit(values ...float64) error {
	for _, v := range values {
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 1 {
			return fmt.Errorf("%w: position must be between 0 and 1", ErrInvalidMessage)
		}
	}
	return nil
}

type TouchTap struct {
	X      float64     `json:"x"`
	Y      float64     `json:"y"`
	Button TouchButton `json:"button"`
}

func (t TouchTap) Validate() error {
	if t.Button != TouchLeft && t.Button != TouchRight {
		return fmt.Errorf("%w: unknown touch button %q", ErrInvalidMessage, t.Button)
	}
	return validUnit(t.X, t.Y)
}

type TouchDrag struct {
	Phase Phase   `json:"phase"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
}

func (d TouchDrag) Validate() error {
	if !d.Phase.valid() {
		return fmt.Errorf("%w: unknown drag phase %q", ErrInvalidMessage, d.Phase)
	}
	return validUnit(d.X, d.Y)
}

type TouchScroll struct {
	X  float64 `json:"x"`
	Y  float64 `json:"y"`
	DX float64 `json:"dx"`
	DY float64 `json:"dy"`
}

func (t TouchScroll) Validate() error {
	if err := validUnit(t.X, t.Y); err != nil {
		return err
	}
	return validDelta(t.DX, t.DY)
}
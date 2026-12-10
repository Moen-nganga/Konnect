package protocol

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
)

const Version = 4

type MessageType string

const (
	TypeHello       MessageType = "hello"
	TypeHelloAck    MessageType = "hello_ack"
	TypePointerMove MessageType = "pointer_move"
	TypeTap         MessageType = "tap"
	TypeDrag        MessageType = "drag"
	TypeScroll      MessageType = "scroll"
	TypePinch       MessageType = "pinch"
	TypeSwipe       MessageType = "swipe"
	TypeKey         MessageType = "key"
	TypeText        MessageType = "text"
	TypeTouchTap    MessageType = "touch_tap"
	TypeTouchDrag   MessageType = "touch_drag"
	TypeTouchScroll MessageType = "touch_scroll"
	TypeFrame       MessageType = "frame"
	TypeFrameAck    MessageType = "frame_ack"
	TypeOpenApp     MessageType = "open_app"
	TypeHeartbeat   MessageType = "heartbeat"
	TypeEndSession  MessageType = "end_session"
	TypeError       MessageType = "error"
)

var knownTypes = map[MessageType]struct{}{
	TypeHello:       {},
	TypeHelloAck:    {},
	TypePointerMove: {},
	TypeTap:         {},
	TypeDrag:        {},
	TypeScroll:      {},
	TypePinch:       {},
	TypeSwipe:       {},
	TypeKey:         {},
	TypeText:        {},
	TypeTouchTap:    {},
	TypeTouchDrag:   {},
	TypeTouchScroll: {},
	TypeFrame:       {},
	TypeFrameAck:    {},
	TypeOpenApp:     {},
	TypeHeartbeat:   {},
	TypeEndSession:  {},
	TypeError:       {},
}

var (
	ErrUnknownType    = errors.New("protocol: unknown message type")
	ErrEmptyPayload   = errors.New("protocol: empty payload")
	ErrInvalidMessage = errors.New("protocol: invalid message")
)

type Envelope struct {
	Type    MessageType     `json:"type"`
	Seq     uint64          `json:"seq,omitempty"`
	Payload json.RawMessage `json:"payload,omitempty"`
	Data    []byte          `json:"-"`
}

func NewEnvelope(t MessageType, seq uint64, payload any) (Envelope, error) {
	if _, ok := knownTypes[t]; !ok {
		return Envelope{}, fmt.Errorf("%w: %q", ErrUnknownType, t)
	}
	env := Envelope{Type: t, Seq: seq}
	if payload == nil {
		return env, nil
	}
	if f, ok := payload.(Frame); ok {
		header, err := json.Marshal(frameHeader{
			Format:    f.Format,
			Width:     f.Width,
			Height:    f.Height,
			Timestamp: f.Timestamp,
		})
		if err != nil {
			return Envelope{}, err
		}
		env.Payload = header
		env.Data = f.Data
		return env, nil
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return Envelope{}, err
	}
	env.Payload = raw
	return env, nil
}

func (e Envelope) Marshal() ([]byte, error) {
	if _, ok := knownTypes[e.Type]; !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownType, e.Type)
	}
	return json.Marshal(e)
}

func Unmarshal(data []byte) (Envelope, error) {
	var e Envelope
	if err := json.Unmarshal(data, &e); err != nil {
		return Envelope{}, fmt.Errorf("%w: %v", ErrInvalidMessage, err)
	}
	if _, ok := knownTypes[e.Type]; !ok {
		return Envelope{}, fmt.Errorf("%w: %q", ErrUnknownType, e.Type)
	}
	return e, nil
}

func (e Envelope) Decode(v any) error {
	if len(e.Payload) == 0 {
		return ErrEmptyPayload
	}
	if f, ok := v.(*Frame); ok {
		var h frameHeader
		if err := json.Unmarshal(e.Payload, &h); err != nil {
			return fmt.Errorf("%w: %v", ErrInvalidMessage, err)
		}
		*f = Frame{
			Format:    h.Format,
			Width:     h.Width,
			Height:    h.Height,
			Timestamp: h.Timestamp,
			Data:      e.Data,
		}
		return f.Validate()
	}
	if err := json.Unmarshal(e.Payload, v); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidMessage, err)
	}
	if val, ok := v.(interface{ Validate() error }); ok {
		return val.Validate()
	}
	return nil
}

type Hello struct {
	ProtocolVersion int    `json:"protocol_version"`
	DeviceName      string `json:"device_name"`
	Token           string `json:"token"`
	WantsFrames     bool   `json:"wants_frames"`
}

func (h Hello) Validate() error {
	if h.ProtocolVersion != Version {
		return fmt.Errorf("%w: unsupported protocol version %d", ErrInvalidMessage, h.ProtocolVersion)
	}
	if h.Token == "" {
		return fmt.Errorf("%w: missing token", ErrInvalidMessage)
	}
	return nil
}

type HelloAck struct {
	Accepted        bool   `json:"accepted"`
	Reason          string `json:"reason,omitempty"`
	ProtocolVersion int    `json:"protocol_version"`
	ScreenWidth     int    `json:"screen_width"`
	ScreenHeight    int    `json:"screen_height"`
}

type FrameFormat string

const (
	FrameJPEG FrameFormat = "jpeg"
	FramePNG  FrameFormat = "png"
	FrameH264 FrameFormat = "h264"
)

type Frame struct {
	Format    FrameFormat `json:"format"`
	Width     int         `json:"width"`
	Height    int         `json:"height"`
	Timestamp int64       `json:"timestamp"`
	Data      []byte      `json:"data"`
}

func (f Frame) Validate() error {
	switch f.Format {
	case FrameJPEG, FramePNG, FrameH264:
	default:
		return fmt.Errorf("%w: unknown frame format %q", ErrInvalidMessage, f.Format)
	}
	if f.Width <= 0 || f.Height <= 0 {
		return fmt.Errorf("%w: invalid frame size", ErrInvalidMessage)
	}
	if len(f.Data) == 0 {
		return fmt.Errorf("%w: empty frame data", ErrInvalidMessage)
	}
	return nil
}

type OpenApp struct {
	Name string `json:"name"`
}

func (o OpenApp) Validate() error {
	if o.Name == "" {
		return fmt.Errorf("%w: missing app name", ErrInvalidMessage)
	}
	return nil
}

type Heartbeat struct {
	Timestamp int64 `json:"timestamp"`
}

type EndSession struct {
	Reason string `json:"reason,omitempty"`
}

type ErrorCode string

const (
	CodeUnauthorized ErrorCode = "unauthorized"
	CodeBadRequest   ErrorCode = "bad_request"
	CodeUnsupported  ErrorCode = "unsupported"
	CodeInternal     ErrorCode = "internal"
)

type ErrorPayload struct {
	Code    ErrorCode `json:"code"`
	Message string    `json:"message"`
}

type frameHeader struct {
	Format    FrameFormat `json:"format"`
	Width     int         `json:"width"`
	Height    int         `json:"height"`
	Timestamp int64       `json:"timestamp"`
}

func (e Envelope) MarshalBinary() ([]byte, error) {
	if _, ok := knownTypes[e.Type]; !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownType, e.Type)
	}
	head, err := json.Marshal(e)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 4+len(head)+len(e.Data))
	binary.BigEndian.PutUint32(out, uint32(len(head)))
	copy(out[4:], head)
	copy(out[4+len(head):], e.Data)
	return out, nil
}

func UnmarshalBinary(data []byte) (Envelope, error) {
	if len(data) < 4 {
		return Envelope{}, fmt.Errorf("%w: message too short", ErrInvalidMessage)
	}
	n := int(binary.BigEndian.Uint32(data))
	if n > len(data)-4 {
		return Envelope{}, fmt.Errorf("%w: bad header length", ErrInvalidMessage)
	}
	e, err := Unmarshal(data[4 : 4+n])
	if err != nil {
		return Envelope{}, err
	}
	e.Data = data[4+n:]
	return e, nil
}
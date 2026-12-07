package protocol

import (
	"encoding/json"
	"errors"
	"fmt"
)

const Version = 1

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
	TypeFrame       MessageType = "frame"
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
	TypeFrame:       {},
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
}

func NewEnvelope(t MessageType, seq uint64, payload any) (Envelope, error) {
	if _, ok := knownTypes[t]; !ok {
		return Envelope{}, fmt.Errorf("%w: %q", ErrUnknownType, t)
	}
	env := Envelope{Type: t, Seq: seq}
	if payload == nil {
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
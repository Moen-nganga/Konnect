package transport

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/Moen-nganga/konnect/internal/protocol"
)

const (
	writeTimeout   = 5 * time.Second
	closeTimeout   = time.Second
	maxMessageSize = 4 << 20
)

type WSConn struct {
	ws        *websocket.Conn
	writeMu   sync.Mutex
	closeOnce sync.Once
}

func NewWSConn(ws *websocket.Conn) *WSConn {
	ws.SetReadLimit(maxMessageSize)
	return &WSConn{ws: ws}
}

func DialWS(ctx context.Context, url string) (*WSConn, error) {
	ws, _, err := websocket.DefaultDialer.DialContext(ctx, url, nil)
	if err != nil {
		return nil, err
	}
	return NewWSConn(ws), nil
}

func (c *WSConn) Send(ctx context.Context, env protocol.Envelope) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	msgType := websocket.TextMessage
	var (
		data []byte
		err  error
	)
	if len(env.Data) > 0 {
		msgType = websocket.BinaryMessage
		data, err = env.MarshalBinary()
	} else {
		data, err = env.Marshal()
	}
	if err != nil {
		return err
	}

	deadline := time.Now().Add(writeTimeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}

	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if err := c.ws.SetWriteDeadline(deadline); err != nil {
		return err
	}
	return c.ws.WriteMessage(msgType, data)
}

func (c *WSConn) Receive(ctx context.Context) (protocol.Envelope, error) {
	var deadline time.Time
	if d, ok := ctx.Deadline(); ok {
		deadline = d
	}
	if err := c.ws.SetReadDeadline(deadline); err != nil {
		return protocol.Envelope{}, err
	}

	msgType, data, err := c.ws.ReadMessage()
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return protocol.Envelope{}, ctxErr
		}
		if websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
			return protocol.Envelope{}, ErrClosed
		}
		return protocol.Envelope{}, err
	}
	switch msgType {
	case websocket.BinaryMessage:
		return protocol.UnmarshalBinary(data)
	case websocket.TextMessage:
		return protocol.Unmarshal(data)
	}
	return protocol.Envelope{}, fmt.Errorf("%w: unexpected message type", protocol.ErrInvalidMessage)
}

func (c *WSConn) Close() error {
	var err error
	c.closeOnce.Do(func() {
		_ = c.ws.WriteControl(
			websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""),
			time.Now().Add(closeTimeout),
		)
		err = c.ws.Close()
	})
	return err
}

func NewWSHandler(handle Handler) http.Handler {
	upgrader := websocket.Upgrader{
		ReadBufferSize:  4096,
		WriteBufferSize: 64 * 1024,
		CheckOrigin:     func(*http.Request) bool { return true },
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		handle(r.Context(), NewWSConn(ws))
	})
}
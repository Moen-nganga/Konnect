package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"

	"github.com/Moen-nganga/konnect/internal/protocol"
	"github.com/Moen-nganga/konnect/internal/transport"
)

const (
	heartbeatInterval = 5 * time.Second
	readTimeout       = 20 * time.Second
	dialTimeout       = 10 * time.Second
	helloTimeout      = 10 * time.Second
	sendTimeout       = 5 * time.Second
	endTimeout        = 2 * time.Second
	outboxSize        = 128
	noticeBuffer      = 4
)

var (
	ErrUnauthorized = errors.New("this phone is no longer paired")
	ErrOffline      = errors.New("your PC is offline")
	ErrRejected     = errors.New("the PC refused the connection")
	ErrEnded        = errors.New("session ended")
)

var httpClient = &http.Client{Timeout: 15 * time.Second}

type Credentials struct {
	Server   string
	Token    string
	AgentID  string
	DeviceID string
}

type outbound struct {
	t       protocol.MessageType
	payload any
}

type Client struct {
	conn         transport.Conn
	ctx          context.Context
	cancel       context.CancelFunc
	seq          atomic.Uint64
	outbox       chan outbound
	frames       chan protocol.Frame
	notices      chan string
	cursors      chan protocol.CursorPosition
	done         chan struct{}
	once         sync.Once
	errMu        sync.Mutex
	err          error
	ScreenWidth  int
	ScreenHeight int
}

func Pair(ctx context.Context, server, code, deviceName string) (Credentials, error) {
	httpBase, _, err := endpoints(server)
	if err != nil {
		return Credentials{}, err
	}

	body, err := json.Marshal(map[string]string{"code": code, "device_name": deviceName})
	if err != nil {
		return Credentials{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, httpBase+"/api/pair", bytes.NewReader(body))
	if err != nil {
		return Credentials{}, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return Credentials{}, fmt.Errorf("could not reach the server: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		return Credentials{}, errors.New(serverMessage(resp))
	}

	var out struct {
		DeviceID   string `json:"device_id"`
		PhoneToken string `json:"phone_token"`
		AgentID    string `json:"agent_id"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&out); err != nil {
		return Credentials{}, fmt.Errorf("unexpected server reply: %w", err)
	}
	if out.PhoneToken == "" {
		return Credentials{}, errors.New("server did not return a token")
	}
	return Credentials{
		Server:   server,
		Token:    out.PhoneToken,
		AgentID:  out.AgentID,
		DeviceID: out.DeviceID,
	}, nil
}

func Connect(ctx context.Context, creds Credentials, deviceName string) (*Client, error) {
	_, wsBase, err := endpoints(creds.Server)
	if err != nil {
		return nil, err
	}

	dialer := websocket.Dialer{
		HandshakeTimeout: dialTimeout,
		Proxy:            http.ProxyFromEnvironment,
		ReadBufferSize:   64 * 1024,
		WriteBufferSize:  4096,
	}
	header := http.Header{"Authorization": []string{"Bearer " + creds.Token}}

	ws, resp, err := dialer.DialContext(ctx, wsBase+"/ws/phone", header)
	if err != nil {
		if resp != nil {
			switch resp.StatusCode {
			case http.StatusUnauthorized:
				return nil, ErrUnauthorized
			case http.StatusServiceUnavailable:
				return nil, ErrOffline
			}
		}
		return nil, fmt.Errorf("could not connect: %w", err)
	}

	conn := transport.NewWSConn(ws)
	ack, err := handshake(ctx, conn, creds.Token, deviceName)
	if err != nil {
		conn.Close()
		return nil, err
	}
	return newClient(conn, ack), nil
}

func handshake(ctx context.Context, conn transport.Conn, token, deviceName string) (protocol.HelloAck, error) {
	hctx, cancel := context.WithTimeout(ctx, helloTimeout)
	defer cancel()

	hello, err := protocol.NewEnvelope(protocol.TypeHello, 0, protocol.Hello{
		ProtocolVersion: protocol.Version,
		DeviceName:      deviceName,
		Token:           token,
		WantsFrames:     true,
	})
	if err != nil {
		return protocol.HelloAck{}, err
	}
	if err := conn.Send(hctx, hello); err != nil {
		return protocol.HelloAck{}, fmt.Errorf("handshake failed: %w", err)
	}

	env, err := conn.Receive(hctx)
	if err != nil {
		return protocol.HelloAck{}, fmt.Errorf("the PC did not answer: %w", err)
	}
	if env.Type != protocol.TypeHelloAck {
		return protocol.HelloAck{}, errors.New("unexpected reply from the PC")
	}

	var ack protocol.HelloAck
	if err := env.Decode(&ack); err != nil {
		return protocol.HelloAck{}, err
	}
	if !ack.Accepted {
		return protocol.HelloAck{}, fmt.Errorf("%w: %s", ErrRejected, ack.Reason)
	}
	return ack, nil
}

func newClient(conn transport.Conn, ack protocol.HelloAck) *Client {
	ctx, cancel := context.WithCancel(context.Background())
	c := &Client{
		conn:         conn,
		ctx:          ctx,
		cancel:       cancel,
		outbox:       make(chan outbound, outboxSize),
		frames:       make(chan protocol.Frame, 1),
		notices:      make(chan string, noticeBuffer),
		cursors:      make(chan protocol.CursorPosition, 1),
		done:         make(chan struct{}),
		ScreenWidth:  ack.ScreenWidth,
		ScreenHeight: ack.ScreenHeight,
	}
	go c.readLoop()
	go c.writeLoop()
	go c.heartbeatLoop()
	return c
}

func (c *Client) Post(t protocol.MessageType, payload any) {
	select {
	case c.outbox <- outbound{t: t, payload: payload}:
	default:
	}
}

func (c *Client) Frames() <-chan protocol.Frame { return c.frames }

func (c *Client) Notices() <-chan string { return c.notices }

func (c *Client) Done() <-chan struct{} { return c.done }

func (c *Client) Err() error {
	c.errMu.Lock()
	defer c.errMu.Unlock()
	return c.err
}

func (c *Client) End() {
	sctx, cancel := context.WithTimeout(c.ctx, endTimeout)
	defer cancel()
	env, err := protocol.NewEnvelope(protocol.TypeEndSession, c.seq.Add(1), protocol.EndSession{Reason: "user"})
	if err == nil {
		_ = c.conn.Send(sctx, env)
	}
	c.fail(ErrEnded)
}

func (c *Client) fail(err error) {
	c.once.Do(func() {
		c.errMu.Lock()
		c.err = err
		c.errMu.Unlock()
		close(c.done)
		c.cancel()
		c.conn.Close()
	})
}

func (c *Client) send(t protocol.MessageType, payload any) error {
	env, err := protocol.NewEnvelope(t, c.seq.Add(1), payload)
	if err != nil {
		return err
	}
	sctx, cancel := context.WithTimeout(c.ctx, sendTimeout)
	defer cancel()
	return c.conn.Send(sctx, env)
}

func (c *Client) writeLoop() {
	for {
		select {
		case <-c.ctx.Done():
			return
		case o := <-c.outbox:
			if err := c.send(o.t, o.payload); err != nil {
				c.fail(fmt.Errorf("connection lost: %w", err))
				return
			}
		}
	}
}

func (c *Client) heartbeatLoop() {
	ticker := time.NewTicker(heartbeatInterval)
	defer ticker.Stop()
	for {
		select {
		case <-c.ctx.Done():
			return
		case <-ticker.C:
			if err := c.send(protocol.TypeHeartbeat, protocol.Heartbeat{Timestamp: time.Now().UnixMilli()}); err != nil {
				c.fail(fmt.Errorf("connection lost: %w", err))
				return
			}
		}
	}
}

func (c *Client) readLoop() {
	for {
		rctx, cancel := context.WithTimeout(c.ctx, readTimeout)
		env, err := c.conn.Receive(rctx)
		cancel()

		if err != nil {
			if errors.Is(err, protocol.ErrInvalidMessage) || errors.Is(err, protocol.ErrUnknownType) {
				continue
			}
			c.fail(fmt.Errorf("connection lost: %w", err))
			return
		}

		switch env.Type {
		case protocol.TypeFrame:
			var frame protocol.Frame
			if err := env.Decode(&frame); err == nil {
				c.pushFrame(frame)
			}
		case protocol.TypeCursor:
			var pos protocol.CursorPosition
			if err := env.Decode(&pos); err == nil {
				c.pushCursor(pos)
			}
		case protocol.TypeError:
			var payload protocol.ErrorPayload
			if err := env.Decode(&payload); err == nil {
				c.pushNotice(payload.Message)
			}
		}
	}
}

func (c *Client) pushFrame(frame protocol.Frame) {
	select {
	case c.frames <- frame:
		return
	default:
	}
	select {
	case <-c.frames:
	default:
	}
	select {
	case c.frames <- frame:
	default:
	}
}

func (c *Client) pushNotice(msg string) {
	select {
	case c.notices <- msg:
	default:
	}
}

func (c *Client) Cursors() <-chan protocol.CursorPosition { return c.cursors }

func (c *Client) pushCursor(pos protocol.CursorPosition) {
	select {
	case c.cursors <- pos:
		return
	default:
	}
	select {
	case <-c.cursors:
	default:
	}
	select {
	case c.cursors <- pos:
	default:
	}
}

func endpoints(server string) (string, string, error) {
	s := strings.TrimSpace(server)
	if s == "" {
		return "", "", errors.New("enter the server address")
	}
	if !strings.Contains(s, "://") {
		s = "http://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return "", "", errors.New("the server address is not valid")
	}

	var httpScheme, wsScheme string
	switch u.Scheme {
	case "http", "ws":
		httpScheme, wsScheme = "http", "ws"
	case "https", "wss":
		httpScheme, wsScheme = "https", "wss"
	default:
		return "", "", errors.New("the server address must start with http, https, ws or wss")
	}

	path := strings.TrimRight(u.Path, "/")
	return httpScheme + "://" + u.Host + path, wsScheme + "://" + u.Host + path, nil
}

func serverMessage(resp *http.Response) string {
	var e struct {
		Error string `json:"error"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&e)
	if e.Error != "" {
		return e.Error
	}
	return resp.Status
}
package session

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Moen-nganga/konnect/internal/protocol"
	"github.com/Moen-nganga/konnect/internal/transport"
)

const (
	DefaultHeartbeatInterval = 5 * time.Second
	DefaultReadTimeout       = 20 * time.Second
	DefaultHandshakeTimeout  = 10 * time.Second
	DefaultGracePeriod       = 2 * time.Minute
	frameBuffer              = 2
)

const (
	cursorInterval = 16 * time.Millisecond
	cursorEpsilon  = 0.0002
)

var (
	ErrBusy         = errors.New("session: another device is already connected")
	ErrUnauthorized = errors.New("session: unauthorized")
	ErrHandshake    = errors.New("session: expected hello message")
)

type Capturer interface {
	Run(ctx context.Context, out chan<- protocol.Frame) error
	ScreenSize() (int, int, error)
}

type Injector interface {
	Handle(env protocol.Envelope) error
	Release() error
	CursorPosition() (float64, float64)
}

type Config struct {
	HeartbeatInterval time.Duration
	ReadTimeout       time.Duration
	HandshakeTimeout  time.Duration
	GracePeriod       time.Duration
	Authenticate      func(token string) bool
}

func (c Config) withDefaults() Config {
	if c.HeartbeatInterval <= 0 {
		c.HeartbeatInterval = DefaultHeartbeatInterval
	}
	if c.ReadTimeout <= 0 {
		c.ReadTimeout = DefaultReadTimeout
	}
	if c.HandshakeTimeout <= 0 {
		c.HandshakeTimeout = DefaultHandshakeTimeout
	}
	if c.GracePeriod <= 0 {
		c.GracePeriod = DefaultGracePeriod
	}
	return c
}

type active struct {
	token string
	conn  transport.Conn
	timer *time.Timer
}

type Manager struct {
	cfg      Config
	capturer Capturer
	injector Injector
	mu       sync.Mutex
	active   *active
}

func NewManager(cfg Config, capturer Capturer, injector Injector) *Manager {
	return &Manager{
		cfg:      cfg.withDefaults(),
		capturer: capturer,
		injector: injector,
	}
}

func (m *Manager) Handler() transport.Handler {
	return func(ctx context.Context, conn transport.Conn) {
		if err := m.Serve(ctx, conn); err != nil && !errors.Is(err, context.Canceled) {
			log.Printf("session ended: %v", err)
		}
	}
}

func (m *Manager) Serve(ctx context.Context, conn transport.Conn) error {
	defer conn.Close()

	hello, err := m.handshake(ctx, conn)
	if err != nil {
		m.reject(ctx, conn, err)
		return err
	}

	sess, err := m.attach(hello.Token, conn)
	if err != nil {
		m.reject(ctx, conn, err)
		return err
	}

	width, height, err := m.capturer.ScreenSize()
	if err != nil {
		m.detach(sess, conn, true)
		m.reject(ctx, conn, err)
		return err
	}

	ack, err := protocol.NewEnvelope(protocol.TypeHelloAck, 0, protocol.HelloAck{
		Accepted:        true,
		ProtocolVersion: protocol.Version,
		ScreenWidth:     width,
		ScreenHeight:    height,
	})
	if err != nil {
		m.detach(sess, conn, false)
		return err
	}
	if err := conn.Send(ctx, ack); err != nil {
		m.detach(sess, conn, false)
		return err
	}

	ended, err := m.run(ctx, conn, hello.WantsFrames)
	m.detach(sess, conn, ended)
	return err
}

func (m *Manager) handshake(ctx context.Context, conn transport.Conn) (protocol.Hello, error) {
	hctx, cancel := context.WithTimeout(ctx, m.cfg.HandshakeTimeout)
	defer cancel()

	env, err := conn.Receive(hctx)
	if err != nil {
		return protocol.Hello{}, err
	}
	if env.Type != protocol.TypeHello {
		return protocol.Hello{}, ErrHandshake
	}

	var hello protocol.Hello
	if err := env.Decode(&hello); err != nil {
		return protocol.Hello{}, err
	}
	if m.cfg.Authenticate != nil && !m.cfg.Authenticate(hello.Token) {
		return protocol.Hello{}, ErrUnauthorized
	}
	return hello, nil
}

func (m *Manager) reject(ctx context.Context, conn transport.Conn, reason error) {
	env, err := protocol.NewEnvelope(protocol.TypeHelloAck, 0, protocol.HelloAck{
		Accepted:        false,
		Reason:          reason.Error(),
		ProtocolVersion: protocol.Version,
	})
	if err != nil {
		return
	}
	sctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	_ = conn.Send(sctx, env)
}

func (m *Manager) attach(token string, conn transport.Conn) (*active, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.active == nil {
		a := &active{token: token, conn: conn}
		m.active = a
		return a, nil
	}
	if m.active.token != token {
		return nil, ErrBusy
	}

	a := m.active
	if a.timer != nil {
		a.timer.Stop()
		a.timer = nil
	}
	old := a.conn
	a.conn = conn
	if old != nil {
		go old.Close()
	}
	return a, nil
}

func (m *Manager) detach(a *active, conn transport.Conn, ended bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if a.conn != conn {
		return
	}
	a.conn = nil
	_ = m.injector.Release()

	if ended {
		if m.active == a {
			m.active = nil
		}
		return
	}
	a.timer = time.AfterFunc(m.cfg.GracePeriod, func() { m.expire(a) })
}

func (m *Manager) expire(a *active) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.active == a && a.conn == nil {
		m.active = nil
	}
}

type sendFunc func(t protocol.MessageType, payload any) error

func (m *Manager) run(ctx context.Context, conn transport.Conn, wantsFrames bool) (bool, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	go func() {
		<-ctx.Done()
		conn.Close()
	}()

	var seq atomic.Uint64
	send := func(t protocol.MessageType, payload any) error {
		env, err := protocol.NewEnvelope(t, seq.Add(1), payload)
		if err != nil {
			return err
		}
		return conn.Send(ctx, env)
	}

	var wg sync.WaitGroup

	wg.Add(1)
	go func() {
		defer wg.Done()
		defer cancel()
		m.heartbeatLoop(ctx, send)
	}()

	if wantsFrames {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer cancel()
			m.frameLoop(ctx, send)
		}()

		wg.Add(1)
		go func() {
			defer wg.Done()
			defer cancel()
			m.cursorLoop(ctx, send)
		}()
	}

	ended, err := m.readLoop(ctx, conn, send)
	cancel()
	wg.Wait()
	return ended, err
}

func (m *Manager) heartbeatLoop(ctx context.Context, send sendFunc) {
	ticker := time.NewTicker(m.cfg.HeartbeatInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := send(protocol.TypeHeartbeat, protocol.Heartbeat{Timestamp: time.Now().UnixMilli()}); err != nil {
				return
			}
		}
	}
}

func (m *Manager) cursorLoop(ctx context.Context, send sendFunc) {
	ticker := time.NewTicker(cursorInterval)
	defer ticker.Stop()

	lastX, lastY := -1.0, -1.0
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			x, y := m.injector.CursorPosition()
			if math.Abs(x-lastX) < cursorEpsilon && math.Abs(y-lastY) < cursorEpsilon {
				continue
			}
			if err := send(protocol.TypeCursor, protocol.CursorPosition{X: x, Y: y}); err != nil {
				return
			}
			lastX, lastY = x, y
		}
	}
}

func (m *Manager) frameLoop(ctx context.Context, send sendFunc) {
	frames := make(chan protocol.Frame, frameBuffer)
	capErr := make(chan error, 1)
	go func() {
		capErr <- m.capturer.Run(ctx, frames)
	}()

	for {
		select {
		case <-ctx.Done():
			return
		case err := <-capErr:
			if err != nil && !errors.Is(err, context.Canceled) {
				_ = send(protocol.TypeError, protocol.ErrorPayload{
					Code:    protocol.CodeInternal,
					Message: err.Error(),
				})
			}
			return
		case frame := <-frames:
			if err := send(protocol.TypeFrame, frame); err != nil {
				return
			}
		}
	}
}

func (m *Manager) readLoop(ctx context.Context, conn transport.Conn, send sendFunc) (bool, error) {
	for {
		rctx, cancel := context.WithTimeout(ctx, m.cfg.ReadTimeout)
		env, err := conn.Receive(rctx)
		cancel()

		if err != nil {
			if errors.Is(err, protocol.ErrInvalidMessage) || errors.Is(err, protocol.ErrUnknownType) {
				_ = send(protocol.TypeError, protocol.ErrorPayload{
					Code:    protocol.CodeBadRequest,
					Message: err.Error(),
				})
				continue
			}
			return false, fmt.Errorf("session: connection lost: %w", err)
		}

		switch {
		case env.Type == protocol.TypeEndSession:
			return true, nil
		case isInput(env.Type):
			if err := m.injector.Handle(env); err != nil {
				_ = send(protocol.TypeError, protocol.ErrorPayload{
					Code:    protocol.CodeBadRequest,
					Message: err.Error(),
				})
			}
		}
	}
}

func isInput(t protocol.MessageType) bool {
	switch t {
	case protocol.TypePointerMove,
		protocol.TypeTap,
		protocol.TypeDrag,
		protocol.TypeScroll,
		protocol.TypePinch,
		protocol.TypeSwipe,
		protocol.TypeKey,
		protocol.TypeText:
		return true
	}
	return false
}
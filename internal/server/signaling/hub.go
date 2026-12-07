package signaling

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/Moen-nganga/konnect/internal/auth"
)

const (
	ControlIncoming   = "incoming"
	DefaultBridgeWait = 10 * time.Second
	pingInterval      = 20 * time.Second
	pongWait          = 50 * time.Second
	writeWait         = 10 * time.Second
	bridgeIdle        = 60 * time.Second
	maxMessageSize    = 4 << 20
	maxControlSize    = 4096
)

var (
	ErrAgentOffline   = errors.New("signaling: agent is offline")
	ErrAgentTimeout   = errors.New("signaling: agent did not answer in time")
	ErrUnknownSession = errors.New("signaling: unknown or expired session")
)

type ControlMessage struct {
	Type      string `json:"type"`
	SessionID string `json:"session_id,omitempty"`
}

type HubConfig struct {
	BridgeWait time.Duration
}

type agentConn struct {
	ws *websocket.Conn
	mu sync.Mutex
}

func (a *agentConn) send(msg ControlMessage) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.ws.SetWriteDeadline(time.Now().Add(writeWait)); err != nil {
		return err
	}
	return a.ws.WriteJSON(msg)
}

func (a *agentConn) ping() error {
	return a.ws.WriteControl(websocket.PingMessage, nil, time.Now().Add(writeWait))
}

type pending struct {
	agentID string
	ready   chan *websocket.Conn
	done    chan struct{}
}

type Hub struct {
	cfg     HubConfig
	mu      sync.Mutex
	agents  map[string]*agentConn
	pending map[string]*pending
}

func NewHub(cfg HubConfig) *Hub {
	if cfg.BridgeWait <= 0 {
		cfg.BridgeWait = DefaultBridgeWait
	}
	return &Hub{
		cfg:     cfg,
		agents:  make(map[string]*agentConn),
		pending: make(map[string]*pending),
	}
}

func (h *Hub) IsOnline(agentID string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	_, ok := h.agents[agentID]
	return ok
}

func (h *Hub) ServeAgentControl(agentID string, ws *websocket.Conn) {
	a := &agentConn{ws: ws}

	h.mu.Lock()
	old := h.agents[agentID]
	h.agents[agentID] = a
	h.mu.Unlock()
	if old != nil {
		old.ws.Close()
	}

	done := make(chan struct{})
	defer func() {
		close(done)
		h.mu.Lock()
		if h.agents[agentID] == a {
			delete(h.agents, agentID)
		}
		h.mu.Unlock()
		ws.Close()
	}()

	ws.SetReadLimit(maxControlSize)
	_ = ws.SetReadDeadline(time.Now().Add(pongWait))
	ws.SetPongHandler(func(string) error {
		return ws.SetReadDeadline(time.Now().Add(pongWait))
	})

	go func() {
		ticker := time.NewTicker(pingInterval)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				if err := a.ping(); err != nil {
					ws.Close()
					return
				}
			}
		}
	}()

	for {
		if _, _, err := ws.ReadMessage(); err != nil {
			return
		}
		_ = ws.SetReadDeadline(time.Now().Add(pongWait))
	}
}

func (h *Hub) ServePhone(ctx context.Context, agentID string, ws *websocket.Conn) error {
	h.mu.Lock()
	a := h.agents[agentID]
	h.mu.Unlock()
	if a == nil {
		return ErrAgentOffline
	}

	id := auth.NewID()
	p := &pending{
		agentID: agentID,
		ready:   make(chan *websocket.Conn, 1),
		done:    make(chan struct{}),
	}

	h.mu.Lock()
	h.pending[id] = p
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		delete(h.pending, id)
		h.mu.Unlock()
	}()

	if err := a.send(ControlMessage{Type: ControlIncoming, SessionID: id}); err != nil {
		return ErrAgentOffline
	}

	timer := time.NewTimer(h.cfg.BridgeWait)
	defer timer.Stop()

	select {
	case agentWS := <-p.ready:
		bridge(ws, agentWS)
		close(p.done)
		return nil
	case <-timer.C:
		return ErrAgentTimeout
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (h *Hub) ServeAgentSession(sessionID, agentID string, ws *websocket.Conn) error {
	h.mu.Lock()
	p, ok := h.pending[sessionID]
	if ok && p.agentID == agentID {
		delete(h.pending, sessionID)
	} else {
		ok = false
	}
	h.mu.Unlock()
	if !ok {
		return ErrUnknownSession
	}

	p.ready <- ws
	<-p.done
	return nil
}

func bridge(a, b *websocket.Conn) {
	var once sync.Once
	closeBoth := func() {
		once.Do(func() {
			a.Close()
			b.Close()
		})
	}

	var wg sync.WaitGroup
	pump := func(src, dst *websocket.Conn) {
		defer wg.Done()
		defer closeBoth()
		src.SetReadLimit(maxMessageSize)
		for {
			if err := src.SetReadDeadline(time.Now().Add(bridgeIdle)); err != nil {
				return
			}
			msgType, data, err := src.ReadMessage()
			if err != nil {
				return
			}
			if err := dst.SetWriteDeadline(time.Now().Add(writeWait)); err != nil {
				return
			}
			if err := dst.WriteMessage(msgType, data); err != nil {
				return
			}
		}
	}

	wg.Add(2)
	go pump(a, b)
	go pump(b, a)
	wg.Wait()
}
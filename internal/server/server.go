package server

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/Moen-nganga/konnect/internal/auth"
	"github.com/Moen-nganga/konnect/internal/server/pairing"
	"github.com/Moen-nganga/konnect/internal/server/signaling"
	"github.com/Moen-nganga/konnect/internal/server/store"
)

const (
	DefaultAgentTokenTTL = 365 * 24 * time.Hour
	DefaultPhoneTokenTTL = 90 * 24 * time.Hour
	maxBodySize          = 4096
	closeWait            = time.Second
)

var errUnauthorized = errors.New("server: unauthorized")

type Config struct {
	Store           *store.Store
	Tokens          *auth.TokenManager
	Hub             *signaling.Hub
	AgentTokenTTL   time.Duration
	PhoneTokenTTL   time.Duration
	RegistrationKey string
	TrustProxy      bool
}

type Server struct {
	cfg         Config
	upgrader    websocket.Upgrader
	registerLim *pairing.Limiter
	pairLim     *pairing.Limiter
	globalLim   *pairing.Limiter
	nameLim     *pairing.Limiter
	regMu       sync.Mutex
	dummyHash   string
}

func New(cfg Config) (*Server, error) {
	if cfg.Store == nil || cfg.Tokens == nil || cfg.Hub == nil {
		return nil, errors.New("server: store, tokens and hub are required")
	}
	if cfg.AgentTokenTTL <= 0 {
		cfg.AgentTokenTTL = DefaultAgentTokenTTL
	}
	if cfg.PhoneTokenTTL <= 0 {
		cfg.PhoneTokenTTL = DefaultPhoneTokenTTL
	}
	dummy, err := auth.HashPassword("konnect-timing-placeholder")
	if err != nil {
		return nil, err
	}

	return &Server{
		cfg:       cfg,
		dummyHash: dummy,
		upgrader: websocket.Upgrader{
			ReadBufferSize:  4096,
			WriteBufferSize: 64 * 1024,
			CheckOrigin:     func(*http.Request) bool { return true },
		},
		registerLim: pairing.NewLimiter(20, time.Hour),
		nameLim:     pairing.NewLimiter(10, 5*time.Minute),
		pairLim:     pairing.NewLimiter(10, time.Minute),
		globalLim:   pairing.NewLimiter(60, time.Minute),
	}, nil
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("POST /api/agent/register", s.handleRegister)
	mux.HandleFunc("POST /api/login", s.handleLogin)
	mux.HandleFunc("GET /ws/agent/control", s.handleAgentControl)
	mux.HandleFunc("GET /ws/agent/session/{id}", s.handleAgentSession)
	mux.HandleFunc("GET /ws/phone", s.handlePhone)
	return mux
}

var namePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{1,30}[a-z0-9]$`)

const nameRules = "PC name must be 3 to 32 characters: letters, numbers, dots, dashes or underscores"

func normalizeName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	if !s.registerLim.Allow(s.clientIP(r)) {
		writeError(w, http.StatusTooManyRequests, "too many requests")
		return
	}
	if s.cfg.RegistrationKey != "" {
		given := auth.HashSecret(r.Header.Get("X-Registration-Key"))
		want := auth.HashSecret(s.cfg.RegistrationKey)
		if !auth.EqualHash(given, want) {
			writeError(w, http.StatusUnauthorized, "invalid registration key")
			return
		}
	}

	var req struct {
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}

	name := normalizeName(req.Name)
	if !namePattern.MatchString(name) {
		writeError(w, http.StatusBadRequest, nameRules)
		return
	}
	if err := auth.ValidatePassword(req.Password); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	key := "name:" + name
	if s.nameLim.Blocked(key) {
		writeError(w, http.StatusTooManyRequests, "too many wrong attempts, try again in a few minutes")
		return
	}

	s.regMu.Lock()
	defer s.regMu.Unlock()

	existing, err := s.cfg.Store.GetAgentByName(r.Context(), name)
	switch {
	case err == nil:
		if existing.Revoked || !auth.CheckPassword(existing.PasswordHash, req.Password) {
			s.nameLim.Record(key)
			writeError(w, http.StatusUnauthorized, "that PC name is already taken, or the password is wrong")
			return
		}
		token, err := s.cfg.Tokens.Issue(auth.RoleAgent, existing.ID, "", s.cfg.AgentTokenTTL)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not issue token")
			return
		}
		if err := s.cfg.Store.UpdateTokenHash(r.Context(), existing.ID, auth.HashSecret(token)); err != nil {
			writeError(w, http.StatusInternalServerError, "could not save device")
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{
			"device_id":   existing.ID,
			"agent_token": token,
		})
	case errors.Is(err, store.ErrNotFound):
		hash, err := auth.HashPassword(req.Password)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not save password")
			return
		}
		id := auth.NewID()
		token, err := s.cfg.Tokens.Issue(auth.RoleAgent, id, "", s.cfg.AgentTokenTTL)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not issue token")
			return
		}
		err = s.cfg.Store.Create(r.Context(), store.Device{
			ID:           id,
			Role:         string(auth.RoleAgent),
			Name:         name,
			TokenHash:    auth.HashSecret(token),
			PasswordHash: hash,
		})
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not save device")
			return
		}
		writeJSON(w, http.StatusCreated, map[string]string{
			"device_id":   id,
			"agent_token": token,
		})
	default:
		writeError(w, http.StatusInternalServerError, "could not look up device")
	}
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if !s.pairLim.Allow(s.clientIP(r)) || !s.globalLim.Allow("global") {
		writeError(w, http.StatusTooManyRequests, "too many attempts")
		return
	}

	var req struct {
		Name       string `json:"name"`
		Password   string `json:"password"`
		DeviceName string `json:"device_name"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}

	name := normalizeName(req.Name)
	key := "name:" + name
	if s.nameLim.Blocked(key) {
		writeError(w, http.StatusTooManyRequests, "too many wrong attempts, try again in a few minutes")
		return
	}

	agent, err := s.cfg.Store.GetAgentByName(r.Context(), name)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusInternalServerError, "could not look up device")
		return
	}

	found := err == nil && !agent.Revoked
	hash := s.dummyHash
	if found {
		hash = agent.PasswordHash
	}
	if !auth.CheckPassword(hash, req.Password) || !found {
		s.nameLim.Record(key)
		writeError(w, http.StatusUnauthorized, "wrong PC name or password")
		return
	}

	phoneID := auth.NewID()
	token, err := s.cfg.Tokens.Issue(auth.RolePhone, phoneID, agent.ID, s.cfg.PhoneTokenTTL)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not issue token")
		return
	}

	err = s.cfg.Store.Create(r.Context(), store.Device{
		ID:        phoneID,
		Role:      string(auth.RolePhone),
		Name:      nameOr(req.DeviceName, "phone"),
		AgentID:   agent.ID,
		TokenHash: auth.HashSecret(token),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not save device")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]string{
		"device_id":   phoneID,
		"phone_token": token,
		"agent_id":    agent.ID,
	})
}

func (s *Server) handleAgentControl(w http.ResponseWriter, r *http.Request) {
	claims, err := s.authenticate(r, auth.RoleAgent)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	ws, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	s.cfg.Hub.ServeAgentControl(claims.Subject, ws)
}

func (s *Server) handleAgentSession(w http.ResponseWriter, r *http.Request) {
	claims, err := s.authenticate(r, auth.RoleAgent)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	ws, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	if err := s.cfg.Hub.ServeAgentSession(r.PathValue("id"), claims.Subject, ws); err != nil {
		closeWS(ws, websocket.ClosePolicyViolation, err.Error())
	}
}

func (s *Server) handlePhone(w http.ResponseWriter, r *http.Request) {
	claims, err := s.authenticate(r, auth.RolePhone)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if !s.cfg.Hub.IsOnline(claims.AgentID) {
		writeError(w, http.StatusServiceUnavailable, "pc is offline")
		return
	}
	ws, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	if err := s.cfg.Hub.ServePhone(r.Context(), claims.AgentID, ws); err != nil {
		closeWS(ws, websocket.CloseTryAgainLater, err.Error())
	}
}

func (s *Server) authenticate(r *http.Request, role auth.Role) (auth.Claims, error) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		token = r.URL.Query().Get("token")
	}
	if token == "" {
		return auth.Claims{}, errUnauthorized
	}

	claims, err := s.cfg.Tokens.Verify(token)
	if err != nil || claims.Role != role {
		return auth.Claims{}, errUnauthorized
	}

	device, err := s.cfg.Store.Get(r.Context(), claims.Subject)
	if err != nil || device.Revoked {
		return auth.Claims{}, errUnauthorized
	}
	if !auth.EqualHash(device.TokenHash, auth.HashSecret(token)) {
		return auth.Claims{}, errUnauthorized
	}
	return claims, nil
}

func (s *Server) clientIP(r *http.Request) string {
	if s.cfg.TrustProxy {
		if fwd := r.Header.Get("X-Forwarded-For"); fwd != "" {
			first, _, _ := strings.Cut(fwd, ",")
			return strings.TrimSpace(first)
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func closeWS(ws *websocket.Conn, code int, reason string) {
	_ = ws.WriteControl(
		websocket.CloseMessage,
		websocket.FormatCloseMessage(code, reason),
		time.Now().Add(closeWait),
	)
	ws.Close()
}

func decodeJSON(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodySize)
	return json.NewDecoder(r.Body).Decode(v)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func nameOr(name, fallback string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return fallback
	}
	if len(name) > 64 {
		name = name[:64]
	}
	return name
}
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gorilla/websocket"

	"github.com/Moen-nganga/konnect/internal/agent/capture"
	"github.com/Moen-nganga/konnect/internal/agent/input"
	"github.com/Moen-nganga/konnect/internal/agent/session"
	"github.com/Moen-nganga/konnect/internal/auth"
	"github.com/Moen-nganga/konnect/internal/server/signaling"
	"github.com/Moen-nganga/konnect/internal/transport"
)

const (
	dialTimeout    = 10 * time.Second
	controlReadMax = 60 * time.Second
	controlPing    = 20 * time.Second
	controlWrite   = 10 * time.Second
	minBackoff     = time.Second
	maxBackoff     = 30 * time.Second
	stableAfter    = 30 * time.Second
	maxLogSize     = 1 << 20
)

var (
	errUnauthorized = errors.New("unauthorized")
	errNoPassword   = errors.New("no password is set for this PC: run the agent once in a terminal to choose one, or pass -password")
)

type permanentError struct{ err error }

func (p permanentError) Error() string { return p.err.Error() }
func (p permanentError) Unwrap() error { return p.err }

func permanent(err error) error { return permanentError{err: err} }

type options struct {
	server          string
	registrationKey string
	name            string
	password        string
	credsPath       string
	logFile         string
	nameSet         bool
	registerOnly    bool
}

type credentials struct {
	Server     string `json:"server"`
	Name       string `json:"name"`
	Password   string `json:"password"`
	DeviceID   string `json:"device_id"`
	AgentToken string `json:"agent_token"`
}

type agent struct {
	opts     options
	httpBase string
	wsBase   string
	http     *http.Client
	mgr      *session.Manager
	mu       sync.Mutex
	creds    credentials
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	opts := parseFlags()

	httpBase, wsBase, err := endpoints(opts.server)
	if err != nil {
		return err
	}

	if !opts.nameSet {
		if saved, err := loadCredentials(opts.credsPath); err == nil && saved.Name != "" && saved.Server == httpBase {
			opts.name = saved.Name
		}
	}

	closeLog, err := setupLogging(opts.logFile)
	if err != nil {
		return err
	}
	defer closeLog()

	release, err := acquireSingleInstance()
	if err != nil {
		return err
	}
	defer release()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	capturer, err := waitForCapturer(ctx)
	if err != nil {
		return err
	}
	injector := input.New(input.Config{})
	defer injector.Release()

	a := &agent{
		opts:     opts,
		httpBase: httpBase,
		wsBase:   wsBase,
		http:     &http.Client{Timeout: 15 * time.Second},
		mgr:      session.NewManager(session.Config{}, capturer, injector),
	}

	fresh, err := a.waitForCredentials(ctx)
	if err != nil {
		return err
	}
	if fresh {
		fmt.Fprintf(console, "\nThis PC is ready.\nIn the Konnect app, sign in with the PC name \"%s\" and the password you chose.\n\n", opts.name)
	}
	if opts.registerOnly {
		if !fresh {
			fmt.Fprintf(console, "\nThis PC is already registered as \"%s\".\n\n", opts.name)
		}
		return nil
	}
	log.Printf("signed in as %q, waiting for your phone", opts.name)

	a.runControl(ctx)
	return nil
}

func parseFlags() options {
	server := flag.String("server", envOr("KONNECT_SERVER", "localhost:8080"), "relay server address")
	key := flag.String("registration-key", os.Getenv("KONNECT_REGISTRATION_KEY"), "registration key set on the relay server")
	name := flag.String("name", defaultName(), "name of this PC; you sign in from the phone with this name and your password")
	password := flag.String("password", os.Getenv("KONNECT_PASSWORD"), "password for this PC (asked for on first run if left out)")
	creds := flag.String("credentials", defaultCredsPath(), "where to store this PC's credentials")
	logFile := flag.String("logfile", "", "write messages to this file instead of the console")
	registerOnly := flag.Bool("register-only", false, "register this PC with the server, then exit")
	flag.Parse()

	nameSet := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "name" {
			nameSet = true
		}
	})

	return options{
		nameSet:         nameSet,
		server:          *server,
		registrationKey: *key,
		name:            strings.ToLower(strings.TrimSpace(*name)),
		password:        *password,
		credsPath:       *creds,
		logFile:         *logFile,
		registerOnly:    *registerOnly,
	}
}

func defaultName() string {
	hostname, _ := os.Hostname()
	var sb strings.Builder
	for _, r := range strings.ToLower(hostname) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '.', r == '_', r == '-':
			sb.WriteRune(r)
		default:
			sb.WriteRune('-')
		}
	}
	name := strings.Trim(sb.String(), "-._")
	if len(name) < 3 {
		return "my-pc"
	}
	if len(name) > 32 {
		name = strings.Trim(name[:32], "-._")
	}
	return name
}

func (a *agent) token() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.creds.AgentToken
}

func (a *agent) ensureCredentials(ctx context.Context) (bool, error) {
	saved, _ := loadCredentials(a.opts.credsPath)
	sameTarget := saved.Server == a.httpBase && saved.Name == a.opts.name

	if sameTarget && saved.AgentToken != "" && saved.Password != "" {
		a.mu.Lock()
		a.creds = saved
		a.mu.Unlock()
		log.Printf("using saved credentials for %q", saved.Name)
		return false, nil
	}

	password := a.opts.password
	if password == "" && sameTarget {
		password = saved.Password
	}
	if password == "" {
		entered, err := promptPassword(a.opts.name)
		if err != nil {
			return false, permanent(err)
		}
		password = entered
	}
	if err := auth.ValidatePassword(password); err != nil {
		return false, permanent(err)
	}

	a.mu.Lock()
	a.creds = credentials{Server: a.httpBase, Name: a.opts.name, Password: password}
	a.mu.Unlock()

	if err := a.register(ctx); err != nil {
		return false, err
	}
	return true, nil
}

func (a *agent) register(ctx context.Context) error {
	a.mu.Lock()
	name, password := a.creds.Name, a.creds.Password
	a.mu.Unlock()

	headers := map[string]string{}
	if a.opts.registrationKey != "" {
		headers["X-Registration-Key"] = a.opts.registrationKey
	}

	var out struct {
		DeviceID   string `json:"device_id"`
		AgentToken string `json:"agent_token"`
	}
	body := map[string]string{"name": name, "password": password}
	if err := a.post(ctx, "/api/agent/register", body, &out, headers); err != nil {
		return fmt.Errorf("could not register with the server: %w", err)
	}

	creds := credentials{
		Server:     a.httpBase,
		Name:       name,
		Password:   password,
		DeviceID:   out.DeviceID,
		AgentToken: out.AgentToken,
	}
	if err := saveCredentials(a.opts.credsPath, creds); err != nil {
		return fmt.Errorf("could not save credentials: %w", err)
	}

	a.mu.Lock()
	a.creds = creds
	a.mu.Unlock()
	log.Printf("registered as %q (device %s)", name, creds.DeviceID)
	return nil
}

func promptPassword(name string) (string, error) {
	fmt.Printf("Choose a password for \"%s\" (%d to %d characters).\n", name, auth.MinPasswordLength, auth.MaxPasswordLength)
	fmt.Print("Password: ")
	first, err := readPassword()
	if err != nil {
		return "", errNoPassword
	}
	fmt.Print("Repeat password: ")
	second, err := readPassword()
	if err != nil {
		return "", errNoPassword
	}
	if first != second {
		return "", errors.New("the two passwords did not match")
	}
	return first, nil
}

func (a *agent) runControl(ctx context.Context) {
	backoff := minBackoff
	for {
		connectedFor, err := a.controlOnce(ctx)
		if ctx.Err() != nil {
			return
		}

		if errors.Is(err, errUnauthorized) {
			log.Printf("the server no longer recognises this PC, registering again")
			if regErr := a.register(ctx); regErr != nil {
				log.Printf("%v", regErr)
			}
		} else {
			log.Printf("control connection lost: %v", err)
		}

		if connectedFor >= stableAfter {
			backoff = minBackoff
		}
		log.Printf("reconnecting in %s", backoff)

		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, maxBackoff)
	}
}

func (a *agent) controlOnce(ctx context.Context) (time.Duration, error) {
	ws, resp, err := a.dial(ctx, a.wsBase+"/ws/agent/control")
	if err != nil {
		if resp != nil && resp.StatusCode == http.StatusUnauthorized {
			return 0, errUnauthorized
		}
		return 0, err
	}
	defer ws.Close()

	stopWatch := make(chan struct{})
	defer close(stopWatch)
	go func() {
		select {
		case <-ctx.Done():
			ws.Close()
		case <-stopWatch:
		}
	}()

	ws.SetReadLimit(4096)
	_ = ws.SetReadDeadline(time.Now().Add(controlReadMax))
	defaultPing := ws.PingHandler()
	ws.SetPingHandler(func(data string) error {
		_ = ws.SetReadDeadline(time.Now().Add(controlReadMax))
		return defaultPing(data)
	})

	ws.SetPongHandler(func(string) error {
		return ws.SetReadDeadline(time.Now().Add(controlReadMax))
	})
	go func() {
		ticker := time.NewTicker(controlPing)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-stopWatch:
				return
			case <-ticker.C:
				if err := ws.WriteControl(websocket.PingMessage, nil, time.Now().Add(controlWrite)); err != nil {
					ws.Close()
					return
				}
			}
		}
	}()

	log.Printf("connected to relay, waiting for your phone")
	start := time.Now()

	for {
		var msg signaling.ControlMessage
		if err := ws.ReadJSON(&msg); err != nil {
			return time.Since(start), err
		}
		_ = ws.SetReadDeadline(time.Now().Add(controlReadMax))

		if msg.Type == signaling.ControlIncoming && msg.SessionID != "" {
			go a.handleSession(ctx, msg.SessionID)
		}
	}
}

func (a *agent) handleSession(ctx context.Context, id string) {
	ws, _, err := a.dial(ctx, a.wsBase+"/ws/agent/session/"+url.PathEscape(id))
	if err != nil {
		log.Printf("could not open session %s: %v", id, err)
		return
	}

	log.Printf("phone connected (session %s)", id)
	err = a.mgr.Serve(ctx, transport.NewWSConn(ws))
	if err != nil && !errors.Is(err, context.Canceled) {
		log.Printf("session %s ended: %v", id, err)
		return
	}
	log.Printf("session %s ended", id)
}

func (a *agent) dial(ctx context.Context, target string) (*websocket.Conn, *http.Response, error) {
	dialer := websocket.Dialer{
		HandshakeTimeout: dialTimeout,
		Proxy:            http.ProxyFromEnvironment,
		ReadBufferSize:   4096,
		WriteBufferSize:  64 * 1024,
	}
	header := http.Header{"Authorization": []string{"Bearer " + a.token()}}
	return dialer.DialContext(ctx, target, header)
}

func (a *agent) post(ctx context.Context, path string, in, out any, headers map[string]string) error {
	var body io.Reader
	if in != nil {
		data, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.httpBase+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := a.http.Do(req)
	if err != nil {
		return fmt.Errorf("could not reach the server: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		msg := serverMessage(resp)
		if resp.StatusCode == http.StatusUnauthorized {
			return fmt.Errorf("%w: %s", errUnauthorized, msg)
		}
		return errors.New(msg)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(out)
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

func endpoints(server string) (string, string, error) {
	s := strings.TrimSpace(server)
	if s == "" {
		return "", "", errors.New("a server address is required (use -server or KONNECT_SERVER)")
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

func defaultCredsPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "agent.json"
	}
	return filepath.Join(dir, "konnect", "agent.json")
}

func loadCredentials(path string) (credentials, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return credentials{}, err
	}
	var creds credentials
	if err := json.Unmarshal(data, &creds); err != nil {
		return credentials{}, err
	}
	return creds, nil
}

func saveCredentials(path string, creds credentials) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(creds, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

var console io.Writer = os.Stdout

func setupLogging(path string) (func(), error) {
	if path == "" {
		return func() {}, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}

	flags := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	if info, err := os.Stat(path); err == nil && info.Size() > maxLogSize {
		flags = os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	}
	f, err := os.OpenFile(path, flags, 0o600)
	if err != nil {
		return nil, err
	}

	log.SetOutput(f)
	console = f
	return func() { f.Close() }, nil
}

func waitForCapturer(ctx context.Context) (*capture.Capturer, error) {
	delay := time.Second
	for {
		c, err := capture.New(capture.Config{})
		if err == nil {
			return c, nil
		}
		log.Printf("screen capture is not ready yet: %v", err)

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(delay):
		}
		delay = min(delay*2, 15*time.Second)
	}
}

func (a *agent) waitForCredentials(ctx context.Context) (bool, error) {
	delay := minBackoff
	for {
		fresh, err := a.ensureCredentials(ctx)
		if err == nil {
			return fresh, nil
		}
		var perm permanentError
		if errors.As(err, &perm) || errors.Is(err, errUnauthorized) {
			return false, err
		}
		log.Printf("%v; trying again in %s", err, delay)

		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(delay):
		}
		delay = min(delay*2, maxBackoff)
	}
}
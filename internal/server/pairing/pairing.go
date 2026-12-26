package pairing

import (
	"errors"
	"sync"
	"time"

	"github.com/Moen-nganga/konnect/internal/auth"
)

const DefaultTTL = 5 * time.Minute

var (
	ErrInvalidCode = errors.New("pairing: invalid code")
	ErrExpiredCode = errors.New("pairing: code expired")
)

type entry struct {
	agentID string
	expires time.Time
}

type Service struct {
	mu      sync.Mutex
	ttl     time.Duration
	codes   map[string]entry
	byAgent map[string]string
}

func NewService(ttl time.Duration) *Service {
	if ttl <= 0 {
		ttl = DefaultTTL
	}
	return &Service{
		ttl:     ttl,
		codes:   make(map[string]entry),
		byAgent: make(map[string]string),
	}
}

func (s *Service) Issue(agentID string) (string, time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	s.purgeLocked(now)

	if old, ok := s.byAgent[agentID]; ok {
		delete(s.codes, old)
	}

	code := auth.NewPairingCode()
	hash := auth.HashSecret(auth.NormalizeCode(code))
	expires := now.Add(s.ttl)

	s.codes[hash] = entry{agentID: agentID, expires: expires}
	s.byAgent[agentID] = hash
	return code, expires
}

func (s *Service) Redeem(code string) (string, error) {
	hash := auth.HashSecret(auth.NormalizeCode(code))

	s.mu.Lock()
	defer s.mu.Unlock()

	e, ok := s.codes[hash]
	if !ok {
		return "", ErrInvalidCode
	}
	delete(s.codes, hash)
	if s.byAgent[e.agentID] == hash {
		delete(s.byAgent, e.agentID)
	}
	if time.Now().After(e.expires) {
		return "", ErrExpiredCode
	}
	return e.agentID, nil
}

func (s *Service) purgeLocked(now time.Time) {
	for hash, e := range s.codes {
		if now.After(e.expires) {
			delete(s.codes, hash)
			if s.byAgent[e.agentID] == hash {
				delete(s.byAgent, e.agentID)
			}
		}
	}
}

type Limiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	hits   map[string][]time.Time
}

func NewLimiter(max int, window time.Duration) *Limiter {
	return &Limiter{
		max:    max,
		window: window,
		hits:   make(map[string][]time.Time),
	}
}

func (l *Limiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	cutoff := now.Add(-l.window)

	if len(l.hits) > 1024 {
		for k, times := range l.hits {
			if len(times) == 0 || times[len(times)-1].Before(cutoff) {
				delete(l.hits, k)
			}
		}
	}

	recent := l.hits[key][:0]
	for _, t := range l.hits[key] {
		if t.After(cutoff) {
			recent = append(recent, t)
		}
	}
	if len(recent) >= l.max {
		l.hits[key] = recent
		return false
	}
	l.hits[key] = append(recent, now)
	return true
}

func (l *Limiter) recentLocked(key string, now time.Time) []time.Time {
	cutoff := now.Add(-l.window)
	recent := l.hits[key][:0]
	for _, t := range l.hits[key] {
		if t.After(cutoff) {
			recent = append(recent, t)
		}
	}
	return recent
}

func (l *Limiter) Blocked(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	recent := l.recentLocked(key, time.Now())
	l.hits[key] = recent
	return len(recent) >= l.max
}

func (l *Limiter) Record(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	l.hits[key] = append(l.recentLocked(key, now), now)
}
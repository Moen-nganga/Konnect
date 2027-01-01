package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

var ErrNotFound = errors.New("store: not found")

const schema = `
CREATE TABLE IF NOT EXISTS devices (
	id         TEXT PRIMARY KEY,
	role       TEXT NOT NULL,
	name       TEXT NOT NULL,
	agent_id   TEXT NOT NULL DEFAULT '',
	token_hash TEXT NOT NULL,
	created_at INTEGER NOT NULL,
	revoked    INTEGER NOT NULL DEFAULT 0,
	password_hash TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_devices_agent ON devices(agent_id);
`

type Device struct {
	ID           string
	Role         string
	Name         string
	AgentID      string
	TokenHash    string
	PasswordHash string
	CreatedAt    time.Time
	Revoked      bool
}

type Store struct {
	db       *sql.DB
	postgres bool
}

func Open(target string) (*Store, error) {
	if IsPostgresURL(target) {
		return openPostgres(target)
	}
	return openSQLite(target)
}

func openSQLite(path string) (*Store, error) {
	dsn := path + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if _, err := db.ExecContext(ctx, schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("store: migrate: %w", err)
	}
	if _, err := db.ExecContext(ctx, `ALTER TABLE devices ADD COLUMN password_hash TEXT NOT NULL DEFAULT ''`); err != nil && !strings.Contains(err.Error(), "duplicate column") {
		db.Close()
		return nil, fmt.Errorf("store: migrate: %w", err)
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) Create(ctx context.Context, d Device) error {
	if d.CreatedAt.IsZero() {
		d.CreatedAt = time.Now()
	}
	_, err := s.db.ExecContext(ctx,
		s.bind(`INSERT INTO devices (id, role, name, agent_id, token_hash, password_hash, created_at, revoked)
		 VALUES (?, ?, ?, ?, ?, ?, ?, 0)`),
		d.ID, d.Role, d.Name, d.AgentID, d.TokenHash, d.PasswordHash, d.CreatedAt.Unix(),
	)
	return err
}

const deviceColumns = `id, role, name, agent_id, token_hash, password_hash, created_at, revoked`

func scanDevice(row *sql.Row) (Device, error) {
	var (
		d       Device
		created int64
		revoked int
	)
	err := row.Scan(&d.ID, &d.Role, &d.Name, &d.AgentID, &d.TokenHash, &d.PasswordHash, &created, &revoked)
	if errors.Is(err, sql.ErrNoRows) {
		return Device{}, ErrNotFound
	}
	if err != nil {
		return Device{}, err
	}
	d.CreatedAt = time.Unix(created, 0)
	d.Revoked = revoked != 0
	return d, nil
}

func (s *Store) Get(ctx context.Context, id string) (Device, error) {
	return scanDevice(s.db.QueryRowContext(ctx,
		s.bind(`SELECT `+deviceColumns+` FROM devices WHERE id = ?`), id))
}

func (s *Store) GetAgentByName(ctx context.Context, name string) (Device, error) {
	return scanDevice(s.db.QueryRowContext(ctx,
		s.bind(`SELECT `+deviceColumns+` FROM devices WHERE role = 'agent' AND name = ?
		 ORDER BY created_at DESC LIMIT 1`), name))
}

func (s *Store) UpdateTokenHash(ctx context.Context, id, tokenHash string) error {
	res, err := s.db.ExecContext(ctx, s.bind(`UPDATE devices SET token_hash = ? WHERE id = ?`), tokenHash, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) Revoke(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx,
		s.bind(`UPDATE devices SET revoked = 1 WHERE id = ? OR agent_id = ?`), id, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
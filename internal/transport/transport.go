package transport

import (
	"context"
	"errors"

	"github.com/Moen-nganga/konnect/internal/protocol"
)

var ErrClosed = errors.New("transport: connection closed")

type Conn interface {
	Send(ctx context.Context, env protocol.Envelope) error
	Receive(ctx context.Context) (protocol.Envelope, error)
	Close() error
}

type Handler func(ctx context.Context, conn Conn)
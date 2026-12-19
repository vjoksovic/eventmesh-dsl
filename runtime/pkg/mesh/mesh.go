// Package mesh provides the shared runtime infrastructure for EventMesh Go microservices:
// configuration, RabbitMQ messaging (publish/consume), JSON serialization, HTTP server,
// and structured logging.
package mesh

import (
	"errors"
	"log/slog"
	"os"
)

// ErrNotImplemented is returned by stubbed runtime methods until their concrete
// transport/server implementation is provided.
var ErrNotImplemented = errors.New("mesh: not implemented")

// NewLogger returns a structured JSON logger tagged with the given service name.
func NewLogger(serviceName string) *slog.Logger {
	handler := slog.NewJSONHandler(os.Stdout, nil)
	return slog.New(handler).With("service", serviceName)
}

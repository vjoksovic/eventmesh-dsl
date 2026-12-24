// Package mesh provides the shared runtime infrastructure for EventMesh Go microservices:
// configuration, RabbitMQ messaging (publish/consume), JSON serialization, HTTP server,
// and structured logging.
package mesh

import (
	"io"
	"log/slog"
	"os"
	"strings"
)

// NewLogger returns a structured JSON logger writing to os.Stdout, tagged with
// serviceName and configured with LOG_LEVEL (DEBUG, INFO, WARN, ERROR; default INFO).
func NewLogger(serviceName string) *slog.Logger {
	return NewLoggerWithWriter(serviceName, os.Stdout, parseLogLevel(os.Getenv("LOG_LEVEL")))
}

// NewLoggerWithWriter returns a structured JSON logger writing to w at the given level.
func NewLoggerWithWriter(serviceName string, w io.Writer, level slog.Level) *slog.Logger {
	if w == nil {
		w = os.Stdout
	}
	handler := slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level})
	if serviceName == "" {
		return slog.New(handler)
	}
	return slog.New(handler).With("service", serviceName)
}

func parseLogLevel(raw string) slog.Level {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "DEBUG":
		return slog.LevelDebug
	case "WARN", "WARNING":
		return slog.LevelWarn
	case "ERROR":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

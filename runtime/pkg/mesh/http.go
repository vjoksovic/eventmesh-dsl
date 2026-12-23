package mesh

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"
)

const (
	defaultReadHeaderTimeout = 10 * time.Second
	defaultShutdownTimeout   = 10 * time.Second
)

// HTTPServer wraps Go's standard http.ServeMux and http.Server with a minimal
// API consumed by generated HTTP routers and app bootstraps.
type HTTPServer struct {
	addr            string
	mux             *http.ServeMux
	shutdownTimeout time.Duration

	mu        sync.Mutex
	logger    *slog.Logger
	server    *http.Server
	boundAddr string
}

// NewHTTPServer creates a new HTTPServer bound to addr (e.g. ":8081").
func NewHTTPServer(addr string) *HTTPServer {
	return &HTTPServer{
		addr:            addr,
		mux:             http.NewServeMux(),
		shutdownTimeout: defaultShutdownTimeout,
	}
}

// SetLogger attaches a structured logger for HTTP request and lifecycle logging.
func (s *HTTPServer) SetLogger(logger *slog.Logger) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.logger = logger
}

// Addr returns the listener address once started, or the configured address beforehand.
func (s *HTTPServer) Addr() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.boundAddr != "" {
		return s.boundAddr
	}
	return s.addr
}

// Handle registers handler for an HTTP method and path pattern (e.g. "POST", "/orders").
func (s *HTTPServer) Handle(method, pattern string, handler http.HandlerFunc) {
	s.mux.HandleFunc(fmt.Sprintf("%s %s", method, pattern), handler)
}

// Handler returns the underlying http.Handler (useful for testing with httptest).
func (s *HTTPServer) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		logger := s.logger
		s.mu.Unlock()

		if logger == nil {
			s.mux.ServeHTTP(w, r)
			return
		}

		start := time.Now()
		rec := &statusResponseWriter{ResponseWriter: w, status: http.StatusOK}
		s.mux.ServeHTTP(rec, r)
		logger.Info("http request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}

// Start begins serving HTTP requests and blocks until ctx is cancelled,
// performing a graceful shutdown before returning.
func (s *HTTPServer) Start(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	ln, err := net.Listen("tcp", s.addr)
	if err != nil {
		return fmt.Errorf("mesh: listen on %s: %w", s.addr, err)
	}

	srv := &http.Server{
		Addr:              ln.Addr().String(),
		Handler:           s.Handler(),
		ReadHeaderTimeout: defaultReadHeaderTimeout,
	}

	s.mu.Lock()
	s.server = srv
	s.boundAddr = ln.Addr().String()
	logger := s.logger
	timeout := s.shutdownTimeout
	s.mu.Unlock()

	if logger != nil {
		logger.Info("http server listening", "addr", ln.Addr().String())
	}

	errCh := make(chan error, 1)
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		if logger != nil {
			logger.Info("http server shutting down", "addr", ln.Addr().String())
		}
		shutdownErr := srv.Shutdown(shutdownCtx)
		serveErr := <-errCh
		return errors.Join(shutdownErr, serveErr)
	}
}

// Shutdown gracefully stops the HTTP server.
func (s *HTTPServer) Shutdown(ctx context.Context) error {
	s.mu.Lock()
	srv := s.server
	s.mu.Unlock()

	if srv == nil {
		return nil
	}
	return srv.Shutdown(ctx)
}

type statusResponseWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusResponseWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

// WriteJSON writes v as a JSON response with the given HTTP status code.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// WriteError writes a JSON error payload with the given HTTP status code.
func WriteError(w http.ResponseWriter, status int, msg string) {
	WriteJSON(w, status, map[string]string{"error": msg})
}

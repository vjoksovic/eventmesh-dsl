package mesh

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

// HTTPServer wraps Go's standard http.ServeMux and http.Server with a minimal
// API consumed by generated HTTP routers and app bootstraps.
type HTTPServer struct {
	addr string
	mux  *http.ServeMux
}

// NewHTTPServer creates a new HTTPServer bound to addr (e.g. ":8081").
func NewHTTPServer(addr string) *HTTPServer {
	return &HTTPServer{
		addr: addr,
		mux:  http.NewServeMux(),
	}
}

// Handle registers handler for an HTTP method and path pattern (e.g. "POST", "/orders").
func (s *HTTPServer) Handle(method, pattern string, handler http.HandlerFunc) {
	s.mux.HandleFunc(fmt.Sprintf("%s %s", method, pattern), handler)
}

// Handler returns the underlying http.Handler (useful for testing with httptest).
func (s *HTTPServer) Handler() http.Handler {
	return s.mux
}

// Start begins serving HTTP requests and blocks until ctx is cancelled.
func (s *HTTPServer) Start(ctx context.Context) error {
	_ = ctx
	return ErrNotImplemented
}

// Shutdown gracefully stops the HTTP server.
func (s *HTTPServer) Shutdown(ctx context.Context) error {
	_ = ctx
	return ErrNotImplemented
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

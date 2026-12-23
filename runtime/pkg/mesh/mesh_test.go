package mesh

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestConfigHelpers(t *testing.T) {
	cfg := Config{
		ServiceName: "order-service",
		BrokerHost:  "rabbitmq",
		BrokerPort:  5672,
		Exchange:    "ecommerce.events",
		HTTPPort:    8081,
	}

	if got, want := cfg.AMQPURL(), "amqp://guest:guest@rabbitmq:5672/"; got != want {
		t.Fatalf("AMQPURL() = %q, want %q", got, want)
	}
	if got, want := cfg.HTTPAddr(), ":8081"; got != want {
		t.Fatalf("HTTPAddr() = %q, want %q", got, want)
	}

	t.Setenv("SERVICE_NAME", "custom-orders")
	t.Setenv("BROKER_HOST", "localhost")
	t.Setenv("BROKER_PORT", "5673")
	t.Setenv("BROKER_USER", "app")
	t.Setenv("BROKER_PASSWORD", "secret")
	t.Setenv("BROKER_EXCHANGE", "custom.exchange")
	t.Setenv("HTTP_PORT", "9090")

	loaded := LoadConfigFromEnv(cfg)
	if loaded.ServiceName != "custom-orders" ||
		loaded.BrokerHost != "localhost" ||
		loaded.BrokerPort != 5673 ||
		loaded.Exchange != "custom.exchange" ||
		loaded.HTTPPort != 9090 {
		t.Fatalf("LoadConfigFromEnv() = %+v, expected env overrides", loaded)
	}
	if got, want := loaded.AMQPURL(), "amqp://app:secret@localhost:5673/"; got != want {
		t.Fatalf("AMQPURL() with credentials = %q, want %q", got, want)
	}
}

func TestConfigServicePortFallbackAndInvalidPorts(t *testing.T) {
	cfg := Config{BrokerHost: "rabbitmq", BrokerPort: 5672, HTTPPort: 8081}

	t.Setenv("HTTP_PORT", "")
	t.Setenv("SERVICE_PORT", "8099")
	t.Setenv("BROKER_PORT", "not-a-number")

	loaded := LoadConfigFromEnv(cfg)
	if loaded.HTTPPort != 8099 {
		t.Fatalf("HTTPPort = %d, want 8099 from SERVICE_PORT fallback", loaded.HTTPPort)
	}
	if loaded.BrokerPort != 5672 {
		t.Fatalf("BrokerPort = %d, want default 5672 on invalid env value", loaded.BrokerPort)
	}
}

func TestJSONEventHelpers(t *testing.T) {
	type sample struct {
		OrderID string `json:"orderId"`
	}

	data, err := MarshalEvent(sample{OrderID: "abc-123"})
	if err != nil {
		t.Fatalf("MarshalEvent() error: %v", err)
	}

	var decoded sample
	if err := UnmarshalEvent(data, &decoded); err != nil {
		t.Fatalf("UnmarshalEvent() error: %v", err)
	}
	if decoded.OrderID != "abc-123" {
		t.Fatalf("decoded OrderID = %q, want %q", decoded.OrderID, "abc-123")
	}
}

func TestHTTPServerRoutingAndRequestLogging(t *testing.T) {
	var logBuf bytes.Buffer
	srv := NewHTTPServer(":8081")
	srv.SetLogger(NewLoggerWithWriter("order-service", &logBuf, slog.LevelInfo))
	srv.Handle(http.MethodGet, "/orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		WriteJSON(w, http.StatusOK, map[string]string{"id": r.PathValue("id")})
	})

	req := httptest.NewRequest(http.MethodGet, "/orders/42", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var entry map[string]any
	if err := json.Unmarshal(logBuf.Bytes(), &entry); err != nil {
		t.Fatalf("structured log is not valid JSON: %v (output: %q)", err, logBuf.String())
	}
	if entry["service"] != "order-service" || entry["method"] != "GET" || entry["path"] != "/orders/42" {
		t.Fatalf("unexpected log entry: %+v", entry)
	}
}

func TestHTTPServerStartAndGracefulShutdown(t *testing.T) {
	srv := NewHTTPServer("127.0.0.1:0")
	srv.Handle(http.MethodGet, "/health", func(w http.ResponseWriter, _ *http.Request) {
		WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.Start(ctx)
	}()

	// Wait until listener binds to an ephemeral port.
	deadline := time.Now().Add(2 * time.Second)
	var addr string
	for time.Now().Before(deadline) {
		addr = srv.Addr()
		if addr != "127.0.0.1:0" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if addr == "127.0.0.1:0" {
		cancel()
		t.Fatal("server did not bind to an ephemeral port in time")
	}

	resp, err := http.Get(fmt.Sprintf("http://%s/health", addr))
	if err != nil {
		cancel()
		t.Fatalf("GET /health error: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		cancel()
		t.Fatalf("GET /health status = %d, want 200", resp.StatusCode)
	}

	// Trigger graceful shutdown via context cancellation.
	cancel()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("Start() returned error on graceful shutdown: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Start() did not return after context cancellation")
	}
}

func TestHTTPServerShutdownBeforeStartIsNoop(t *testing.T) {
	srv := NewHTTPServer(":8081")
	if err := srv.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown() before Start() error = %v, want nil", err)
	}
}

func TestNewLoggerStructuredOutputAndLevels(t *testing.T) {
	if logger := NewLogger("order-service"); logger == nil {
		t.Fatal("NewLogger() returned nil")
	}

	var buf bytes.Buffer
	logger := NewLoggerWithWriter("payment-service", &buf, slog.LevelWarn)
	logger.Info("ignored info message")
	logger.Warn("payment retried", "orderId", "ord-7")

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("log output is not valid JSON: %v (raw: %q)", err, buf.String())
	}
	if entry["level"] != "WARN" || entry["service"] != "payment-service" || entry["orderId"] != "ord-7" {
		t.Fatalf("unexpected structured log entry: %+v", entry)
	}

	if got := parseLogLevel("debug"); got != slog.LevelDebug {
		t.Fatalf("parseLogLevel(debug) = %v, want DEBUG", got)
	}
	if got := parseLogLevel("ERROR"); got != slog.LevelError {
		t.Fatalf("parseLogLevel(ERROR) = %v, want ERROR", got)
	}
	if got := parseLogLevel(""); got != slog.LevelInfo {
		t.Fatalf("parseLogLevel(\"\") = %v, want INFO", got)
	}
}

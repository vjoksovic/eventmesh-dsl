package mesh

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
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

	t.Setenv("BROKER_HOST", "localhost")
	t.Setenv("HTTP_PORT", "9090")
	loaded := LoadConfigFromEnv(cfg)
	if loaded.BrokerHost != "localhost" || loaded.HTTPPort != 9090 {
		t.Fatalf("LoadConfigFromEnv() = %+v, expected env overrides", loaded)
	}
}

func TestBrokerClientStubAPI(t *testing.T) {
	ctx := context.Background()
	client, err := NewBrokerClient(ctx, Config{BrokerHost: "rabbitmq", BrokerPort: 5672})
	if err != nil {
		t.Fatalf("NewBrokerClient() unexpected error: %v", err)
	}
	defer func() {
		if err := client.Close(); err != nil {
			t.Fatalf("Close() unexpected error: %v", err)
		}
	}()

	if err := client.EnsureExchange(ctx, "ecommerce.events"); !errors.Is(err, ErrNotImplemented) {
		t.Fatalf("EnsureExchange() error = %v, want ErrNotImplemented", err)
	}
	if err := client.EnsureQueue(ctx, "ecommerce.events", "q", "OrderCreated"); !errors.Is(err, ErrNotImplemented) {
		t.Fatalf("EnsureQueue() error = %v, want ErrNotImplemented", err)
	}
	if err := client.Publish(ctx, "ecommerce.events", "OrderCreated", map[string]string{"id": "1"}); !errors.Is(err, ErrNotImplemented) {
		t.Fatalf("Publish() error = %v, want ErrNotImplemented", err)
	}
	if err := client.Consume(ctx, "q", func(context.Context, []byte) error { return nil }); !errors.Is(err, ErrNotImplemented) {
		t.Fatalf("Consume() error = %v, want ErrNotImplemented", err)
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

func TestHTTPServerStubAPI(t *testing.T) {
	srv := NewHTTPServer(":8081")
	srv.Handle(http.MethodGet, "/orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		WriteJSON(w, http.StatusOK, map[string]string{"id": r.PathValue("id")})
	})

	req := httptest.NewRequest(http.MethodGet, "/orders/42", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if err := srv.Start(context.Background()); !errors.Is(err, ErrNotImplemented) {
		t.Fatalf("Start() error = %v, want ErrNotImplemented", err)
	}
}

func TestNewLogger(t *testing.T) {
	if logger := NewLogger("order-service"); logger == nil {
		t.Fatal("NewLogger() returned nil")
	}
}

//go:build integration

package mesh

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"
	"time"
)

type testOrderCreated struct {
	OrderID     string    `json:"orderId"`
	CustomerID  string    `json:"customerId"`
	TotalAmount float64   `json:"totalAmount"`
	CreatedAt   time.Time `json:"createdAt"`
}

func integrationConfig(t *testing.T) Config {
	t.Helper()
	return LoadConfigFromEnv(Config{
		ServiceName: "mesh-integration-test",
		BrokerHost:  "127.0.0.1",
		BrokerPort:  5672,
		Exchange:    fmt.Sprintf("eventmesh.test.%d", time.Now().UnixNano()),
		HTTPPort:    0,
	})
}

func newIntegrationClient(t *testing.T, cfg Config) BrokerClient {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	client, err := NewBrokerClient(ctx, cfg)
	if err != nil {
		t.Fatalf("NewBrokerClient(%s) failed (is RabbitMQ running locally?): %v", cfg.AMQPURL(), err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Errorf("client.Close() error: %v", err)
		}
	})
	return client
}

func TestIntegrationRabbitMQPublishConsumeAck(t *testing.T) {
	cfg := integrationConfig(t)
	client := newIntegrationClient(t, cfg)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	queue := cfg.Exchange + ".payment-service.OrderCreated"
	if err := client.EnsureExchange(ctx, cfg.Exchange); err != nil {
		t.Fatalf("EnsureExchange() error: %v", err)
	}
	if err := client.EnsureQueue(ctx, cfg.Exchange, queue, "OrderCreated"); err != nil {
		t.Fatalf("EnsureQueue() error: %v", err)
	}

	want := testOrderCreated{
		OrderID:     "ord-100",
		CustomerID:  "cust-42",
		TotalAmount: 250.75,
		CreatedAt:   time.Now().UTC().Truncate(time.Millisecond),
	}

	gotCh := make(chan testOrderCreated, 1)
	consumeCtx, stopConsume := context.WithCancel(ctx)
	consumeErrCh := make(chan error, 1)
	go func() {
		consumeErrCh <- client.Consume(consumeCtx, queue, func(_ context.Context, body []byte) error {
			var ev testOrderCreated
			if err := UnmarshalEvent(body, &ev); err != nil {
				return err
			}
			gotCh <- ev
			stopConsume()
			return nil
		})
	}()

	if err := client.Publish(ctx, cfg.Exchange, "OrderCreated", want); err != nil {
		stopConsume()
		t.Fatalf("Publish() error: %v", err)
	}

	select {
	case got := <-gotCh:
		if got != want {
			t.Fatalf("consumed event = %+v, want %+v", got, want)
		}
	case <-ctx.Done():
		t.Fatalf("timed out waiting for OrderCreated delivery: %v", ctx.Err())
	}

	if err := <-consumeErrCh; !errors.Is(err, context.Canceled) {
		t.Fatalf("Consume() exit error = %v, want context.Canceled", err)
	}
}

func TestIntegrationRabbitMQFanOutMultipleSubscribers(t *testing.T) {
	cfg := integrationConfig(t)
	client := newIntegrationClient(t, cfg)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := client.EnsureExchange(ctx, cfg.Exchange); err != nil {
		t.Fatalf("EnsureExchange() error: %v", err)
	}

	qPayment := cfg.Exchange + ".payment-service.OrderCreated"
	qAnalytics := cfg.Exchange + ".analytics-service.OrderCreated"
	qUnrelated := cfg.Exchange + ".order-service.PaymentProcessed"

	for _, binding := range []struct {
		queue      string
		routingKey string
	}{
		{qPayment, "OrderCreated"},
		{qAnalytics, "OrderCreated"},
		{qUnrelated, "PaymentProcessed"},
	} {
		if err := client.EnsureQueue(ctx, cfg.Exchange, binding.queue, binding.routingKey); err != nil {
			t.Fatalf("EnsureQueue(%s) error: %v", binding.queue, err)
		}
	}

	paymentGot := make(chan string, 1)
	analyticsGot := make(chan string, 1)
	var unrelatedCount atomic.Int32

	consumeCtx, stopConsume := context.WithCancel(ctx)
	defer stopConsume()

	go func() {
		_ = client.Consume(consumeCtx, qPayment, func(_ context.Context, body []byte) error {
			var ev testOrderCreated
			if err := UnmarshalEvent(body, &ev); err != nil {
				return err
			}
			paymentGot <- ev.OrderID
			return nil
		})
	}()
	go func() {
		_ = client.Consume(consumeCtx, qAnalytics, func(_ context.Context, body []byte) error {
			var ev testOrderCreated
			if err := UnmarshalEvent(body, &ev); err != nil {
				return err
			}
			analyticsGot <- ev.OrderID
			return nil
		})
	}()
	go func() {
		_ = client.Consume(consumeCtx, qUnrelated, func(_ context.Context, _ []byte) error {
			unrelatedCount.Add(1)
			return nil
		})
	}()

	if err := client.Publish(ctx, cfg.Exchange, "OrderCreated", testOrderCreated{OrderID: "ord-fanout"}); err != nil {
		t.Fatalf("Publish() error: %v", err)
	}

	for name, ch := range map[string]chan string{"payment": paymentGot, "analytics": analyticsGot} {
		select {
		case id := <-ch:
			if id != "ord-fanout" {
				t.Fatalf("%s received OrderID = %q, want ord-fanout", name, id)
			}
		case <-ctx.Done():
			t.Fatalf("timed out waiting for %s subscriber", name)
		}
	}

	// Give unrelated consumer a brief window to confirm no cross-routing happened.
	time.Sleep(150 * time.Millisecond)
	if got := unrelatedCount.Load(); got != 0 {
		t.Fatalf("unrelated PaymentProcessed queue received %d messages, want 0", got)
	}
}

func TestIntegrationRabbitMQConsumeNackDoesNotRequeuePoisonMessage(t *testing.T) {
	cfg := integrationConfig(t)
	client := newIntegrationClient(t, cfg)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	queue := cfg.Exchange + ".nack-service.OrderCreated"
	if err := client.EnsureExchange(ctx, cfg.Exchange); err != nil {
		t.Fatalf("EnsureExchange() error: %v", err)
	}
	if err := client.EnsureQueue(ctx, cfg.Exchange, queue, "OrderCreated"); err != nil {
		t.Fatalf("EnsureQueue() error: %v", err)
	}

	// Publish a message that the handler will reject (Nack), followed by a valid one (Ack).
	if err := client.Publish(ctx, cfg.Exchange, "OrderCreated", testOrderCreated{OrderID: "poison"}); err != nil {
		t.Fatalf("Publish(poison) error: %v", err)
	}
	if err := client.Publish(ctx, cfg.Exchange, "OrderCreated", testOrderCreated{OrderID: "good"}); err != nil {
		t.Fatalf("Publish(good) error: %v", err)
	}

	var poisonSeen atomic.Int32
	goodCh := make(chan string, 1)

	consumeCtx, stopConsume := context.WithCancel(ctx)
	consumeErrCh := make(chan error, 1)
	go func() {
		consumeErrCh <- client.Consume(consumeCtx, queue, func(_ context.Context, body []byte) error {
			var ev testOrderCreated
			if err := UnmarshalEvent(body, &ev); err != nil {
				return err
			}
			if ev.OrderID == "poison" {
				poisonSeen.Add(1)
				return errors.New("simulated handler failure")
			}
			goodCh <- ev.OrderID
			stopConsume()
			return nil
		})
	}()

	select {
	case id := <-goodCh:
		if id != "good" {
			t.Fatalf("received %q, want good", id)
		}
	case <-ctx.Done():
		t.Fatalf("timed out waiting for good message after Nack: %v", ctx.Err())
	}

	if err := <-consumeErrCh; !errors.Is(err, context.Canceled) {
		t.Fatalf("Consume() exit error = %v, want context.Canceled", err)
	}
	if got := poisonSeen.Load(); got != 1 {
		t.Fatalf("poison message delivered %d times, want exactly 1 (no requeue)", got)
	}
}

func TestIntegrationHTTPToRabbitMQFlow(t *testing.T) {
	cfg := integrationConfig(t)
	client := newIntegrationClient(t, cfg)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	queue := cfg.Exchange + ".notification-service.OrderCreated"
	if err := client.EnsureExchange(ctx, cfg.Exchange); err != nil {
		t.Fatalf("EnsureExchange() error: %v", err)
	}
	if err := client.EnsureQueue(ctx, cfg.Exchange, queue, "OrderCreated"); err != nil {
		t.Fatalf("EnsureQueue() error: %v", err)
	}

	srv := NewHTTPServer("127.0.0.1:0")
	srv.Handle(http.MethodPost, "/orders", func(w http.ResponseWriter, r *http.Request) {
		var order testOrderCreated
		if err := UnmarshalEvent(mustReadAll(t, r), &order); err != nil {
			WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := client.Publish(r.Context(), cfg.Exchange, "OrderCreated", order); err != nil {
			WriteError(w, http.StatusInternalServerError, err.Error())
			return
		}
		WriteJSON(w, http.StatusAccepted, map[string]string{"orderId": order.OrderID})
	})

	runCtx, stopAll := context.WithCancel(ctx)
	httpErrCh := make(chan error, 1)
	go func() {
		httpErrCh <- srv.Start(runCtx)
	}()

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
		stopAll()
		t.Fatal("HTTPServer did not bind in time")
	}

	receivedCh := make(chan testOrderCreated, 1)
	go func() {
		_ = client.Consume(runCtx, queue, func(_ context.Context, body []byte) error {
			var ev testOrderCreated
			if err := UnmarshalEvent(body, &ev); err != nil {
				return err
			}
			receivedCh <- ev
			return nil
		})
	}()

	body, err := MarshalEvent(testOrderCreated{OrderID: "ord-http-1", CustomerID: "cust-9", TotalAmount: 42.0})
	if err != nil {
		stopAll()
		t.Fatalf("MarshalEvent() error: %v", err)
	}

	resp, err := http.Post(fmt.Sprintf("http://%s/orders", addr), "application/json", bytes.NewReader(body))
	if err != nil {
		stopAll()
		t.Fatalf("POST /orders error: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		stopAll()
		t.Fatalf("POST /orders status = %d, want 202", resp.StatusCode)
	}

	select {
	case ev := <-receivedCh:
		if ev.OrderID != "ord-http-1" || ev.TotalAmount != 42.0 {
			stopAll()
			t.Fatalf("consumed event = %+v, want ord-http-1 / 42.0", ev)
		}
	case <-ctx.Done():
		stopAll()
		t.Fatalf("timed out waiting for RabbitMQ delivery from HTTP handler: %v", ctx.Err())
	}

	stopAll()
	if err := <-httpErrCh; err != nil {
		t.Fatalf("HTTPServer.Start() graceful shutdown error = %v, want nil", err)
	}
}

func mustReadAll(t *testing.T, r *http.Request) []byte {
	t.Helper()
	var buf bytes.Buffer
	if _, err := buf.ReadFrom(r.Body); err != nil {
		t.Fatalf("reading request body: %v", err)
	}
	return buf.Bytes()
}

package mesh

import (
	"context"
	"errors"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

type exchangeCall struct {
	name       string
	kind       string
	durable    bool
	autoDelete bool
	internal   bool
	noWait     bool
}

type queueDeclareCall struct {
	name       string
	durable    bool
	autoDelete bool
	exclusive  bool
	noWait     bool
}

type queueBindCall struct {
	name     string
	key      string
	exchange string
	noWait   bool
}

type fakeChannel struct {
	closed          bool
	exchangeErr     error
	queueDeclareErr error
	queueBindErr    error
	exchanges       []exchangeCall
	queues          []queueDeclareCall
	bindings        []queueBindCall
}

func (f *fakeChannel) ExchangeDeclare(name, kind string, durable, autoDelete, internal, noWait bool, _ amqp.Table) error {
	if f.exchangeErr != nil {
		return f.exchangeErr
	}
	f.exchanges = append(f.exchanges, exchangeCall{
		name:       name,
		kind:       kind,
		durable:    durable,
		autoDelete: autoDelete,
		internal:   internal,
		noWait:     noWait,
	})
	return nil
}

func (f *fakeChannel) QueueDeclare(name string, durable, autoDelete, exclusive, noWait bool, _ amqp.Table) (amqp.Queue, error) {
	if f.queueDeclareErr != nil {
		return amqp.Queue{}, f.queueDeclareErr
	}
	f.queues = append(f.queues, queueDeclareCall{
		name:       name,
		durable:    durable,
		autoDelete: autoDelete,
		exclusive:  exclusive,
		noWait:     noWait,
	})
	return amqp.Queue{Name: name}, nil
}

func (f *fakeChannel) QueueBind(name, key, exchange string, noWait bool, _ amqp.Table) error {
	if f.queueBindErr != nil {
		return f.queueBindErr
	}
	f.bindings = append(f.bindings, queueBindCall{
		name:     name,
		key:      key,
		exchange: exchange,
		noWait:   noWait,
	})
	return nil
}

func (f *fakeChannel) IsClosed() bool { return f.closed }

func (f *fakeChannel) Close() error {
	f.closed = true
	return nil
}

type fakeConnection struct {
	closed     bool
	channelErr error
	ch         *fakeChannel
}

func (f *fakeConnection) Channel() (amqpChannel, error) {
	if f.channelErr != nil {
		return nil, f.channelErr
	}
	if f.ch == nil || f.ch.closed {
		f.ch = &fakeChannel{}
	}
	return f.ch, nil
}

func (f *fakeConnection) IsClosed() bool { return f.closed }

func (f *fakeConnection) Close() error {
	f.closed = true
	return nil
}

func TestRabbitMQClientConnectRetriesWithBackoff(t *testing.T) {
	var attempts int
	var slept []time.Duration
	var dialedURL string
	conn := &fakeConnection{}

	dial := func(url string) (amqpConnection, error) {
		dialedURL = url
		attempts++
		if attempts < 3 {
			return nil, errors.New("connection refused")
		}
		return conn, nil
	}
	sleep := func(_ context.Context, d time.Duration) error {
		slept = append(slept, d)
		return nil
	}

	cfg := Config{BrokerHost: "rabbitmq", BrokerPort: 5672}
	client, err := newRabbitMQClient(context.Background(), cfg, dial, 5, 100*time.Millisecond, 250*time.Millisecond, sleep)
	if err != nil {
		t.Fatalf("newRabbitMQClient() error = %v", err)
	}
	defer client.Close()

	if dialedURL != "amqp://guest:guest@rabbitmq:5672/" {
		t.Fatalf("dialed URL = %q, want %q", dialedURL, "amqp://guest:guest@rabbitmq:5672/")
	}
	if attempts != 3 {
		t.Fatalf("attempts = %d, want 3", attempts)
	}
	if len(slept) != 2 || slept[0] != 100*time.Millisecond || slept[1] != 200*time.Millisecond {
		t.Fatalf("backoff delays = %v, want [100ms 200ms]", slept)
	}
}

func TestRabbitMQClientConnectStopsOnContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	dial := func(string) (amqpConnection, error) {
		return nil, errors.New("broker starting")
	}
	sleep := func(ctx context.Context, _ time.Duration) error {
		cancel()
		return ctx.Err()
	}

	_, err := newRabbitMQClient(ctx, Config{BrokerHost: "rabbitmq", BrokerPort: 5672}, dial, 10, 10*time.Millisecond, 50*time.Millisecond, sleep)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
}

func TestRabbitMQClientEnsureExchangeAndQueue(t *testing.T) {
	conn := &fakeConnection{}
	dial := func(string) (amqpConnection, error) { return conn, nil }

	client, err := newRabbitMQClient(context.Background(), Config{BrokerHost: "rabbitmq", BrokerPort: 5672}, dial, 1, time.Millisecond, time.Millisecond, nil)
	if err != nil {
		t.Fatalf("newRabbitMQClient() error = %v", err)
	}
	defer client.Close()

	ctx := context.Background()
	if err := client.EnsureExchange(ctx, "ecommerce"); err != nil {
		t.Fatalf("EnsureExchange() error = %v", err)
	}
	if err := client.EnsureQueue(ctx, "ecommerce", "payment-service.OrderCreated", "OrderCreated"); err != nil {
		t.Fatalf("EnsureQueue() error = %v", err)
	}

	ch := conn.ch
	if len(ch.exchanges) != 1 {
		t.Fatalf("exchanges declared = %d, want 1", len(ch.exchanges))
	}
	gotEx := ch.exchanges[0]
	if gotEx.name != "ecommerce" || gotEx.kind != "topic" || !gotEx.durable || gotEx.autoDelete || gotEx.internal {
		t.Fatalf("unexpected exchange declaration: %+v", gotEx)
	}

	if len(ch.queues) != 1 {
		t.Fatalf("queues declared = %d, want 1", len(ch.queues))
	}
	gotQ := ch.queues[0]
	if gotQ.name != "payment-service.OrderCreated" || !gotQ.durable || gotQ.autoDelete || gotQ.exclusive {
		t.Fatalf("unexpected queue declaration: %+v", gotQ)
	}

	if len(ch.bindings) != 1 {
		t.Fatalf("bindings = %d, want 1", len(ch.bindings))
	}
	gotB := ch.bindings[0]
	if gotB.name != "payment-service.OrderCreated" || gotB.exchange != "ecommerce" || gotB.key != "OrderCreated" {
		t.Fatalf("unexpected queue binding: %+v", gotB)
	}
}

func TestRabbitMQClientReconnectsAndRedeclaresTopology(t *testing.T) {
	conn1 := &fakeConnection{}
	conn2 := &fakeConnection{}
	dials := 0
	dial := func(string) (amqpConnection, error) {
		dials++
		if dials == 1 {
			return conn1, nil
		}
		return conn2, nil
	}

	client, err := newRabbitMQClient(context.Background(), Config{BrokerHost: "rabbitmq", BrokerPort: 5672}, dial, 3, time.Millisecond, time.Millisecond, func(context.Context, time.Duration) error { return nil })
	if err != nil {
		t.Fatalf("newRabbitMQClient() error = %v", err)
	}
	defer client.Close()

	ctx := context.Background()
	if err := client.EnsureExchange(ctx, "ecommerce"); err != nil {
		t.Fatalf("EnsureExchange() error = %v", err)
	}
	if err := client.EnsureQueue(ctx, "ecommerce", "order-service.PaymentProcessed", "PaymentProcessed"); err != nil {
		t.Fatalf("EnsureQueue() error = %v", err)
	}

	// Simulate connection drop.
	conn1.closed = true
	conn1.ch.closed = true

	// Subsequent declaration should trigger reconnect and re-declare prior topology.
	if err := client.EnsureQueue(ctx, "ecommerce", "order-service.OrderCancelled", "OrderCancelled"); err != nil {
		t.Fatalf("EnsureQueue() after reconnect error = %v", err)
	}

	if dials != 2 {
		t.Fatalf("dial count = %d, want 2", dials)
	}
	if len(conn2.ch.exchanges) != 1 || conn2.ch.exchanges[0].name != "ecommerce" {
		t.Fatalf("redeclared exchanges = %+v, want [ecommerce]", conn2.ch.exchanges)
	}
	if len(conn2.ch.bindings) != 2 {
		t.Fatalf("bindings on reconnected channel = %+v, want 2", conn2.ch.bindings)
	}
	if conn2.ch.bindings[0].key != "PaymentProcessed" || conn2.ch.bindings[1].key != "OrderCancelled" {
		t.Fatalf("unexpected bindings after reconnect: %+v", conn2.ch.bindings)
	}
}

func TestRabbitMQClientCloseIsIdempotentAndBlocksFurtherCalls(t *testing.T) {
	conn := &fakeConnection{}
	dial := func(string) (amqpConnection, error) { return conn, nil }

	client, err := newRabbitMQClient(context.Background(), Config{BrokerHost: "rabbitmq", BrokerPort: 5672}, dial, 1, time.Millisecond, time.Millisecond, nil)
	if err != nil {
		t.Fatalf("newRabbitMQClient() error = %v", err)
	}

	if err := client.Close(); err != nil {
		t.Fatalf("first Close() error = %v", err)
	}
	if err := client.Close(); err != nil {
		t.Fatalf("second Close() error = %v", err)
	}
	if !conn.closed || !conn.ch.closed {
		t.Fatalf("expected connection and channel to be closed")
	}

	if err := client.EnsureExchange(context.Background(), "ecommerce"); !errors.Is(err, ErrClientClosed) {
		t.Fatalf("EnsureExchange() after Close = %v, want ErrClientClosed", err)
	}
}

func TestRabbitMQClientValidationErrors(t *testing.T) {
	conn := &fakeConnection{}
	dial := func(string) (amqpConnection, error) { return conn, nil }

	client, err := newRabbitMQClient(context.Background(), Config{BrokerHost: "rabbitmq", BrokerPort: 5672}, dial, 1, time.Millisecond, time.Millisecond, nil)
	if err != nil {
		t.Fatalf("newRabbitMQClient() error = %v", err)
	}
	defer client.Close()

	ctx := context.Background()
	if err := client.EnsureExchange(ctx, ""); err == nil {
		t.Fatal("EnsureExchange(\"\") expected error, got nil")
	}
	if err := client.EnsureQueue(ctx, "", "q", "OrderCreated"); err == nil {
		t.Fatal("EnsureQueue with empty exchange expected error, got nil")
	}
	if err := client.EnsureQueue(ctx, "ex", "", "OrderCreated"); err == nil {
		t.Fatal("EnsureQueue with empty queue expected error, got nil")
	}
	if err := client.EnsureQueue(ctx, "ex", "q", ""); err == nil {
		t.Fatal("EnsureQueue with empty routingKey expected error, got nil")
	}
}

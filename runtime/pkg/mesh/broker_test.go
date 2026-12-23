package mesh

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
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

type publishCall struct {
	exchange   string
	routingKey string
	mandatory  bool
	immediate  bool
	msg        amqp.Publishing
}

type consumeCall struct {
	queue   string
	autoAck bool
}

type fakeAcknowledger struct {
	mu     sync.Mutex
	acked  []uint64
	nacked []struct {
		tag      uint64
		multiple bool
		requeue  bool
	}
}

func (a *fakeAcknowledger) Ack(tag uint64, _ bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.acked = append(a.acked, tag)
	return nil
}

func (a *fakeAcknowledger) Nack(tag uint64, multiple bool, requeue bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.nacked = append(a.nacked, struct {
		tag      uint64
		multiple bool
		requeue  bool
	}{tag: tag, multiple: multiple, requeue: requeue})
	return nil
}

func (a *fakeAcknowledger) Reject(uint64, bool) error { return nil }

type fakeChannel struct {
	mu              sync.Mutex
	closed          bool
	exchangeErr     error
	queueDeclareErr error
	queueBindErr    error
	publishErr      error
	consumeErr      error
	exchanges       []exchangeCall
	queues          []queueDeclareCall
	bindings        []queueBindCall
	published       []publishCall
	consumed        []consumeCall
	deliveries      chan amqp.Delivery
}

func (f *fakeChannel) ExchangeDeclare(name, kind string, durable, autoDelete, internal, noWait bool, _ amqp.Table) error {
	f.mu.Lock()
	defer f.mu.Unlock()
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
	f.mu.Lock()
	defer f.mu.Unlock()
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
	f.mu.Lock()
	defer f.mu.Unlock()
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

func (f *fakeChannel) PublishWithContext(_ context.Context, exchange, key string, mandatory, immediate bool, msg amqp.Publishing) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.publishErr != nil {
		return f.publishErr
	}
	f.published = append(f.published, publishCall{
		exchange:   exchange,
		routingKey: key,
		mandatory:  mandatory,
		immediate:  immediate,
		msg:        msg,
	})
	return nil
}

func (f *fakeChannel) ConsumeWithContext(_ context.Context, queue, _ string, autoAck, _, _, _ bool, _ amqp.Table) (<-chan amqp.Delivery, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.consumeErr != nil {
		return nil, f.consumeErr
	}
	f.consumed = append(f.consumed, consumeCall{
		queue:   queue,
		autoAck: autoAck,
	})
	if f.deliveries == nil {
		f.deliveries = make(chan amqp.Delivery)
	}
	return f.deliveries, nil
}

func (f *fakeChannel) IsClosed() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.closed
}

func (f *fakeChannel) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = true
	return nil
}

type fakeConnection struct {
	mu           sync.Mutex
	closed       bool
	channelErr   error
	ch           *fakeChannel
	consumerChs  []*fakeChannel
	nextDeliver  []chan amqp.Delivery
	channelCalls int
}

func (f *fakeConnection) Channel() (amqpChannel, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.channelErr != nil {
		return nil, f.channelErr
	}
	f.channelCalls++
	if f.ch == nil || f.ch.IsClosed() {
		f.ch = &fakeChannel{}
		return f.ch, nil
	}
	ch := &fakeChannel{}
	if len(f.nextDeliver) > 0 {
		ch.deliveries = f.nextDeliver[0]
		f.nextDeliver = f.nextDeliver[1:]
	}
	f.consumerChs = append(f.consumerChs, ch)
	return ch, nil
}

func (f *fakeConnection) IsClosed() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.closed
}

func (f *fakeConnection) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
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

func TestRabbitMQClientPublishSerializesJSON(t *testing.T) {
	type orderCreated struct {
		OrderID     string  `json:"orderId"`
		TotalAmount float64 `json:"totalAmount"`
	}

	conn := &fakeConnection{}
	dial := func(string) (amqpConnection, error) { return conn, nil }

	client, err := newRabbitMQClient(context.Background(), Config{BrokerHost: "rabbitmq", BrokerPort: 5672}, dial, 1, time.Millisecond, time.Millisecond, nil)
	if err != nil {
		t.Fatalf("newRabbitMQClient() error = %v", err)
	}
	defer client.Close()

	want := orderCreated{OrderID: "ord-42", TotalAmount: 99.5}
	if err := client.Publish(context.Background(), "ecommerce", "OrderCreated", want); err != nil {
		t.Fatalf("Publish() error = %v", err)
	}

	if len(conn.ch.published) != 1 {
		t.Fatalf("published count = %d, want 1", len(conn.ch.published))
	}
	got := conn.ch.published[0]
	if got.exchange != "ecommerce" || got.routingKey != "OrderCreated" {
		t.Fatalf("publish target = (%q, %q), want (ecommerce, OrderCreated)", got.exchange, got.routingKey)
	}
	if got.msg.ContentType != "application/json" {
		t.Fatalf("ContentType = %q, want application/json", got.msg.ContentType)
	}
	if got.msg.DeliveryMode != amqp.Persistent {
		t.Fatalf("DeliveryMode = %d, want %d", got.msg.DeliveryMode, amqp.Persistent)
	}

	var decoded orderCreated
	if err := UnmarshalEvent(got.msg.Body, &decoded); err != nil {
		t.Fatalf("UnmarshalEvent() error = %v", err)
	}
	if decoded != want {
		t.Fatalf("decoded payload = %+v, want %+v", decoded, want)
	}
}

func TestRabbitMQClientPublishReconnectsOnClosedConnection(t *testing.T) {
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

	conn1.closed = true
	conn1.ch.closed = true

	if err := client.Publish(context.Background(), "ecommerce", "OrderCreated", map[string]string{"orderId": "1"}); err != nil {
		t.Fatalf("Publish() after reconnect error = %v", err)
	}
	if dials != 2 {
		t.Fatalf("dial count = %d, want 2", dials)
	}
	if len(conn2.ch.published) != 1 {
		t.Fatalf("published on reconnected channel = %d, want 1", len(conn2.ch.published))
	}
}

func TestRabbitMQClientConsumeAckAndNack(t *testing.T) {
	type orderEvent struct {
		OrderID string `json:"orderId"`
	}

	deliveries := make(chan amqp.Delivery, 2)
	conn := &fakeConnection{
		nextDeliver: []chan amqp.Delivery{deliveries},
	}
	dial := func(string) (amqpConnection, error) { return conn, nil }

	client, err := newRabbitMQClient(context.Background(), Config{BrokerHost: "rabbitmq", BrokerPort: 5672}, dial, 1, time.Millisecond, time.Millisecond, nil)
	if err != nil {
		t.Fatalf("newRabbitMQClient() error = %v", err)
	}
	defer client.Close()

	validBody, err := MarshalEvent(orderEvent{OrderID: "ord-1"})
	if err != nil {
		t.Fatalf("MarshalEvent() error = %v", err)
	}

	ack := &fakeAcknowledger{}
	deliveries <- amqp.Delivery{DeliveryTag: 1, Body: validBody, Acknowledger: ack}
	deliveries <- amqp.Delivery{DeliveryTag: 2, Body: []byte(`{"orderId":`), Acknowledger: ack}

	ctx, cancel := context.WithCancel(context.Background())
	var received []string
	errCh := make(chan error, 1)
	go func() {
		errCh <- client.Consume(ctx, "payment-service.OrderCreated", func(_ context.Context, body []byte) error {
			var ev orderEvent
			if err := json.Unmarshal(body, &ev); err != nil {
				cancel()
				return err
			}
			received = append(received, ev.OrderID)
			return nil
		})
	}()

	if err := <-errCh; !errors.Is(err, context.Canceled) {
		t.Fatalf("Consume() error = %v, want context.Canceled", err)
	}

	if len(received) != 1 || received[0] != "ord-1" {
		t.Fatalf("received = %v, want [ord-1]", received)
	}
	if len(ack.acked) != 1 || ack.acked[0] != 1 {
		t.Fatalf("acked tags = %v, want [1]", ack.acked)
	}
	if len(ack.nacked) != 1 || ack.nacked[0].tag != 2 || ack.nacked[0].multiple || ack.nacked[0].requeue {
		t.Fatalf("nacked = %+v, want [{tag:2 multiple:false requeue:false}]", ack.nacked)
	}

	if len(conn.consumerChs) != 1 {
		t.Fatalf("consumer channels opened = %d, want 1", len(conn.consumerChs))
	}
	cch := conn.consumerChs[0]
	if len(cch.consumed) != 1 || cch.consumed[0].queue != "payment-service.OrderCreated" || cch.consumed[0].autoAck {
		t.Fatalf("unexpected consume call: %+v", cch.consumed)
	}
	if !cch.IsClosed() {
		t.Fatal("expected consumer channel to be closed after Consume exits")
	}
}

func TestRabbitMQClientConsumeReconnectsOnChannelClose(t *testing.T) {
	deliveries1 := make(chan amqp.Delivery, 1)
	deliveries2 := make(chan amqp.Delivery, 1)
	conn1 := &fakeConnection{nextDeliver: []chan amqp.Delivery{deliveries1}}
	conn2 := &fakeConnection{nextDeliver: []chan amqp.Delivery{deliveries2}}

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

	// Close first delivery channel to simulate broker disconnect, then deliver on reconnected channel.
	close(deliveries1)
	ack := &fakeAcknowledger{}
	deliveries2 <- amqp.Delivery{DeliveryTag: 7, Body: []byte(`{"ok":true}`), Acknowledger: ack}

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		errCh <- client.Consume(ctx, "payment-service.OrderCreated", func(_ context.Context, _ []byte) error {
			cancel()
			return nil
		})
	}()

	if err := <-errCh; !errors.Is(err, context.Canceled) {
		t.Fatalf("Consume() error = %v, want context.Canceled", err)
	}
	if dials != 2 {
		t.Fatalf("dial count = %d, want 2", dials)
	}
	if len(ack.acked) != 1 || ack.acked[0] != 7 {
		t.Fatalf("acked tags after reconnect = %v, want [7]", ack.acked)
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
	if err := client.Publish(context.Background(), "ecommerce", "OrderCreated", map[string]string{"id": "1"}); !errors.Is(err, ErrClientClosed) {
		t.Fatalf("Publish() after Close = %v, want ErrClientClosed", err)
	}
	if err := client.Consume(context.Background(), "q", func(context.Context, []byte) error { return nil }); !errors.Is(err, ErrClientClosed) {
		t.Fatalf("Consume() after Close = %v, want ErrClientClosed", err)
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
	if err := client.Publish(ctx, "", "OrderCreated", map[string]string{}); err == nil {
		t.Fatal("Publish with empty exchange expected error, got nil")
	}
	if err := client.Publish(ctx, "ex", "", map[string]string{}); err == nil {
		t.Fatal("Publish with empty routingKey expected error, got nil")
	}
	if err := client.Publish(ctx, "ex", "OrderCreated", nil); err == nil {
		t.Fatal("Publish with nil payload expected error, got nil")
	}
	if err := client.Publish(ctx, "ex", "OrderCreated", make(chan int)); err == nil {
		t.Fatal("Publish with unmarshalable payload expected error, got nil")
	}
	if err := client.Consume(ctx, "", func(context.Context, []byte) error { return nil }); err == nil {
		t.Fatal("Consume with empty queue expected error, got nil")
	}
	if err := client.Consume(ctx, "q", nil); err == nil {
		t.Fatal("Consume with nil handler expected error, got nil")
	}
}

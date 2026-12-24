package mesh

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	topicExchangeKind         = "topic"
	defaultMaxConnectAttempts = 15
	defaultInitialRetryDelay  = 500 * time.Millisecond
	defaultMaxRetryDelay      = 5 * time.Second
)

// ErrClientClosed is returned when an operation is invoked on a closed BrokerClient.
var ErrClientClosed = errors.New("mesh: broker client is closed")

// MessageHandler processes a single raw message payload delivered from a queue.
// Returning nil signals the broker client to Ack the message; returning a non-nil
// error signals it to Nack the message.
type MessageHandler func(ctx context.Context, body []byte) error

// BrokerClient defines the messaging contract used by generated publishers,
// consumers, and application bootstraps.
type BrokerClient interface {
	// EnsureExchange declares the system topic exchange if it does not already exist.
	EnsureExchange(ctx context.Context, exchange string) error
	// EnsureQueue declares a service-owned queue and binds it to the exchange with routingKey.
	EnsureQueue(ctx context.Context, exchange, queue, routingKey string) error
	// Publish serializes payload as JSON and publishes it to exchange under routingKey.
	Publish(ctx context.Context, exchange, routingKey string, payload any) error
	// Consume registers handler for messages arriving on queue and blocks until ctx is done.
	Consume(ctx context.Context, queue string, handler MessageHandler) error
	// Close releases underlying broker connections and channels.
	Close() error
}

type amqpDialer func(url string) (amqpConnection, error)

type amqpConnection interface {
	Channel() (amqpChannel, error)
	IsClosed() bool
	Close() error
}

type amqpChannel interface {
	ExchangeDeclare(name, kind string, durable, autoDelete, internal, noWait bool, args amqp.Table) error
	QueueDeclare(name string, durable, autoDelete, exclusive, noWait bool, args amqp.Table) (amqp.Queue, error)
	QueueBind(name, key, exchange string, noWait bool, args amqp.Table) error
	PublishWithContext(ctx context.Context, exchange, key string, mandatory, immediate bool, msg amqp.Publishing) error
	ConsumeWithContext(ctx context.Context, queue, consumer string, autoAck, exclusive, noLocal, noWait bool, args amqp.Table) (<-chan amqp.Delivery, error)
	IsClosed() bool
	Close() error
}

type realAMQPConnection struct {
	conn *amqp.Connection
}

func (r *realAMQPConnection) Channel() (amqpChannel, error) {
	return r.conn.Channel()
}

func (r *realAMQPConnection) IsClosed() bool {
	return r.conn.IsClosed()
}

func (r *realAMQPConnection) Close() error {
	return r.conn.Close()
}

func defaultDial(url string) (amqpConnection, error) {
	conn, err := amqp.Dial(url)
	if err != nil {
		return nil, err
	}
	return &realAMQPConnection{conn: conn}, nil
}

func sleepWithContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

type queueBinding struct {
	exchange   string
	queue      string
	routingKey string
}

// RabbitMQClient is the concrete BrokerClient backed by RabbitMQ (AMQP 0-9-1).
type RabbitMQClient struct {
	cfg          Config
	dial         amqpDialer
	maxAttempts  int
	initialDelay time.Duration
	maxDelay     time.Duration
	sleep        func(context.Context, time.Duration) error

	mu        sync.Mutex
	conn      amqpConnection
	ch        amqpChannel
	closed    bool
	exchanges []string
	queues    []queueBinding
}

// Compile-time check that *RabbitMQClient implements BrokerClient.
var _ BrokerClient = (*RabbitMQClient)(nil)

// NewBrokerClient connects to RabbitMQ with retry/backoff for container startup
// and returns a BrokerClient configured for cfg.
func NewBrokerClient(ctx context.Context, cfg Config) (BrokerClient, error) {
	return newRabbitMQClient(
		ctx,
		cfg,
		defaultDial,
		defaultMaxConnectAttempts,
		defaultInitialRetryDelay,
		defaultMaxRetryDelay,
		sleepWithContext,
	)
}

func newRabbitMQClient(
	ctx context.Context,
	cfg Config,
	dial amqpDialer,
	maxAttempts int,
	initialDelay time.Duration,
	maxDelay time.Duration,
	sleep func(context.Context, time.Duration) error,
) (*RabbitMQClient, error) {
	if maxAttempts < 1 {
		maxAttempts = 1
	}
	if initialDelay <= 0 {
		initialDelay = defaultInitialRetryDelay
	}
	if maxDelay < initialDelay {
		maxDelay = initialDelay
	}
	if sleep == nil {
		sleep = sleepWithContext
	}

	client := &RabbitMQClient{
		cfg:          cfg,
		dial:         dial,
		maxAttempts:  maxAttempts,
		initialDelay: initialDelay,
		maxDelay:     maxDelay,
		sleep:        sleep,
	}

	if err := client.connectLocked(ctx); err != nil {
		return nil, err
	}
	return client, nil
}

// EnsureExchange declares a durable topic exchange for the system.
func (c *RabbitMQClient) EnsureExchange(ctx context.Context, exchange string) error {
	if exchange == "" {
		return errors.New("mesh: exchange name must not be empty")
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	ch, err := c.ensureChannelLocked(ctx)
	if err != nil {
		return err
	}

	if err := declareTopicExchange(ch, exchange); err != nil {
		if !c.isTransportClosedLocked() {
			return fmt.Errorf("mesh: declare topic exchange %q: %w", exchange, err)
		}
		ch, err = c.reconnectLocked(ctx)
		if err != nil {
			return err
		}
		if err := declareTopicExchange(ch, exchange); err != nil {
			return fmt.Errorf("mesh: declare topic exchange %q: %w", exchange, err)
		}
	}

	c.recordExchangeLocked(exchange)
	return nil
}

// EnsureQueue declares a durable service-owned queue and binds it to exchange with routingKey.
func (c *RabbitMQClient) EnsureQueue(ctx context.Context, exchange, queue, routingKey string) error {
	if exchange == "" {
		return errors.New("mesh: exchange name must not be empty")
	}
	if queue == "" {
		return errors.New("mesh: queue name must not be empty")
	}
	if routingKey == "" {
		return errors.New("mesh: routing key must not be empty")
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	ch, err := c.ensureChannelLocked(ctx)
	if err != nil {
		return err
	}

	binding := queueBinding{
		exchange:   exchange,
		queue:      queue,
		routingKey: routingKey,
	}
	if err := declareAndBindQueue(ch, binding); err != nil {
		if !c.isTransportClosedLocked() {
			return err
		}
		ch, err = c.reconnectLocked(ctx)
		if err != nil {
			return err
		}
		if err := declareAndBindQueue(ch, binding); err != nil {
			return err
		}
	}

	c.recordQueueLocked(binding)
	return nil
}

// Publish marshals payload to JSON and publishes it to exchange using routingKey.
func (c *RabbitMQClient) Publish(ctx context.Context, exchange, routingKey string, payload any) error {
	if exchange == "" {
		return errors.New("mesh: exchange name must not be empty")
	}
	if routingKey == "" {
		return errors.New("mesh: routing key must not be empty")
	}
	if payload == nil {
		return errors.New("mesh: payload must not be nil")
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	body, err := MarshalEvent(payload)
	if err != nil {
		return fmt.Errorf("mesh: marshal event payload: %w", err)
	}

	msg := amqp.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp.Persistent,
		Timestamp:    time.Now().UTC(),
		Body:         body,
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	ch, err := c.ensureChannelLocked(ctx)
	if err != nil {
		return err
	}

	if err := ch.PublishWithContext(ctx, exchange, routingKey, false, false, msg); err != nil {
		if !c.isTransportClosedLocked() {
			return fmt.Errorf("mesh: publish to exchange %q with routing key %q: %w", exchange, routingKey, err)
		}
		ch, err = c.reconnectLocked(ctx)
		if err != nil {
			return err
		}
		if err := ch.PublishWithContext(ctx, exchange, routingKey, false, false, msg); err != nil {
			return fmt.Errorf("mesh: publish to exchange %q with routing key %q: %w", exchange, routingKey, err)
		}
	}

	return nil
}

// Consume starts consuming messages from queue and dispatches each delivery to handler.
// A nil error from handler Acks the delivery; a non-nil error Nacks it (without requeue).
// Consume blocks until ctx is cancelled, the client is closed, or an unrecoverable error occurs.
func (c *RabbitMQClient) Consume(ctx context.Context, queue string, handler MessageHandler) error {
	if queue == "" {
		return errors.New("mesh: queue name must not be empty")
	}
	if handler == nil {
		return errors.New("mesh: message handler must not be nil")
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	for {
		consumerCh, err := c.openConsumerChannel(ctx)
		if err != nil {
			return err
		}

		deliveries, err := consumerCh.ConsumeWithContext(
			ctx,
			queue,
			"",    // auto-generated consumer tag
			false, // autoAck: explicit Ack/Nack per delivery
			false, // exclusive
			false, // noLocal
			false, // noWait
			nil,   // args
		)
		if err != nil {
			_ = consumerCh.Close()
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if c.isClosed() {
				return ErrClientClosed
			}
			if recErr := c.reconnect(ctx); recErr != nil {
				return fmt.Errorf("mesh: consume from queue %q: %w", queue, err)
			}
			continue
		}

		closedUnexpectedly, err := consumeLoop(ctx, deliveries, handler)
		_ = consumerCh.Close()
		if err != nil {
			return err
		}
		if !closedUnexpectedly {
			return nil
		}
		if c.isClosed() {
			return ErrClientClosed
		}
		if err := c.reconnect(ctx); err != nil {
			return err
		}
	}
}

func consumeLoop(ctx context.Context, deliveries <-chan amqp.Delivery, handler MessageHandler) (closedUnexpectedly bool, err error) {
	for {
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case delivery, ok := <-deliveries:
			if !ok {
				if ctx.Err() != nil {
					return false, ctx.Err()
				}
				return true, nil
			}
			if err := handler(ctx, delivery.Body); err != nil {
				_ = delivery.Nack(false, false)
			} else {
				_ = delivery.Ack(false)
			}
		}
	}
}

func (c *RabbitMQClient) openConsumerChannel(ctx context.Context) (amqpChannel, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.closed {
		return nil, ErrClientClosed
	}
	if c.conn == nil || c.conn.IsClosed() {
		if _, err := c.reconnectLocked(ctx); err != nil {
			return nil, err
		}
	}
	ch, err := c.conn.Channel()
	if err != nil {
		if _, recErr := c.reconnectLocked(ctx); recErr != nil {
			return nil, recErr
		}
		return c.conn.Channel()
	}
	return ch, nil
}

func (c *RabbitMQClient) reconnect(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, err := c.reconnectLocked(ctx)
	return err
}

func (c *RabbitMQClient) isClosed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closed
}

// Close closes the underlying AMQP channel and connection.
func (c *RabbitMQClient) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.closed {
		return nil
	}
	c.closed = true

	var errs []error
	if c.ch != nil && !c.ch.IsClosed() {
		if err := c.ch.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	if c.conn != nil && !c.conn.IsClosed() {
		if err := c.conn.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	c.ch = nil
	c.conn = nil

	return errors.Join(errs...)
}

func (c *RabbitMQClient) connectLocked(ctx context.Context) error {
	delay := c.initialDelay
	var lastErr error

	for attempt := 1; attempt <= c.maxAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			if lastErr != nil {
				return fmt.Errorf("mesh: connect to rabbitmq: %w (last error: %v)", err, lastErr)
			}
			return fmt.Errorf("mesh: connect to rabbitmq: %w", err)
		}

		conn, err := c.dial(c.cfg.AMQPURL())
		if err == nil {
			ch, chErr := conn.Channel()
			if chErr == nil {
				c.conn = conn
				c.ch = ch
				return nil
			}
			_ = conn.Close()
			err = chErr
		}
		lastErr = err

		if attempt == c.maxAttempts {
			break
		}
		if err := c.sleep(ctx, delay); err != nil {
			return fmt.Errorf("mesh: connect to rabbitmq: %w (last error: %v)", err, lastErr)
		}
		delay *= 2
		if delay > c.maxDelay {
			delay = c.maxDelay
		}
	}

	return fmt.Errorf("mesh: connect to rabbitmq after %d attempts: %w", c.maxAttempts, lastErr)
}

func (c *RabbitMQClient) ensureChannelLocked(ctx context.Context) (amqpChannel, error) {
	if c.closed {
		return nil, ErrClientClosed
	}
	if c.conn != nil && !c.conn.IsClosed() {
		if c.ch != nil && !c.ch.IsClosed() {
			return c.ch, nil
		}
		ch, err := c.conn.Channel()
		if err == nil {
			c.ch = ch
			return ch, nil
		}
	}
	return c.reconnectLocked(ctx)
}

func (c *RabbitMQClient) reconnectLocked(ctx context.Context) (amqpChannel, error) {
	if c.closed {
		return nil, ErrClientClosed
	}

	if c.ch != nil && !c.ch.IsClosed() {
		_ = c.ch.Close()
	}
	if c.conn != nil && !c.conn.IsClosed() {
		_ = c.conn.Close()
	}
	c.ch = nil
	c.conn = nil

	if err := c.connectLocked(ctx); err != nil {
		return nil, err
	}
	if err := c.redeclareTopologyLocked(); err != nil {
		return nil, err
	}
	return c.ch, nil
}

func (c *RabbitMQClient) redeclareTopologyLocked() error {
	for _, exchange := range c.exchanges {
		if err := declareTopicExchange(c.ch, exchange); err != nil {
			return fmt.Errorf("mesh: redeclare topic exchange %q: %w", exchange, err)
		}
	}
	for _, binding := range c.queues {
		if err := declareAndBindQueue(c.ch, binding); err != nil {
			return fmt.Errorf("mesh: redeclare queue %q: %w", binding.queue, err)
		}
	}
	return nil
}

func (c *RabbitMQClient) isTransportClosedLocked() bool {
	return c.conn == nil || c.conn.IsClosed() || c.ch == nil || c.ch.IsClosed()
}

func (c *RabbitMQClient) recordExchangeLocked(exchange string) {
	if !slices.Contains(c.exchanges, exchange) {
		c.exchanges = append(c.exchanges, exchange)
	}
}

func (c *RabbitMQClient) recordQueueLocked(binding queueBinding) {
	if !slices.Contains(c.queues, binding) {
		c.queues = append(c.queues, binding)
	}
}

func declareTopicExchange(ch amqpChannel, exchange string) error {
	return ch.ExchangeDeclare(
		exchange,
		topicExchangeKind,
		true,  // durable
		false, // auto-deleted
		false, // internal
		false, // no-wait
		nil,   // arguments
	)
}

func declareAndBindQueue(ch amqpChannel, binding queueBinding) error {
	if _, err := ch.QueueDeclare(
		binding.queue,
		true,  // durable
		false, // auto-deleted
		false, // exclusive
		false, // no-wait
		nil,   // arguments
	); err != nil {
		return fmt.Errorf("mesh: declare queue %q: %w", binding.queue, err)
	}
	if err := ch.QueueBind(
		binding.queue,
		binding.routingKey,
		binding.exchange,
		false, // no-wait
		nil,   // arguments
	); err != nil {
		return fmt.Errorf("mesh: bind queue %q to exchange %q with routing key %q: %w", binding.queue, binding.exchange, binding.routingKey, err)
	}
	return nil
}

// MarshalEvent encodes an event struct into JSON bytes.
func MarshalEvent(v any) ([]byte, error) {
	return json.Marshal(v)
}

// UnmarshalEvent decodes JSON bytes into the target event struct pointer.
func UnmarshalEvent(data []byte, dst any) error {
	return json.Unmarshal(data, dst)
}

package mesh

import (
	"context"
	"encoding/json"
)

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

// RabbitMQClient is the concrete BrokerClient stub backed by RabbitMQ.
type RabbitMQClient struct {
	cfg Config
}

// Compile-time check that *RabbitMQClient implements BrokerClient.
var _ BrokerClient = (*RabbitMQClient)(nil)

// NewBrokerClient constructs a BrokerClient configured for the given service Config.
func NewBrokerClient(ctx context.Context, cfg Config) (BrokerClient, error) {
	_ = ctx
	return &RabbitMQClient{cfg: cfg}, nil
}

// EnsureExchange declares a topic exchange on the broker.
func (c *RabbitMQClient) EnsureExchange(ctx context.Context, exchange string) error {
	_, _ = ctx, exchange
	return ErrNotImplemented
}

// EnsureQueue declares a durable queue and binds it to exchange with routingKey.
func (c *RabbitMQClient) EnsureQueue(ctx context.Context, exchange, queue, routingKey string) error {
	_, _, _, _ = ctx, exchange, queue, routingKey
	return ErrNotImplemented
}

// Publish marshals payload to JSON and publishes it to exchange using routingKey.
func (c *RabbitMQClient) Publish(ctx context.Context, exchange, routingKey string, payload any) error {
	_, _, _, _ = ctx, exchange, routingKey, payload
	return ErrNotImplemented
}

// Consume starts consuming messages from queue and dispatches each delivery to handler.
func (c *RabbitMQClient) Consume(ctx context.Context, queue string, handler MessageHandler) error {
	_, _, _ = ctx, queue, handler
	return ErrNotImplemented
}

// Close closes the underlying broker connection.
func (c *RabbitMQClient) Close() error {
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

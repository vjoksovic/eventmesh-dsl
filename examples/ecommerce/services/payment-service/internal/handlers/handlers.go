package handlers

import (
	"context"
	"log/slog"

	"github.com/eventmesh/ecommerce/services/payment-service/gen/events"
	"github.com/eventmesh/ecommerce/services/payment-service/gen/messaging"
)

// PaymentProcessedPublisher defines the publish contract satisfied by *messaging.PaymentProcessedPublisher.
type PaymentProcessedPublisher interface {
	Publish(ctx context.Context, event events.PaymentProcessed) error
}

// OrderCreatedHandler processes incoming OrderCreated events and publishes PaymentProcessed.
type OrderCreatedHandler struct {
	publisher PaymentProcessedPublisher
	logger    *slog.Logger
}

// NewOrderCreatedHandler creates an OrderCreatedHandler wired to publisher.
func NewOrderCreatedHandler(publisher PaymentProcessedPublisher, logger *slog.Logger) *OrderCreatedHandler {
	return &OrderCreatedHandler{
		publisher: publisher,
		logger:    logger,
	}
}

// Handle simulates payment processing for an OrderCreated event and publishes PaymentProcessed.
func (h *OrderCreatedHandler) Handle(event events.OrderCreated) error {
	success := event.TotalAmount > 0

	processed := events.PaymentProcessed{
		OrderID: event.OrderID,
		Success: success,
	}
	if err := h.publisher.Publish(context.Background(), processed); err != nil {
		if h.logger != nil {
			h.logger.Error("failed to publish PaymentProcessed",
				"orderId", event.OrderID,
				"error", err,
			)
		}
		return err
	}

	if h.logger != nil {
		h.logger.Info("processed payment and published PaymentProcessed",
			"orderId", event.OrderID,
			"totalAmount", event.TotalAmount,
			"success", success,
		)
	}
	return nil
}

var _ messaging.OrderCreatedHandler = (*OrderCreatedHandler)(nil)

package handlers

import (
	"github.com/eventmesh/ecommerce/services/payment-service/gen/events"
	"github.com/eventmesh/ecommerce/services/payment-service/gen/messaging"
)

// TODO: implement business logic for PaymentService.

type OrderCreatedHandler struct{}

func (h OrderCreatedHandler) Handle(event events.OrderCreated) error {
	// TODO: handle OrderCreated
	_ = event
	return nil
}

var _ messaging.OrderCreatedHandler = OrderCreatedHandler{}

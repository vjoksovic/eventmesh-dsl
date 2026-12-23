package handlers

import (
	"github.com/eventmesh/ecommerce/services/order-service/gen/events"
	genhttp "github.com/eventmesh/ecommerce/services/order-service/gen/http"
	"github.com/eventmesh/ecommerce/services/order-service/gen/messaging"
	"net/http"
)

// TODO: implement business logic for OrderService.

type PaymentProcessedHandler struct{}

func (h PaymentProcessedHandler) Handle(event events.PaymentProcessed) error {
	// TODO: handle PaymentProcessed
	_ = event
	return nil
}

var _ messaging.PaymentProcessedHandler = PaymentProcessedHandler{}

type OrderServiceHTTPHandler struct{}

func (h OrderServiceHTTPHandler) GetOrder(w http.ResponseWriter, r *http.Request) {
	// TODO: implement GetOrder
	_ = r
	_ = w
}

func (h OrderServiceHTTPHandler) CreateOrder(w http.ResponseWriter, r *http.Request) {
	// TODO: implement CreateOrder
	_ = r
	_ = w
}

var _ genhttp.OrderServiceHTTPHandler = OrderServiceHTTPHandler{}

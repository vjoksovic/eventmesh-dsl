package handlers_test

import (
	"context"
	"testing"

	"github.com/eventmesh/ecommerce/services/payment-service/gen/events"
	"github.com/eventmesh/ecommerce/services/payment-service/internal/handlers"
)

type stubPaymentPublisher struct {
	published []events.PaymentProcessed
}

func (s *stubPaymentPublisher) Publish(_ context.Context, event events.PaymentProcessed) error {
	s.published = append(s.published, event)
	return nil
}

func TestOrderCreatedHandlerPublishesPaymentProcessed(t *testing.T) {
	pub := &stubPaymentPublisher{}
	h := handlers.NewOrderCreatedHandler(pub, nil)

	if err := h.Handle(events.OrderCreated{OrderID: "ord-1", CustomerID: "cust-1", TotalAmount: 50.0}); err != nil {
		t.Fatalf("Handle(positive) error: %v", err)
	}
	if err := h.Handle(events.OrderCreated{OrderID: "ord-2", CustomerID: "cust-1", TotalAmount: 0}); err != nil {
		t.Fatalf("Handle(zero) error: %v", err)
	}

	if len(pub.published) != 2 {
		t.Fatalf("published count = %d, want 2", len(pub.published))
	}
	if pub.published[0].OrderID != "ord-1" || !pub.published[0].Success {
		t.Fatalf("first event = %+v, want ord-1 success=true", pub.published[0])
	}
	if pub.published[1].OrderID != "ord-2" || pub.published[1].Success {
		t.Fatalf("second event = %+v, want ord-2 success=false", pub.published[1])
	}
}

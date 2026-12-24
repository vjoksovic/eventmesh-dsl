package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/eventmesh/ecommerce/pkg/mesh"
	"github.com/eventmesh/ecommerce/services/order-service/gen/events"
	genhttp "github.com/eventmesh/ecommerce/services/order-service/gen/http"
	"github.com/eventmesh/ecommerce/services/order-service/internal/handlers"
)

type stubOrderPublisher struct {
	published []events.OrderCreated
}

func (s *stubOrderPublisher) Publish(_ context.Context, event events.OrderCreated) error {
	s.published = append(s.published, event)
	return nil
}

func TestOrderServiceLifecycle(t *testing.T) {
	store := handlers.NewOrderStore()
	pub := &stubOrderPublisher{}
	httpHandler := handlers.NewOrderServiceHTTPHandler(store, pub, nil)
	paymentHandler := handlers.NewPaymentProcessedHandler(store, nil)

	srv := mesh.NewHTTPServer(":0")
	genhttp.RegisterRoutes(srv, httpHandler)

	// 1. POST /orders -> 201 Created, status PENDING, OrderCreated published.
	postReq := httptest.NewRequest(http.MethodPost, "/orders", bytes.NewBufferString(`{"customerId":"cust-1","totalAmount":149.5}`))
	postRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(postRec, postReq)

	if postRec.Code != http.StatusCreated {
		t.Fatalf("POST /orders status = %d, want 201 (body: %s)", postRec.Code, postRec.Body.String())
	}
	var created handlers.Order
	if err := json.Unmarshal(postRec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if created.OrderID == "" || created.Status != handlers.StatusPending {
		t.Fatalf("unexpected created order: %+v", created)
	}
	if len(pub.published) != 1 || pub.published[0].OrderID != created.OrderID {
		t.Fatalf("published events = %+v, want 1 event for %s", pub.published, created.OrderID)
	}

	// 2. PaymentProcessed(Success: true) -> status transitions to PAID.
	if err := paymentHandler.Handle(events.PaymentProcessed{OrderID: created.OrderID, Success: true}); err != nil {
		t.Fatalf("PaymentProcessedHandler.Handle() error: %v", err)
	}

	// 3. GET /orders/{id} -> 200 OK with status PAID.
	getReq := httptest.NewRequest(http.MethodGet, "/orders/"+created.OrderID, nil)
	getRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(getRec, getReq)

	if getRec.Code != http.StatusOK {
		t.Fatalf("GET /orders/%s status = %d, want 200", created.OrderID, getRec.Code)
	}
	var fetched handlers.Order
	if err := json.Unmarshal(getRec.Body.Bytes(), &fetched); err != nil {
		t.Fatalf("decode GET response: %v", err)
	}
	if fetched.Status != handlers.StatusPaid {
		t.Fatalf("order status = %q, want %q", fetched.Status, handlers.StatusPaid)
	}

	// 4. PaymentProcessed(Success: false) -> status transitions to PAYMENT_FAILED.
	if err := paymentHandler.Handle(events.PaymentProcessed{OrderID: created.OrderID, Success: false}); err != nil {
		t.Fatalf("PaymentProcessedHandler.Handle(false) error: %v", err)
	}
	updated, _ := store.Get(created.OrderID)
	if updated.Status != handlers.StatusPaymentFailed {
		t.Fatalf("order status = %q, want %q", updated.Status, handlers.StatusPaymentFailed)
	}
}

func TestOrderServiceValidationAndNotFound(t *testing.T) {
	store := handlers.NewOrderStore()
	srv := mesh.NewHTTPServer(":0")
	genhttp.RegisterRoutes(srv, handlers.NewOrderServiceHTTPHandler(store, &stubOrderPublisher{}, nil))

	for _, tc := range []struct {
		name   string
		method string
		path   string
		body   string
		want   int
	}{
		{"invalid JSON", http.MethodPost, "/orders", `{bad`, http.StatusBadRequest},
		{"missing customerId", http.MethodPost, "/orders", `{"totalAmount":10}`, http.StatusBadRequest},
		{"zero amount", http.MethodPost, "/orders", `{"customerId":"c1","totalAmount":0}`, http.StatusBadRequest},
		{"unknown order", http.MethodGet, "/orders/missing", ``, http.StatusNotFound},
	} {
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, bytes.NewBufferString(tc.body)))
		if rec.Code != tc.want {
			t.Fatalf("%s: status = %d, want %d", tc.name, rec.Code, tc.want)
		}
	}
}

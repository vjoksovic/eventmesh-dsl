package handlers

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/eventmesh/ecommerce/pkg/mesh"
	"github.com/eventmesh/ecommerce/services/order-service/gen/events"
	genhttp "github.com/eventmesh/ecommerce/services/order-service/gen/http"
	"github.com/eventmesh/ecommerce/services/order-service/gen/messaging"
)

const (
	StatusPending       = "PENDING"
	StatusPaid          = "PAID"
	StatusPaymentFailed = "PAYMENT_FAILED"
)

// Order represents an order tracked by OrderService.
type Order struct {
	OrderID     string    `json:"orderId"`
	CustomerID  string    `json:"customerId"`
	TotalAmount float64   `json:"totalAmount"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"createdAt"`
}

// OrderStore is a thread-safe in-memory repository for orders.
type OrderStore struct {
	mu     sync.RWMutex
	orders map[string]Order
}

// NewOrderStore creates an empty OrderStore.
func NewOrderStore() *OrderStore {
	return &OrderStore{
		orders: make(map[string]Order),
	}
}

// Create stores a new order.
func (s *OrderStore) Create(order Order) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.orders[order.OrderID] = order
}

// Get retrieves an order by ID.
func (s *OrderStore) Get(orderID string) (Order, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	order, ok := s.orders[orderID]
	return order, ok
}

// UpdateStatus updates the status of an existing order.
func (s *OrderStore) UpdateStatus(orderID, status string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	order, ok := s.orders[orderID]
	if !ok {
		return false
	}
	order.Status = status
	s.orders[orderID] = order
	return true
}

// OrderCreatedPublisher defines the publish contract satisfied by *messaging.OrderCreatedPublisher.
type OrderCreatedPublisher interface {
	Publish(ctx context.Context, event events.OrderCreated) error
}

// PaymentProcessedHandler updates order status when PaymentService reports a payment result.
type PaymentProcessedHandler struct {
	store  *OrderStore
	logger *slog.Logger
}

// NewPaymentProcessedHandler creates a PaymentProcessedHandler backed by store.
func NewPaymentProcessedHandler(store *OrderStore, logger *slog.Logger) *PaymentProcessedHandler {
	return &PaymentProcessedHandler{
		store:  store,
		logger: logger,
	}
}

// Handle processes a PaymentProcessed event and updates the corresponding order's status.
func (h *PaymentProcessedHandler) Handle(event events.PaymentProcessed) error {
	status := StatusPaymentFailed
	if event.Success {
		status = StatusPaid
	}

	updated := h.store.UpdateStatus(event.OrderID, status)
	if h.logger != nil {
		h.logger.Info("payment processed for order",
			"orderId", event.OrderID,
			"success", event.Success,
			"status", status,
			"found", updated,
		)
	}
	return nil
}

var _ messaging.PaymentProcessedHandler = (*PaymentProcessedHandler)(nil)

type createOrderRequest struct {
	OrderID     string  `json:"orderId"`
	CustomerID  string  `json:"customerId"`
	TotalAmount float64 `json:"totalAmount"`
}

// OrderServiceHTTPHandler implements the HTTP endpoints for OrderService.
type OrderServiceHTTPHandler struct {
	store     *OrderStore
	publisher OrderCreatedPublisher
	logger    *slog.Logger
}

// NewOrderServiceHTTPHandler creates an HTTP handler wired to store and publisher.
func NewOrderServiceHTTPHandler(
	store *OrderStore,
	publisher OrderCreatedPublisher,
	logger *slog.Logger,
) *OrderServiceHTTPHandler {
	return &OrderServiceHTTPHandler{
		store:     store,
		publisher: publisher,
		logger:    logger,
	}
}

// CreateOrder handles POST /orders, persists the order as PENDING, and publishes OrderCreated.
func (h *OrderServiceHTTPHandler) CreateOrder(w http.ResponseWriter, r *http.Request) {
	var req createOrderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		mesh.WriteError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	if req.CustomerID == "" {
		mesh.WriteError(w, http.StatusBadRequest, "customerId is required")
		return
	}
	if req.TotalAmount <= 0 {
		mesh.WriteError(w, http.StatusBadRequest, "totalAmount must be positive")
		return
	}

	orderID := req.OrderID
	if orderID == "" {
		orderID = newUUID()
	}

	now := time.Now().UTC()
	order := Order{
		OrderID:     orderID,
		CustomerID:  req.CustomerID,
		TotalAmount: req.TotalAmount,
		Status:      StatusPending,
		CreatedAt:   now,
	}
	h.store.Create(order)

	event := events.OrderCreated{
		OrderID:     order.OrderID,
		CustomerID:  order.CustomerID,
		TotalAmount: order.TotalAmount,
		CreatedAt:   order.CreatedAt,
	}
	if err := h.publisher.Publish(r.Context(), event); err != nil {
		if h.logger != nil {
			h.logger.Error("failed to publish OrderCreated", "orderId", order.OrderID, "error", err)
		}
		mesh.WriteError(w, http.StatusBadGateway, "failed to publish OrderCreated event")
		return
	}

	if h.logger != nil {
		h.logger.Info("order created and published",
			"orderId", order.OrderID,
			"customerId", order.CustomerID,
			"totalAmount", order.TotalAmount,
		)
	}
	mesh.WriteJSON(w, http.StatusCreated, order)
}

// GetOrder handles GET /orders/{id} and returns the current order state.
func (h *OrderServiceHTTPHandler) GetOrder(w http.ResponseWriter, r *http.Request) {
	orderID := r.PathValue("id")
	if orderID == "" {
		mesh.WriteError(w, http.StatusBadRequest, "order id is required")
		return
	}

	order, ok := h.store.Get(orderID)
	if !ok {
		mesh.WriteError(w, http.StatusNotFound, "order not found")
		return
	}
	mesh.WriteJSON(w, http.StatusOK, order)
}

var _ genhttp.OrderServiceHTTPHandler = (*OrderServiceHTTPHandler)(nil)

func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

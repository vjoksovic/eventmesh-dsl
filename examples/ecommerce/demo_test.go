//go:build integration

package ecommerce_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

type orderResponse struct {
	OrderID     string  `json:"orderId"`
	CustomerID  string  `json:"customerId"`
	TotalAmount float64 `json:"totalAmount"`
	Status      string  `json:"status"`
}

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("allocate free port: %v", err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func TestIntegrationECommerceFullLoop(t *testing.T) {
	brokerHost := os.Getenv("BROKER_HOST")
	if brokerHost == "" {
		brokerHost = "127.0.0.1"
	}
	brokerPort := os.Getenv("BROKER_PORT")
	if brokerPort == "" {
		brokerPort = "5672"
	}
	exchange := fmt.Sprintf("ecommerce.demo.%d", time.Now().UnixNano())
	orderPort := freePort(t)
	paymentPort := freePort(t)

	binDir := t.TempDir()
	orderBin := filepath.Join(binDir, "order-service")
	paymentBin := filepath.Join(binDir, "payment-service")

	for _, svc := range []struct {
		out string
		pkg string
	}{
		{orderBin, "./services/order-service"},
		{paymentBin, "./services/payment-service"},
	} {
		cmd := exec.Command("go", "build", "-o", svc.out, svc.pkg)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go build %s failed: %v\n%s", svc.pkg, err, string(out))
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	startService := func(bin string, port int) *exec.Cmd {
		cmd := exec.CommandContext(ctx, bin)
		cmd.Env = append(os.Environ(),
			"BROKER_HOST="+brokerHost,
			"BROKER_PORT="+brokerPort,
			"BROKER_EXCHANGE="+exchange,
			"HTTP_PORT="+strconv.Itoa(port),
		)
		if err := cmd.Start(); err != nil {
			t.Fatalf("start %s: %v", bin, err)
		}
		t.Cleanup(func() {
			cancel()
			_ = cmd.Wait()
		})
		return cmd
	}

	startService(paymentBin, paymentPort)
	startService(orderBin, orderPort)

	baseURL := fmt.Sprintf("http://127.0.0.1:%d", orderPort)

	// Wait for OrderService HTTP server to become ready (after connecting to RabbitMQ).
	deadline := time.Now().Add(30 * time.Second)
	var postResp *http.Response
	var postErr error
	for time.Now().Before(deadline) {
		body := bytes.NewBufferString(`{"customerId":"cust-e2e","totalAmount":299.99}`)
		postResp, postErr = http.Post(baseURL+"/orders", "application/json", body)
		if postErr == nil {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if postErr != nil {
		t.Fatalf("POST /orders never became ready: %v", postErr)
	}
	defer postResp.Body.Close()

	if postResp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /orders status = %d, want 201", postResp.StatusCode)
	}
	var created orderResponse
	if err := json.NewDecoder(postResp.Body).Decode(&created); err != nil {
		t.Fatalf("decode POST /orders: %v", err)
	}
	if created.OrderID == "" {
		t.Fatal("expected non-empty orderId")
	}

	// Poll GET /orders/{id} until PaymentService processes OrderCreated and
	// OrderService processes PaymentProcessed -> status becomes PAID.
	pollDeadline := time.Now().Add(10 * time.Second)
	var fetched orderResponse
	for time.Now().Before(pollDeadline) {
		resp, err := http.Get(baseURL + "/orders/" + created.OrderID)
		if err != nil {
			time.Sleep(100 * time.Millisecond)
			continue
		}
		_ = json.NewDecoder(resp.Body).Decode(&fetched)
		resp.Body.Close()
		if fetched.Status == "PAID" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}

	if fetched.Status != "PAID" {
		t.Fatalf("order %s final status = %q, want PAID", created.OrderID, fetched.Status)
	}
}

package main

import (
	"log"

	"github.com/eventmesh/ecommerce/pkg/mesh"
	"github.com/eventmesh/ecommerce/services/order-service/gen/app"
	"github.com/eventmesh/ecommerce/services/order-service/internal/handlers"
)

func main() {
	cfg := mesh.LoadConfigFromEnv(mesh.Config{
		ServiceName: "order-service",
		BrokerHost:  "rabbitmq",
		BrokerPort:  5672,
		Exchange:    "ecommerce.events",
		HTTPPort:    8081,
	})

	if err := app.Run(cfg, app.Handlers{
		PaymentProcessed: handlers.PaymentProcessedHandler{},
		HTTP:             handlers.OrderServiceHTTPHandler{},
	}); err != nil {
		log.Fatal(err)
	}
}

package main

import (
	"log"

	"github.com/eventmesh/ecommerce/pkg/mesh"
	"github.com/eventmesh/ecommerce/services/payment-service/gen/app"
	"github.com/eventmesh/ecommerce/services/payment-service/internal/handlers"
)

func main() {
	cfg := mesh.LoadConfigFromEnv(mesh.Config{
		ServiceName: "payment-service",
		BrokerHost:  "rabbitmq",
		BrokerPort:  5672,
		Exchange:    "ecommerce.events",
		HTTPPort:    8082,
	})

	if err := app.Run(cfg, app.Handlers{
		OrderCreated: handlers.OrderCreatedHandler{},
	}); err != nil {
		log.Fatal(err)
	}
}

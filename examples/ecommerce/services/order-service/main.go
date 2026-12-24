package main

import (
	"context"
	"log"

	"github.com/eventmesh/ecommerce/pkg/mesh"
	"github.com/eventmesh/ecommerce/services/order-service/gen/app"
	"github.com/eventmesh/ecommerce/services/order-service/gen/messaging"
	"github.com/eventmesh/ecommerce/services/order-service/internal/handlers"
)

func main() {
	cfg := mesh.LoadConfigFromEnv(mesh.Config{
		ServiceName: "order-service",
		BrokerHost:  "rabbitmq",
		BrokerPort:  5672,
		Exchange:    "ecommerce",
		HTTPPort:    8081,
	})

	ctx := context.Background()
	logger := mesh.NewLogger(cfg.ServiceName)

	pubClient, err := mesh.NewBrokerClient(ctx, cfg)
	if err != nil {
		log.Fatal(err)
	}
	defer pubClient.Close()

	if err := pubClient.EnsureExchange(ctx, cfg.Exchange); err != nil {
		log.Fatal(err)
	}

	store := handlers.NewOrderStore()
	orderPublisher := messaging.NewOrderCreatedPublisher(pubClient, cfg.Exchange)

	if err := app.Run(cfg, app.Handlers{
		PaymentProcessed: handlers.NewPaymentProcessedHandler(store, logger),
		HTTP:             handlers.NewOrderServiceHTTPHandler(store, orderPublisher, logger),
	}); err != nil {
		log.Fatal(err)
	}
}

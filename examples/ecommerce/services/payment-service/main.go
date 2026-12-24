package main

import (
	"context"
	"log"

	"github.com/eventmesh/ecommerce/pkg/mesh"
	"github.com/eventmesh/ecommerce/services/payment-service/gen/app"
	"github.com/eventmesh/ecommerce/services/payment-service/gen/messaging"
	"github.com/eventmesh/ecommerce/services/payment-service/internal/handlers"
)

func main() {
	cfg := mesh.LoadConfigFromEnv(mesh.Config{
		ServiceName: "payment-service",
		BrokerHost:  "rabbitmq",
		BrokerPort:  5672,
		Exchange:    "ecommerce",
		HTTPPort:    8082,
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

	paymentPublisher := messaging.NewPaymentProcessedPublisher(pubClient, cfg.Exchange)

	if err := app.Run(cfg, app.Handlers{
		OrderCreated: handlers.NewOrderCreatedHandler(paymentPublisher, logger),
	}); err != nil {
		log.Fatal(err)
	}
}

system Demo {
  broker { host "rabbitmq" port 5672 }
  service OrderService { port 8081
    endpoint PATCH "/orders" handler UpdateOrder
  }
}

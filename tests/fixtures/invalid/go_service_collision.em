system Demo {
  broker { host "rabbitmq" port 5672 }
  service OrderService { port 8081 }
  service order_service { port 8082 }
}

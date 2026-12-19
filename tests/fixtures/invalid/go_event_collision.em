system Demo {
  broker { host "rabbitmq" port 5672 }
  event OrderCreated {}
  event order_created {}
}

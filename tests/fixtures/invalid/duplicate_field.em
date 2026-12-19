system Demo {
  broker { host "rabbitmq" port 5672 }
  event OrderCreated {
    orderId: uuid
    orderId: string
  }
}

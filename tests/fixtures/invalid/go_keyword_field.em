system Demo {
  broker { host "rabbitmq" port 5672 }
  event OrderCreated {
    map: string
  }
}

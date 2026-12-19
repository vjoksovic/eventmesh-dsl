system Demo {
  broker { host "rabbitmq" port 5672 }
  event OrderCreated {}
  service Writer { port 8080 publishes OrderCreated }
}

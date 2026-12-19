system Demo {
  broker { host "rabbitmq" port 5672 }
  event OrderCreated {}
  service Reader { port 8080 subscribes OrderCreated }
}

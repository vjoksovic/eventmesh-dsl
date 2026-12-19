system Demo {
  broker { host "rabbitmq" port 5672 }
  event Known {}
  service Reader { port 8080 subscribes Missing }
}

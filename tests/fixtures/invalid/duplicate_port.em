system Demo {
  broker { host "rabbitmq" port 5672 }
  service First { port 8080 }
  service Second { port 8080 }
}

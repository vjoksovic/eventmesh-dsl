system ECommerce {
  broker {
    host "rabbitmq"
    port 5672
  }

  event OrderCreated {
    orderId: uuid required
    customerId: uuid required
    totalAmount: float required
    createdAt: timestamp
  }

  event PaymentProcessed {
    orderId: uuid required
    success: bool required
  }

  service OrderService {
    port 8081
    publishes OrderCreated
    subscribes PaymentProcessed
    endpoint POST "/orders" handler CreateOrder
    endpoint GET "/orders/{id}" handler GetOrder
  }

  service PaymentService {
    port 8082
    subscribes OrderCreated
    publishes PaymentProcessed
  }
}

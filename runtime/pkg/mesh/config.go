package mesh

import (
	"fmt"
	"os"
	"strconv"
)

// Config holds runtime connection and server settings for a generated microservice.
type Config struct {
	ServiceName string
	BrokerHost  string
	BrokerPort  int
	Exchange    string
	HTTPPort    int
}

// AMQPURL builds the RabbitMQ AMQP connection string from BrokerHost and BrokerPort.
func (c Config) AMQPURL() string {
	return fmt.Sprintf("amqp://guest:guest@%s:%d/", c.BrokerHost, c.BrokerPort)
}

// HTTPAddr returns the listen address in ":<port>" form.
func (c Config) HTTPAddr() string {
	return fmt.Sprintf(":%d", c.HTTPPort)
}

// LoadConfigFromEnv returns a copy of defaults overridden by standard environment
// variables (BROKER_HOST, BROKER_PORT, BROKER_EXCHANGE, HTTP_PORT) when set.
func LoadConfigFromEnv(defaults Config) Config {
	cfg := defaults

	if v := os.Getenv("BROKER_HOST"); v != "" {
		cfg.BrokerHost = v
	}
	if v := os.Getenv("BROKER_PORT"); v != "" {
		if port, err := strconv.Atoi(v); err == nil {
			cfg.BrokerPort = port
		}
	}
	if v := os.Getenv("BROKER_EXCHANGE"); v != "" {
		cfg.Exchange = v
	}
	if v := os.Getenv("HTTP_PORT"); v != "" {
		if port, err := strconv.Atoi(v); err == nil {
			cfg.HTTPPort = port
		}
	}

	return cfg
}

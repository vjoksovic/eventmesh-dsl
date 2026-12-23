package mesh

import (
	"fmt"
	"os"
	"strconv"
)

// Config holds runtime connection and server settings for a generated microservice.
type Config struct {
	ServiceName    string
	BrokerHost     string
	BrokerPort     int
	BrokerUser     string
	BrokerPassword string
	Exchange       string
	HTTPPort       int
}

// AMQPURL builds the RabbitMQ AMQP connection string from BrokerHost, BrokerPort,
// and optional credentials (defaulting to guest:guest).
func (c Config) AMQPURL() string {
	user := c.BrokerUser
	if user == "" {
		user = "guest"
	}
	pass := c.BrokerPassword
	if pass == "" {
		pass = "guest"
	}
	return fmt.Sprintf("amqp://%s:%s@%s:%d/", user, pass, c.BrokerHost, c.BrokerPort)
}

// HTTPAddr returns the listen address in ":<port>" form.
func (c Config) HTTPAddr() string {
	return fmt.Sprintf(":%d", c.HTTPPort)
}

// LoadConfigFromEnv returns a copy of defaults overridden by standard environment
// variables (SERVICE_NAME, BROKER_HOST, BROKER_PORT, BROKER_USER, BROKER_PASSWORD,
// BROKER_EXCHANGE, HTTP_PORT / SERVICE_PORT) when set.
func LoadConfigFromEnv(defaults Config) Config {
	cfg := defaults

	if v := os.Getenv("SERVICE_NAME"); v != "" {
		cfg.ServiceName = v
	}
	if v := os.Getenv("BROKER_HOST"); v != "" {
		cfg.BrokerHost = v
	}
	if v := os.Getenv("BROKER_PORT"); v != "" {
		if port, err := strconv.Atoi(v); err == nil && port > 0 {
			cfg.BrokerPort = port
		}
	}
	if v := os.Getenv("BROKER_USER"); v != "" {
		cfg.BrokerUser = v
	}
	if v := os.Getenv("BROKER_PASSWORD"); v != "" {
		cfg.BrokerPassword = v
	}
	if v := os.Getenv("BROKER_EXCHANGE"); v != "" {
		cfg.Exchange = v
	}
	if v := os.Getenv("HTTP_PORT"); v != "" {
		if port, err := strconv.Atoi(v); err == nil && port > 0 {
			cfg.HTTPPort = port
		}
	} else if v := os.Getenv("SERVICE_PORT"); v != "" {
		if port, err := strconv.Atoi(v); err == nil && port > 0 {
			cfg.HTTPPort = port
		}
	}

	return cfg
}

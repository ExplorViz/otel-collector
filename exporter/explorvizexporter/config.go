package explorvizexporter

import (
	"errors"
	"time"

	"go.opentelemetry.io/collector/component"
)

type Config struct {
	// Network endpoint of the Kafka broker to use.
	Broker string `mapstructure:"broker"`

	// Kafka topic to produce extracted entity results into.
	Topic string `mapstructure:"topic"`

	// Time after which an entity that was already sent is sent again when telemetry describes it.
	// Within this time, the entity is sent only once, regardless of how much telemetry describes it.
	// Zero disables this, so that an entity is sent for every span, metric datapoint and log record.
	ResendInterval time.Duration `mapstructure:"resend_interval"`

	// Metrics-specific configuration options.
	MetricsCfg MetricsConfig `mapstructure:"metrics"`

	// Logs-specific configuration options.
	LogsCfg LogsConfig `mapstructure:"logs"`
}

type MetricsConfig struct {
	// Reports whether the exporter should allow sending entities of generic type,
	// meaning entities which could not be further classified based on the provided attributes.
	// Depending on the number of instrumented scopes, these can produce a lot of clutter in the
	// visualization while potentially never being involved in any communication.
	ProduceGenericEntities bool `mapstructure:"produce_generic_entities"`
}

type LogsConfig struct {
	// Reports whether the exporter should allow sending entities of generic type,
	// meaning entities which could not be further classified based on the provided attributes.
	// Depending on the number of instrumented scopes, these can produce a lot of clutter in the
	// visualization while potentially never being involved in any communication.
	ProduceGenericEntities bool `mapstructure:"produce_generic_entities"`
}

var _ component.Config = (*Config)(nil)

func (c *Config) Validate() error {
	if c.ResendInterval < 0 {
		return errors.New("resend_interval must not be negative")
	}
	return nil
}

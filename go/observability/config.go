package observability

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	EnvServiceName      = "OTEL_SERVICE_NAME"
	EnvServiceVersion   = "OTEL_SERVICE_VERSION"
	EnvEnvironment      = "OTEL_DEPLOYMENT_ENVIRONMENT"
	EnvServiceNamespace = "OTEL_SERVICE_NAMESPACE"
	EnvOTLPEndpoint     = "OTEL_EXPORTER_OTLP_ENDPOINT"
	EnvOTLPInsecure     = "OTEL_EXPORTER_OTLP_INSECURE"
	EnvTraceSampleRatio = "OTEL_TRACE_SAMPLE_RATIO"
	EnvBatchTimeout     = "OTEL_BSP_SCHEDULE_DELAY"
	EnvMetricInterval   = "OTEL_METRIC_EXPORT_INTERVAL"
	EnvOTLPHeaders      = "OTEL_EXPORTER_OTLP_HEADERS"
)

type Config struct {
	ServiceName      string
	ServiceVersion   string
	Environment      string
	ServiceNamespace string
	OTLPEndpoint     string
	OTLPInsecure     bool
	OTLPHeaders      map[string]string
	TraceSampleRatio float64
	BatchTimeout     time.Duration
	MetricInterval   time.Duration
}

func DefaultConfig() Config {
	return Config{
		OTLPEndpoint:     "otel-gateway.observability.svc.cluster.local:4317",
		OTLPInsecure:     true,
		TraceSampleRatio: 1.0,
		BatchTimeout:     5 * time.Second,
		MetricInterval:   15 * time.Second,
	}
}

func ConfigFromEnv() (Config, error) {
	cfg := DefaultConfig()
	cfg.ServiceName = strings.TrimSpace(os.Getenv(EnvServiceName))
	cfg.ServiceVersion = strings.TrimSpace(os.Getenv(EnvServiceVersion))
	cfg.Environment = strings.TrimSpace(os.Getenv(EnvEnvironment))
	cfg.ServiceNamespace = strings.TrimSpace(os.Getenv(EnvServiceNamespace))

	if v := strings.TrimSpace(os.Getenv(EnvOTLPEndpoint)); v != "" {
		cfg.OTLPEndpoint = v
	}
	if v := strings.TrimSpace(os.Getenv(EnvOTLPInsecure)); v != "" {
		parsed, err := strconv.ParseBool(v)
		if err != nil {
			return Config{}, fmt.Errorf("%s: %w", EnvOTLPInsecure, err)
		}
		cfg.OTLPInsecure = parsed
	}
	if v := strings.TrimSpace(os.Getenv(EnvTraceSampleRatio)); v != "" {
		parsed, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return Config{}, fmt.Errorf("%s: %w", EnvTraceSampleRatio, err)
		}
		cfg.TraceSampleRatio = parsed
	}
	if v := strings.TrimSpace(os.Getenv(EnvBatchTimeout)); v != "" {
		ms, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return Config{}, fmt.Errorf("%s: %w", EnvBatchTimeout, err)
		}
		cfg.BatchTimeout = time.Duration(ms) * time.Millisecond
	}
	if v := strings.TrimSpace(os.Getenv(EnvMetricInterval)); v != "" {
		ms, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return Config{}, fmt.Errorf("%s: %w", EnvMetricInterval, err)
		}
		cfg.MetricInterval = time.Duration(ms) * time.Millisecond
	}
	if v := strings.TrimSpace(os.Getenv(EnvOTLPHeaders)); v != "" {
		headers, err := parseHeaders(v)
		if err != nil {
			return Config{}, fmt.Errorf("%s: %w", EnvOTLPHeaders, err)
		}
		cfg.OTLPHeaders = headers
	}

	return cfg, cfg.Validate()
}

func (c Config) Validate() error {
	var errs []error
	if strings.TrimSpace(c.ServiceName) == "" {
		errs = append(errs, errors.New("service name is required"))
	}
	if strings.TrimSpace(c.OTLPEndpoint) == "" {
		errs = append(errs, errors.New("OTLP endpoint is required"))
	}
	if c.TraceSampleRatio < 0 || c.TraceSampleRatio > 1 {
		errs = append(errs, errors.New("trace sample ratio must be between 0 and 1"))
	}
	if c.BatchTimeout <= 0 {
		errs = append(errs, errors.New("batch timeout must be positive"))
	}
	if c.MetricInterval <= 0 {
		errs = append(errs, errors.New("metric interval must be positive"))
	}
	return errors.Join(errs...)
}

func parseHeaders(value string) (map[string]string, error) {
	result := make(map[string]string)
	for _, item := range strings.Split(value, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		key, val, ok := strings.Cut(item, "=")
		if !ok || strings.TrimSpace(key) == "" {
			return nil, fmt.Errorf("invalid header %q", item)
		}
		result[strings.TrimSpace(key)] = strings.TrimSpace(val)
	}
	return result, nil
}

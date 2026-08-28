package observability

import (
	"os"
	"testing"
	"time"
)

func TestConfigValidate(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ServiceName = "orders"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	cfg.TraceSampleRatio = 1.1
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected validation error")
	}
}

func TestConfigFromEnv(t *testing.T) {
	t.Setenv(EnvServiceName, "orders")
	t.Setenv(EnvServiceVersion, "1.2.3")
	t.Setenv(EnvEnvironment, "production")
	t.Setenv(EnvServiceNamespace, "platform")
	t.Setenv(EnvOTLPEndpoint, "otel-gateway:4317")
	t.Setenv(EnvOTLPInsecure, "true")
	t.Setenv(EnvTraceSampleRatio, "0.25")
	t.Setenv(EnvBatchTimeout, "1500")
	t.Setenv(EnvMetricInterval, "10000")
	t.Setenv(EnvOTLPHeaders, "api-key=secret,x-env=prod")

	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatalf("ConfigFromEnv failed: %v", err)
	}
	if cfg.ServiceName != "orders" || cfg.TraceSampleRatio != 0.25 || cfg.BatchTimeout != 1500*time.Millisecond {
		t.Fatalf("unexpected config: %+v", cfg)
	}
	if cfg.OTLPHeaders["api-key"] != "secret" {
		t.Fatal("headers were not parsed")
	}

	_ = os.Getenv(EnvServiceName)
}

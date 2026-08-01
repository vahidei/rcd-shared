package kafka

import (
	"testing"
)

func TestNewDialerWithSCRAM(t *testing.T) {
	dialer, err := NewDialer(Config{
		SecurityProtocol: "SASL_SSL",
		SASLMechanism:    "SCRAM-SHA-512",
		Username:         "test-user",
		Password:         "test-password",
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if dialer.SASLMechanism == nil {
		t.Fatal("expected SASL mechanism")
	}

	if dialer.TLS == nil {
		t.Fatal("expected TLS config")
	}
}

package kafka

import (
	"crypto/tls"
	"fmt"
	"strings"

	kafka "github.com/segmentio/kafka-go"
	"github.com/segmentio/kafka-go/sasl"
	"github.com/segmentio/kafka-go/sasl/plain"
	"github.com/segmentio/kafka-go/sasl/scram"
)

func NewDialer(cfg Config) (*kafka.Dialer, error) {
	dialer := &kafka.Dialer{
		Timeout:   kafka.DefaultDialer.Timeout,
		DualStack: kafka.DefaultDialer.DualStack,
	}

	if strings.HasPrefix(
		strings.ToUpper(cfg.SecurityProtocol),
		"SASL",
	) {
		mechanism, err := getSASLMechanism(
			cfg.SASLMechanism,
			cfg.Username,
			cfg.Password,
		)

		if err != nil {
			return nil, fmt.Errorf(
				"failed to create SASL mechanism: %w",
				err,
			)
		}

		dialer.SASLMechanism = mechanism

		if strings.EqualFold(cfg.SecurityProtocol, "SASL_SSL") {
			dialer.TLS = &tls.Config{}
		}
	}

	return dialer, nil
}

func getSASLMechanism(
	saslMechanism string,
	username string,
	password string,
) (sasl.Mechanism, error) {

	switch strings.ToLower(saslMechanism) {

	case "plain":
		return &plain.Mechanism{
			Username: username,
			Password: password,
		}, nil

	case "scram-sha-512":
		return scram.Mechanism(
			scram.SHA512,
			username,
			password,
		)

	default:
		return nil, fmt.Errorf(
			"unsupported SASL mechanism: %s",
			saslMechanism,
		)
	}
}

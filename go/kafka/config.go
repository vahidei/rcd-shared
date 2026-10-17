package kafka

import "time"

type Config struct {
	SecurityProtocol string
	SASLMechanism    string
	Username         string
	Password         string
	BatchTimeout     time.Duration
	BatchSize        int
}

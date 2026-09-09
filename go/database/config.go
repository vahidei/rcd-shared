package database

import (
	"fmt"
	"time"
)

// Config holds database configuration parameters.
type Config struct {
	// DSN is the PostgreSQL Data Source Name.
	DSN string

	// MaxOpenConns is the maximum number of open connections to the database.
	MaxOpenConns int

	// MaxIdleConns is the maximum number of connections in the idle connection pool.
	MaxIdleConns int

	// ConnMaxLifetime is the maximum amount of time a connection may be reused.
	ConnMaxLifetime time.Duration

	// ConnMaxIdleTime is the maximum amount of time a connection may be idle.
	ConnMaxIdleTime time.Duration

	// PingTimeout is the timeout for the database health check (ping).
	PingTimeout time.Duration
}

// Defaults returns a Config with sensible default values, using the provided DSN.
func Defaults(dsn string) Config {
	return Config{
		DSN:             dsn,
		MaxOpenConns:    20,
		MaxIdleConns:    5,
		ConnMaxLifetime: time.Hour,
		ConnMaxIdleTime: 30 * time.Minute,
		PingTimeout:     5 * time.Second,
	}
}

// WithDefaults merges the provided Config with defaults, preferring non-zero values from cfg.
func WithDefaults(cfg Config) Config {
	defaults := Defaults(cfg.DSN)

	if cfg.MaxOpenConns == 0 {
		cfg.MaxOpenConns = defaults.MaxOpenConns
	}
	if cfg.MaxIdleConns == 0 {
		cfg.MaxIdleConns = defaults.MaxIdleConns
	}
	if cfg.ConnMaxLifetime == 0 {
		cfg.ConnMaxLifetime = defaults.ConnMaxLifetime
	}
	if cfg.ConnMaxIdleTime == 0 {
		cfg.ConnMaxIdleTime = defaults.ConnMaxIdleTime
	}
	if cfg.PingTimeout == 0 {
		cfg.PingTimeout = defaults.PingTimeout
	}

	return cfg
}

// Validate checks that the configuration is valid.
func (c Config) Validate() error {
	if c.DSN == "" {
		return fmt.Errorf("%w: DSN is required", ErrInvalidConfig)
	}
	if c.MaxOpenConns < 1 {
		return fmt.Errorf("%w: MaxOpenConns must be at least 1", ErrInvalidConfig)
	}
	if c.MaxIdleConns < 0 {
		return fmt.Errorf("%w: MaxIdleConns must be >= 0", ErrInvalidConfig)
	}
	if c.ConnMaxLifetime < 0 {
		return fmt.Errorf("%w: ConnMaxLifetime must be >= 0", ErrInvalidConfig)
	}
	if c.ConnMaxIdleTime < 0 {
		return fmt.Errorf("%w: ConnMaxIdleTime must be >= 0", ErrInvalidConfig)
	}
	if c.PingTimeout < 0 {
		return fmt.Errorf("%w: PingTimeout must be >= 0", ErrInvalidConfig)
	}
	return nil
}

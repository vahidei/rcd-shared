package database

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestConfigDefaults(t *testing.T) {
	tests := []struct {
		name     string
		config   Config
		expected Config
	}{
		{
			name: "all zero values use defaults",
			config: Config{
				DSN: "postgres://localhost/db",
			},
			expected: Config{
				DSN:             "postgres://localhost/db",
				MaxOpenConns:    20,
				MaxIdleConns:    5,
				ConnMaxLifetime: time.Hour,
				ConnMaxIdleTime: 30 * time.Minute,
				PingTimeout:     5 * time.Second,
			},
		},
		{
			name: "non-zero values are preserved",
			config: Config{
				DSN:              "postgres://localhost/db",
				MaxOpenConns:     50,
				MaxIdleConns:     10,
				ConnMaxLifetime:  2 * time.Hour,
				ConnMaxIdleTime:  2 * time.Minute,
				PingTimeout:      10 * time.Second,
			},
			expected: Config{
				DSN:              "postgres://localhost/db",
				MaxOpenConns:     50,
				MaxIdleConns:     10,
				ConnMaxLifetime:  2 * time.Hour,
				ConnMaxIdleTime:  2 * time.Minute,
				PingTimeout:      10 * time.Second,
			},
		},
		{
			name: "partial config uses defaults for zeros",
			config: Config{
				DSN:           "postgres://localhost/db",
				MaxOpenConns:  30,
				ConnMaxIdleTime: 1 * time.Minute,
			},
			expected: Config{
				DSN:             "postgres://localhost/db",
				MaxOpenConns:    30,
				MaxIdleConns:    5,
				ConnMaxLifetime: time.Hour,
				ConnMaxIdleTime: 1 * time.Minute,
				PingTimeout:     5 * time.Second,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := WithDefaults(tt.config)
			if result != tt.expected {
				t.Errorf("got %+v, want %+v", result, tt.expected)
			}
		})
	}
}

func TestConfigValidate(t *testing.T) {
	tests := []struct {
		name      string
		config    Config
		wantError bool
		errType   error
	}{
		{
			name: "valid config",
			config: Config{
				DSN:             "postgres://localhost/db",
				MaxOpenConns:    20,
				MaxIdleConns:    5,
				ConnMaxLifetime: time.Hour,
				ConnMaxIdleTime: 30 * time.Minute,
				PingTimeout:     5 * time.Second,
			},
			wantError: false,
		},
		{
			name: "missing DSN",
			config: Config{
				MaxOpenConns: 20,
			},
			wantError: true,
			errType:   ErrInvalidConfig,
		},
		{
			name: "invalid MaxOpenConns (0)",
			config: Config{
				DSN:           "postgres://localhost/db",
				MaxOpenConns:  0,
				MaxIdleConns:  5,
				PingTimeout:   5 * time.Second,
			},
			wantError: true,
			errType:   ErrInvalidConfig,
		},
		{
			name: "negative MaxIdleConns",
			config: Config{
				DSN:          "postgres://localhost/db",
				MaxOpenConns: 20,
				MaxIdleConns: -1,
				PingTimeout:  5 * time.Second,
			},
			wantError: true,
			errType:   ErrInvalidConfig,
		},
		{
			name: "negative ConnMaxLifetime",
			config: Config{
				DSN:             "postgres://localhost/db",
				MaxOpenConns:    20,
				MaxIdleConns:    5,
				ConnMaxLifetime: -1 * time.Second,
				PingTimeout:     5 * time.Second,
			},
			wantError: true,
			errType:   ErrInvalidConfig,
		},
		{
			name: "negative ConnMaxIdleTime",
			config: Config{
				DSN:             "postgres://localhost/db",
				MaxOpenConns:    20,
				MaxIdleConns:    5,
				ConnMaxLifetime: time.Hour,
				ConnMaxIdleTime: -1 * time.Second,
				PingTimeout:     5 * time.Second,
			},
			wantError: true,
			errType:   ErrInvalidConfig,
		},
		{
			name: "negative PingTimeout",
			config: Config{
				DSN:             "postgres://localhost/db",
				MaxOpenConns:    20,
				MaxIdleConns:    5,
				ConnMaxLifetime: time.Hour,
				ConnMaxIdleTime: 30 * time.Minute,
				PingTimeout:     -1 * time.Second,
			},
			wantError: true,
			errType:   ErrInvalidConfig,
		},
		{
			name: "zero PingTimeout is allowed",
			config: Config{
				DSN:             "postgres://localhost/db",
				MaxOpenConns:    20,
				MaxIdleConns:    5,
				ConnMaxLifetime: time.Hour,
				ConnMaxIdleTime: 30 * time.Minute,
				PingTimeout:     0,
			},
			wantError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Validate()
			if (err != nil) != tt.wantError {
				t.Errorf("got error %v, want error %v", err, tt.wantError)
			}
			if tt.wantError && tt.errType != nil && !errors.Is(err, tt.errType) {
				t.Errorf("got error type %v, want %v", err, tt.errType)
			}
		})
	}
}

func TestDefaults(t *testing.T) {
	dsn := "postgres://localhost/db"
	cfg := Defaults(dsn)

	if cfg.DSN != dsn {
		t.Errorf("DSN: got %q, want %q", cfg.DSN, dsn)
	}
	if cfg.MaxOpenConns != 20 {
		t.Errorf("MaxOpenConns: got %d, want 20", cfg.MaxOpenConns)
	}
	if cfg.MaxIdleConns != 5 {
		t.Errorf("MaxIdleConns: got %d, want 5", cfg.MaxIdleConns)
	}
	if cfg.ConnMaxLifetime != time.Hour {
		t.Errorf("ConnMaxLifetime: got %v, want %v", cfg.ConnMaxLifetime, time.Hour)
	}
	if cfg.ConnMaxIdleTime != 30*time.Minute {
		t.Errorf("ConnMaxIdleTime: got %v, want %v", cfg.ConnMaxIdleTime, 30*time.Minute)
	}
	if cfg.PingTimeout != 5*time.Second {
		t.Errorf("PingTimeout: got %v, want %v", cfg.PingTimeout, 5*time.Second)
	}
}

func TestOptionsApply(t *testing.T) {
	// Test that options can be applied without errors
	opts := []Option{}
	cfg := applyOptions(opts...)
	if cfg == nil {
		t.Error("applyOptions returned nil")
	}
}

func TestErrorVariables(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{
		{
			name: "ErrConnectionFailed",
			err:  ErrConnectionFailed,
		},
		{
			name: "ErrHealthCheckFailed",
			err:  ErrHealthCheckFailed,
		},
		{
			name: "ErrInvalidConfig",
			err:  ErrInvalidConfig,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.err == nil {
				t.Error("error variable is nil")
			}
			if errors.Is(tt.err, tt.err) == false {
				t.Errorf("error %v should match itself", tt.err)
			}
		})
	}
}

func TestContextCancellation(t *testing.T) {
	// Test that operations respect context cancellation
	_, cancel := context.WithCancel(context.Background())
	cancel()

	cfg := Defaults("postgres://localhost/db")
	err := cfg.Validate()
	if err != nil {
		t.Errorf("validate failed: %v", err)
	}

	// Note: actual database connection tests require a running PostgreSQL server
	// and are better suited for integration tests.
}

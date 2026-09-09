package database

import (
	"context"
	"fmt"
	"strings"

	"github.com/vahidei/rcd-shared/go/observability"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// New initializes and returns a ready-to-use GORM database instance.
//
// It performs the following initialization steps:
//  1. Validates the configuration
//  2. Creates a GORM PostgreSQL connection
//  3. Configures the GORM logger to use observability logger
//  4. Configures SQL connection pool
//  5. Initializes OpenTelemetry instrumentation (tracing and metrics)
//  6. Registers GORM hooks for automatic query instrumentation
//  7. Starts connection pool monitoring
//  8. Executes a health check (ping) with timeout
//  9. Returns the ready-to-use *gorm.DB
//
// Database telemetry is automatically recorded:
//   - Query execution time (database.query.duration)
//   - Query errors (database.query.errors)
//   - Connection pool metrics (database.connections.*)
//   - Query spans (as child spans of incoming context)
//
// If any step fails, it logs the error, closes the connection, and returns the error.
func New(
	ctx context.Context,
	cfg Config,
	obs *observability.Observability,
	opts ...Option,
) (*gorm.DB, error) {
	logger := obs.Logger()

	// Apply default values for unspecified config fields
	cfg = WithDefaults(cfg)

	// Validate configuration
	if err := cfg.Validate(); err != nil {
		logger.ErrorContext(ctx, "invalid database configuration", "error", err)
		return nil, err
	}

	logger.InfoContext(ctx, "initializing database connection",
		"max_open_conns", cfg.MaxOpenConns,
		"max_idle_conns", cfg.MaxIdleConns,
		"conn_max_lifetime", cfg.ConnMaxLifetime,
		"conn_max_idle_time", cfg.ConnMaxIdleTime,
	)

	// Apply optional configurations
	_ = applyOptions(opts...)

	// Create GORM connection
	db, err := gorm.Open(postgres.Open(cfg.DSN), &gorm.Config{
		Logger: newGORMLogger(logger),
	})
	if err != nil {
		logger.ErrorContext(ctx, "failed to connect to database", "error", err)
		return nil, fmt.Errorf("%w: %v", ErrConnectionFailed, err)
	}

	// Configure connection pool
	sqlDB, err := db.DB()
	if err != nil {
		logger.ErrorContext(ctx, "failed to get database/sql instance", "error", err)
		return nil, fmt.Errorf("%w: %v", ErrConnectionFailed, err)
	}

	sqlDB.SetMaxOpenConns(cfg.MaxOpenConns)
	sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)
	sqlDB.SetConnMaxLifetime(cfg.ConnMaxLifetime)
	sqlDB.SetConnMaxIdleTime(cfg.ConnMaxIdleTime)

	logger.DebugContext(ctx, "database connection pool configured")

	// Initialize OpenTelemetry instrumentation
	dbName := extractDatabaseName(cfg.DSN)
	instrumenter, err := newInstrumenter(obs, dbName)
	if err != nil {
		logger.WarnContext(ctx, "failed to initialize database instrumentation (telemetry disabled)", "error", err)
		// Continue without instrumentation rather than failing
	} else {
		// Register GORM hooks for automatic query tracing and metrics
		if err := registerHook(db, instrumenter); err != nil {
			logger.WarnContext(ctx, "failed to register database hooks", "error", err)
		}

		// Start connection pool monitoring
		meter := obs.Meter("database.postgres")
		if _, err := startPoolMonitoring(sqlDB, meter); err != nil {
			logger.DebugContext(ctx, "connection pool monitoring not available", "error", err)
		}

		logger.DebugContext(ctx, "database instrumentation initialized")
	}

	// Execute health check with timeout
	healthCtx, cancel := context.WithTimeout(ctx, cfg.PingTimeout)
	defer cancel()

	if err := sqlDB.PingContext(healthCtx); err != nil {
		logger.ErrorContext(ctx, "database health check failed", "error", err)
		_ = sqlDB.Close()
		return nil, fmt.Errorf("%w: %v", ErrHealthCheckFailed, err)
	}

	logger.InfoContext(ctx, "database connection established and health check passed")

	return db, nil
}

// extractDatabaseName extracts the database name from a PostgreSQL DSN.
// It attempts to parse the DSN to find the database name.
// Returns "postgres" as default if extraction fails.
func extractDatabaseName(dsn string) string {
	// Try to extract from path component
	// DSN format: scheme://user:password@host:port/dbname?params
	if idx := strings.Index(dsn, "://"); idx != -1 {
		// Look for a path separator after the authority part
		rest := dsn[idx+3:]
		if idx := strings.LastIndex(rest, "/"); idx != -1 {
			// Get everything after the last /
			dbName := rest[idx+1:]
			// Remove query parameters
			if idx := strings.Index(dbName, "?"); idx != -1 {
				dbName = dbName[:idx]
			}
			if dbName != "" {
				return dbName
			}
		}
	}

	// Default fallback
	return "postgres"
}

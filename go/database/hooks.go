package database

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"go.opentelemetry.io/otel/metric"
	"gorm.io/gorm"
)

// queryHook is a GORM plugin that records tracing and metrics for database queries.
type queryHook struct {
	instrumenter *instrumenter
}

// Name returns the name of the plugin.
func (h *queryHook) Name() string {
	return "database.instrumentation"
}

// Initialize initializes the plugin with the GORM database instance.
func (h *queryHook) Initialize(db *gorm.DB) error {
	// Register the before query callback
	db.Callback().Create().Before("gorm:before_create").Register("instrumentation:before_create", h.beforeQuery)
	db.Callback().Query().Before("gorm:query").Register("instrumentation:before_query", h.beforeQuery)
	db.Callback().Update().Before("gorm:before_update").Register("instrumentation:before_update", h.beforeQuery)
	db.Callback().Delete().Before("gorm:before_delete").Register("instrumentation:before_delete", h.beforeQuery)
	db.Callback().Raw().Before("gorm:raw").Register("instrumentation:before_raw", h.beforeQuery)

	// Register the after query callback
	db.Callback().Create().After("gorm:after_create").Register("instrumentation:after_create", h.afterQuery)
	db.Callback().Query().After("gorm:after_query").Register("instrumentation:after_query", h.afterQuery)
	db.Callback().Update().After("gorm:after_update").Register("instrumentation:after_update", h.afterQuery)
	db.Callback().Delete().After("gorm:after_delete").Register("instrumentation:after_delete", h.afterQuery)
	db.Callback().Raw().After("gorm:after_raw").Register("instrumentation:after_raw", h.afterQuery)

	return nil
}

// beforeQuery is called before a query executes.
func (h *queryHook) beforeQuery(db *gorm.DB) {
	// Store the start time in the DB instance for use in afterQuery
	db.Set("instrumentation:start_time", time.Now())
}

// afterQuery is called after a query executes.
func (h *queryHook) afterQuery(db *gorm.DB) {
	if h.instrumenter == nil {
		return
	}

	// Get the start time from the DB instance
	startTimeI, ok := db.Get("instrumentation:start_time")
	if !ok {
		return
	}

	startTime, ok := startTimeI.(time.Time)
	if !ok {
		return
	}

	// Use the DB context or background context
	ctx := db.Statement.Context
	if ctx == nil {
		ctx = context.Background()
	}

	if shouldSkipQueryTracing(ctx) {
		return
	}

	// Get the SQL statement
	sql := db.Statement.SQL.String()
	if sql == "" {
		// Try to get from raw SQL
		if db.Statement.Dest != nil {
			sql = db.Statement.SQL.String()
		}
	}

	// Clean up the SQL - remove extra whitespace
	sql = strings.TrimSpace(sql)
	if sql == "" {
		sql = "unknown"
	}

	if shouldSkipEmptyResult(ctx) && db.RowsAffected == 0 && db.Error == nil {
		return
	}

	// Record the query with tracing and metrics
	h.instrumenter.recordQuery(ctx, startTime, sql, db.RowsAffected, db.Error)
}

// registerHook registers the query hook with GORM.
func registerHook(db *gorm.DB, instrumenter *instrumenter) error {
	hook := &queryHook{instrumenter: instrumenter}
	return db.Use(hook)
}

// poolStatsMonitor wraps *sql.DB to periodically record connection pool statistics.
type poolStatsMonitor struct {
	db      *sql.DB
	monitor *connectionPoolMonitor
}

// startPoolMonitoring starts monitoring connection pool statistics.
func startPoolMonitoring(sqlDB *sql.DB, meterObj metric.Meter) (*poolStatsMonitor, error) {
	if meterObj == nil || sqlDB == nil {
		return nil, nil // Silently skip if not available
	}

	monitor, err := newConnectionPoolMonitor(meterObj, sqlDB)
	if err != nil {
		// If monitoring fails to initialize, continue without it
		return nil, nil
	}

	return &poolStatsMonitor{
		db:      sqlDB,
		monitor: monitor,
	}, nil
}

// Stop stops monitoring the connection pool.
func (p *poolStatsMonitor) Stop() {
	if p != nil && p.monitor != nil {
		p.monitor.stop()
	}
}

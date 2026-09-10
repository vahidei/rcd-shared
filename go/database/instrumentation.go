package database

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
	"gorm.io/gorm"
)

// instrumenter wraps tracing and metrics collection for database operations.
type instrumenter struct {
	tracer            trace.Tracer
	meter             metric.Meter
	queryDurationHist metric.Float64Histogram
	queryErrorCounter metric.Int64Counter
	dbName            string
}

// newInstrumenter creates a new instrumenter using the observability providers.
func newInstrumenter(obs interface {
	Tracer(name string, opts ...trace.TracerOption) trace.Tracer
	Meter(name string, opts ...metric.MeterOption) metric.Meter
}, dbName string) (*instrumenter, error) {
	tracer := obs.Tracer("database.postgres")
	meter := obs.Meter("database.postgres")

	// Create query duration histogram (in seconds)
	queryDurationHist, err := meter.Float64Histogram(
		"database.query.duration",
		metric.WithDescription("Time spent executing a database query"),
		metric.WithUnit("s"),
	)
	if err != nil {
		return nil, fmt.Errorf("create query duration histogram: %w", err)
	}

	// Create query error counter
	queryErrorCounter, err := meter.Int64Counter(
		"database.query.errors",
		metric.WithDescription("Number of database query errors"),
	)
	if err != nil {
		return nil, fmt.Errorf("create query error counter: %w", err)
	}

	return &instrumenter{
		tracer:            tracer,
		meter:             meter,
		queryDurationHist: queryDurationHist,
		queryErrorCounter: queryErrorCounter,
		dbName:            dbName,
	}, nil
}

// recordQuery records a single query execution with tracing and metrics.
func (i *instrumenter) recordQuery(ctx context.Context, begin time.Time, sql string, rowsAffected int64, err error) {
	if ctx == nil {
		return
	}

	elapsed := time.Since(begin).Seconds()
	operation := extractOperation(sql)

	// Record trace
	spanName := fmt.Sprintf("db.%s.query", operation)

	if customName := querySpanName(ctx); customName != "" {
		spanName = customName
	}

	ctx, span := i.tracer.Start(ctx, spanName,
		trace.WithAttributes(
			attribute.String("db.system", "postgresql"),
			attribute.String("db.operation", operation),
			attribute.String("db.name", i.dbName),
			attribute.String("db.sql", sql),
		),
	)
	defer span.End()

	// Record metrics
	i.queryDurationHist.Record(ctx, elapsed,
		metric.WithAttributes(
			attribute.String("operation", operation),
		),
	)

	// Record error if present
	if err != nil && err != gorm.ErrRecordNotFound {
		span.RecordError(err, trace.WithAttributes(
			attribute.String("error.type", errorType(err)),
		))
		span.SetStatus(codes.Error, err.Error())

		i.queryErrorCounter.Add(ctx, 1,
			metric.WithAttributes(
				attribute.String("operation", operation),
				attribute.String("error_type", errorType(err)),
			),
		)
	}

	// Set span attributes
	span.SetAttributes(
		attribute.Int64("db.sql.rows_affected", rowsAffected),
		attribute.Float64("duration_seconds", elapsed),
	)
}

// extractOperation extracts the SQL operation type (SELECT, INSERT, UPDATE, DELETE, etc.)
// from a SQL statement.
func extractOperation(sql string) string {
	if sql == "" {
		return "unknown"
	}

	// Trim and uppercase the first word
	parts := strings.Fields(strings.TrimSpace(sql))
	if len(parts) == 0 {
		return "unknown"
	}

	op := strings.ToUpper(parts[0])

	// Normalize common operations
	switch op {
	case "SELECT", "INSERT", "UPDATE", "DELETE":
		return op
	case "CREATE":
		if len(parts) > 1 && strings.ToUpper(parts[1]) == "TABLE" {
			return "CREATE"
		}
		return "CREATE"
	case "DROP":
		return "DROP"
	case "ALTER":
		return "ALTER"
	case "BEGIN", "COMMIT", "ROLLBACK":
		return "TRANSACTION"
	default:
		return op
	}
}

// errorType returns a normalized error type string for the given error.
func errorType(err error) string {
	if err == nil {
		return ""
	}

	errStr := err.Error()

	// Check for common PostgreSQL errors
	if strings.Contains(errStr, "connection refused") {
		return "connection_refused"
	}
	if strings.Contains(errStr, "connection reset") {
		return "connection_reset"
	}
	if strings.Contains(errStr, "timeout") {
		return "timeout"
	}
	if strings.Contains(errStr, "no rows") {
		return "no_rows"
	}
	if strings.Contains(errStr, "unique violation") || strings.Contains(errStr, "unique constraint") {
		return "unique_violation"
	}
	if strings.Contains(errStr, "foreign key violation") || strings.Contains(errStr, "foreign key constraint") {
		return "foreign_key_violation"
	}
	if strings.Contains(errStr, "syntax error") {
		return "syntax_error"
	}

	return "other"
}

// connectionPoolMonitor periodically records connection pool metrics.
type connectionPoolMonitor struct {
	meter            metric.Meter
	sqlDB            *sql.DB
	done             chan struct{}
	unregisterFunc   metric.Registration
	openConnsGauge   metric.Int64ObservableGauge
	inUseConnsGauge  metric.Int64ObservableGauge
	idleConnsGauge   metric.Int64ObservableGauge
	waitCountCounter metric.Int64ObservableCounter
	maxConnsGauge    metric.Int64ObservableGauge
}

// newConnectionPoolMonitor creates a new connection pool monitor.
func newConnectionPoolMonitor(meterObj metric.Meter, sqlDB *sql.DB) (*connectionPoolMonitor, error) {
	if meterObj == nil || sqlDB == nil {
		return nil, fmt.Errorf("meter and sqlDB must not be nil")
	}

	monitor := &connectionPoolMonitor{
		meter: meterObj,
		sqlDB: sqlDB,
		done:  make(chan struct{}),
	}

	// Create instruments
	openConns, _ := meterObj.Int64ObservableGauge("database.connections.open",
		metric.WithDescription("Number of open database connections"))
	inUseConns, _ := meterObj.Int64ObservableGauge("database.connections.in_use",
		metric.WithDescription("Number of database connections in use"))
	idleConns, _ := meterObj.Int64ObservableGauge("database.connections.idle",
		metric.WithDescription("Number of idle database connections"))
	waitCount, _ := meterObj.Int64ObservableCounter("database.connections.wait_count",
		metric.WithDescription("Total number of connection wait events"))
	maxConns, _ := meterObj.Int64ObservableGauge("database.connections.max",
		metric.WithDescription("Maximum number of database connections allowed"))

	monitor.openConnsGauge = openConns
	monitor.inUseConnsGauge = inUseConns
	monitor.idleConnsGauge = idleConns
	monitor.waitCountCounter = waitCount
	monitor.maxConnsGauge = maxConns

	// Register callback for all observable metrics
	unregisterFunc, err := meterObj.RegisterCallback(
		func(_ context.Context, o metric.Observer) error {
			stats := sqlDB.Stats()

			if openConns != nil {
				o.ObserveInt64(openConns, int64(stats.OpenConnections),
					metric.WithAttributes(attribute.String("pool", "default")))
			}
			if inUseConns != nil {
				o.ObserveInt64(inUseConns, int64(stats.InUse),
					metric.WithAttributes(attribute.String("pool", "default")))
			}
			if idleConns != nil {
				o.ObserveInt64(idleConns, int64(stats.Idle),
					metric.WithAttributes(attribute.String("pool", "default")))
			}
			if waitCount != nil {
				o.ObserveInt64(waitCount, int64(stats.WaitCount),
					metric.WithAttributes(attribute.String("pool", "default")))
			}
			if maxConns != nil {
				o.ObserveInt64(maxConns, int64(stats.MaxOpenConnections),
					metric.WithAttributes(attribute.String("pool", "default")))
			}

			return nil
		},
		openConns,
		inUseConns,
		idleConns,
		waitCount,
		maxConns,
	)

	if err != nil {
		// If callback registration fails, continue without it
		return monitor, nil
	}

	monitor.unregisterFunc = unregisterFunc
	return monitor, nil
}

// stop stops monitoring the connection pool.
func (m *connectionPoolMonitor) stop() {
	if m.unregisterFunc != nil {
		m.unregisterFunc.Unregister()
	}
	close(m.done)
}

func (m *connectionPoolMonitor) recordStats() {
	if m.sqlDB == nil {
		return
	}
	stats := m.sqlDB.Stats()
	_ = stats
}

func (m *connectionPoolMonitor) start() {
	m.recordStats()
}

// toObservableGauge converts a value to a metric.Int64ObservableGauge.
// It returns nil if the value is nil or is not an observable gauge.
func toObservableGauge(v any) metric.Int64ObservableGauge {
	if v == nil {
		return nil
	}

	gauge, ok := v.(metric.Int64ObservableGauge)
	if !ok {
		return nil
	}
	return gauge
}

// toObservableCounter converts a value to a metric.Int64ObservableCounter.
// It returns nil if the value is nil or is not an observable counter.
func toObservableCounter(v any) metric.Int64ObservableCounter {
	if v == nil {
		return nil
	}

	counter, ok := v.(metric.Int64ObservableCounter)
	if !ok {
		return nil
	}
	return counter
}

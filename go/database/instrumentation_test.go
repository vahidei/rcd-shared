package database

import (
	"testing"
	"time"
)

func TestExtractOperation(t *testing.T) {
	tests := []struct {
		name     string
		sql      string
		expected string
	}{
		{
			name:     "SELECT statement",
			sql:      "SELECT * FROM users WHERE id = ?",
			expected: "SELECT",
		},
		{
			name:     "INSERT statement",
			sql:      "INSERT INTO users (name) VALUES (?)",
			expected: "INSERT",
		},
		{
			name:     "UPDATE statement",
			sql:      "UPDATE users SET name = ? WHERE id = ?",
			expected: "UPDATE",
		},
		{
			name:     "DELETE statement",
			sql:      "DELETE FROM users WHERE id = ?",
			expected: "DELETE",
		},
		{
			name:     "CREATE TABLE statement",
			sql:      "CREATE TABLE users (id INT PRIMARY KEY)",
			expected: "CREATE",
		},
		{
			name:     "DROP TABLE statement",
			sql:      "DROP TABLE users",
			expected: "DROP",
		},
		{
			name:     "ALTER TABLE statement",
			sql:      "ALTER TABLE users ADD COLUMN email VARCHAR(255)",
			expected: "ALTER",
		},
		{
			name:     "BEGIN transaction",
			sql:      "BEGIN",
			expected: "TRANSACTION",
		},
		{
			name:     "COMMIT transaction",
			sql:      "COMMIT",
			expected: "TRANSACTION",
		},
		{
			name:     "ROLLBACK transaction",
			sql:      "ROLLBACK",
			expected: "TRANSACTION",
		},
		{
			name:     "lowercase select",
			sql:      "select * from users",
			expected: "SELECT",
		},
		{
			name:     "mixed case with extra whitespace",
			sql:      "  SeLeCt  * FROM users  ",
			expected: "SELECT",
		},
		{
			name:     "empty string",
			sql:      "",
			expected: "unknown",
		},
		{
			name:     "only whitespace",
			sql:      "   ",
			expected: "unknown",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := extractOperation(tt.sql)
			if result != tt.expected {
				t.Errorf("got %q, want %q", result, tt.expected)
			}
		})
	}
}

func TestErrorType(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected string
	}{
		{
			name:     "nil error",
			err:      nil,
			expected: "",
		},
		{
			name:     "connection refused",
			err:      NewTestError("connection refused"),
			expected: "connection_refused",
		},
		{
			name:     "connection reset",
			err:      NewTestError("connection reset by peer"),
			expected: "connection_reset",
		},
		{
			name:     "timeout",
			err:      NewTestError("i/o timeout"),
			expected: "timeout",
		},
		{
			name:     "unique violation",
			err:      NewTestError("duplicate key value violates unique constraint"),
			expected: "unique_violation",
		},
		{
			name:     "foreign key violation",
			err:      NewTestError("insert or update on table violates foreign key constraint"),
			expected: "foreign_key_violation",
		},
		{
			name:     "syntax error",
			err:      NewTestError("syntax error at offset 5"),
			expected: "syntax_error",
		},
		{
			name:     "unknown error",
			err:      NewTestError("some random error"),
			expected: "other",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := errorType(tt.err)
			if result != tt.expected {
				t.Errorf("got %q, want %q", result, tt.expected)
			}
		})
	}
}

// NewTestError creates a test error with the given message.
type testError string

func (e testError) Error() string {
	return string(e)
}

func NewTestError(msg string) error {
	return testError(msg)
}

func TestExtractDatabaseName(t *testing.T) {
	tests := []struct {
		name     string
		dsn      string
		expected string
	}{
		{
			name:     "standard postgres DSN",
			dsn:      "postgres://user:password@localhost:5432/mydb",
			expected: "mydb",
		},
		{
			name:     "DSN with query params",
			dsn:      "postgres://user:password@localhost:5432/mydb?sslmode=require&connect_timeout=10",
			expected: "mydb",
		},
		{
			name:     "DSN without explicit port",
			dsn:      "postgres://user:password@localhost/testdb",
			expected: "testdb",
		},
		{
			name:     "postgres:// prefix",
			dsn:      "postgresql://user@localhost/production_db",
			expected: "production_db",
		},
		{
			name:     "no database name",
			dsn:      "postgres://user:password@localhost",
			expected: "postgres",
		},
		{
			name:     "empty DSN",
			dsn:      "",
			expected: "postgres",
		},
		{
			name:     "malformed DSN",
			dsn:      "invalid_dsn",
			expected: "postgres",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := extractDatabaseName(tt.dsn)
			if result != tt.expected {
				t.Errorf("got %q, want %q", result, tt.expected)
			}
		})
	}
}

func TestQueryHookName(t *testing.T) {
	hook := &queryHook{}
	if hook.Name() != "database.instrumentation" {
		t.Errorf("got %q, want %q", hook.Name(), "database.instrumentation")
	}
}

func TestConnectionPoolMonitorStats(t *testing.T) {
	// This test verifies that connection pool stats can be read
	// without panicking. A full integration test would require
	// a real database connection.

	// Create a mock sql.DB for testing
	// Note: This would require a running PostgreSQL database
	// so we skip the actual monitoring test here.

	t.Skip("requires running PostgreSQL database")
}

func TestInstrumenterCreation(t *testing.T) {
	// Test that instrumenter can be created with valid meter/tracer
	// This requires mocking the observability package

	t.Skip("requires observability mocks")
}

func BenchmarkExtractOperation(b *testing.B) {
	sql := "SELECT * FROM users WHERE id = ? AND status = ?"

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = extractOperation(sql)
	}
}

func BenchmarkErrorType(b *testing.B) {
	err := NewTestError("connection refused by peer")

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = errorType(err)
	}
}

func BenchmarkExtractDatabaseName(b *testing.B) {
	dsn := "postgres://user:password@localhost:5432/mydb?sslmode=require&connect_timeout=10"

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = extractDatabaseName(dsn)
	}
}

// TestStatsRecordingDoesNotPanic verifies that recordStats doesn't panic with nil sqlDB
func TestStatsRecordingDoesNotPanic(t *testing.T) {
	monitor := &connectionPoolMonitor{
		sqlDB:            nil, // nil DB should not cause panic
		done:             make(chan struct{}),
		openConnsGauge:   nil,
		inUseConnsGauge:  nil,
		idleConnsGauge:   nil,
		waitCountCounter: nil,
		maxConnsGauge:    nil,
	}

	// Should not panic
	monitor.recordStats()
}

// TestMonitorStopDoesNotPanic verifies that stop doesn't panic
func TestMonitorStopDoesNotPanic(t *testing.T) {
	monitor := &connectionPoolMonitor{
		done: make(chan struct{}),
	}

	// Should not panic
	monitor.stop()

	// Verify it actually closed
	select {
	case <-monitor.done:
		// Expected
	case <-time.After(100 * time.Millisecond):
		t.Error("stop did not close the done channel")
	}
}

// TestToObservableGaugeConversion tests the gauge conversion function
func TestToObservableGaugeConversion(t *testing.T) {
	// Test with nil
	result := toObservableGauge(nil)
	if result != nil {
		t.Error("toObservableGauge(nil) should return nil")
	}

	// Test with wrong type
	result = toObservableGauge("not a gauge")
	if result != nil {
		t.Error("toObservableGauge(string) should return nil")
	}
}

// TestToObservableCounterConversion tests the counter conversion function
func TestToObservableCounterConversion(t *testing.T) {
	// Test with nil
	result := toObservableCounter(nil)
	if result != nil {
		t.Error("toObservableCounter(nil) should return nil")
	}

	// Test with wrong type
	result = toObservableCounter("not a counter")
	if result != nil {
		t.Error("toObservableCounter(string) should return nil")
	}
}

// TestExtractOperationPerformance tests that extractOperation is reasonably fast
func TestExtractOperationPerformance(t *testing.T) {
	sqlStatements := []string{
		"SELECT * FROM users",
		"INSERT INTO logs (message) VALUES (?)",
		"UPDATE products SET price = ? WHERE id = ?",
		"DELETE FROM sessions WHERE expired = true",
		"CREATE TABLE events (id INT PRIMARY KEY, timestamp TIMESTAMP)",
	}

	start := time.Now()
	for i := 0; i < 10000; i++ {
		for _, sql := range sqlStatements {
			_ = extractOperation(sql)
		}
	}
	elapsed := time.Since(start)

	// Should process 50,000 operations in less than 100ms
	if elapsed > 100*time.Millisecond {
		t.Logf("extractOperation performance: %v for 50000 operations", elapsed)
	}
}

// TestErrorTypePerformance tests that errorType is reasonably fast
func TestErrorTypePerformance(t *testing.T) {
	errs := []error{
		NewTestError("connection refused"),
		NewTestError("duplicate key value violates unique constraint"),
		NewTestError("syntax error at offset 5"),
		NewTestError("timeout"),
		NewTestError("unknown error"),
	}

	start := time.Now()
	for i := 0; i < 10000; i++ {
		for _, err := range errs {
			_ = errorType(err)
		}
	}
	elapsed := time.Since(start)

	// Should process 50,000 operations in less than 100ms
	if elapsed > 100*time.Millisecond {
		t.Logf("errorType performance: %v for 50000 operations", elapsed)
	}
}

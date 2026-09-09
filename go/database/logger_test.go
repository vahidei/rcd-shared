package database

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestGORMLoggerImplementation(t *testing.T) {
	// Create a test logger
	testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))

	// Verify that newGORMLogger returns a valid logger.Interface
	gormLogger := newGORMLogger(testLogger)

	if gormLogger == nil {
		t.Fatal("newGORMLogger returned nil")
	}

	// Verify it implements the Interface
	var _ logger.Interface = gormLogger
}

func TestGORMLoggerLogMode(t *testing.T) {
	testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
	gormLogger := newGORMLogger(testLogger)

	// Test LogMode method
	result := gormLogger.LogMode(logger.Info)
	if result == nil {
		t.Fatal("LogMode returned nil")
	}

	// Verify we can chain
	result2 := result.LogMode(logger.Warn)
	if result2 == nil {
		t.Fatal("chained LogMode returned nil")
	}
}

func TestGORMLoggerMethods(t *testing.T) {
	testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
	gormLogger := newGORMLogger(testLogger)
	ctx := context.Background()

	// Test that these methods don't panic
	gormLogger.Info(ctx, "test info", "key", "value")
	gormLogger.Warn(ctx, "test warn", "key", "value")
	gormLogger.Error(ctx, "test error", "key", "value")

	// Test Trace method
	gormLogger.Trace(ctx, time.Now(), func() (string, int64) {
		return "SELECT * FROM users", 1
	}, nil)

	// Test Trace with error
	gormLogger.Trace(ctx, time.Now(), func() (string, int64) {
		return "SELECT * FROM users", 0
	}, gorm.ErrRecordNotFound)

	// Test slow query (elapsed > 200ms)
	gormLogger.LogMode(logger.Warn)
	start := time.Now().Add(-300 * time.Millisecond)
	gormLogger.Trace(ctx, start, func() (string, int64) {
		return "SELECT * FROM users", 1
	}, nil)
}

func TestGORMLoggerSlowThreshold(t *testing.T) {
	testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
	gormLoggerIface := newGORMLogger(testLogger)

	// Verify default slow threshold is set
	gl, ok := gormLoggerIface.(*gormLogger)
	if !ok {
		t.Fatal("newGORMLogger result is not a gormLogger")
	}
	if gl.slowThreshold != 200*time.Millisecond {
		t.Errorf("slowThreshold: got %v, want 200ms", gl.slowThreshold)
	}
}

func TestGORMLoggerIgnoreRecordNotFound(t *testing.T) {
	testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
	gormLoggerIface := newGORMLogger(testLogger)

	gl, ok := gormLoggerIface.(*gormLogger)
	if !ok {
		t.Fatal("newGORMLogger result is not a gormLogger")
	}
	if !gl.ignoreRecordNotFound {
		t.Error("ignoreRecordNotFound should be true by default")
	}
}

func TestGORMLoggerLogLevel(t *testing.T) {
	testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
	gormLoggerIface := newGORMLogger(testLogger)

	gl, ok := gormLoggerIface.(*gormLogger)
	if !ok {
		t.Fatal("newGORMLogger result is not a gormLogger")
	}
	if gl.logLevel != logger.Warn {
		t.Errorf("logLevel: got %v, want Warn", gl.logLevel)
	}

	// Test changing log level
	gormLoggerIface.LogMode(logger.Info)
	if gl.logLevel != logger.Info {
		t.Errorf("logLevel after change: got %v, want Info", gl.logLevel)
	}
}

func TestGORMLoggerSilentMode(t *testing.T) {
	testLogger := slog.New(slog.NewTextHandler(io.Discard, nil))
	gormLogger := newGORMLogger(testLogger)
	ctx := context.Background()

	gormLogger.LogMode(logger.Silent)

	// This should not panic or log anything
	gormLogger.Trace(ctx, time.Now(), func() (string, int64) {
		return "SELECT * FROM users", 1
	}, nil)
}

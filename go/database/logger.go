package database

import (
	"context"
	"log/slog"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// gormLogger implements gorm.io/gorm/logger.Interface using a provided slog.Logger.
type gormLogger struct {
	slogLogger *slog.Logger
	slowThreshold time.Duration
	logLevel   logger.LogLevel
	ignoreRecordNotFound bool
}

// newGORMLogger creates a new GORM logger adapter using the provided slog.Logger.
func newGORMLogger(slogLogger *slog.Logger) logger.Interface {
	return &gormLogger{
		slogLogger:           slogLogger,
		slowThreshold:        200 * time.Millisecond,
		logLevel:             logger.Warn,
		ignoreRecordNotFound: true,
	}
}

// LogMode sets the logger level.
func (l *gormLogger) LogMode(level logger.LogLevel) logger.Interface {
	l.logLevel = level
	return l
}

// Info logs an info message.
func (l *gormLogger) Info(ctx context.Context, msg string, data ...interface{}) {
	l.slogLogger.InfoContext(ctx, msg, slog.Any("data", data))
}

// Warn logs a warning message.
func (l *gormLogger) Warn(ctx context.Context, msg string, data ...interface{}) {
	l.slogLogger.WarnContext(ctx, msg, slog.Any("data", data))
}

// Error logs an error message.
func (l *gormLogger) Error(ctx context.Context, msg string, data ...interface{}) {
	l.slogLogger.ErrorContext(ctx, msg, slog.Any("data", data))
}

// Trace logs the SQL trace (used for slow queries, errors, and general query logging).
func (l *gormLogger) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	if l.logLevel == logger.Silent {
		return
	}

	elapsed := time.Since(begin)
	sql, rows := fc()

	switch {
	case err != nil && (!l.ignoreRecordNotFound || err != gorm.ErrRecordNotFound):
		l.slogLogger.ErrorContext(ctx, "query error",
			slog.Duration("elapsed_ms", elapsed),
			slog.String("sql", sql),
			slog.Int64("rows", rows),
		)

	case elapsed > l.slowThreshold && l.logLevel == logger.Warn:
		l.slogLogger.WarnContext(ctx, "slow query",
			slog.Duration("elapsed_ms", elapsed),
			slog.String("sql", sql),
			slog.Int64("rows", rows),
		)

	case l.logLevel == logger.Info:
		l.slogLogger.InfoContext(ctx, "query",
			slog.Duration("elapsed_ms", elapsed),
			slog.String("sql", sql),
			slog.Int64("rows", rows),
		)
	}
}

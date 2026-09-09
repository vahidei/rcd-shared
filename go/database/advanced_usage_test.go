// Package database provides examples of advanced usage patterns.
package database_test

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/vahidei/rcd-shared/go/database"
	"github.com/vahidei/rcd-shared/go/observability"
)

// ExampleNewWithEnvironment demonstrates loading config from environment.
func DemoNewWithEnvironment() {
	ctx := context.Background()

	// In production, use observability.NewFromEnv()
	obs, _ := observability.New(ctx, observability.Config{
		ServiceName:    "myservice",
		ServiceVersion: "1.0.0",
		Environment:    "production",
	})
	defer obs.Shutdown(ctx)

	// DSN typically comes from environment variable
	// e.g., os.Getenv("DATABASE_URL")
	dsn := "postgres://user:password@db.example.com:5432/mydb?sslmode=require"

	// Minimal config, everything else uses defaults
	db, err := database.New(ctx, database.Config{DSN: dsn}, obs)
	if err != nil {
		log.Fatal(err)
	}

	sqlDB, _ := db.DB()
	_ = sqlDB.Close()
}

// ExampleNewWithContextTimeout demonstrates using context with timeout.
func DemoNewWithContextTimeout() {
	// Create a context with timeout for database initialization
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	obs, _ := observability.New(ctx, observability.Config{
		ServiceName:    "myservice",
		ServiceVersion: "1.0.0",
		Environment:    "development",
	})
	defer obs.Shutdown(ctx)

	db, err := database.New(
		ctx,
		database.Config{
			DSN:         "postgres://localhost/db",
			PingTimeout: 5 * time.Second,
		},
		obs,
	)
	if err != nil {
		// Handle timeout or connection errors
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			log.Println("Database initialization timed out")
		}
	}

	if db != nil {
		sqlDB, _ := db.DB()
		_ = sqlDB.Close()
	}
}

// ExampleNewWithHighConcurrency demonstrates configuration for high concurrency.
func DemoNewWithHighConcurrency() {
	ctx := context.Background()

	obs, _ := observability.New(ctx, observability.Config{
		ServiceName:    "high-traffic-service",
		ServiceVersion: "1.0.0",
		Environment:    "production",
	})
	defer obs.Shutdown(ctx)

	// Tuned for high concurrency service
	db, _ := database.New(
		ctx,
		database.Config{
			DSN:              "postgres://user:password@db.example.com/db",
			MaxOpenConns:     100, // More connections for high concurrency
			MaxIdleConns:     20,
			ConnMaxLifetime:  30 * time.Minute,
			ConnMaxIdleTime:  5 * time.Minute,
			PingTimeout:      5 * time.Second,
		},
		obs,
	)

	log.Println("Database configured for high concurrency")

	sqlDB, _ := db.DB()
	_ = sqlDB.Close()
}

// ExampleNewWithLowResourceUsage demonstrates configuration for low resource environments.
func DemoNewWithLowResourceUsage() {
	ctx := context.Background()

	obs, _ := observability.New(ctx, observability.Config{
		ServiceName:    "low-resource-service",
		ServiceVersion: "1.0.0",
		Environment:    "development",
	})
	defer obs.Shutdown(ctx)

	// Tuned for low resource environments (edge devices, serverless)
	db, _ := database.New(
		ctx,
		database.Config{
			DSN:              "postgres://user:password@db.example.com/db",
			MaxOpenConns:     5,   // Minimal connections
			MaxIdleConns:     2,
			ConnMaxLifetime:  15 * time.Minute,
			ConnMaxIdleTime:  2 * time.Minute,
			PingTimeout:      3 * time.Second,
		},
		obs,
	)

	log.Println("Database configured for low resource usage")

	sqlDB, _ := db.DB()
	_ = sqlDB.Close()
}

// ExampleNewErrorHandling demonstrates proper error handling.
func DemoNewErrorHandling() {
	ctx := context.Background()

	obs, _ := observability.New(ctx, observability.Config{
		ServiceName:    "myservice",
		ServiceVersion: "1.0.0",
		Environment:    "development",
	})
	defer obs.Shutdown(ctx)

	db, err := database.New(
		ctx,
		database.Config{
			DSN:         "postgres://invalid-host/db",
			PingTimeout: 2 * time.Second,
		},
		obs,
	)

	if err != nil {
		// Check specific error types
		if errors.Is(err, database.ErrConnectionFailed) {
			log.Printf("Failed to connect to database: %v\n", err)
		} else if errors.Is(err, database.ErrHealthCheckFailed) {
			log.Printf("Database health check failed: %v\n", err)
		} else if errors.Is(err, database.ErrInvalidConfig) {
			log.Printf("Invalid configuration: %v\n", err)
		} else {
			log.Printf("Unknown error: %v\n", err)
		}
		return
	}

	if db != nil {
		sqlDB, _ := db.DB()
		_ = sqlDB.Close()
	}
}

// ExampleNewWithServiceStartup demonstrates integration in service startup.
func DemoNewWithServiceStartup() {
	ctx := context.Background()

	// Step 1: Initialize observability
	obs, err := observability.New(ctx, observability.Config{
		ServiceName:    "myservice",
		ServiceVersion: "1.0.0",
		Environment:    "production",
	})
	if err != nil {
		log.Fatalf("Failed to initialize observability: %v", err)
	}
	defer obs.Shutdown(ctx)

	// Step 2: Initialize database
	db, err := database.New(
		ctx,
		database.Config{
			DSN: "postgres://user:password@localhost/mydb",
		},
		obs,
	)
	if err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}

	// Step 3: Ready to start service with db and obs
	log.Println("Service ready")

	// Cleanup
	sqlDB, _ := db.DB()
	_ = sqlDB.Close()
}

// ExampleNewWithPoolExhaustion demonstrates what happens with undersized pool.
func DemoNewWithPoolExhaustion() {
	ctx := context.Background()

	obs, _ := observability.New(ctx, observability.Config{
		ServiceName:    "myservice",
		ServiceVersion: "1.0.0",
		Environment:    "development",
	})
	defer obs.Shutdown(ctx)

	// This config will log warnings if connections are exhausted
	// (when more than MaxOpenConns concurrent queries are attempted)
	db, _ := database.New(
		ctx,
		database.Config{
			DSN:           "postgres://localhost/db",
			MaxOpenConns:  10, // Limited for demonstration
			MaxIdleConns:  2,
		},
		obs,
	)

	log.Println("Database initialized with limited connection pool")
	log.Println("In production, monitor connection pool metrics")

	sqlDB, _ := db.DB()
	_ = sqlDB.Close()
}

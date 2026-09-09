package database_test

import (
	"context"
	"log"
	"time"

	"github.com/vahidei/rcd-shared/go/database"
	"github.com/vahidei/rcd-shared/go/observability"
)

// ExampleNew demonstrates how to initialize the database package.
func ExampleNew() {
	ctx := context.Background()

	// Initialize observability (usually from environment)
	obs, err := observability.New(ctx, observability.Config{
		ServiceName:    "example-service",
		ServiceVersion: "1.0.0",
		Environment:    "development",
	})
	if err != nil {
		log.Fatal(err)
	}
	defer obs.Shutdown(ctx)

	// Initialize database with minimal configuration (uses defaults)
	db, err := database.New(
		ctx,
		database.Config{
			DSN: "postgres://user:password@localhost/mydb?sslmode=disable",
		},
		obs,
	)
	if err != nil {
		log.Fatal(err)
	}

	// db is now ready to use with GORM
	// Pass it to your repositories or services
	log.Println("Database connected successfully")

	// Clean up
	sqlDB, _ := db.DB()
	_ = sqlDB.Close()
}

// ExampleNewWithCustomConfig demonstrates custom configuration.
func DemoNewWithCustomConfig() {
	ctx := context.Background()

	obs, _ := observability.New(ctx, observability.Config{
		ServiceName:    "example-service",
		ServiceVersion: "1.0.0",
		Environment:    "production",
	})
	defer obs.Shutdown(ctx)

	// Initialize database with custom configuration
	db, err := database.New(
		ctx,
		database.Config{
			DSN:              "postgres://user:password@prod-db.example.com/mydb?sslmode=require",
			MaxOpenConns:     50,
			MaxIdleConns:     10,
			ConnMaxLifetime:  2 * time.Hour,
			ConnMaxIdleTime:  1 * time.Minute,
			PingTimeout:      10 * time.Second,
		},
		obs,
	)
	if err != nil {
		log.Fatal(err)
	}

	log.Println("Database connected with custom config")

	sqlDB, _ := db.DB()
	_ = sqlDB.Close()
}

// ExampleErrorHandling demonstrates error handling patterns.
func DemoErrorHandling() {
	ctx := context.Background()

	obs, _ := observability.New(ctx, observability.Config{
		ServiceName:    "example-service",
		ServiceVersion: "1.0.0",
		Environment:    "development",
	})
	defer obs.Shutdown(ctx)

	// Invalid DSN will cause connection error
	db, err := database.New(
		ctx,
		database.Config{
			DSN: "postgres://invalid-host/db",
		},
		obs,
	)

	// Check specific error type
	if err != nil {
		log.Printf("Failed to connect: %v\n", err)
	}

	if db != nil {
		sqlDB, _ := db.DB()
		_ = sqlDB.Close()
	}
}

package main

import (
	"context"
	"log"
	"os"
	"time"

	obs "github.com/vahidei/rcd-shared/go/observability"
	obsgrpc "github.com/vahidei/rcd-shared/go/observability/grpc"
	"google.golang.org/grpc"
)

func main() {
	ctx := context.Background()
	telemetry, err := obs.NewFromEnv(ctx)
	if err != nil {
		log.Fatal(err)
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = telemetry.Shutdown(shutdownCtx)
	}()

	logger := telemetry.Logger()
	logger.InfoContext(ctx, "orders service starting", "pid", os.Getpid())

	_ = grpc.NewServer(obsgrpc.ServerOptions(telemetry)...)
}

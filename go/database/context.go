package database

import "context"

type skipEmptyResultKey struct{}
type querySpanNameKey struct{}

func WithSkipEmptyResult(ctx context.Context) context.Context {
	return context.WithValue(ctx, skipEmptyResultKey{}, true)
}

func shouldSkipEmptyResult(ctx context.Context) bool {
	value, ok := ctx.Value(skipEmptyResultKey{}).(bool)
	return ok && value
}

func WithQuerySpanName(ctx context.Context, name string) context.Context {
	return context.WithValue(ctx, querySpanNameKey{}, name)
}

func querySpanName(ctx context.Context) string {
	name, _ := ctx.Value(querySpanNameKey{}).(string)
	return name
}

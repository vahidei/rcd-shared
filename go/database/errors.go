package database

import "errors"

// ErrConnectionFailed indicates that the database connection failed.
var ErrConnectionFailed = errors.New("database connection failed")

// ErrHealthCheckFailed indicates that the database health check (ping) failed.
var ErrHealthCheckFailed = errors.New("database health check failed")

// ErrInvalidConfig indicates that the provided configuration is invalid.
var ErrInvalidConfig = errors.New("invalid database configuration")

package record_control

import (
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func invalidArgument(message string) error {
	return status.Error(codes.InvalidArgument, message)
}

func notFound(message string) error {
	return status.Error(codes.NotFound, message)
}

func databaseError(operation, table string, err error) error {
	return status.Errorf(codes.Internal, "recordcontrol: %s %s: %v", operation, table, err)
}

func internalError(message string) error {
	return status.Error(codes.Internal, message)
}

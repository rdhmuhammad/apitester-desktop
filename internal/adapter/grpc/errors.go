package grpcadapter

import (
	"context"
	"errors"

	"github.com/rdhmuhammad/apitester/pkg/localerror"
	"github.com/rdhmuhammad/apitester/pkg/logger"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// mapError translates domain/usecase errors into gRPC statuses while hiding raw internal stacks.
func mapError(lg logger.Logger, err error) error {
	if err == nil {
		return nil
	}
	if _, ok := status.FromError(err); ok {
		return err
	}
	var invalidErr localerror.InvalidDataError
	if errors.As(err, &invalidErr) {
		return status.Error(codes.InvalidArgument, invalidErr.Error())
	}
	if errors.Is(err, context.Canceled) {
		return status.Error(codes.Canceled, err.Error())
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return status.Error(codes.DeadlineExceeded, err.Error())
	}
	if lg != nil {
		lg.Error(err)
	}
	return status.Error(codes.Internal, err.Error())
}

package grpcadapter

import (
	"context"
	"crypto/subtle"
	"fmt"
	"os"
	"strings"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func unaryAuthInterceptor(expectedToken string) grpc.UnaryServerInterceptor {
	expected := strings.TrimSpace(expectedToken)
	if expected == "" {
		fmt.Fprintln(os.Stderr, "WARNING: gRPC launch token is empty; gRPC loopback auth is disabled")
	}
	return func(
		ctx context.Context,
		req any,
		_ *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (any, error) {
		if err := authorizeContext(ctx, expected); err != nil {
			return nil, err
		}
		return handler(ctx, req)
	}
}

func streamAuthInterceptor(expectedToken string) grpc.StreamServerInterceptor {
	expected := strings.TrimSpace(expectedToken)
	return func(
		srv any,
		ss grpc.ServerStream,
		_ *grpc.StreamServerInfo,
		handler grpc.StreamHandler,
	) error {
		if err := authorizeContext(ss.Context(), expected); err != nil {
			return err
		}
		return handler(srv, ss)
	}
}

func authorizeContext(ctx context.Context, expected string) error {
	if expected == "" {
		return nil
	}
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return status.Error(codes.Unauthenticated, "unauthorized")
	}
	vals := md.Get("authorization")
	if len(vals) == 0 {
		return status.Error(codes.Unauthenticated, "unauthorized")
	}
	token, hasBearer := strings.CutPrefix(vals[0], "Bearer ")
	if !hasBearer || subtle.ConstantTimeCompare([]byte(token), []byte(expected)) != 1 {
		return status.Error(codes.Unauthenticated, "unauthorized")
	}
	return nil
}

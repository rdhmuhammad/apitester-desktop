package grpcadapter

import (
	"strings"

	"github.com/rdhmuhammad/apitester/pkg/logger"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const MaxMessageBytes = 32 << 20

// NewServer builds the loopback gRPC server with launch-token auth interceptors and 32 MiB message limits.
func NewServer(_ logger.Logger, launchToken string) *grpc.Server {
	expected := strings.TrimSpace(launchToken)
	return grpc.NewServer(
		grpc.MaxRecvMsgSize(MaxMessageBytes),
		grpc.MaxSendMsgSize(MaxMessageBytes),
		grpc.UnaryInterceptor(unaryAuthInterceptor(expected)),
		grpc.StreamInterceptor(streamAuthInterceptor(expected)),
		grpc.UnknownServiceHandler(func(_ any, stream grpc.ServerStream) error {
			if err := authorizeContext(stream.Context(), expected); err != nil {
				return err
			}
			return status.Error(codes.Unimplemented, "unknown service")
		}),
	)
}

package grpcadapter

import (
	"context"
	"errors"
	"net"
	"sync"
	"testing"
	"time"

	apitesterv1 "github.com/rdhmuhammad/apitester/internal/adapter/grpc/gen/apitester/v1"
	"github.com/rdhmuhammad/apitester/pkg/localerror"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func TestMapError(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		err  error
		want codes.Code
	}{
		{"nil", nil, codes.OK},
		{"invalid_data", localerror.InvalidData("bad payload"), codes.InvalidArgument},
		{"passthrough_grpc_status", status.Error(codes.NotFound, "missing"), codes.NotFound},
		{"canceled", context.Canceled, codes.Canceled},
		{"deadline", context.DeadlineExceeded, codes.DeadlineExceeded},
		{"internal", errors.New("boom"), codes.Internal},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := status.Code(mapError(nil, tc.err))
			if got != tc.want {
				t.Fatalf("status.Code(mapError) = %v, want %v", got, tc.want)
			}
		})
	}
}

type fakePingTreeServer struct {
	apitesterv1.UnimplementedTreeServiceServer
	apitesterv1.UnimplementedDocumentationServiceServer
}

func (f fakePingTreeServer) GetRequestTree(_ context.Context, _ *apitesterv1.GetRequestTreeRequest) (*apitesterv1.GetRequestTreeResponse, error) {
	return &apitesterv1.GetRequestTreeResponse{}, nil
}

func (f fakePingTreeServer) WatchDocumentationRefresh(_ *apitesterv1.WatchDocumentationRefreshRequest, stream grpc.ServerStreamingServer[apitesterv1.WatchDocumentationRefreshResponse]) error {
	return stream.Send(&apitesterv1.WatchDocumentationRefreshResponse{Refresh: true})
}

func TestTokenInterceptors_UnaryAndStream(t *testing.T) {
	t.Parallel()
	const secret = "phase4-launch-secret"
	srv := NewServer(nil, secret)
	svc := fakePingTreeServer{}
	apitesterv1.RegisterTreeServiceServer(srv, svc)
	apitesterv1.RegisterDocumentationServiceServer(srv, svc)

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	defer lis.Close()
	go func() { _ = srv.Serve(lis) }()
	defer srv.Stop()

	conn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer conn.Close()

	treeClient := apitesterv1.NewTreeServiceClient(conn)
	docClient := apitesterv1.NewDocumentationServiceClient(conn)

	// Missing metadata -> Unauthenticated
	if _, err := treeClient.GetRequestTree(context.Background(), &apitesterv1.GetRequestTreeRequest{}); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("missing token unary code = %v, want Unauthenticated", status.Code(err))
	}

	// Wrong token -> Unauthenticated
	badCtx := metadata.NewOutgoingContext(context.Background(), metadata.Pairs("authorization", "Bearer wrong"))
	if _, err := treeClient.GetRequestTree(badCtx, &apitesterv1.GetRequestTreeRequest{}); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("wrong token unary code = %v, want Unauthenticated", status.Code(err))
	}

	// Valid token -> OK
	goodCtx := metadata.NewOutgoingContext(context.Background(), metadata.Pairs("authorization", "Bearer "+secret))
	if _, err := treeClient.GetRequestTree(goodCtx, &apitesterv1.GetRequestTreeRequest{}); err != nil {
		t.Fatalf("valid token unary error = %v", err)
	}

	// Stream without token -> Unauthenticated
	streamBad, err := docClient.WatchDocumentationRefresh(badCtx, &apitesterv1.WatchDocumentationRefreshRequest{})
	if err == nil {
		_, err = streamBad.Recv()
	}
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("wrong token stream code = %v, want Unauthenticated", status.Code(err))
	}

	// Stream with valid token -> receives event
	streamGood, err := docClient.WatchDocumentationRefresh(goodCtx, &apitesterv1.WatchDocumentationRefreshRequest{})
	if err != nil {
		t.Fatalf("valid token stream open error = %v", err)
	}
	msg, err := streamGood.Recv()
	if err != nil || !msg.Refresh {
		t.Fatalf("valid token stream recv = (%v, %v), want Refresh=true", msg, err)
	}
}

func TestRefreshHub_MultiSubscriberAndCancelCleanup(t *testing.T) {
	t.Parallel()
	hub := NewRefreshHub[int]()

	ctx1, cancel1 := context.WithCancel(context.Background())
	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()

	ch1, stop1 := hub.Subscribe(ctx1)
	defer stop1()
	ch2, stop2 := hub.Subscribe(ctx2)
	defer stop2()

	hub.Publish(42)
	if got := <-ch1; got != 42 {
		t.Fatalf("sub1 got %d, want 42", got)
	}
	if got := <-ch2; got != 42 {
		t.Fatalf("sub2 got %d, want 42", got)
	}

	cancel1()
	select {
	case _, ok := <-ch1:
		if ok {
			t.Fatal("expected canceled subscriber channel to close")
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for canceled channel close")
	}

	// Remaining subscriber still receives after sibling cancels; concurrent publish stays race-free
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			hub.Publish(99)
		}()
	}
	wg.Wait()
	if got := <-ch2; got != 99 {
		t.Fatalf("sub2 got %d, want 99", got)
	}
}

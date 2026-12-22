package api

import (
	"context"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/credentials/insecure"
)

func TestApiListenGRPCAndShutdown(t *testing.T) {
	a := &Api{}

	addr, err := a.ListenGRPC("127.0.0.1:0")
	if err != nil {
		t.Fatalf("ListenGRPC failed: %v", err)
	}
	tcpAddr, ok := addr.(*net.TCPAddr)
	if !ok || tcpAddr.Port <= 0 {
		t.Fatalf("expected valid TCP port, got %v", addr)
	}

	errCh := make(chan error, 1)
	go func() { errCh <- a.Start() }()

	conn, err := grpc.NewClient(addr.String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("grpc.NewClient: %v", err)
	}
	defer conn.Close()
	conn.Connect()

	readyCtx, readyCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer readyCancel()
	for state := conn.GetState(); state != connectivity.Ready; state = conn.GetState() {
		if !conn.WaitForStateChange(readyCtx, state) {
			t.Fatalf("gRPC server failed to reach Ready state on %s", addr.String())
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := a.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown failed: %v", err)
	}
	if startErr := <-errCh; startErr != nil {
		t.Fatalf("Start returned error after Shutdown: %v", startErr)
	}
}

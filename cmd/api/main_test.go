package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	apitesterv1 "github.com/rdhmuhammad/apitester/internal/adapter/grpc/gen/apitester/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func TestChildProcessLifecycleAndTokenAuth(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real-binary child lifecycle test in -short mode")
	}

	tmpDir := t.TempDir()
	binName := "apitester-api-test"
	if runtime.GOOS == "windows" {
		binName += ".exe"
	}
	binPath := filepath.Join(tmpDir, binName)

	buildCmd := exec.Command("go", "build", "-o", binPath, ".")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("go build failed: %v\n%s", err, string(out))
	}

	const token = "phase4-test-launch-token"
	dbPath := filepath.Join(tmpDir, "collection.db")
	envPath := filepath.Join(tmpDir, ".env.missing")

	cmd := exec.Command(
		binPath,
		"--env", envPath,
		"--grpc-listen", "127.0.0.1:0",
		"--handshake-stdout",
		"--exit-on-stdin-eof",
	)
	cmd.Env = append(os.Environ(),
		"BOLT_DB_PATH="+dbPath,
		"APITESTER_LAUNCH_TOKEN="+token,
		"LOG_PATH=",
	)

	stdinPipe, err := cmd.StdinPipe()
	if err != nil {
		t.Fatalf("StdinPipe: %v", err)
	}
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("StdoutPipe: %v", err)
	}
	var stderrBuf strings.Builder
	cmd.Stderr = &stderrBuf

	if err := cmd.Start(); err != nil {
		t.Fatalf("cmd.Start: %v", err)
	}
	t.Cleanup(func() {
		_ = stdinPipe.Close()
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	})

	readyCh := make(chan int, 1)
	errCh := make(chan error, 1)
	go func() {
		scanner := bufio.NewScanner(stdoutPipe)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if raw, ok := strings.CutPrefix(line, "READY "); ok {
				var info struct {
					GRPCPort int `json:"grpcPort"`
				}
				if err := json.Unmarshal([]byte(raw), &info); err != nil {
					errCh <- fmt.Errorf("invalid READY json %q: %w", raw, err)
					return
				}
				readyCh <- info.GRPCPort
				return
			}
			errCh <- fmt.Errorf("unexpected non-READY stdout line: %q", line)
			return
		}
		if err := scanner.Err(); err != nil {
			errCh <- err
			return
		}
		errCh <- fmt.Errorf("stdout closed without READY (stderr=%s)", stderrBuf.String())
	}()

	var grpcPort int
	select {
	case grpcPort = <-readyCh:
	case err := <-errCh:
		t.Fatalf("handshake failed: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatalf("handshake timed out (stderr=%s)", stderrBuf.String())
	}
	if grpcPort <= 0 {
		t.Fatalf("invalid READY grpcPort=%d", grpcPort)
	}

	grpcConn, err := grpc.NewClient(fmt.Sprintf("127.0.0.1:%d", grpcPort), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("grpc NewClient: %v", err)
	}
	defer grpcConn.Close()
	client := apitesterv1.NewProjectServiceClient(grpcConn)

	// Missing token -> Unauthenticated
	if _, err := client.ListProjects(t.Context(), &apitesterv1.ListProjectsRequest{}); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("unauthed gRPC code = %v, want Unauthenticated", status.Code(err))
	}

	// Wrong token -> Unauthenticated
	wrongCtx := metadata.NewOutgoingContext(t.Context(), metadata.Pairs("authorization", "Bearer wrong"))
	if _, err := client.ListProjects(wrongCtx, &apitesterv1.ListProjectsRequest{}); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("wrong-token gRPC code = %v, want Unauthenticated", status.Code(err))
	}

	// Valid token -> OK
	goodCtx := metadata.NewOutgoingContext(t.Context(), metadata.Pairs("authorization", "Bearer "+token))
	if _, err := client.ListProjects(goodCtx, &apitesterv1.ListProjectsRequest{}); err != nil {
		t.Fatalf("authed gRPC ListProjects failed: %v", err)
	}

	// Closing stdin must trigger graceful shutdown < 6s
	if err := stdinPipe.Close(); err != nil {
		t.Fatalf("close stdin: %v", err)
	}

	waitCh := make(chan error, 1)
	go func() { waitCh <- cmd.Wait() }()
	select {
	case err := <-waitCh:
		if err != nil {
			t.Fatalf("expected clean exit on stdin EOF, got %v (stderr=%s)", err, stderrBuf.String())
		}
	case <-time.After(6 * time.Second):
		t.Fatalf("process did not exit within 6s after stdin EOF (stderr=%s)", stderrBuf.String())
	}
}

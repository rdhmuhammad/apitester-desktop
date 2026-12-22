package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/joho/godotenv"
	"github.com/rdhmuhammad/apitester/cmd/bootstrap"
	"github.com/rdhmuhammad/apitester/pkg/elog"
	"github.com/rdhmuhammad/apitester/shared/api"
)

func main() {
	var envFile string
	var grpcListenAddr string
	var handshakeStdout bool
	var exitOnStdinEOF bool
	flag.StringVar(&envFile, "env", ".env.stag", "Provide env file path")
	flag.StringVar(&grpcListenAddr, "grpc-listen", "", "gRPC listen address (e.g. 127.0.0.1:0); empty defaults to 127.0.0.1:0 when --handshake-stdout is set")
	flag.BoolVar(&handshakeStdout, "handshake-stdout", false, "Emit READY JSON on stdout and route logs to stderr")
	flag.BoolVar(&exitOnStdinEOF, "exit-on-stdin-eof", false, "Shut down gracefully when stdin reaches EOF")
	flag.Parse()

	handshakeOut := os.Stdout
	if handshakeStdout {
		// Redirect stdout before initializing loggers so READY stays the only stdout line.
		os.Stdout = os.Stderr
		log.SetOutput(os.Stderr)
		if grpcListenAddr == "" {
			grpcListenAddr = "127.0.0.1:0"
		}
	}

	_ = elog.Init("Apitester-backend")
	defer elog.Close()

	if err := godotenv.Load(envFile); err != nil {
		elog.Warningf(elog.EIDFileNotFound, "Notice: could not load env file '%s': %v (using system environment)", envFile, err)
	}

	start := api.Default()
	bootstrap.Register(start)

	if grpcListenAddr != "" {
		grpcAddr, err := start.ListenGRPC(grpcListenAddr)
		if err != nil {
			elog.Panicf(elog.EIDGenericError, "gRPC listen failed on '%s': %v", grpcListenAddr, err)
		}
		if handshakeStdout {
			if err := writeReadyLine(handshakeOut, grpcAddr); err != nil {
				elog.Panicf(elog.EIDGenericError, "Failed to write READY handshake: %v", err)
			}
		}
	}

	sigCtx, stopSig := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSig()

	ctx, cancel := context.WithCancel(sigCtx)
	defer cancel()

	if exitOnStdinEOF {
		go func() {
			_, _ = io.Copy(io.Discard, os.Stdin)
			cancel()
		}()
	}

	var shutdownOnce sync.Once
	shutdown := func() {
		shutdownOnce.Do(func() {
			sdCtx, sdCancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer sdCancel()
			if err := start.Shutdown(sdCtx); err != nil {
				elog.Errorf(elog.EIDGenericError, "API shutdown error: %v", err)
			}
		})
	}

	go func() {
		<-ctx.Done()
		shutdown()
	}()

	if err := start.Start(); err != nil {
		elog.Panicf(elog.EIDGenericError, "API start failed: %v", err)
	}
	shutdown()
}

func writeReadyLine(w *os.File, grpcAddr net.Addr) error {
	tcpAddr, ok := grpcAddr.(*net.TCPAddr)
	if !ok {
		return fmt.Errorf("unexpected gRPC listener address type %T", grpcAddr)
	}
	payload, err := json.Marshal(struct {
		GRPCPort int `json:"grpcPort"`
	}{GRPCPort: tcpAddr.Port})
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "READY %s\n", payload); err != nil {
		return err
	}
	// os.File writes are unbuffered, so READY has already reached the pipe. Sync is only a
	// best-effort flush: on Linux/macOS fsync on a pipe fails with EINVAL, which must not be fatal.
	_ = w.Sync()
	return nil
}

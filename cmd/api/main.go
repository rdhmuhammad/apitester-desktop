package main

import (
	"context"
	"flag"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"
	"github.com/rdhmuhammad/apitester/cmd/bootstrap"
	"github.com/rdhmuhammad/apitester/pkg/elog"
	"github.com/rdhmuhammad/apitester/shared/api"
)

func main() {
	var envFile string
	flag.StringVar(&envFile, "env", ".env.stag", "Provide env file path")
	flag.Parse()

	_ = elog.Init("Apitester-backend")
	defer elog.Close()

	if err := godotenv.Load(envFile); err != nil {
		elog.Warningf(elog.EIDFileNotFound, "Notice: could not load env file '%s': %v (using system environment)", envFile, err)
	}

	start := api.Default()
	bootstrap.Register(start)

	sigCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		<-sigCtx.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := start.Shutdown(ctx); err != nil {
			elog.Errorf(elog.EIDGenericError, "API shutdown error: %v", err)
		}
	}()

	if err := start.Start(); err != nil {
		elog.Panicf(elog.EIDGenericError, "API start failed: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = start.Shutdown(ctx)
}

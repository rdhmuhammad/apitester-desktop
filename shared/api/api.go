package api

import (
	"context"
	"errors"
	"net"
	"os"
	"strings"

	"github.com/rdhmuhammad/apitester/pkg/logger"
	"github.com/rdhmuhammad/apitester/pkg/watcher"
	"go.etcd.io/bbolt"
	"google.golang.org/grpc"
)

type GRPCServerFactory func(Conns) *grpc.Server
type GRPCRegistrar func(Conns, grpc.ServiceRegistrar)

type Conns struct {
	DB     *bbolt.DB
	Logger *logger.ReZero
}

type Api struct {
	grpcFactory    GRPCServerFactory
	grpcRegistrars []GRPCRegistrar
	grpcServer     *grpc.Server
	grpcLis        net.Listener
	db             *bbolt.DB
	logger         *logger.ReZero
}

func (a *Api) ConfigureGRPC(factory GRPCServerFactory) {
	a.grpcFactory = factory
}

func (a *Api) RegisterGRPC(r GRPCRegistrar) {
	a.grpcRegistrars = append(a.grpcRegistrars, r)
}

// ListenGRPC binds addr (use "127.0.0.1:0" for an ephemeral port) before Start begins serving.
func (a *Api) ListenGRPC(addr string) (net.Addr, error) {
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	a.grpcLis = lis
	return lis.Addr(), nil
}

func (a *Api) Start() error {
	if a.grpcLis == nil {
		port := strings.TrimSpace(os.Getenv("APP_PORT"))
		if port == "" {
			port = "8999"
		}
		if _, err := a.ListenGRPC("127.0.0.1:" + port); err != nil {
			return err
		}
	}

	conns := Conns{DB: a.db, Logger: a.logger}
	if a.grpcServer == nil && a.grpcFactory != nil {
		a.grpcServer = a.grpcFactory(conns)
	}
	if a.grpcServer == nil {
		a.grpcServer = grpc.NewServer()
	}
	for _, reg := range a.grpcRegistrars {
		reg(conns, a.grpcServer)
	}

	err := a.grpcServer.Serve(a.grpcLis)
	if errors.Is(err, grpc.ErrServerStopped) {
		return nil
	}
	return err
}

func (a *Api) Shutdown(ctx context.Context) error {
	var errs []error
	if a.grpcServer != nil {
		done := make(chan struct{})
		go func() {
			a.grpcServer.GracefulStop()
			close(done)
		}()
		select {
		case <-done:
		case <-ctx.Done():
			a.grpcServer.Stop()
		}
	} else if a.grpcLis != nil {
		if err := a.grpcLis.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			errs = append(errs, err)
		}
	}
	if err := watcher.CloseDefault(); err != nil {
		errs = append(errs, err)
	}
	if a.db != nil {
		if err := a.db.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	if a.logger != nil {
		if err := a.logger.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

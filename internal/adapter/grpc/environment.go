package grpcadapter

import (
	"context"
	"maps"

	apitesterv1 "github.com/rdhmuhammad/apitester/internal/adapter/grpc/gen/apitester/v1"
	service "github.com/rdhmuhammad/apitester/internal/service/environment"
	"github.com/rdhmuhammad/apitester/pkg/logger"
	"go.etcd.io/bbolt"
)

type EnvironmentUsecase interface {
	ReadEnvironments(ctx context.Context, id string) (service.ReadEnvironmentsResponse, error)
	WriteEnvironments(ctx context.Context, id string, req service.WriteEnvironmentsRequest) error
}

type EnvironmentHandler struct {
	apitesterv1.UnimplementedEnvironmentServiceServer
	usecase EnvironmentUsecase
	logger  logger.Logger
}

func NewEnvironmentHandler(lg logger.Logger, database *bbolt.DB) *EnvironmentHandler {
	return &EnvironmentHandler{
		usecase: service.NewUsecase(lg, database),
		logger:  lg,
	}
}

func (h *EnvironmentHandler) ReadEnvironments(ctx context.Context, req *apitesterv1.ReadEnvironmentsRequest) (*apitesterv1.ReadEnvironmentsResponse, error) {
	res, err := h.usecase.ReadEnvironments(ctx, req.GetCollectionId())
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.ReadEnvironmentsResponse{
		Environments: sliceMap(res.Environments, func(e service.EnvironmentEntry) *apitesterv1.EnvironmentEntry {
			return &apitesterv1.EnvironmentEntry{
				Name:      e.Name,
				Variables: maps.Clone(e.Variables),
			}
		}),
	}, nil
}

func (h *EnvironmentHandler) WriteEnvironments(ctx context.Context, req *apitesterv1.WriteEnvironmentsRequest) (*apitesterv1.WriteEnvironmentsResponse, error) {
	entries := sliceMap(req.GetEnvironments(), func(e *apitesterv1.EnvironmentEntry) service.EnvironmentEntry {
		vars := maps.Clone(e.GetVariables())
		if vars == nil {
			vars = map[string]string{}
		}
		return service.EnvironmentEntry{
			Name:      e.GetName(),
			Variables: vars,
		}
	})
	if err := h.usecase.WriteEnvironments(ctx, req.GetCollectionId(), service.WriteEnvironmentsRequest{
		Environments: entries,
	}); err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.WriteEnvironmentsResponse{Message: "Environments written successfully"}, nil
}

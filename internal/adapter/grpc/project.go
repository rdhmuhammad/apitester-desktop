package grpcadapter

import (
	"context"

	apitesterv1 "github.com/rdhmuhammad/apitester/internal/adapter/grpc/gen/apitester/v1"
	service "github.com/rdhmuhammad/apitester/internal/service/project"
	"github.com/rdhmuhammad/apitester/pkg/logger"
	"go.etcd.io/bbolt"
)

type ProjectUsecase interface {
	ListProjects(ctx context.Context) ([]service.ProjectResponse, error)
	OpenProject(ctx context.Context, req service.OpenProjectRequest) (service.ProjectResponse, error)
	SelectProject(ctx context.Context, id string) (service.ProjectResponse, error)
	UpdateProjectByID(ctx context.Context, id string, req service.UpdateProjectRequest) (service.ProjectResponse, error)
	DeleteProject(ctx context.Context, id string) error
}

type ProjectHandler struct {
	apitesterv1.UnimplementedProjectServiceServer
	usecase ProjectUsecase
	logger  logger.Logger
}

func NewProjectHandler(lg logger.Logger, database *bbolt.DB) *ProjectHandler {
	return &ProjectHandler{
		usecase: service.NewUsecase(lg, database),
		logger:  lg,
	}
}

func (h *ProjectHandler) ListProjects(ctx context.Context, _ *apitesterv1.ListProjectsRequest) (*apitesterv1.ListProjectsResponse, error) {
	res, err := h.usecase.ListProjects(ctx)
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.ListProjectsResponse{
		Projects: sliceMap(res, projectRespToProto),
	}, nil
}

func (h *ProjectHandler) OpenProject(ctx context.Context, req *apitesterv1.OpenProjectRequest) (*apitesterv1.OpenProjectResponse, error) {
	res, err := h.usecase.OpenProject(ctx, service.OpenProjectRequest{
		Name: req.GetName(),
		Path: req.GetPath(),
	})
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.OpenProjectResponse{Project: projectRespToProto(res)}, nil
}

func (h *ProjectHandler) SelectProject(ctx context.Context, req *apitesterv1.SelectProjectRequest) (*apitesterv1.SelectProjectResponse, error) {
	res, err := h.usecase.SelectProject(ctx, req.GetId())
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.SelectProjectResponse{Project: projectRespToProto(res)}, nil
}

func (h *ProjectHandler) UpdateProject(ctx context.Context, req *apitesterv1.UpdateProjectRequest) (*apitesterv1.UpdateProjectResponse, error) {
	res, err := h.usecase.UpdateProjectByID(ctx, req.GetId(), service.UpdateProjectRequest{
		Name: req.GetName(),
		Path: req.GetPath(),
	})
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.UpdateProjectResponse{Project: projectRespToProto(res)}, nil
}

func (h *ProjectHandler) DeleteProject(ctx context.Context, req *apitesterv1.DeleteProjectRequest) (*apitesterv1.DeleteProjectResponse, error) {
	if err := h.usecase.DeleteProject(ctx, req.GetId()); err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.DeleteProjectResponse{Message: "Project deleted"}, nil
}

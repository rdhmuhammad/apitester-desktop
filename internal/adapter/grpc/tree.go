package grpcadapter

import (
	"context"

	apitesterv1 "github.com/rdhmuhammad/apitester/internal/adapter/grpc/gen/apitester/v1"
	"github.com/rdhmuhammad/apitester/internal/service/tree"
	"github.com/rdhmuhammad/apitester/pkg/logger"
	"go.etcd.io/bbolt"
)

type TreeUsecase interface {
	GetRequestTree(ctx context.Context) ([]tree.RequestTree, error)
	GetTestSuiteTree(ctx context.Context, collectionID string) ([]tree.RequestTree, error)
}

type TreeHandler struct {
	apitesterv1.UnimplementedTreeServiceServer
	usecase TreeUsecase
	logger  logger.Logger
}

func NewTreeHandler(lg logger.Logger, database *bbolt.DB) *TreeHandler {
	return &TreeHandler{
		usecase: tree.NewUsecase(lg, database),
		logger:  lg,
	}
}

func (h *TreeHandler) GetRequestTree(ctx context.Context, _ *apitesterv1.GetRequestTreeRequest) (*apitesterv1.GetRequestTreeResponse, error) {
	res, err := h.usecase.GetRequestTree(ctx)
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.GetRequestTreeResponse{
		Items: sliceMap(res, requestTreeToProto),
	}, nil
}

func (h *TreeHandler) GetTestSuiteTree(ctx context.Context, req *apitesterv1.GetTestSuiteTreeRequest) (*apitesterv1.GetTestSuiteTreeResponse, error) {
	res, err := h.usecase.GetTestSuiteTree(ctx, req.GetCollectionId())
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.GetTestSuiteTreeResponse{
		Items: sliceMap(res, requestTreeToProto),
	}, nil
}

func requestTreeToProto(n tree.RequestTree) *apitesterv1.RequestTree {
	return &apitesterv1.RequestTree{
		Id:       n.ID,
		Name:     n.Name,
		Item:     sliceMap(n.Item, requestTreeToProto),
		IsActive: n.IsActive,
		Method:   n.Method,
		Type:     n.Type,
		Category: n.Category,
		BodyMode: n.BodyMode,
	}
}

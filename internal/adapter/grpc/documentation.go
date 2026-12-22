package grpcadapter

import (
	"context"

	apitesterv1 "github.com/rdhmuhammad/apitester/internal/adapter/grpc/gen/apitester/v1"
	service "github.com/rdhmuhammad/apitester/internal/service/documentation"
	"github.com/rdhmuhammad/apitester/pkg/logger"
	"go.etcd.io/bbolt"
	"google.golang.org/grpc"
)

type DocumentationUsecase interface {
	GetTree(ctx context.Context) ([]service.DocumentTree, error)
	CreateDocument(ctx context.Context, req service.CreateDocumentRequest) (service.DocumentResponse, error)
	CreateFolder(ctx context.Context, req service.CreateFolderRequest) (service.DocumentTree, error)
	GetContent(ctx context.Context, id string) (service.DocumentResponse, error)
	RenameDocument(ctx context.Context, req service.RenameDocumentRequest) (service.DocumentResponse, error)
	MoveDocument(ctx context.Context, req service.MoveDocumentRequest) (service.DocumentResponse, error)
	DeleteItem(ctx context.Context, id string) error
	EditContent(ctx context.Context, req service.EditDocumentContentRequest) (service.DocumentResponse, error)
}

type DocumentationHandler struct {
	apitesterv1.UnimplementedDocumentationServiceServer
	usecase DocumentationUsecase
	hub     *RefreshHub[*apitesterv1.WatchDocumentationRefreshResponse]
	logger  logger.Logger
}

func NewDocumentationHandler(lg logger.Logger, database *bbolt.DB) *DocumentationHandler {
	uc := service.NewUsecase(lg, database)
	hub := NewRefreshHub[*apitesterv1.WatchDocumentationRefreshResponse]()
	uc.SetOnRefresh(func(refresh bool) {
		hub.Publish(&apitesterv1.WatchDocumentationRefreshResponse{Refresh: refresh})
	})
	return &DocumentationHandler{
		usecase: uc,
		hub:     hub,
		logger:  lg,
	}
}

func (h *DocumentationHandler) GetDocumentTree(ctx context.Context, _ *apitesterv1.GetDocumentTreeRequest) (*apitesterv1.GetDocumentTreeResponse, error) {
	items, err := h.usecase.GetTree(ctx)
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.GetDocumentTreeResponse{
		Items: sliceMap(items, documentTreeToProto),
	}, nil
}

func (h *DocumentationHandler) GetDocumentContent(ctx context.Context, req *apitesterv1.GetDocumentContentRequest) (*apitesterv1.GetDocumentContentResponse, error) {
	doc, err := h.usecase.GetContent(ctx, req.GetId())
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.GetDocumentContentResponse{Document: documentResponseToProto(doc)}, nil
}

func (h *DocumentationHandler) CreateDocument(ctx context.Context, req *apitesterv1.CreateDocumentRequest) (*apitesterv1.CreateDocumentResponse, error) {
	doc, err := h.usecase.CreateDocument(ctx, service.CreateDocumentRequest{
		Name:     req.GetName(),
		ParentID: req.GetParentId(),
	})
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.CreateDocumentResponse{Document: documentResponseToProto(doc)}, nil
}

func (h *DocumentationHandler) CreateDocumentFolder(ctx context.Context, req *apitesterv1.CreateDocumentFolderRequest) (*apitesterv1.CreateDocumentFolderResponse, error) {
	folder, err := h.usecase.CreateFolder(ctx, service.CreateFolderRequest{
		ParentID: req.GetParentId(),
		Name:     req.GetName(),
	})
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.CreateDocumentFolderResponse{Folder: documentTreeToProto(folder)}, nil
}

func (h *DocumentationHandler) RenameDocument(ctx context.Context, req *apitesterv1.RenameDocumentRequest) (*apitesterv1.RenameDocumentResponse, error) {
	doc, err := h.usecase.RenameDocument(ctx, service.RenameDocumentRequest{
		ID:   req.GetId(),
		Name: req.GetName(),
	})
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.RenameDocumentResponse{Document: documentResponseToProto(doc)}, nil
}

func (h *DocumentationHandler) MoveDocument(ctx context.Context, req *apitesterv1.MoveDocumentRequest) (*apitesterv1.MoveDocumentResponse, error) {
	doc, err := h.usecase.MoveDocument(ctx, service.MoveDocumentRequest{
		ID:             req.GetId(),
		TargetFolderID: req.GetTargetFolderId(),
	})
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.MoveDocumentResponse{Document: documentResponseToProto(doc)}, nil
}

func (h *DocumentationHandler) DeleteDocumentItem(ctx context.Context, req *apitesterv1.DeleteDocumentItemRequest) (*apitesterv1.DeleteDocumentItemResponse, error) {
	if err := h.usecase.DeleteItem(ctx, req.GetId()); err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.DeleteDocumentItemResponse{Message: "Item deleted"}, nil
}

func (h *DocumentationHandler) EditDocumentContent(ctx context.Context, req *apitesterv1.EditDocumentContentRequest) (*apitesterv1.EditDocumentContentResponse, error) {
	doc, err := h.usecase.EditContent(ctx, service.EditDocumentContentRequest{
		ID:       req.GetId(),
		Content:  req.GetContent(),
		StartPos: int(req.GetStartPos()),
		Length:   int(req.GetLength()),
	})
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.EditDocumentContentResponse{Document: documentResponseToProto(doc)}, nil
}

func (h *DocumentationHandler) WatchDocumentationRefresh(
	_ *apitesterv1.WatchDocumentationRefreshRequest,
	stream grpc.ServerStreamingServer[apitesterv1.WatchDocumentationRefreshResponse],
) error {
	ch, cleanup := h.hub.Subscribe(stream.Context())
	defer cleanup()
	for ev := range ch {
		if err := stream.Send(ev); err != nil {
			return err
		}
	}
	return nil
}

func documentTreeToProto(t service.DocumentTree) *apitesterv1.DocumentTree {
	return &apitesterv1.DocumentTree{
		Id:       t.ID,
		Name:     t.Name,
		Path:     t.Path,
		Category: t.Category,
		IsActive: t.IsActive,
		Show:     t.Show,
		Item:     sliceMap(t.Item, documentTreeToProto),
	}
}

func documentResponseToProto(d service.DocumentResponse) *apitesterv1.DocumentResponse {
	return &apitesterv1.DocumentResponse{
		Id:      d.ID,
		Name:    d.Name,
		Path:    d.Path,
		Content: d.Content,
		Version: d.Version,
	}
}

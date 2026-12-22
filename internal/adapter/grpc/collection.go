package grpcadapter

import (
	"context"

	apitesterv1 "github.com/rdhmuhammad/apitester/internal/adapter/grpc/gen/apitester/v1"
	"github.com/rdhmuhammad/apitester/internal/domain"
	service "github.com/rdhmuhammad/apitester/internal/service/collection"
	"github.com/rdhmuhammad/apitester/pkg/logger"
	"go.etcd.io/bbolt"
	"google.golang.org/grpc"
)

type CollectionUsecase interface {
	ListCollections(ctx context.Context, rescan bool) ([]domain.Collection, error)
	CreateCollection(ctx context.Context, req service.CreateCollectionRequest) (domain.Collection, error)
	UpdateCollectionByID(ctx context.Context, id string, req service.UpdateCollectionRequest) (domain.Collection, error)
	DeleteCollection(ctx context.Context, id string) error
	SelectCollection(ctx context.Context, id string) (domain.Collection, error)
	GetActiveCollection(ctx context.Context) (service.ActiveCollectionResponse, error)
	GetVariables(ctx context.Context) ([]service.CollectionVar, error)
	SearchVariables(ctx context.Context, key string) ([]service.VariableSearchDTO, error)
	ResolveVariable(ctx context.Context, key string) (string, error)
	GetPreScript(ctx context.Context) (string, error)
	UpdatePreScript(ctx context.Context, req service.UpdatePreScriptRequest) (service.UpdatePreScriptResponse, error)
	CreateVariable(ctx context.Context, req service.CreateVariableRequest) (service.CreateVariableResponse, error)
	UpdateVariable(ctx context.Context, id string, req service.UpdateVariableRequest) (service.CreateVariableResponse, error)
	DeleteVariable(ctx context.Context, id string) (service.CreateVariableResponse, error)
	GetAuth(ctx context.Context) (*service.CollectionAuth, error)
	UpdateAuth(ctx context.Context, req service.UpdateCollectionAuthRequest) (*service.CollectionAuth, error)
	SelectBaseURL(ctx context.Context, req service.SelectBaseURLRequest) (service.SelectBaseURLResponse, error)
}

type CollectionWatcherUsecase interface {
	Start(ctx context.Context) (service.WatchStatus, error)
	Stop(ctx context.Context) error
}

type CollectionHandler struct {
	apitesterv1.UnimplementedCollectionServiceServer
	usecase CollectionUsecase
	watcher CollectionWatcherUsecase
	hub     *RefreshHub[*apitesterv1.WatchCollectionRefreshResponse]
	logger  logger.Logger
}

func NewCollectionHandler(lg logger.Logger, database *bbolt.DB) *CollectionHandler {
	uc := service.NewUsecase(lg, database)
	hub := NewRefreshHub[*apitesterv1.WatchCollectionRefreshResponse]()
	uc.SetOnRefresh(func(refresh bool) {
		hub.Publish(&apitesterv1.WatchCollectionRefreshResponse{Refresh: refresh})
	})
	service.SetOnListChange(func(ev service.ListChangeEvent) {
		hub.Publish(&apitesterv1.WatchCollectionRefreshResponse{
			Refresh:         true,
			Scope:           "list",
			SelectedChanged: ev.SelectedChanged,
		})
	})
	return &CollectionHandler{
		usecase: uc,
		watcher: service.NewTreeSync(lg, database),
		hub:     hub,
		logger:  lg,
	}
}

func (h *CollectionHandler) ListCollections(ctx context.Context, req *apitesterv1.ListCollectionsRequest) (*apitesterv1.ListCollectionsResponse, error) {
	res, err := h.usecase.ListCollections(ctx, req.GetRescan())
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.ListCollectionsResponse{
		Collections: sliceMap(res, collectionDomainToProto),
	}, nil
}

func (h *CollectionHandler) StartWatching(ctx context.Context, _ *apitesterv1.StartWatchingRequest) (*apitesterv1.StartWatchingResponse, error) {
	res, err := h.watcher.Start(ctx)
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.StartWatchingResponse{
		Status: &apitesterv1.WatchStatus{Watching: res.Watching, ProjectId: res.ProjectID},
	}, nil
}

func (h *CollectionHandler) StopWatching(ctx context.Context, _ *apitesterv1.StopWatchingRequest) (*apitesterv1.StopWatchingResponse, error) {
	if err := h.watcher.Stop(ctx); err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.StopWatchingResponse{Message: "Collection watcher stopped"}, nil
}

func (h *CollectionHandler) GetVariables(ctx context.Context, _ *apitesterv1.GetVariablesRequest) (*apitesterv1.GetVariablesResponse, error) {
	res, err := h.usecase.GetVariables(ctx)
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.GetVariablesResponse{Variables: sliceMap(res, collectionVarToProto)}, nil
}

func (h *CollectionHandler) SearchVariables(ctx context.Context, req *apitesterv1.SearchVariablesRequest) (*apitesterv1.SearchVariablesResponse, error) {
	res, err := h.usecase.SearchVariables(ctx, req.GetKey())
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.SearchVariablesResponse{
		Variables: sliceMap(res, func(v service.VariableSearchDTO) *apitesterv1.VariableSearchItem {
			return &apitesterv1.VariableSearchItem{Key: v.Key, Type: v.Type}
		}),
	}, nil
}

func (h *CollectionHandler) ResolveVariable(ctx context.Context, req *apitesterv1.ResolveVariableRequest) (*apitesterv1.ResolveVariableResponse, error) {
	val, err := h.usecase.ResolveVariable(ctx, req.GetKey())
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.ResolveVariableResponse{Value: val}, nil
}

func (h *CollectionHandler) GetPreScript(ctx context.Context, _ *apitesterv1.GetPreScriptRequest) (*apitesterv1.GetPreScriptResponse, error) {
	script, err := h.usecase.GetPreScript(ctx)
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.GetPreScriptResponse{Script: script}, nil
}

func (h *CollectionHandler) UpdatePreScript(ctx context.Context, req *apitesterv1.UpdatePreScriptRequest) (*apitesterv1.UpdatePreScriptResponse, error) {
	res, err := h.usecase.UpdatePreScript(ctx, service.UpdatePreScriptRequest{
		Exec: append([]string{}, req.GetExec()...),
		Type: req.GetType(),
	})
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.UpdatePreScriptResponse{Script: res.Script, Version: res.Version}, nil
}

func (h *CollectionHandler) GetCollectionAuth(ctx context.Context, _ *apitesterv1.GetCollectionAuthRequest) (*apitesterv1.GetCollectionAuthResponse, error) {
	auth, err := h.usecase.GetAuth(ctx)
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.GetCollectionAuthResponse{Auth: collectionAuthToProto(auth)}, nil
}

func (h *CollectionHandler) UpdateCollectionAuth(ctx context.Context, req *apitesterv1.UpdateCollectionAuthRequest) (*apitesterv1.UpdateCollectionAuthResponse, error) {
	auth, err := h.usecase.UpdateAuth(ctx, service.UpdateCollectionAuthRequest{
		Type:   req.GetType(),
		Bearer: sliceMap(req.GetBearer(), protoToProperty),
	})
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.UpdateCollectionAuthResponse{Auth: collectionAuthToProto(auth)}, nil
}

func (h *CollectionHandler) CreateCollection(ctx context.Context, req *apitesterv1.CreateCollectionRequest) (*apitesterv1.CreateCollectionResponse, error) {
	col, err := h.usecase.CreateCollection(ctx, service.CreateCollectionRequest{
		ProjectID: req.GetProjectId(),
		Name:      req.GetName(),
		Path:      req.GetPath(),
	})
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.CreateCollectionResponse{Collection: collectionDomainToProto(col)}, nil
}

func (h *CollectionHandler) UpdateCollection(ctx context.Context, req *apitesterv1.UpdateCollectionRequest) (*apitesterv1.UpdateCollectionResponse, error) {
	col, err := h.usecase.UpdateCollectionByID(ctx, req.GetId(), service.UpdateCollectionRequest{
		Name: req.GetName(),
		Path: req.GetPath(),
	})
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.UpdateCollectionResponse{Collection: collectionDomainToProto(col)}, nil
}

func (h *CollectionHandler) DeleteCollection(ctx context.Context, req *apitesterv1.DeleteCollectionRequest) (*apitesterv1.DeleteCollectionResponse, error) {
	if err := h.usecase.DeleteCollection(ctx, req.GetId()); err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.DeleteCollectionResponse{Message: "Collection deleted"}, nil
}

func (h *CollectionHandler) SelectCollection(ctx context.Context, req *apitesterv1.SelectCollectionRequest) (*apitesterv1.SelectCollectionResponse, error) {
	col, err := h.usecase.SelectCollection(ctx, req.GetId())
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.SelectCollectionResponse{Collection: collectionDomainToProto(col)}, nil
}

func (h *CollectionHandler) GetActiveCollection(ctx context.Context, _ *apitesterv1.GetActiveCollectionRequest) (*apitesterv1.GetActiveCollectionResponse, error) {
	col, err := h.usecase.GetActiveCollection(ctx)
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.GetActiveCollectionResponse{Collection: activeCollectionToProto(col)}, nil
}

func (h *CollectionHandler) CreateVariable(ctx context.Context, req *apitesterv1.CreateVariableRequest) (*apitesterv1.CreateVariableResponse, error) {
	res, err := h.usecase.CreateVariable(ctx, service.CreateVariableRequest{
		Key:      req.GetKey(),
		Value:    req.GetValue(),
		Category: req.GetCategory(),
	})
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.CreateVariableResponse{
		Variable: collectionVarToProto(res.Variable),
		Version:  res.Version,
	}, nil
}

func (h *CollectionHandler) UpdateVariable(ctx context.Context, req *apitesterv1.UpdateVariableRequest) (*apitesterv1.UpdateVariableResponse, error) {
	res, err := h.usecase.UpdateVariable(ctx, req.GetId(), service.UpdateVariableRequest{
		Key:   req.GetKey(),
		Value: req.GetValue(),
		Type:  req.GetType(),
	})
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.UpdateVariableResponse{
		Variable: collectionVarToProto(res.Variable),
		Version:  res.Version,
	}, nil
}

func (h *CollectionHandler) DeleteVariable(ctx context.Context, req *apitesterv1.DeleteVariableRequest) (*apitesterv1.DeleteVariableResponse, error) {
	res, err := h.usecase.DeleteVariable(ctx, req.GetId())
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.DeleteVariableResponse{
		Variable: collectionVarToProto(res.Variable),
		Version:  res.Version,
	}, nil
}

func (h *CollectionHandler) SelectBaseURL(ctx context.Context, req *apitesterv1.SelectBaseURLRequest) (*apitesterv1.SelectBaseURLResponse, error) {
	res, err := h.usecase.SelectBaseURL(ctx, service.SelectBaseURLRequest{
		ID:    req.GetId(),
		Key:   req.GetKey(),
		Value: req.GetValue(),
	})
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.SelectBaseURLResponse{
		Variable: collectionVarToProto(res.Variable),
		Version:  res.Version,
	}, nil
}

func (h *CollectionHandler) WatchCollectionRefresh(
	_ *apitesterv1.WatchCollectionRefreshRequest,
	stream grpc.ServerStreamingServer[apitesterv1.WatchCollectionRefreshResponse],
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

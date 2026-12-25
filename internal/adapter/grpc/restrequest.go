package grpcadapter

import (
	"context"
	"strings"

	apitesterv1 "github.com/rdhmuhammad/apitester/internal/adapter/grpc/gen/apitester/v1"
	"github.com/rdhmuhammad/apitester/internal/domain"
	"github.com/rdhmuhammad/apitester/internal/mockdata"
	collectionSvc "github.com/rdhmuhammad/apitester/internal/service/collection"
	service "github.com/rdhmuhammad/apitester/internal/service/restrequest"
	"github.com/rdhmuhammad/apitester/pkg/db"
	"github.com/rdhmuhammad/apitester/pkg/elog"
	"github.com/rdhmuhammad/apitester/pkg/logger"
	"github.com/rdhmuhammad/apitester/shared/base"
	"go.etcd.io/bbolt"
)

type RestRequestUsecase interface {
	CreateRequest(ctx context.Context, collectionID string, opts ...service.CreateRequestPayload) (service.RequestResponse, error)
	CreateFolder(ctx context.Context, collectionID string, req service.CreateFolderPayload) (service.FolderResponse, error)
	RenameItem(ctx context.Context, collectionID, itemID string, req service.UpdateNameRequest) (service.FolderResponse, error)
	Get(ctx context.Context, collectionID, requestID string) (service.RequestResponse, error)
	UpdateSocketRequest(ctx context.Context, collectionID, requestID string, req service.UpdateSocketRequestPayload) (service.RequestResponse, error)
	Delete(ctx context.Context, collectionID, requestID string) (service.RequestResponse, error)
	UpdateTree(ctx context.Context, collectionID string, req []service.UpdateTreeItem) (service.UpdateTreeResponse, error)
	UpdateURL(ctx context.Context, collectionID, requestID string, req service.UpdateURLRequest) (service.RequestResponse, error)
	EditPathVariable(ctx context.Context, collectionID, requestID string, req service.EditPathVariableRequest) (service.RequestResponse, error)
	UpdateHeaders(ctx context.Context, collectionID, requestID string, req service.UpdateHeadersRequest) (service.RequestResponse, error)
	UpdateAuth(ctx context.Context, collectionID, requestID string, req service.UpdateAuthRequest) (service.RequestResponse, error)
	UpdateMethod(ctx context.Context, collectionID, requestID string, req service.UpdateMethodRequest) (service.RequestResponse, error)
	UpdateName(ctx context.Context, collectionID, requestID string, req service.UpdateNameRequest) (service.RequestResponse, error)
	UpdateQuery(ctx context.Context, collectionID, requestID string, req service.UpdateQueryRequest) (service.RequestResponse, error)
	UpdateJSONBody(ctx context.Context, collectionID, requestID string, req service.UpdateJSONBodyRequest) (service.RequestResponse, error)
	UpdateFormDataBody(ctx context.Context, collectionID, requestID string, req service.UpdateFormDataBodyRequest) (service.RequestResponse, error)
	UpdateGraphQLBody(ctx context.Context, collectionID, requestID string, req service.UpdateGraphQLBodyRequest) (service.RequestResponse, error)
	UpdatePostRequestScript(ctx context.Context, collectionID, requestID string, req service.UpdatePostRequestScriptRequest) (service.RequestResponse, error)
	SaveResponse(ctx context.Context, collectionID, requestID string, req service.SaveResponseRequest) (service.RequestResponse, error)
	SavePostRequestScript(ctx context.Context, collectionID, requestID string, req service.SavePostRequestScriptRequest) (service.RequestResponse, error)
}

type RestRequestHandler struct {
	apitesterv1.UnimplementedRestRequestServiceServer
	usecase        RestRequestUsecase
	collectionRepo db.RepositoryInterface[domain.Collection]
	logger         logger.Logger
}

func NewRestRequestHandler(lg logger.Logger, database *bbolt.DB) *RestRequestHandler {
	colRepo, err := db.NewRepository[domain.Collection](database)
	if err != nil {
		elog.Panicf(elog.EIDGenericError, "failed to initialize collection repo for restrequest gRPC: %v", err)
	}
	return &RestRequestHandler{
		usecase:        service.NewUsecase(lg, database),
		collectionRepo: colRepo,
		logger:         lg,
	}
}

func (h *RestRequestHandler) resolveCollectionID(ctx context.Context, raw string) string {
	if trimmed := strings.TrimSpace(raw); trimmed != "" {
		return trimmed
	}
	if h.collectionRepo != nil {
		if selected := base.FindSelectedCollection(ctx, h.collectionRepo); selected != nil {
			return selected.ID
		}
	}
	return ""
}

func (h *RestRequestHandler) toRestProto(res service.RequestResponse, err error) (*apitesterv1.RequestResponse, error) {
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	pb, convErr := restRequestResponseToProto(res)
	if convErr != nil {
		return nil, mapError(h.logger, convErr)
	}
	return pb, nil
}

func (h *RestRequestHandler) GetMockData(_ context.Context, req *apitesterv1.GetMockDataRequest) (*apitesterv1.GetMockDataResponse, error) {
	val, err := anyToProtoValue(mockdata.GenerateMockData(req.GetKey()))
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.GetMockDataResponse{Value: val}, nil
}

func (h *RestRequestHandler) CreateRestRequest(ctx context.Context, req *apitesterv1.CreateRestRequestRequest) (*apitesterv1.CreateRestRequestResponse, error) {
	res, err := h.usecase.CreateRequest(ctx, h.resolveCollectionID(ctx, req.GetCollectionId()), service.CreateRequestPayload{
		Name:     req.GetName(),
		ParentID: req.GetParentId(),
		Type:     req.GetType(),
	})
	pb, mapErrRes := h.toRestProto(res, err)
	if mapErrRes != nil {
		return nil, mapErrRes
	}
	return &apitesterv1.CreateRestRequestResponse{Request: pb}, nil
}

func (h *RestRequestHandler) CreateRestFolder(ctx context.Context, req *apitesterv1.CreateRestFolderRequest) (*apitesterv1.CreateRestFolderResponse, error) {
	res, err := h.usecase.CreateFolder(ctx, h.resolveCollectionID(ctx, req.GetCollectionId()), service.CreateFolderPayload{
		Name:     req.GetName(),
		ParentID: req.GetParentId(),
	})
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.CreateRestFolderResponse{
		Folder: &apitesterv1.FolderResponse{Id: res.ID, Name: res.Name, Version: res.Version},
	}, nil
}

func (h *RestRequestHandler) RenameTreeItem(ctx context.Context, req *apitesterv1.RenameTreeItemRequest) (*apitesterv1.RenameTreeItemResponse, error) {
	res, err := h.usecase.RenameItem(ctx, h.resolveCollectionID(ctx, req.GetCollectionId()), req.GetItemId(), service.UpdateNameRequest{
		Name: req.GetName(),
	})
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.RenameTreeItemResponse{
		Folder: &apitesterv1.FolderResponse{Id: res.ID, Name: res.Name, Version: res.Version},
	}, nil
}

func (h *RestRequestHandler) GetRestRequest(ctx context.Context, req *apitesterv1.GetRestRequestRequest) (*apitesterv1.GetRestRequestResponse, error) {
	res, err := h.usecase.Get(ctx, h.resolveCollectionID(ctx, req.GetCollectionId()), req.GetRequestId())
	pb, mapErrRes := h.toRestProto(res, err)
	if mapErrRes != nil {
		return nil, mapErrRes
	}
	return &apitesterv1.GetRestRequestResponse{Request: pb}, nil
}

func (h *RestRequestHandler) UpdateSocketRequest(ctx context.Context, req *apitesterv1.UpdateSocketRequestRequest) (*apitesterv1.UpdateSocketRequestResponse, error) {
	res, err := h.usecase.UpdateSocketRequest(ctx, h.resolveCollectionID(ctx, req.GetCollectionId()), req.GetRequestId(), service.UpdateSocketRequestPayload{
		URL:       protoToRequestURL(req.GetUrl()),
		Headers:   sliceMap(req.GetHeaders(), protoToHeader),
		Messages:  sliceMap(req.GetMessages(), protoToSocketMessage),
		Listeners: sliceMap(req.GetListeners(), protoToSocketListener),
	})
	pb, mapErrRes := h.toRestProto(res, err)
	if mapErrRes != nil {
		return nil, mapErrRes
	}
	return &apitesterv1.UpdateSocketRequestResponse{Request: pb}, nil
}

func (h *RestRequestHandler) DeleteRestRequest(ctx context.Context, req *apitesterv1.DeleteRestRequestRequest) (*apitesterv1.DeleteRestRequestResponse, error) {
	res, err := h.usecase.Delete(ctx, h.resolveCollectionID(ctx, req.GetCollectionId()), req.GetRequestId())
	pb, mapErrRes := h.toRestProto(res, err)
	if mapErrRes != nil {
		return nil, mapErrRes
	}
	return &apitesterv1.DeleteRestRequestResponse{Request: pb}, nil
}

func (h *RestRequestHandler) UpdateRequestTree(ctx context.Context, req *apitesterv1.UpdateRequestTreeRequest) (*apitesterv1.UpdateRequestTreeResponse, error) {
	res, err := h.usecase.UpdateTree(ctx, h.resolveCollectionID(ctx, req.GetCollectionId()), protoToUpdateTreeItems(req.GetItem()))
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	items, convErr := sliceMapErr(res.Item, collectionItemToProto)
	if convErr != nil {
		return nil, mapError(h.logger, convErr)
	}
	return &apitesterv1.UpdateRequestTreeResponse{Item: items, Version: res.Version}, nil
}

func (h *RestRequestHandler) UpdateMethod(ctx context.Context, req *apitesterv1.UpdateMethodRequest) (*apitesterv1.UpdateMethodResponse, error) {
	res, err := h.usecase.UpdateMethod(ctx, h.resolveCollectionID(ctx, req.GetCollectionId()), req.GetRequestId(), service.UpdateMethodRequest{Method: req.GetMethod()})
	pb, mapErrRes := h.toRestProto(res, err)
	if mapErrRes != nil {
		return nil, mapErrRes
	}
	return &apitesterv1.UpdateMethodResponse{Request: pb}, nil
}

func (h *RestRequestHandler) UpdateName(ctx context.Context, req *apitesterv1.UpdateNameRequest) (*apitesterv1.UpdateNameResponse, error) {
	res, err := h.usecase.UpdateName(ctx, h.resolveCollectionID(ctx, req.GetCollectionId()), req.GetRequestId(), service.UpdateNameRequest{Name: req.GetName()})
	pb, mapErrRes := h.toRestProto(res, err)
	if mapErrRes != nil {
		return nil, mapErrRes
	}
	return &apitesterv1.UpdateNameResponse{Request: pb}, nil
}

func (h *RestRequestHandler) UpdateURL(ctx context.Context, req *apitesterv1.UpdateURLRequest) (*apitesterv1.UpdateURLResponse, error) {
	res, err := h.usecase.UpdateURL(ctx, h.resolveCollectionID(ctx, req.GetCollectionId()), req.GetRequestId(), service.UpdateURLRequest{URL: protoToRequestURL(req.GetUrl())})
	pb, mapErrRes := h.toRestProto(res, err)
	if mapErrRes != nil {
		return nil, mapErrRes
	}
	return &apitesterv1.UpdateURLResponse{Request: pb}, nil
}

func (h *RestRequestHandler) EditPathVariable(ctx context.Context, req *apitesterv1.EditPathVariableRequest) (*apitesterv1.EditPathVariableResponse, error) {
	res, err := h.usecase.EditPathVariable(ctx, h.resolveCollectionID(ctx, req.GetCollectionId()), req.GetRequestId(), service.EditPathVariableRequest{Key: req.GetKey(), Value: req.GetValue()})
	pb, mapErrRes := h.toRestProto(res, err)
	if mapErrRes != nil {
		return nil, mapErrRes
	}
	return &apitesterv1.EditPathVariableResponse{Request: pb}, nil
}

func (h *RestRequestHandler) UpdateHeaders(ctx context.Context, req *apitesterv1.UpdateHeadersRequest) (*apitesterv1.UpdateHeadersResponse, error) {
	res, err := h.usecase.UpdateHeaders(ctx, h.resolveCollectionID(ctx, req.GetCollectionId()), req.GetRequestId(), service.UpdateHeadersRequest{Headers: sliceMap(req.GetHeaders(), protoToHeader)})
	pb, mapErrRes := h.toRestProto(res, err)
	if mapErrRes != nil {
		return nil, mapErrRes
	}
	return &apitesterv1.UpdateHeadersResponse{Request: pb}, nil
}

func (h *RestRequestHandler) UpdateRequestAuth(ctx context.Context, req *apitesterv1.UpdateRequestAuthRequest) (*apitesterv1.UpdateRequestAuthResponse, error) {
	res, err := h.usecase.UpdateAuth(ctx, h.resolveCollectionID(ctx, req.GetCollectionId()), req.GetRequestId(), service.UpdateAuthRequest{
		Type:       req.GetType(),
		Bearer:     sliceMap(req.GetBearer(), protoToProperty),
		AuthSource: req.GetAuthSource(),
	})
	pb, mapErrRes := h.toRestProto(res, err)
	if mapErrRes != nil {
		return nil, mapErrRes
	}
	return &apitesterv1.UpdateRequestAuthResponse{Request: pb}, nil
}

func (h *RestRequestHandler) UpdateQuery(ctx context.Context, req *apitesterv1.UpdateQueryRequest) (*apitesterv1.UpdateQueryResponse, error) {
	res, err := h.usecase.UpdateQuery(ctx, h.resolveCollectionID(ctx, req.GetCollectionId()), req.GetRequestId(), service.UpdateQueryRequest{Query: sliceMap(req.GetQuery(), protoToProperty)})
	pb, mapErrRes := h.toRestProto(res, err)
	if mapErrRes != nil {
		return nil, mapErrRes
	}
	return &apitesterv1.UpdateQueryResponse{Request: pb}, nil
}

func (h *RestRequestHandler) UpdateJSONBody(ctx context.Context, req *apitesterv1.UpdateJSONBodyRequest) (*apitesterv1.UpdateJSONBodyResponse, error) {
	res, err := h.usecase.UpdateJSONBody(ctx, h.resolveCollectionID(ctx, req.GetCollectionId()), req.GetRequestId(), service.UpdateJSONBodyRequest{Raw: req.GetRaw()})
	pb, mapErrRes := h.toRestProto(res, err)
	if mapErrRes != nil {
		return nil, mapErrRes
	}
	return &apitesterv1.UpdateJSONBodyResponse{Request: pb}, nil
}

func (h *RestRequestHandler) UpdateFormDataBody(ctx context.Context, req *apitesterv1.UpdateFormDataBodyRequest) (*apitesterv1.UpdateFormDataBodyResponse, error) {
	res, err := h.usecase.UpdateFormDataBody(ctx, h.resolveCollectionID(ctx, req.GetCollectionId()), req.GetRequestId(), service.UpdateFormDataBodyRequest{FormData: sliceMap(req.GetFormdata(), protoToProperty)})
	pb, mapErrRes := h.toRestProto(res, err)
	if mapErrRes != nil {
		return nil, mapErrRes
	}
	return &apitesterv1.UpdateFormDataBodyResponse{Request: pb}, nil
}

func (h *RestRequestHandler) UpdateGraphQLBody(ctx context.Context, req *apitesterv1.UpdateGraphQLBodyRequest) (*apitesterv1.UpdateGraphQLBodyResponse, error) {
	res, err := h.usecase.UpdateGraphQLBody(ctx, h.resolveCollectionID(ctx, req.GetCollectionId()), req.GetRequestId(), service.UpdateGraphQLBodyRequest{
		Query:           req.GetQuery(),
		Variables:       req.GetVariables(),
		OperationName:   req.OperationName,
		SubscriptionURL: req.SubscriptionUrl,
	})
	pb, mapErrRes := h.toRestProto(res, err)
	if mapErrRes != nil {
		return nil, mapErrRes
	}
	return &apitesterv1.UpdateGraphQLBodyResponse{Request: pb}, nil
}

func (h *RestRequestHandler) UpdatePostRequestScript(ctx context.Context, req *apitesterv1.UpdatePostRequestScriptRequest) (*apitesterv1.UpdatePostRequestScriptResponse, error) {
	res, err := h.usecase.UpdatePostRequestScript(ctx, h.resolveCollectionID(ctx, req.GetCollectionId()), req.GetRequestId(), service.UpdatePostRequestScriptRequest{
		Exec: append([]string{}, req.GetExec()...),
		Type: req.GetType(),
	})
	pb, mapErrRes := h.toRestProto(res, err)
	if mapErrRes != nil {
		return nil, mapErrRes
	}
	return &apitesterv1.UpdatePostRequestScriptResponse{Request: pb}, nil
}

func (h *RestRequestHandler) SaveResponse(ctx context.Context, req *apitesterv1.SaveResponseRequest) (*apitesterv1.SaveResponseResponse, error) {
	var responses []collectionSvc.CollectionResponse
	if req.GetHasResponses() || len(req.GetResponses()) > 0 {
		responses = sliceMap(req.GetResponses(), protoToCollectionResponse)
	}
	var single *collectionSvc.CollectionResponse
	if req.Response != nil {
		mapped := protoToCollectionResponse(req.Response)
		single = &mapped
	}
	res, err := h.usecase.SaveResponse(ctx, h.resolveCollectionID(ctx, req.GetCollectionId()), req.GetRequestId(), service.SaveResponseRequest{
		ID:              req.GetId(),
		Action:          req.GetAction(),
		Responses:       responses,
		Response:        single,
		Name:            req.GetName(),
		OriginalRequest: protoToRequest(req.OriginalRequest),
		Status:          req.GetStatus(),
		Code:            int(req.GetCode()),
		PreviewLanguage: req.PostmanPreviewlanguage,
		Header:          sliceMap(req.GetHeader(), protoToHeader),
		Cookie:          sliceMap(req.GetCookie(), protoToResponseCookie),
		Body:            req.GetBody(),
	})
	pb, mapErrRes := h.toRestProto(res, err)
	if mapErrRes != nil {
		return nil, mapErrRes
	}
	return &apitesterv1.SaveResponseResponse{Request: pb}, nil
}

func (h *RestRequestHandler) SavePostRequestScript(ctx context.Context, req *apitesterv1.SavePostRequestScriptRequest) (*apitesterv1.SavePostRequestScriptResponse, error) {
	res, err := h.usecase.SavePostRequestScript(ctx, h.resolveCollectionID(ctx, req.GetCollectionId()), req.GetRequestId(), service.SavePostRequestScriptRequest{
		Exec:   append([]string{}, req.GetExec()...),
		Script: req.GetScript(),
		Type:   req.GetType(),
	})
	pb, mapErrRes := h.toRestProto(res, err)
	if mapErrRes != nil {
		return nil, mapErrRes
	}
	return &apitesterv1.SavePostRequestScriptResponse{Request: pb}, nil
}

func protoToUpdateTreeItems(items []*apitesterv1.UpdateTreeItem) []service.UpdateTreeItem {
	return sliceMap(items, func(it *apitesterv1.UpdateTreeItem) service.UpdateTreeItem {
		var children []service.UpdateTreeItem
		if len(it.GetItem()) > 0 {
			children = protoToUpdateTreeItems(it.GetItem())
		}
		return service.UpdateTreeItem{ID: it.GetId(), Item: children}
	})
}

package grpcadapter

import (
	"context"
	"maps"
	"sort"

	apitesterv1 "github.com/rdhmuhammad/apitester/internal/adapter/grpc/gen/apitester/v1"
	service "github.com/rdhmuhammad/apitester/internal/service/requestruntime"
	"github.com/rdhmuhammad/apitester/internal/service/scriptruntime"
	"github.com/rdhmuhammad/apitester/pkg/logger"
)

type RuntimeUsecase interface {
	Execute(ctx context.Context, in service.ExecuteRequest) (service.ExecuteResponse, error)
	ResolveRequest(ctx context.Context, in service.ExecuteRequest) (service.ResolvedRequest, error)
	IntrospectGraphQL(ctx context.Context, in service.ExecuteRequest) (service.IntrospectResult, error)
	GetGraphQLSchema(ctx context.Context, collectionID, requestID string) (*service.GraphQLSchema, error)
	ImportGraphQLSchema(ctx context.Context, collectionID, requestID, filePath string) (service.ImportResult, error)
	ClearGraphQLSchema(ctx context.Context, collectionID, requestID string) error
}

type PreScriptRunner interface {
	RunPreRequest(ctx context.Context, in scriptruntime.PreRequestInput) (scriptruntime.PreRequestOutput, error)
}

type RuntimeHandler struct {
	apitesterv1.UnimplementedRuntimeServiceServer
	usecase  RuntimeUsecase
	scriptUC PreScriptRunner
	logger   logger.Logger
}

func NewRuntimeHandler(lg logger.Logger, uc RuntimeUsecase, scriptUC PreScriptRunner) *RuntimeHandler {
	return &RuntimeHandler{usecase: uc, scriptUC: scriptUC, logger: lg}
}

func (h *RuntimeHandler) Execute(ctx context.Context, req *apitesterv1.ExecuteRequest) (*apitesterv1.ExecuteResponse, error) {
	res, err := h.usecase.Execute(ctx, service.ExecuteRequest{
		CollectionID:       req.GetCollectionId(),
		Request:            protoToRestRequestResponse(req.GetRequest()),
		InsecureSkipVerify: req.InsecureSkipVerify,
	})
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return executeResponseToProto(res, h.logger)
}

func (h *RuntimeHandler) ResolveRequest(ctx context.Context, req *apitesterv1.ResolveRequestRequest) (*apitesterv1.ResolveRequestResponse, error) {
	res, err := h.usecase.ResolveRequest(ctx, service.ExecuteRequest{
		CollectionID:       req.GetCollectionId(),
		Request:            protoToRestRequestResponse(req.GetRequest()),
		InsecureSkipVerify: req.InsecureSkipVerify,
	})
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.ResolveRequestResponse{
		Method:             res.Method,
		Url:                res.URL,
		Headers:            sliceMap(res.Headers, headerToProto),
		ContentType:        res.ContentType,
		Body:               res.Body,
		WebsocketUrl:       res.WebSocketURL,
		InsecureSkipVerify: res.InsecureSkipVerify,
		Error:              res.Error,
	}, nil
}

func (h *RuntimeHandler) IntrospectGraphQL(ctx context.Context, req *apitesterv1.IntrospectGraphQLRequest) (*apitesterv1.IntrospectGraphQLResponse, error) {
	res, err := h.usecase.IntrospectGraphQL(ctx, service.ExecuteRequest{
		CollectionID:       req.GetCollectionId(),
		Request:            protoToRestRequestResponse(req.GetRequest()),
		InsecureSkipVerify: req.InsecureSkipVerify,
	})
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.IntrospectGraphQLResponse{
		Schema:     graphQLSchemaToProto(res.Schema),
		Error:      res.Error,
		StatusCode: int32(res.StatusCode),
	}, nil
}

func (h *RuntimeHandler) GetGraphQLSchema(ctx context.Context, req *apitesterv1.GetGraphQLSchemaRequest) (*apitesterv1.GetGraphQLSchemaResponse, error) {
	schema, err := h.usecase.GetGraphQLSchema(ctx, req.GetCollectionId(), req.GetRequestId())
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.GetGraphQLSchemaResponse{Schema: graphQLSchemaToProto(schema)}, nil
}

func (h *RuntimeHandler) ImportGraphQLSchema(ctx context.Context, req *apitesterv1.ImportGraphQLSchemaRequest) (*apitesterv1.ImportGraphQLSchemaResponse, error) {
	res, err := h.usecase.ImportGraphQLSchema(ctx, req.GetCollectionId(), req.GetRequestId(), req.GetFilePath())
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.ImportGraphQLSchemaResponse{Schema: graphQLSchemaToProto(res.Schema), Warning: res.Warning}, nil
}

func (h *RuntimeHandler) ClearGraphQLSchema(ctx context.Context, req *apitesterv1.ClearGraphQLSchemaRequest) (*apitesterv1.ClearGraphQLSchemaResponse, error) {
	if err := h.usecase.ClearGraphQLSchema(ctx, req.GetCollectionId(), req.GetRequestId()); err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.ClearGraphQLSchemaResponse{}, nil
}

func graphQLSchemaToProto(s *service.GraphQLSchema) *apitesterv1.GraphQLSchema {
	if s == nil {
		return nil
	}
	return &apitesterv1.GraphQLSchema{
		CollectionId:      s.CollectionID,
		RequestId:         s.RequestID,
		Source:            s.Source,
		Origin:            s.Origin,
		FetchedAt:         s.FetchedAt,
		IntrospectionJson: s.IntrospectionJSON,
		Sdl:               s.SDL,
	}
}

func (h *RuntimeHandler) RunPreScript(ctx context.Context, req *apitesterv1.RunPreScriptRequest) (*apitesterv1.RunPreScriptResponse, error) {
	out, err := h.scriptUC.RunPreRequest(ctx, scriptruntime.PreRequestInput{
		Script:    req.GetScript(),
		Request:   protoToRestRequestResponse(req.GetRequest()),
		Variables: maps.Clone(req.GetVariables()),
	})
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return runPreScriptResponseToProto(out, h.logger)
}

func executeResponseToProto(res service.ExecuteResponse, lg logger.Logger) (*apitesterv1.ExecuteResponse, error) {
	respInput, err := scriptResponseInputToProto(res.Response)
	if err != nil {
		return nil, mapError(lg, err)
	}
	results, err := sliceMapErr(res.Results, func(r service.ScriptResultEntry) (*apitesterv1.ScriptResultEntry, error) {
		val, convErr := rawToProtoValue(r.Data)
		if convErr != nil {
			return nil, convErr
		}
		return &apitesterv1.ScriptResultEntry{Type: r.Type, Data: val}, nil
	})
	if err != nil {
		return nil, mapError(lg, err)
	}
	return &apitesterv1.ExecuteResponse{
		Response:        respInput,
		Results:         results,
		Mutations:       mutationsToProto(res.Mutations),
		Logs:            scriptLogsToProto(res.Logs),
		Tests:           scriptTestsToProto(res.Tests),
		Skipped:         res.Skipped,
		Canceled:        res.Canceled,
		NextRequest:     res.NextRequest,
		Error:           res.Error,
		PreScriptError:  res.PreScriptError,
		PostScriptError: res.PostScriptError,
	}, nil
}

func runPreScriptResponseToProto(out scriptruntime.PreRequestOutput, lg logger.Logger) (*apitesterv1.RunPreScriptResponse, error) {
	resultVal, err := rawToProtoValue(out.Result)
	if err != nil {
		return nil, mapError(lg, err)
	}
	reqProto, err := restRequestResponseToProto(out.Request)
	if err != nil {
		return nil, mapError(lg, err)
	}
	return &apitesterv1.RunPreScriptResponse{
		Ok:          out.OK,
		Error:       out.Error,
		Result:      resultVal,
		Request:     reqProto,
		Mutations:   mutationsToProto(out.Mutations),
		Logs:        scriptLogsToProto(out.Logs),
		Tests:       scriptTestsToProto(out.Tests),
		SkipRequest: out.SkipRequest,
		NextRequest: out.NextRequest,
	}, nil
}

func scriptLogsToProto(logs []scriptruntime.ScriptLog) []*apitesterv1.ScriptLog {
	return sliceMap(logs, func(l scriptruntime.ScriptLog) *apitesterv1.ScriptLog {
		return &apitesterv1.ScriptLog{
			Type:       l.Type,
			Message:    l.Message,
			Timestamp:  l.Timestamp,
			ScriptType: l.ScriptType,
		}
	})
}

func scriptTestsToProto(tests []scriptruntime.ScriptTestResult) []*apitesterv1.ScriptTestResult {
	return sliceMap(tests, func(t scriptruntime.ScriptTestResult) *apitesterv1.ScriptTestResult {
		return &apitesterv1.ScriptTestResult{Name: t.Name, Passed: t.Passed, Error: t.Error}
	})
}

func mutationsToProto(mutations map[string]*string) []*apitesterv1.VariableMutation {
	if len(mutations) == 0 {
		return []*apitesterv1.VariableMutation{}
	}
	keys := make([]string, 0, len(mutations))
	for k := range mutations {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]*apitesterv1.VariableMutation, 0, len(keys))
	for _, k := range keys {
		out = append(out, &apitesterv1.VariableMutation{Key: k, Value: mutations[k]})
	}
	return out
}

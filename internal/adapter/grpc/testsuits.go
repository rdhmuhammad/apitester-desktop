package grpcadapter

import (
	"context"

	apitesterv1 "github.com/rdhmuhammad/apitester/internal/adapter/grpc/gen/apitester/v1"
	service "github.com/rdhmuhammad/apitester/internal/service/testsuits"
	"github.com/rdhmuhammad/apitester/pkg/logger"
	"go.etcd.io/bbolt"
)

type TestSuiteUsecase interface {
	ListTests(ctx context.Context, id string) ([]service.TestFileInfo, error)
	ReadTest(ctx context.Context, id, name string) (service.TestFileContent, error)
	WriteTest(ctx context.Context, id, name string, payload service.TestFileContent) error
	DeleteTest(ctx context.Context, id, name string) error
}

type TestSuiteHandler struct {
	apitesterv1.UnimplementedTestSuiteServiceServer
	usecase TestSuiteUsecase
	logger  logger.Logger
}

func NewTestSuiteHandler(lg logger.Logger, database *bbolt.DB) *TestSuiteHandler {
	return &TestSuiteHandler{
		usecase: service.NewUsecase(lg, database),
		logger:  lg,
	}
}

func (h *TestSuiteHandler) ListTests(ctx context.Context, req *apitesterv1.ListTestsRequest) (*apitesterv1.ListTestsResponse, error) {
	res, err := h.usecase.ListTests(ctx, req.GetCollectionId())
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.ListTestsResponse{
		Tests: sliceMap(res, func(t service.TestFileInfo) *apitesterv1.TestFileInfo {
			return &apitesterv1.TestFileInfo{
				Name:       t.Name,
				Filename:   t.Filename,
				TotalSteps: int32(t.TotalSteps),
			}
		}),
	}, nil
}

func (h *TestSuiteHandler) ReadTest(ctx context.Context, req *apitesterv1.ReadTestRequest) (*apitesterv1.ReadTestResponse, error) {
	res, err := h.usecase.ReadTest(ctx, req.GetCollectionId(), req.GetName())
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.ReadTestResponse{
		Content: testFileContentToProto(res),
	}, nil
}

func (h *TestSuiteHandler) WriteTest(ctx context.Context, req *apitesterv1.WriteTestRequest) (*apitesterv1.WriteTestResponse, error) {
	err := h.usecase.WriteTest(ctx, req.GetCollectionId(), req.GetName(), protoToTestFileContent(req.GetContent()))
	if err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.WriteTestResponse{Message: "Test written successfully"}, nil
}

func (h *TestSuiteHandler) DeleteTest(ctx context.Context, req *apitesterv1.DeleteTestRequest) (*apitesterv1.DeleteTestResponse, error) {
	if err := h.usecase.DeleteTest(ctx, req.GetCollectionId(), req.GetName()); err != nil {
		return nil, mapError(h.logger, err)
	}
	return &apitesterv1.DeleteTestResponse{Message: "Test deleted successfully"}, nil
}

func testFileContentToProto(c service.TestFileContent) *apitesterv1.TestFileContent {
	return &apitesterv1.TestFileContent{
		Name: c.Name,
		Steps: sliceMap(c.Steps, func(s service.TestStep) *apitesterv1.TestStep {
			return &apitesterv1.TestStep{
				Id:     s.ID,
				Name:   s.Name,
				Method: s.Method,
				Url:    s.URL,
				Headers: sliceMap(s.Headers, func(hd service.TestHeader) *apitesterv1.TestHeader {
					return &apitesterv1.TestHeader{Key: hd.Key, Value: hd.Value}
				}),
				Body: s.Body,
				Assertions: sliceMap(s.Assertions, func(a service.AssertionRule) *apitesterv1.AssertionRule {
					return &apitesterv1.AssertionRule{Id: a.ID, Expression: a.Expression}
				}),
				Captures: sliceMap(s.Captures, func(cp service.CaptureRule) *apitesterv1.CaptureRule {
					return &apitesterv1.CaptureRule{Id: cp.ID, VarName: cp.VarName, Expression: cp.Expression}
				}),
			}
		}),
	}
}

func protoToTestFileContent(c *apitesterv1.TestFileContent) service.TestFileContent {
	if c == nil {
		return service.TestFileContent{}
	}
	return service.TestFileContent{
		Name: c.Name,
		Steps: sliceMap(c.Steps, func(s *apitesterv1.TestStep) service.TestStep {
			return service.TestStep{
				ID:     s.GetId(),
				Name:   s.GetName(),
				Method: s.GetMethod(),
				URL:    s.GetUrl(),
				Headers: sliceMap(s.GetHeaders(), func(hd *apitesterv1.TestHeader) service.TestHeader {
					return service.TestHeader{Key: hd.GetKey(), Value: hd.GetValue()}
				}),
				Body: s.GetBody(),
				Assertions: sliceMap(s.GetAssertions(), func(a *apitesterv1.AssertionRule) service.AssertionRule {
					return service.AssertionRule{ID: a.GetId(), Expression: a.GetExpression()}
				}),
				Captures: sliceMap(s.GetCaptures(), func(cp *apitesterv1.CaptureRule) service.CaptureRule {
					return service.CaptureRule{ID: cp.GetId(), VarName: cp.GetVarName(), Expression: cp.GetExpression()}
				}),
			}
		}),
	}
}

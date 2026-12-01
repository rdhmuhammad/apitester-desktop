package environment

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	service "github.com/rdhmuhammad/apitester/internal/service/environment"
	"github.com/rdhmuhammad/apitester/pkg/localerror"
	"github.com/rdhmuhammad/apitester/pkg/mapper"
)

type envUsecaseStub struct {
	readID    string
	writeID   string
	writeReq  service.WriteEnvironmentsRequest
	readResp  service.ReadEnvironmentsResponse
	errReturn error
}

func (s *envUsecaseStub) ReadEnvironments(ctx context.Context, id string) (service.ReadEnvironmentsResponse, error) {
	if ctx == nil {
		panic("nil context")
	}
	s.readID = id
	return s.readResp, s.errReturn
}

func (s *envUsecaseStub) WriteEnvironments(ctx context.Context, id string, req service.WriteEnvironmentsRequest) error {
	if ctx == nil {
		panic("nil context")
	}
	s.writeID = id
	s.writeReq = req
	return s.errReturn
}

func setupEnvRouter(stub *envUsecaseStub) *gin.Engine {
	gin.SetMode(gin.TestMode)
	ctrl := Controller{usecase: stub, mapper: mapper.NewMapper()}
	r := gin.New()
	ctrl.Route(r.Group(""))
	return r
}

func TestEnvironmentRoutes(t *testing.T) {
	stub := &envUsecaseStub{
		readResp: service.ReadEnvironmentsResponse{
			Environments: []service.EnvironmentEntry{{Name: "dev", Variables: map[string]string{"host": "localhost"}}},
		},
	}
	r := setupEnvRouter(stub)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/collection/col-1/environments", nil)
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || stub.readID != "col-1" {
		t.Fatalf("read status = %d, id = %q", rec.Code, stub.readID)
	}

	var readBody struct {
		Success bool                             `json:"success"`
		Data    service.ReadEnvironmentsResponse `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &readBody); err != nil {
		t.Fatal(err)
	}
	if !readBody.Success || len(readBody.Data.Environments) != 1 {
		t.Fatalf("unexpected read body: %+v", readBody)
	}

	body, _ := json.Marshal(service.WriteEnvironmentsRequest{
		Environments: []service.EnvironmentEntry{{Name: "prod", Variables: map[string]string{"host": "api.example.com"}}},
	})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/collection/col-1/environments", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || stub.writeID != "col-1" || len(stub.writeReq.Environments) != 1 {
		t.Fatalf("write status = %d, id = %q, envs = %+v", rec.Code, stub.writeID, stub.writeReq)
	}
}

func TestEnvironmentValidationAndErrors(t *testing.T) {
	r := setupEnvRouter(&envUsecaseStub{})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/collection/col-1/environments", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing environments binding status = %d, want 400", rec.Code)
	}

	rErr := setupEnvRouter(&envUsecaseStub{errReturn: localerror.InvalidData("Collection not found")})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/collection/missing/environments", nil)
	rErr.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("not found status = %d, want 400", rec.Code)
	}
}

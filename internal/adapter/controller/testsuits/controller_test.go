package testsuits

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	service "github.com/rdhmuhammad/apitester/internal/service/testsuits"
	"github.com/rdhmuhammad/apitester/pkg/localerror"
	"github.com/rdhmuhammad/apitester/pkg/mapper"
)

type testsuitsUsecaseStub struct {
	id        string
	name      string
	written   service.TestFileContent
	errReturn error
}

func (s *testsuitsUsecaseStub) ListTests(ctx context.Context, id string) ([]service.TestFileInfo, error) {
	if ctx == nil {
		panic("nil context")
	}
	s.id = id
	return []service.TestFileInfo{{Name: "auth", Filename: "auth.http", TotalSteps: 1}}, s.errReturn
}

func (s *testsuitsUsecaseStub) ReadTest(ctx context.Context, id, name string) (service.TestFileContent, error) {
	if ctx == nil {
		panic("nil context")
	}
	s.id = id
	s.name = name
	return service.TestFileContent{Name: name}, s.errReturn
}

func (s *testsuitsUsecaseStub) WriteTest(ctx context.Context, id, name string, payload service.TestFileContent) error {
	if ctx == nil {
		panic("nil context")
	}
	s.id = id
	s.name = name
	s.written = payload
	return s.errReturn
}

func (s *testsuitsUsecaseStub) DeleteTest(ctx context.Context, id, name string) error {
	if ctx == nil {
		panic("nil context")
	}
	s.id = id
	s.name = name
	return s.errReturn
}

func setupTestsuitsRouter(stub *testsuitsUsecaseStub) *gin.Engine {
	gin.SetMode(gin.TestMode)
	ctrl := Controller{usecase: stub, mapper: mapper.NewMapper()}
	r := gin.New()
	ctrl.Route(r.Group(""))
	return r
}

func TestTestsuitsRoutes(t *testing.T) {
	stub := &testsuitsUsecaseStub{}
	r := setupTestsuitsRouter(stub)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/collection/col-1/tests", nil)
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || stub.id != "col-1" {
		t.Fatalf("list status = %d, id = %q", rec.Code, stub.id)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/collection/col-1/tests/smoke", nil)
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || stub.name != "smoke" {
		t.Fatalf("read status = %d, name = %q", rec.Code, stub.name)
	}

	body, _ := json.Marshal(service.TestFileContent{
		Name:  "smoke",
		Steps: []service.TestStep{{ID: "1", Name: "health", Method: "GET", URL: "http://localhost"}},
	})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/collection/col-1/tests/smoke", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || len(stub.written.Steps) != 1 {
		t.Fatalf("write status = %d, written = %+v", rec.Code, stub.written)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/collection/col-1/tests/smoke", strings.NewReader(`{bad`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid json status = %d, want 400", rec.Code)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodDelete, "/collection/col-1/tests/smoke", nil)
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || stub.name != "smoke" {
		t.Fatalf("delete status = %d, name = %q", rec.Code, stub.name)
	}
}

func TestTestsuitsErrorMapping(t *testing.T) {
	r := setupTestsuitsRouter(&testsuitsUsecaseStub{errReturn: localerror.InvalidData("Test file not found")})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/collection/col-1/tests/missing", nil)
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

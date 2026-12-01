package project

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	service "github.com/rdhmuhammad/apitester/internal/service/project"
	"github.com/rdhmuhammad/apitester/pkg/localerror"
	"github.com/rdhmuhammad/apitester/pkg/mapper"
)

type projectUsecaseStub struct {
	selectedID string
	deletedID  string
	errReturn  error
}

func (s *projectUsecaseStub) ListProjects(_ context.Context) ([]service.ProjectResponse, error) {
	return []service.ProjectResponse{{ID: "proj-1", Name: "Demo"}}, s.errReturn
}

func (s *projectUsecaseStub) OpenProject(_ context.Context, req service.OpenProjectRequest) (service.ProjectResponse, error) {
	return service.ProjectResponse{ID: "proj-1", Name: req.Name, Path: req.Path}, s.errReturn
}

func (s *projectUsecaseStub) SelectProject(_ context.Context, id string) (service.ProjectResponse, error) {
	s.selectedID = id
	return service.ProjectResponse{ID: id, IsSelected: true}, s.errReturn
}

func (s *projectUsecaseStub) UpdateProjectByID(_ context.Context, id string, req service.UpdateProjectRequest) (service.ProjectResponse, error) {
	return service.ProjectResponse{ID: id, Name: req.Name, Path: req.Path}, s.errReturn
}

func (s *projectUsecaseStub) DeleteProject(_ context.Context, id string) error {
	s.deletedID = id
	return s.errReturn
}

func setupProjectRouter(stub *projectUsecaseStub) *gin.Engine {
	gin.SetMode(gin.TestMode)
	ctrl := Controller{usecase: stub, mapper: mapper.NewMapper()}
	r := gin.New()
	ctrl.Route(r.Group(""))
	return r
}

func TestProjectRoutes(t *testing.T) {
	stub := &projectUsecaseStub{}
	r := setupProjectRouter(stub)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/project/list", nil)
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d, want 200", rec.Code)
	}

	openBody, _ := json.Marshal(service.OpenProjectRequest{Name: "API", Path: "/tmp/api"})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/project/open", strings.NewReader(string(openBody)))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("open status = %d, want 200", rec.Code)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/project/open", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("open invalid status = %d, want 400", rec.Code)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/project/select/proj-1", nil)
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || stub.selectedID != "proj-1" {
		t.Fatalf("select status = %d, id = %q", rec.Code, stub.selectedID)
	}

	updBody, _ := json.Marshal(service.UpdateProjectRequest{Name: "Renamed"})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/project/proj-1", strings.NewReader(string(updBody)))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("update status = %d, want 200", rec.Code)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/project/proj-1", strings.NewReader(`{bad`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("update invalid JSON status = %d, want 400", rec.Code)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodDelete, "/project/proj-1", nil)
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || stub.deletedID != "proj-1" {
		t.Fatalf("delete status = %d, id = %q", rec.Code, stub.deletedID)
	}
}

func TestProjectUsecaseErrorMapping(t *testing.T) {
	r := setupProjectRouter(&projectUsecaseStub{errReturn: localerror.InvalidData("Project not found")})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodDelete, "/project/missing", nil)
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

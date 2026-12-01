package docctrl

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	service "github.com/rdhmuhammad/apitester/internal/service/documentation"
	"github.com/rdhmuhammad/apitester/pkg/localerror"
	"github.com/rdhmuhammad/apitester/pkg/mapper"
)

type docUsecaseStub struct {
	createReq    service.CreateDocumentRequest
	getContentID string
	deletedID    string
	err          error
}

func (s *docUsecaseStub) GetTree(_ context.Context) ([]service.DocumentTree, error) {
	return []service.DocumentTree{{ID: "readme.md", Name: "readme", Category: "DOC"}}, s.err
}

func (s *docUsecaseStub) CreateDocument(_ context.Context, req service.CreateDocumentRequest) (service.DocumentResponse, error) {
	s.createReq = req
	return service.DocumentResponse{ID: "doc.md", Name: req.Name}, s.err
}

func (s *docUsecaseStub) CreateFolder(_ context.Context, req service.CreateFolderRequest) (service.DocumentTree, error) {
	return service.DocumentTree{ID: req.Name, Name: req.Name, Category: "FOLD"}, s.err
}

func (s *docUsecaseStub) GetContent(_ context.Context, id string) (service.DocumentResponse, error) {
	s.getContentID = id
	return service.DocumentResponse{ID: id, Content: "# Hello"}, s.err
}

func (s *docUsecaseStub) RenameDocument(_ context.Context, req service.RenameDocumentRequest) (service.DocumentResponse, error) {
	return service.DocumentResponse{ID: req.ID, Name: req.Name}, s.err
}

func (s *docUsecaseStub) MoveDocument(_ context.Context, req service.MoveDocumentRequest) (service.DocumentResponse, error) {
	return service.DocumentResponse{ID: req.ID}, s.err
}

func (s *docUsecaseStub) DeleteItem(_ context.Context, id string) error {
	s.deletedID = id
	return s.err
}

func setupDocRouter(stub *docUsecaseStub) *gin.Engine {
	gin.SetMode(gin.TestMode)
	ctrl := Controller{usecase: stub, mapper: mapper.NewMapper()}
	r := gin.New()
	ctrl.Route(r.Group(""))
	return r
}

func TestDocumentationRoutes(t *testing.T) {
	stub := &docUsecaseStub{}
	r := setupDocRouter(stub)

	t.Run("GetTree", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/documentation/tree", nil)
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
	})

	t.Run("CreateDocumentEmptyBodyAllowed", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/documentation/create", nil)
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
	})

	t.Run("CreateDocumentMalformedJSONRejected", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/documentation/create", strings.NewReader("{bad"))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rec.Code)
		}
	})

	t.Run("CreateFolderMalformedJSONRejected", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/documentation/folder", strings.NewReader("{bad"))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rec.Code)
		}
	})

	t.Run("GetContent", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/documentation/content?id=docs/a.md", nil)
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || stub.getContentID != "docs/a.md" {
			t.Fatalf("status = %d, id = %q", rec.Code, stub.getContentID)
		}
	})

	t.Run("DeleteItemQueryAndBodyAndMalformed", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodDelete, "/documentation?id=a.md", nil)
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || stub.deletedID != "a.md" {
			t.Fatalf("query delete status = %d, id = %q", rec.Code, stub.deletedID)
		}

		rec = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodDelete, "/documentation", strings.NewReader(`{"id":"b.md"}`))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || stub.deletedID != "b.md" {
			t.Fatalf("body delete status = %d, id = %q", rec.Code, stub.deletedID)
		}

		rec = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodDelete, "/documentation", strings.NewReader(`{bad`))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("malformed delete status = %d, want 400", rec.Code)
		}
	})

	t.Run("RenameAndMove", func(t *testing.T) {
		body, _ := json.Marshal(service.RenameDocumentRequest{ID: "a.md", Name: "b"})
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPut, "/documentation/rename", strings.NewReader(string(body)))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("rename status = %d, want 200", rec.Code)
		}

		moveBody, _ := json.Marshal(service.MoveDocumentRequest{ID: "a.md", TargetFolderID: "dir"})
		rec = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodPut, "/documentation/move", strings.NewReader(string(moveBody)))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("move status = %d, want 200", rec.Code)
		}
	})
}

func TestDocumentationInvalidDataError(t *testing.T) {
	stub := &docUsecaseStub{err: localerror.InvalidData("Document not found")}
	r := setupDocRouter(stub)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/documentation/content?id=missing.md", nil)
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

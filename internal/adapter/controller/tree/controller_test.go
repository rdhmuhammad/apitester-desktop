package tree

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/rdhmuhammad/apitester/internal/service/tree"
	"github.com/rdhmuhammad/apitester/pkg/localerror"
	"github.com/rdhmuhammad/apitester/pkg/mapper"
)

type treeUsecaseStub struct {
	collectionID string
	errReturn    error
}

func (s *treeUsecaseStub) GetRequestTree(ctx context.Context) ([]tree.RequestTree, error) {
	if ctx == nil {
		panic("nil context")
	}
	return []tree.RequestTree{{ID: "req-1", Name: "Get Users", Category: "REQ", Method: "GET"}}, s.errReturn
}

func (s *treeUsecaseStub) GetTestSuiteTree(ctx context.Context, collectionID string) ([]tree.RequestTree, error) {
	if ctx == nil {
		panic("nil context")
	}
	s.collectionID = collectionID
	return []tree.RequestTree{{ID: "smoke.http", Name: "smoke", Category: "TESTSUITE"}}, s.errReturn
}

func setupTreeRouter(stub *treeUsecaseStub) *gin.Engine {
	gin.SetMode(gin.TestMode)
	ctrl := Controller{usecase: stub, mapper: mapper.NewMapper()}
	r := gin.New()
	ctrl.Route(r.Group(""))
	return r
}

func TestTreeRoutes(t *testing.T) {
	stub := &treeUsecaseStub{}
	r := setupTreeRouter(stub)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/restrequest/tree", nil)
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("request tree status = %d, want 200", rec.Code)
	}

	var resp struct {
		Data []tree.RequestTree `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Data) != 1 || resp.Data[0].ID != "req-1" {
		t.Fatalf("unexpected tree response: %+v", resp.Data)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/restrequest/tree/testsuite/col-1", nil)
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || stub.collectionID != "col-1" {
		t.Fatalf("testsuite tree status = %d, id = %q", rec.Code, stub.collectionID)
	}

	stub.collectionID = "stale"
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/restrequest/tree/testsuite", nil)
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || stub.collectionID != "" {
		t.Fatalf("default testsuite tree status = %d, id = %q", rec.Code, stub.collectionID)
	}
}

func TestTreeErrorMapping(t *testing.T) {
	r := setupTreeRouter(&treeUsecaseStub{errReturn: localerror.InvalidData("No active collection")})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/restrequest/tree", nil)
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

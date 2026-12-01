package restrequest

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	collectionService "github.com/rdhmuhammad/apitester/internal/service/collection"
	service "github.com/rdhmuhammad/apitester/internal/service/restrequest"
	"github.com/rdhmuhammad/apitester/pkg/mapper"
)

type createRequestUsecaseStub struct {
	collectionID        string
	requestID           string
	deleteRequestCalled bool
	updateTreeCalled    bool
	updateTreeReq       []service.UpdateTreeItem
}

func (stub *createRequestUsecaseStub) CreateRequest(_ context.Context, collectionID string, _ ...service.CreateRequestPayload) (service.RequestResponse, error) {
	stub.collectionID = collectionID
	return service.RequestResponse{ID: "request-id"}, nil
}

func (stub *createRequestUsecaseStub) CreateFolder(_ context.Context, collectionID string, req service.CreateFolderPayload) (service.FolderResponse, error) {
	stub.collectionID = collectionID
	return service.FolderResponse{ID: "folder-id", Name: req.Name}, nil
}

func (stub *createRequestUsecaseStub) RenameItem(_ context.Context, collectionID, itemID string, req service.UpdateNameRequest) (service.FolderResponse, error) {
	stub.collectionID = collectionID
	stub.requestID = itemID
	return service.FolderResponse{ID: itemID, Name: req.Name}, nil
}

func (stub *createRequestUsecaseStub) Get(_ context.Context, _, _ string) (service.RequestResponse, error) {
	return service.RequestResponse{}, nil
}

func (stub *createRequestUsecaseStub) Delete(_ context.Context, collectionID, requestID string) (service.RequestResponse, error) {
	stub.collectionID = collectionID
	stub.requestID = requestID
	stub.deleteRequestCalled = true
	return service.RequestResponse{ID: requestID, Version: "next-version"}, nil
}

func (stub *createRequestUsecaseStub) UpdateTree(_ context.Context, collectionID string, req []service.UpdateTreeItem) (service.UpdateTreeResponse, error) {
	stub.collectionID = collectionID
	stub.updateTreeCalled = true
	stub.updateTreeReq = req
	return service.UpdateTreeResponse{
		Item:    []collectionService.CollectionItem{{ID: "req-1"}},
		Version: "tree-version",
	}, nil
}

func TestCreateRequestRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	stub := &createRequestUsecaseStub{}
	controller := Controller{usecase: stub, mapper: mapper.NewMapper()}
	router := gin.New()
	controller.Route(router.Group(""))

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/restrequest/create-request/collection-id", nil)
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
	if stub.collectionID != "collection-id" {
		t.Fatalf("collection ID = %q, want %q", stub.collectionID, "collection-id")
	}
	var response struct {
		Data service.RequestResponse `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Data.ID != "request-id" {
		t.Fatalf("response request ID = %q, want %q", response.Data.ID, "request-id")
	}
}

func TestDeleteRequestRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	stub := &createRequestUsecaseStub{}
	controller := Controller{usecase: stub, mapper: mapper.NewMapper()}
	router := gin.New()
	controller.Route(router.Group(""))

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodDelete, "/restrequest/collection-id/request-id", nil)
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
	if !stub.deleteRequestCalled {
		t.Fatal("delete request usecase was not called")
	}
	if stub.collectionID != "collection-id" {
		t.Fatalf("collection ID = %q, want %q", stub.collectionID, "collection-id")
	}
	if stub.requestID != "request-id" {
		t.Fatalf("request ID = %q, want %q", stub.requestID, "request-id")
	}
	var response struct {
		Data service.RequestResponse `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Data.ID != "request-id" {
		t.Fatalf("response request ID = %q, want %q", response.Data.ID, "request-id")
	}
	if response.Data.Version != "next-version" {
		t.Fatalf("response version = %q, want %q", response.Data.Version, "next-version")
	}
}

func TestUpdateTreeRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	stub := &createRequestUsecaseStub{}
	controller := Controller{usecase: stub, mapper: mapper.NewMapper()}
	router := gin.New()
	controller.Route(router.Group(""))

	body := []service.UpdateTreeItem{
		{ID: "req-1"},
	}
	bodyBytes, _ := json.Marshal(body)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPut, "/restrequest/tree/collection-id", bytes.NewReader(bodyBytes))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
	if !stub.updateTreeCalled {
		t.Fatal("update tree usecase was not called")
	}
	if stub.collectionID != "collection-id" {
		t.Fatalf("collection ID = %q, want %q", stub.collectionID, "collection-id")
	}
	if len(stub.updateTreeReq) != 1 || stub.updateTreeReq[0].ID != "req-1" {
		t.Fatalf("unexpected tree req: %+v", stub.updateTreeReq)
	}
}

func TestCreateRequestMalformedJSONAndOtherRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	stub := &createRequestUsecaseStub{}
	controller := Controller{usecase: stub, mapper: mapper.NewMapper()}
	router := gin.New()
	controller.Route(router.Group(""))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/restrequest/create-request/collection-id", bytes.NewBufferString(`{bad`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("malformed create-request status = %d, want 400", rec.Code)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/restrequest/create-folder/collection-id", bytes.NewBufferString(`{"name":"Auth"}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("create-folder status = %d, want 200", rec.Code)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/restrequest/rename/collection-id/item-1", bytes.NewBufferString(`{"name":"Renamed"}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("rename status = %d, want 200", rec.Code)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/restrequest/collection-id/req-1", nil)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("get status = %d, want 200", rec.Code)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/restrequest/mock-data?key=email", nil)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("mock-data status = %d, want 200", rec.Code)
	}
}

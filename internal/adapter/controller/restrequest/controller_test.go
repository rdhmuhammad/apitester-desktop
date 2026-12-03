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
	createReq           service.CreateRequestPayload
	socketReq           service.UpdateSocketRequestPayload
}

func (stub *createRequestUsecaseStub) CreateRequest(_ context.Context, collectionID string, opts ...service.CreateRequestPayload) (service.RequestResponse, error) {
	stub.collectionID = collectionID
	if len(opts) > 0 {
		stub.createReq = opts[0]
	}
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

func (stub *createRequestUsecaseStub) UpdateSocketRequest(_ context.Context, collectionID, requestID string, req service.UpdateSocketRequestPayload) (service.RequestResponse, error) {
	stub.collectionID = collectionID
	stub.requestID = requestID
	stub.socketReq = req
	return service.RequestResponse{ID: requestID, Type: "websocket"}, nil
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

func TestSocketRequestRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	stub := &createRequestUsecaseStub{}
	router := gin.New()
	Controller{usecase: stub, mapper: mapper.NewMapper()}.Route(router.Group(""))

	create := httptest.NewRequest(http.MethodPost, "/restrequest/create-request/collection-id", bytes.NewBufferString(`{"name":"Chat","parentId":"folder","type":"socketio"}`))
	create.Header.Set("Content-Type", "application/json")
	created := httptest.NewRecorder()
	router.ServeHTTP(created, create)
	if created.Code != http.StatusOK || stub.createReq.Type != "socketio" || stub.createReq.ParentID != "folder" {
		t.Fatalf("socket create route: status=%d payload=%+v", created.Code, stub.createReq)
	}

	update := httptest.NewRequest(http.MethodPut, "/restrequest/socket/collection-id/request-id", bytes.NewBufferString(`{"url":{"raw":"wss://example.com"},"headers":[{"key":"X-Token","value":"abc"}],"messages":[{"name":"Greeting","format":"text","payload":"hello"}]}`))
	update.Header.Set("Content-Type", "application/json")
	updated := httptest.NewRecorder()
	router.ServeHTTP(updated, update)
	if updated.Code != http.StatusOK || stub.requestID != "request-id" || stub.socketReq.URL.Raw != "wss://example.com" || len(stub.socketReq.Messages) != 1 || len(stub.socketReq.Headers) != 1 {
		t.Fatalf("socket update route: status=%d payload=%+v", updated.Code, stub.socketReq)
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

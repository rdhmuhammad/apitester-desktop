package collection

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/gin-gonic/gin"
	"github.com/rdhmuhammad/apitester/internal/domain"
	service "github.com/rdhmuhammad/apitester/internal/service/collection"
	"github.com/rdhmuhammad/apitester/pkg/localerror"
	"github.com/rdhmuhammad/apitester/pkg/mapper"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type collectionUsecaseStub struct {
	authToReturn           *service.CollectionAuth
	authErrToReturn        error
	getAuthPassedID        []string
	searchKeysToReturn     []string
	searchErrToReturn      error
	collectionsToReturn    []domain.Collection
	collectionsErrToReturn error
	listRescanCalls        []bool
}

type watcherUsecaseStub struct {
	statusToReturn service.WatchStatus
	startErr       error
	stopErr        error
	startCalls     int
	stopCalls      int
}

func (s *watcherUsecaseStub) Start(ctx context.Context) (service.WatchStatus, error) {
	s.startCalls++
	return s.statusToReturn, s.startErr
}

func (s *watcherUsecaseStub) Stop(ctx context.Context) error {
	s.stopCalls++
	return s.stopErr
}

func (s *collectionUsecaseStub) ListCollections(ctx context.Context, rescan bool) ([]domain.Collection, error) {
	s.listRescanCalls = append(s.listRescanCalls, rescan)
	return s.collectionsToReturn, s.collectionsErrToReturn
}
func (s *collectionUsecaseStub) CreateCollection(ctx context.Context, req service.CreateCollectionRequest) (domain.Collection, error) {
	return domain.Collection{}, nil
}
func (s *collectionUsecaseStub) UpdateCollectionByID(ctx context.Context, id string, req service.UpdateCollectionRequest) (domain.Collection, error) {
	return domain.Collection{}, nil
}
func (s *collectionUsecaseStub) DeleteCollection(ctx context.Context, id string) error {
	return nil
}
func (s *collectionUsecaseStub) SelectCollection(ctx context.Context, id string) (domain.Collection, error) {
	return domain.Collection{}, nil
}
func (s *collectionUsecaseStub) GetActiveCollection(ctx context.Context) (service.ActiveCollectionResponse, error) {
	return service.ActiveCollectionResponse{}, nil
}
func (s *collectionUsecaseStub) GetVariables(ctx context.Context) ([]service.CollectionVar, error) {
	return nil, nil
}
func (s *collectionUsecaseStub) SearchVariables(ctx context.Context, key string) ([]service.VariableSearchDTO, error) {
	if s.searchKeysToReturn != nil {
		var ret []service.VariableSearchDTO
		for _, k := range s.searchKeysToReturn {
			ret = append(ret, service.VariableSearchDTO{Key: k, Type: "variable"})
		}
		return ret, s.searchErrToReturn
	}
	return []service.VariableSearchDTO{{Key: "userId", Type: "variable"}, {Key: "username", Type: "variable"}}, nil
}
func (s *collectionUsecaseStub) ResolveVariable(ctx context.Context, key string) (string, error) {
	return "test", nil
}
func (s *collectionUsecaseStub) GetPreScript(ctx context.Context) (string, error) {
	return "", nil
}
func (s *collectionUsecaseStub) UpdatePreScript(ctx context.Context, req service.UpdatePreScriptRequest) (service.UpdatePreScriptResponse, error) {
	return service.UpdatePreScriptResponse{}, nil
}
func (s *collectionUsecaseStub) CreateVariable(ctx context.Context, req service.CreateVariableRequest) (service.CreateVariableResponse, error) {
	return service.CreateVariableResponse{}, nil
}
func (s *collectionUsecaseStub) UpdateVariable(ctx context.Context, id string, req service.UpdateVariableRequest) (service.CreateVariableResponse, error) {
	return service.CreateVariableResponse{}, nil
}
func (s *collectionUsecaseStub) DeleteVariable(ctx context.Context, id string) (service.CreateVariableResponse, error) {
	return service.CreateVariableResponse{}, nil
}

func (s *collectionUsecaseStub) GetAuth(ctx context.Context) (*service.CollectionAuth, error) {
	return s.authToReturn, s.authErrToReturn
}

func (s *collectionUsecaseStub) UpdateAuth(ctx context.Context, req service.UpdateCollectionAuthRequest) (*service.CollectionAuth, error) {
	return s.authToReturn, s.authErrToReturn
}
func (s *collectionUsecaseStub) SelectBaseURL(ctx context.Context, req service.SelectBaseURLRequest) (service.SelectBaseURLResponse, error) {
	return service.SelectBaseURLResponse{}, nil
}

func TestGetAuthActiveCollection(t *testing.T) {
	gin.SetMode(gin.TestMode)
	stub := &collectionUsecaseStub{
		authToReturn: &service.CollectionAuth{
			Type: "bearer",
			Bearer: []service.Property{
				{
					Key:   "token",
					Value: "my-secret-token",
					Type:  "string",
				},
			},
		},
	}
	controller := Controller{usecase: stub, mapper: mapper.NewMapper()}
	router := gin.New()
	controller.Route(router.Group(""))

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/collection/auth", nil)
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}

	if len(stub.getAuthPassedID) != 0 {
		t.Fatalf("expected no collectionID passed, got %v", stub.getAuthPassedID)
	}

	var response struct {
		Success bool                    `json:"success"`
		Message string                  `json:"message"`
		Data    *service.CollectionAuth `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}

	if !response.Success {
		t.Fatalf("expected success true, got false")
	}
	if response.Data == nil {
		t.Fatal("expected data not nil")
	}
	if response.Data.Type != "bearer" {
		t.Errorf("expected type bearer, got %s", response.Data.Type)
	}
	if len(response.Data.Bearer) != 1 || response.Data.Bearer[0].Value != "my-secret-token" {
		t.Errorf("unexpected bearer data: %+v", response.Data.Bearer)
	}
}

func TestGetAuthNullWhenNoAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	stub := &collectionUsecaseStub{
		authToReturn: nil,
	}
	controller := Controller{usecase: stub, mapper: mapper.NewMapper()}
	router := gin.New()
	controller.Route(router.Group(""))

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/collection/auth", nil)
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}

	var response struct {
		Success bool                    `json:"success"`
		Message string                  `json:"message"`
		Data    *service.CollectionAuth `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}

	if !response.Success {
		t.Fatalf("expected success true, got false")
	}
	if response.Data != nil {
		t.Fatalf("expected data to be null, got %+v", response.Data)
	}
}

func TestGetAuthInvalidDataError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	stub := &collectionUsecaseStub{
		authErrToReturn: localerror.InvalidData("No active collection"),
	}
	controller := Controller{usecase: stub, mapper: mapper.NewMapper()}
	router := gin.New()
	controller.Route(router.Group(""))

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/collection/auth", nil)
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusBadRequest)
	}
}

func TestGetAuthInternalError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	stub := &collectionUsecaseStub{
		authErrToReturn: errors.New("database failure"),
	}
	controller := Controller{usecase: stub, mapper: mapper.NewMapper()}
	router := gin.New()
	controller.Route(router.Group(""))

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/collection/auth", nil)
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusInternalServerError)
	}
}

func TestUpdateAuthRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	stub := &collectionUsecaseStub{
		authToReturn: &service.CollectionAuth{
			Type: "bearer",
			Bearer: []service.Property{
				{Key: "token", Value: "saved-token"},
			},
		},
	}
	controller := Controller{usecase: stub, mapper: mapper.NewMapper()}
	router := gin.New()
	controller.Route(router.Group(""))

	body, _ := json.Marshal(service.UpdateCollectionAuthRequest{
		Type: "bearer",
		Bearer: []service.Property{
			{Key: "token", Value: "saved-token"},
		},
	})
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPut, "/collection/auth", strings.NewReader(string(body)))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}

	var response struct {
		Success bool                    `json:"success"`
		Message string                  `json:"message"`
		Data    *service.CollectionAuth `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if !response.Success {
		t.Fatal("expected success true")
	}
	if response.Data == nil || response.Data.Type != "bearer" {
		t.Fatalf("unexpected data: %+v", response.Data)
	}
}

func TestSelectBaseURLRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	stub := &collectionUsecaseStub{}
	controller := Controller{usecase: stub, mapper: mapper.NewMapper()}
	router := gin.New()
	controller.Route(router.Group(""))

	body, _ := json.Marshal(service.SelectBaseURLRequest{
		Value: "https://api.example.com",
	})
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPut, "/collection/select-base-url", strings.NewReader(string(body)))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
}

func TestSearchVariablesRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	stub := &collectionUsecaseStub{
		searchKeysToReturn: []string{"userId", "username", "useLanguage"},
	}
	controller := Controller{usecase: stub, mapper: mapper.NewMapper()}
	router := gin.New()
	controller.Route(router.Group(""))

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/collection/variables/search?key=use", nil)
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}

	var response struct {
		Data []service.VariableSearchDTO `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if len(response.Data) != 3 {
		t.Fatalf("expected 3 keys, got %d", len(response.Data))
	}
}

func TestListCollectionsRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	stub := &collectionUsecaseStub{
		collectionsToReturn: []domain.Collection{
			{ID: "col-1", Name: "API One", Path: "/path/to/one.json"},
			{ID: "col-2", Name: "API Two", Path: "/path/to/two.json"},
		},
	}
	controller := Controller{usecase: stub, mapper: mapper.NewMapper()}
	router := gin.New()
	controller.Route(router.Group(""))

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/collection/list", nil)
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}

	var response struct {
		Data []domain.Collection `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if len(response.Data) != 2 {
		t.Fatalf("expected 2 collections, got %d", len(response.Data))
	}
	if response.Data[0].Name != "API One" || response.Data[1].Name != "API Two" {
		t.Fatalf("unexpected collections returned: %+v", response.Data)
	}
	if len(stub.listRescanCalls) != 1 || stub.listRescanCalls[0] {
		t.Fatalf("expected default ListCollections call with rescan=false, got %v", stub.listRescanCalls)
	}
}

func TestListCollectionsRescanQueryRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	stub := &collectionUsecaseStub{
		collectionsToReturn: []domain.Collection{{ID: "col-1", Name: "API One"}},
	}
	controller := Controller{usecase: stub, mapper: mapper.NewMapper()}
	router := gin.New()
	controller.Route(router.Group(""))

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/collection/list?rescan=true", nil)
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
	if len(stub.listRescanCalls) != 1 || !stub.listRescanCalls[0] {
		t.Fatalf("expected rescan=true passed to usecase, got %v", stub.listRescanCalls)
	}
}

func TestWatchStartAndStopRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	stub := &collectionUsecaseStub{}
	wStub := &watcherUsecaseStub{
		statusToReturn: service.WatchStatus{Watching: true, ProjectID: "proj-1"},
	}
	controller := Controller{usecase: stub, watcher: wStub, mapper: mapper.NewMapper()}
	router := gin.New()
	controller.Route(router.Group(""))

	startRec := httptest.NewRecorder()
	startReq := httptest.NewRequest(http.MethodPost, "/collection/watch/start", nil)
	router.ServeHTTP(startRec, startReq)

	if startRec.Code != http.StatusOK {
		t.Fatalf("start status = %d, want %d", startRec.Code, http.StatusOK)
	}
	if wStub.startCalls != 1 {
		t.Fatalf("expected 1 start call, got %d", wStub.startCalls)
	}

	var startResp struct {
		Success bool                `json:"success"`
		Data    service.WatchStatus `json:"data"`
	}
	if err := json.Unmarshal(startRec.Body.Bytes(), &startResp); err != nil {
		t.Fatal(err)
	}
	if !startResp.Success || !startResp.Data.Watching || startResp.Data.ProjectID != "proj-1" {
		t.Fatalf("unexpected start response: %+v", startResp)
	}

	stopRec := httptest.NewRecorder()
	stopReq := httptest.NewRequest(http.MethodPost, "/collection/watch/stop", nil)
	router.ServeHTTP(stopRec, stopReq)

	if stopRec.Code != http.StatusOK {
		t.Fatalf("stop status = %d, want %d", stopRec.Code, http.StatusOK)
	}
	if wStub.stopCalls != 1 {
		t.Fatalf("expected 1 stop call, got %d", wStub.stopCalls)
	}
}

package grpcadapter

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	apitesterv1 "github.com/rdhmuhammad/apitester/internal/adapter/grpc/gen/apitester/v1"
	"github.com/rdhmuhammad/apitester/internal/domain"
	colSvc "github.com/rdhmuhammad/apitester/internal/service/collection"
	docSvc "github.com/rdhmuhammad/apitester/internal/service/documentation"
	restSvc "github.com/rdhmuhammad/apitester/internal/service/restrequest"
	"github.com/rdhmuhammad/apitester/pkg/db"
	"github.com/rdhmuhammad/apitester/pkg/localerror"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type collectionStub struct {
	err            error
	deletedID      string
	createdVarReq  colSvc.CreateVariableRequest
	updatedAuth    colSvc.UpdateCollectionAuthRequest
	selectedBaseID string
}

func (s *collectionStub) ListCollections(_ context.Context, rescan bool) ([]domain.Collection, error) {
	return []domain.Collection{{ID: "col-1", ProjectID: "p-1", Name: "API", IsSelected: rescan}}, s.err
}
func (s *collectionStub) CreateCollection(_ context.Context, req colSvc.CreateCollectionRequest) (domain.Collection, error) {
	return domain.Collection{ID: "col-1", Name: req.Name, Path: req.Path}, s.err
}
func (s *collectionStub) UpdateCollectionByID(_ context.Context, id string, req colSvc.UpdateCollectionRequest) (domain.Collection, error) {
	return domain.Collection{ID: id, Name: req.Name}, s.err
}
func (s *collectionStub) DeleteCollection(_ context.Context, id string) error {
	s.deletedID = id
	return s.err
}
func (s *collectionStub) SelectCollection(_ context.Context, id string) (domain.Collection, error) {
	return domain.Collection{ID: id, IsSelected: true}, s.err
}
func (s *collectionStub) GetActiveCollection(_ context.Context) (colSvc.ActiveCollectionResponse, error) {
	return colSvc.ActiveCollectionResponse{ID: "col-1", Name: "Active", Version: "v1"}, s.err
}
func (s *collectionStub) GetVariables(_ context.Context) ([]colSvc.CollectionVar, error) {
	return []colSvc.CollectionVar{{ID: "v1", Key: "BASE_URL", Category: "BASE_URL", Value: "https://api.test", IsSelected: true}}, s.err
}
func (s *collectionStub) SearchVariables(_ context.Context, key string) ([]colSvc.VariableSearchDTO, error) {
	return []colSvc.VariableSearchDTO{{Key: key, Type: "variable"}}, s.err
}
func (s *collectionStub) ResolveVariable(_ context.Context, key string) (string, error) {
	return "resolved-" + key, s.err
}
func (s *collectionStub) GetPreScript(_ context.Context) (string, error) {
	return "console.log(1)", s.err
}
func (s *collectionStub) UpdatePreScript(_ context.Context, _ colSvc.UpdatePreScriptRequest) (colSvc.UpdatePreScriptResponse, error) {
	return colSvc.UpdatePreScriptResponse{Script: "ok", Version: "v2"}, s.err
}
func (s *collectionStub) CreateVariable(_ context.Context, req colSvc.CreateVariableRequest) (colSvc.CreateVariableResponse, error) {
	s.createdVarReq = req
	return colSvc.CreateVariableResponse{Variable: colSvc.CollectionVar{ID: "v2", Key: req.Key, Value: req.Value}, Version: "v2"}, s.err
}
func (s *collectionStub) UpdateVariable(_ context.Context, id string, req colSvc.UpdateVariableRequest) (colSvc.CreateVariableResponse, error) {
	return colSvc.CreateVariableResponse{Variable: colSvc.CollectionVar{ID: id, Key: req.Key, Value: req.Value}, Version: "v3"}, s.err
}
func (s *collectionStub) DeleteVariable(_ context.Context, id string) (colSvc.CreateVariableResponse, error) {
	return colSvc.CreateVariableResponse{Variable: colSvc.CollectionVar{ID: id}, Version: "v4"}, s.err
}
func (s *collectionStub) GetAuth(_ context.Context) (*colSvc.CollectionAuth, error) {
	return nil, s.err
}
func (s *collectionStub) UpdateAuth(_ context.Context, req colSvc.UpdateCollectionAuthRequest) (*colSvc.CollectionAuth, error) {
	s.updatedAuth = req
	return &colSvc.CollectionAuth{Type: req.Type, Bearer: req.Bearer}, s.err
}
func (s *collectionStub) SelectBaseURL(_ context.Context, req colSvc.SelectBaseURLRequest) (colSvc.SelectBaseURLResponse, error) {
	s.selectedBaseID = req.ID
	return colSvc.SelectBaseURLResponse{Variable: colSvc.CollectionVar{ID: req.ID, IsSelected: true}, Version: "v5"}, s.err
}

type colWatcherStub struct{ started bool }

func (w *colWatcherStub) Start(_ context.Context) (colSvc.WatchStatus, error) {
	w.started = true
	return colSvc.WatchStatus{Watching: true, ProjectID: "p-1"}, nil
}
func (w *colWatcherStub) Stop(_ context.Context) error { w.started = false; return nil }

type restStub struct {
	saveRespReq restSvc.SaveResponseRequest
	gqlReq      restSvc.UpdateGraphQLBodyRequest
	colID       string
	reqID       string
	err         error
}

func (r *restStub) CreateRequest(_ context.Context, cid string, opts ...restSvc.CreateRequestPayload) (restSvc.RequestResponse, error) {
	r.colID = cid
	typ := ""
	if len(opts) > 0 {
		typ = opts[0].Type
	}
	return restSvc.RequestResponse{ID: "req-new", Type: typ}, r.err
}
func (r *restStub) CreateFolder(_ context.Context, cid string, req restSvc.CreateFolderPayload) (restSvc.FolderResponse, error) {
	r.colID = cid
	return restSvc.FolderResponse{ID: "fold-1", Name: req.Name}, r.err
}
func (r *restStub) RenameItem(_ context.Context, cid, iid string, req restSvc.UpdateNameRequest) (restSvc.FolderResponse, error) {
	r.colID, r.reqID = cid, iid
	return restSvc.FolderResponse{ID: iid, Name: req.Name}, r.err
}
func (r *restStub) Get(_ context.Context, cid, rid string) (restSvc.RequestResponse, error) {
	r.colID, r.reqID = cid, rid
	return restSvc.RequestResponse{ID: rid, Name: "Get", Body: &colSvc.RequestBody{Mode: "raw", Raw: "{}"}}, r.err
}
func (r *restStub) UpdateSocketRequest(_ context.Context, cid, rid string, req restSvc.UpdateSocketRequestPayload) (restSvc.RequestResponse, error) {
	r.colID, r.reqID = cid, rid
	return restSvc.RequestResponse{ID: rid, URL: req.URL, Messages: req.Messages}, r.err
}
func (r *restStub) Delete(_ context.Context, cid, rid string) (restSvc.RequestResponse, error) {
	r.colID, r.reqID = cid, rid
	return restSvc.RequestResponse{ID: rid}, r.err
}
func (r *restStub) UpdateTree(_ context.Context, cid string, _ []restSvc.UpdateTreeItem) (restSvc.UpdateTreeResponse, error) {
	r.colID = cid
	return restSvc.UpdateTreeResponse{Item: []colSvc.CollectionItem{{ID: "i-1", Name: "Root"}}, Version: "v2"}, r.err
}
func (r *restStub) UpdateURL(_ context.Context, cid, rid string, req restSvc.UpdateURLRequest) (restSvc.RequestResponse, error) {
	r.colID, r.reqID = cid, rid
	return restSvc.RequestResponse{ID: rid, URL: req.URL}, r.err
}
func (r *restStub) EditPathVariable(_ context.Context, cid, rid string, _ restSvc.EditPathVariableRequest) (restSvc.RequestResponse, error) {
	r.colID, r.reqID = cid, rid
	return restSvc.RequestResponse{ID: rid}, r.err
}
func (r *restStub) UpdateHeaders(_ context.Context, cid, rid string, req restSvc.UpdateHeadersRequest) (restSvc.RequestResponse, error) {
	r.colID, r.reqID = cid, rid
	return restSvc.RequestResponse{ID: rid, Headers: req.Headers}, r.err
}
func (r *restStub) UpdateAuth(_ context.Context, cid, rid string, req restSvc.UpdateAuthRequest) (restSvc.RequestResponse, error) {
	r.colID, r.reqID = cid, rid
	return restSvc.RequestResponse{ID: rid, Auth: &colSvc.ReqAuth{Type: req.Type, AuthSource: req.AuthSource}}, r.err
}
func (r *restStub) UpdateMethod(_ context.Context, cid, rid string, req restSvc.UpdateMethodRequest) (restSvc.RequestResponse, error) {
	r.colID, r.reqID = cid, rid
	return restSvc.RequestResponse{ID: rid, Method: req.Method}, r.err
}
func (r *restStub) UpdateName(_ context.Context, cid, rid string, req restSvc.UpdateNameRequest) (restSvc.RequestResponse, error) {
	r.colID, r.reqID = cid, rid
	return restSvc.RequestResponse{ID: rid, Name: req.Name}, r.err
}
func (r *restStub) UpdateQuery(_ context.Context, cid, rid string, req restSvc.UpdateQueryRequest) (restSvc.RequestResponse, error) {
	r.colID, r.reqID = cid, rid
	return restSvc.RequestResponse{ID: rid, Query: req.Query}, r.err
}
func (r *restStub) UpdateJSONBody(_ context.Context, cid, rid string, req restSvc.UpdateJSONBodyRequest) (restSvc.RequestResponse, error) {
	r.colID, r.reqID = cid, rid
	return restSvc.RequestResponse{ID: rid, Body: &colSvc.RequestBody{Mode: "raw", Raw: req.Raw}}, r.err
}
func (r *restStub) UpdateFormDataBody(_ context.Context, cid, rid string, req restSvc.UpdateFormDataBodyRequest) (restSvc.RequestResponse, error) {
	r.colID, r.reqID = cid, rid
	return restSvc.RequestResponse{ID: rid, Body: &colSvc.RequestBody{Mode: "formdata", FormData: req.FormData}}, r.err
}
func (r *restStub) UpdateGraphQLBody(_ context.Context, cid, rid string, req restSvc.UpdateGraphQLBodyRequest) (restSvc.RequestResponse, error) {
	r.colID, r.reqID = cid, rid
	r.gqlReq = req
	return restSvc.RequestResponse{ID: rid, Body: &colSvc.RequestBody{Mode: "graphql", GraphQL: map[string]any{"query": req.Query, "variables": req.Variables}}}, r.err
}
func (r *restStub) UpdatePostRequestScript(_ context.Context, cid, rid string, _ restSvc.UpdatePostRequestScriptRequest) (restSvc.RequestResponse, error) {
	r.colID, r.reqID = cid, rid
	return restSvc.RequestResponse{ID: rid}, r.err
}
func (r *restStub) SaveResponse(_ context.Context, cid, rid string, req restSvc.SaveResponseRequest) (restSvc.RequestResponse, error) {
	r.colID, r.reqID = cid, rid
	r.saveRespReq = req
	return restSvc.RequestResponse{ID: rid}, r.err
}
func (r *restStub) SavePostRequestScript(_ context.Context, cid, rid string, req restSvc.SavePostRequestScriptRequest) (restSvc.RequestResponse, error) {
	r.colID, r.reqID = cid, rid
	return restSvc.RequestResponse{ID: rid, Script: req.Script}, r.err
}

type docStub struct {
	edited docSvc.EditDocumentContentRequest
	err    error
}

func (d *docStub) GetTree(_ context.Context) ([]docSvc.DocumentTree, error) {
	return []docSvc.DocumentTree{{ID: "readme.md", Name: "readme", Category: "DOC_MD", Show: true}}, d.err
}
func (d *docStub) CreateDocument(_ context.Context, req docSvc.CreateDocumentRequest) (docSvc.DocumentResponse, error) {
	return docSvc.DocumentResponse{ID: "new.md", Name: req.Name}, d.err
}
func (d *docStub) CreateFolder(_ context.Context, req docSvc.CreateFolderRequest) (docSvc.DocumentTree, error) {
	return docSvc.DocumentTree{ID: req.Name, Name: req.Name, Category: "FOLD"}, d.err
}
func (d *docStub) GetContent(_ context.Context, id string) (docSvc.DocumentResponse, error) {
	return docSvc.DocumentResponse{ID: id, Content: "# Title"}, d.err
}
func (d *docStub) RenameDocument(_ context.Context, req docSvc.RenameDocumentRequest) (docSvc.DocumentResponse, error) {
	return docSvc.DocumentResponse{ID: req.ID, Name: req.Name}, d.err
}
func (d *docStub) MoveDocument(_ context.Context, req docSvc.MoveDocumentRequest) (docSvc.DocumentResponse, error) {
	return docSvc.DocumentResponse{ID: req.TargetFolderID + "/moved.md"}, d.err
}
func (d *docStub) DeleteItem(_ context.Context, _ string) error { return d.err }
func (d *docStub) EditContent(_ context.Context, req docSvc.EditDocumentContentRequest) (docSvc.DocumentResponse, error) {
	d.edited = req
	return docSvc.DocumentResponse{ID: req.ID, Content: req.ApplyTo("hello world"), Version: "2"}, d.err
}

func TestSlices234Services_UnaryStreamsAndMappers(t *testing.T) {
	t.Parallel()
	colHub := NewRefreshHub[*apitesterv1.WatchCollectionRefreshResponse]()
	docHub := NewRefreshHub[*apitesterv1.WatchDocumentationRefreshResponse]()
	colStub := &collectionStub{}
	colWatcher := &colWatcherStub{}
	restMock := &restStub{}
	docMock := &docStub{}

	tmpDir := t.TempDir()
	boltDB, err := db.NewBoltDB(filepath.Join(tmpDir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer boltDB.Close()
	colRepo, err := db.NewRepository[domain.Collection](boltDB.DB())
	if err != nil {
		t.Fatal(err)
	}
	_ = colRepo.Create(context.Background(), "fallback-col", &domain.Collection{ID: "fallback-col", IsSelected: true})

	conn, ctx := startTestGRPC(t, func(srv *grpc.Server) {
		apitesterv1.RegisterCollectionServiceServer(srv, &CollectionHandler{usecase: colStub, watcher: colWatcher, hub: colHub})
		apitesterv1.RegisterRestRequestServiceServer(srv, &RestRequestHandler{usecase: restMock, collectionRepo: colRepo})
		apitesterv1.RegisterDocumentationServiceServer(srv, &DocumentationHandler{usecase: docMock, hub: docHub})
	})

	// Collection unary + WatchRefresh stream
	colClient := apitesterv1.NewCollectionServiceClient(conn)
	authRes, err := colClient.GetCollectionAuth(ctx, &apitesterv1.GetCollectionAuthRequest{})
	if err != nil || authRes.Auth != nil {
		t.Fatalf("GetCollectionAuth = (%+v, %v)", authRes, err)
	}
	if _, err := colClient.StartWatching(ctx, &apitesterv1.StartWatchingRequest{}); err != nil || !colWatcher.started {
		t.Fatalf("StartWatching err=%v started=%v", err, colWatcher.started)
	}
	if _, err := colClient.SelectBaseURL(ctx, &apitesterv1.SelectBaseURLRequest{Id: "base-2"}); err != nil || colStub.selectedBaseID != "base-2" {
		t.Fatalf("SelectBaseUrl err=%v id=%q", err, colStub.selectedBaseID)
	}

	streamCtx, streamCancel := context.WithCancel(ctx)
	colStream, err := colClient.WatchCollectionRefresh(streamCtx, &apitesterv1.WatchCollectionRefreshRequest{})
	if err != nil {
		t.Fatal(err)
	}
	// Allow subscription registration on server goroutine
	time.Sleep(25 * time.Millisecond)
	colHub.Publish(&apitesterv1.WatchCollectionRefreshResponse{Refresh: true, Scope: "list", SelectedChanged: true})
	colEv, err := colStream.Recv()
	if err != nil || !colEv.Refresh || colEv.Scope != "list" || !colEv.SelectedChanged {
		t.Fatalf("WatchCollectionRefresh Recv = (%+v, %v)", colEv, err)
	}
	streamCancel()

	// RestRequest fallback selected collection + SaveResponse bulk clear flag + MockData
	restClient := apitesterv1.NewRestRequestServiceClient(conn)
	mockRes, err := restClient.GetMockData(ctx, &apitesterv1.GetMockDataRequest{Key: "mock.firstName"})
	if err != nil || mockRes.GetValue().GetStringValue() == "" {
		t.Fatalf("GetMockData = (%+v, %v)", mockRes, err)
	}
	if _, err := restClient.UpdateMethod(ctx, &apitesterv1.UpdateMethodRequest{RequestId: "r-1", Method: "PATCH"}); err != nil || restMock.colID != "fallback-col" {
		t.Fatalf("UpdateMethod err=%v colID=%q", err, restMock.colID)
	}
	if _, err := restClient.SaveResponse(ctx, &apitesterv1.SaveResponseRequest{CollectionId: "c-1", RequestId: "r-1", HasResponses: true}); err != nil || restMock.saveRespReq.Responses == nil {
		t.Fatalf("SaveResponse HasResponses err=%v req=%+v", err, restMock.saveRespReq)
	}
	gqlRes, err := restClient.UpdateGraphQLBody(ctx, &apitesterv1.UpdateGraphQLBodyRequest{CollectionId: "c-1", RequestId: "r-1", Query: "{ me { id } }", Variables: `{"a":1}`})
	if err != nil || restMock.gqlReq.Query != "{ me { id } }" || restMock.gqlReq.Variables != `{"a":1}` || restMock.gqlReq.OperationName != nil {
		t.Fatalf("UpdateGraphQLBody err=%v req=%+v", err, restMock.gqlReq)
	}
	if body := gqlRes.GetRequest().GetBody(); body.GetMode() != "graphql" || body.GetGraphql().GetStructValue().GetFields()["query"].GetStringValue() != "{ me { id } }" {
		t.Fatalf("UpdateGraphQLBody body = %+v", body)
	}
	op := "Named"
	if _, err := restClient.UpdateGraphQLBody(ctx, &apitesterv1.UpdateGraphQLBodyRequest{RequestId: "r-1", Query: "query Named { a }", OperationName: &op}); err != nil || restMock.gqlReq.OperationName == nil || *restMock.gqlReq.OperationName != "Named" {
		t.Fatalf("UpdateGraphQLBody operationName err=%v req=%+v", err, restMock.gqlReq)
	}

	// Documentation EditContent UTF-16 splice + stream
	docClient := apitesterv1.NewDocumentationServiceClient(conn)
	editRes, err := docClient.EditDocumentContent(ctx, &apitesterv1.EditDocumentContentRequest{Id: "readme.md", Content: "there", StartPos: 6, Length: 5})
	if err != nil || editRes.GetDocument().GetContent() != "hello there" {
		t.Fatalf("EditDocumentContent = (%+v, %v)", editRes, err)
	}
	docStream, err := docClient.WatchDocumentationRefresh(ctx, &apitesterv1.WatchDocumentationRefreshRequest{})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(25 * time.Millisecond)
	docHub.Publish(&apitesterv1.WatchDocumentationRefreshResponse{Refresh: true})
	docEv, err := docStream.Recv()
	if err != nil || !docEv.Refresh {
		t.Fatalf("WatchDocumentationRefresh Recv = (%+v, %v)", docEv, err)
	}

	colStub.err = localerror.InvalidData("missing variable")
	if _, err := colClient.CreateVariable(ctx, &apitesterv1.CreateVariableRequest{Key: "a"}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("error code = %v, want InvalidArgument", status.Code(err))
	}
}

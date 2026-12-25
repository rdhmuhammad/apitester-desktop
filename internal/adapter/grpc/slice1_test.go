package grpcadapter

import (
	"context"
	"net"
	"testing"
	"time"

	apitesterv1 "github.com/rdhmuhammad/apitester/internal/adapter/grpc/gen/apitester/v1"
	colSvc "github.com/rdhmuhammad/apitester/internal/service/collection"
	envSvc "github.com/rdhmuhammad/apitester/internal/service/environment"
	projSvc "github.com/rdhmuhammad/apitester/internal/service/project"
	runtimeSvc "github.com/rdhmuhammad/apitester/internal/service/requestruntime"
	"github.com/rdhmuhammad/apitester/internal/service/scriptruntime"
	testSvc "github.com/rdhmuhammad/apitester/internal/service/testsuits"
	treeSvc "github.com/rdhmuhammad/apitester/internal/service/tree"
	"github.com/rdhmuhammad/apitester/pkg/localerror"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
)

type slice1Stub struct {
	selectedProjectID string
	deletedProjectID  string
	envReadID         string
	envWriteID        string
	envWritten        envSvc.WriteEnvironmentsRequest
	testWritten       testSvc.TestFileContent
	treeCollectionID  string
	execSawCtx        bool
	execIn            runtimeSvc.ExecuteRequest
	resolveIn         runtimeSvc.ExecuteRequest
	cleared           string
	preSawCtx         bool
	preIn             scriptruntime.PreRequestInput
	preOut            scriptruntime.PreRequestOutput
	err               error
}

func (s *slice1Stub) ListProjects(_ context.Context) ([]projSvc.ProjectResponse, error) {
	return []projSvc.ProjectResponse{{
		ID: "proj-1", Name: "Demo", IsSelected: true, Path: "/tmp/demo",
		CreatedAt: time.Unix(1700000000, 0).UTC(), UpdatedAt: time.Unix(1700000100, 0).UTC(),
	}}, s.err
}
func (s *slice1Stub) OpenProject(_ context.Context, req projSvc.OpenProjectRequest) (projSvc.ProjectResponse, error) {
	return projSvc.ProjectResponse{ID: "proj-1", Name: req.Name, Path: req.Path}, s.err
}
func (s *slice1Stub) SelectProject(_ context.Context, id string) (projSvc.ProjectResponse, error) {
	s.selectedProjectID = id
	return projSvc.ProjectResponse{ID: id, IsSelected: true}, s.err
}
func (s *slice1Stub) UpdateProjectByID(_ context.Context, id string, req projSvc.UpdateProjectRequest) (projSvc.ProjectResponse, error) {
	return projSvc.ProjectResponse{ID: id, Name: req.Name, Path: req.Path}, s.err
}
func (s *slice1Stub) DeleteProject(_ context.Context, id string) error {
	s.deletedProjectID = id
	return s.err
}

func (s *slice1Stub) ReadEnvironments(_ context.Context, id string) (envSvc.ReadEnvironmentsResponse, error) {
	s.envReadID = id
	return envSvc.ReadEnvironmentsResponse{
		Environments: []envSvc.EnvironmentEntry{{Name: "dev", Variables: map[string]string{"host": "localhost"}}},
	}, s.err
}
func (s *slice1Stub) WriteEnvironments(_ context.Context, id string, req envSvc.WriteEnvironmentsRequest) error {
	s.envWriteID = id
	s.envWritten = req
	return s.err
}

func (s *slice1Stub) ListTests(_ context.Context, _ string) ([]testSvc.TestFileInfo, error) {
	return []testSvc.TestFileInfo{{Name: "smoke", Filename: "smoke.http", TotalSteps: 2}}, s.err
}
func (s *slice1Stub) ReadTest(_ context.Context, _, name string) (testSvc.TestFileContent, error) {
	return testSvc.TestFileContent{
		Name: name,
		Steps: []testSvc.TestStep{{
			ID: "s1", Name: "ping", Method: "GET", URL: "/ping",
			Headers: []testSvc.TestHeader{{Key: "Accept", Value: "application/json"}},
		}},
	}, s.err
}
func (s *slice1Stub) WriteTest(_ context.Context, _, _ string, payload testSvc.TestFileContent) error {
	s.testWritten = payload
	return s.err
}
func (s *slice1Stub) DeleteTest(_ context.Context, _, _ string) error {
	return s.err
}

func (s *slice1Stub) GetRequestTree(_ context.Context) ([]treeSvc.RequestTree, error) {
	return []treeSvc.RequestTree{{
		ID: "f1", Name: "Auth", Category: "FOLD",
		Item: []treeSvc.RequestTree{{ID: "r1", Name: "Login", Category: "REQ", Method: "POST"}},
	}}, s.err
}
func (s *slice1Stub) GetTestSuiteTree(_ context.Context, collectionID string) ([]treeSvc.RequestTree, error) {
	s.treeCollectionID = collectionID
	return []treeSvc.RequestTree{{ID: "t1", Name: "smoke", Category: "TESTSUITE"}}, s.err
}

func (s *slice1Stub) IntrospectGraphQL(_ context.Context, in runtimeSvc.ExecuteRequest) (runtimeSvc.IntrospectResult, error) {
	s.resolveIn = in
	if s.err != nil {
		return runtimeSvc.IntrospectResult{}, s.err
	}
	return runtimeSvc.IntrospectResult{
		Schema:     &runtimeSvc.GraphQLSchema{CollectionID: in.CollectionID, RequestID: in.Request.ID, Source: "introspection", Origin: "https://api.test/graphql", FetchedAt: 7, IntrospectionJSON: `{"__schema":{}}`},
		StatusCode: 200,
	}, nil
}

func (s *slice1Stub) GetGraphQLSchema(_ context.Context, collectionID, requestID string) (*runtimeSvc.GraphQLSchema, error) {
	if requestID == "none" {
		return nil, s.err
	}
	return &runtimeSvc.GraphQLSchema{CollectionID: collectionID, RequestID: requestID, Source: "file", SDL: "type Query { a: Int }"}, s.err
}

func (s *slice1Stub) ImportGraphQLSchema(_ context.Context, collectionID, requestID, filePath string) (runtimeSvc.ImportResult, error) {
	if s.err != nil {
		return runtimeSvc.ImportResult{}, s.err
	}
	return runtimeSvc.ImportResult{Schema: &runtimeSvc.GraphQLSchema{CollectionID: collectionID, RequestID: requestID, Source: "file", Origin: filePath, SDL: "type Query { a: Int }"}, Warning: "w"}, nil
}

func (s *slice1Stub) ClearGraphQLSchema(_ context.Context, _, requestID string) error {
	s.cleared = requestID
	return s.err
}

func (s *slice1Stub) ResolveRequest(_ context.Context, in runtimeSvc.ExecuteRequest) (runtimeSvc.ResolvedRequest, error) {
	s.resolveIn = in
	if s.err != nil {
		return runtimeSvc.ResolvedRequest{}, s.err
	}
	return runtimeSvc.ResolvedRequest{
		Method:       "POST",
		URL:          "https://api.test/graphql",
		Headers:      []colSvc.Header{{Key: "Authorization", Value: "Bearer t"}},
		ContentType:  "application/json",
		Body:         `{"query":"subscription { tick }","variables":{}}`,
		WebSocketURL: "wss://api.test/graphql",
	}, nil
}

func (s *slice1Stub) Execute(ctx context.Context, in runtimeSvc.ExecuteRequest) (runtimeSvc.ExecuteResponse, error) {
	s.execSawCtx = ctx != nil
	s.execIn = in
	if s.err != nil {
		return runtimeSvc.ExecuteResponse{}, s.err
	}
	val := "updated"
	return runtimeSvc.ExecuteResponse{
		Response: &scriptruntime.ScriptResponseInput{
			StatusCode: 201, StatusText: "Created", Protocol: "HTTP/1.1",
			Data: []byte(`{"ok":true}`), Headers: map[string]string{"content-type": "application/json"},
		},
		Mutations: map[string]*string{"token": &val, "removed": nil},
		Logs:      []scriptruntime.ScriptLog{{Type: "log", Message: "ran", Timestamp: 1234, ScriptType: "prerequest"}},
	}, nil
}

func (s *slice1Stub) RunPreRequest(ctx context.Context, in scriptruntime.PreRequestInput) (scriptruntime.PreRequestOutput, error) {
	s.preSawCtx = ctx != nil
	s.preIn = in
	if s.err != nil {
		return scriptruntime.PreRequestOutput{}, s.err
	}
	if s.preOut.OK || s.preOut.Error != "" {
		return s.preOut, nil
	}
	mutated := in.Request
	mutated.Method = "PUT"
	val := "dry-run-val"
	return scriptruntime.PreRequestOutput{
		OK:        true,
		Result:    []byte(`"ran"`),
		Request:   mutated,
		Mutations: map[string]*string{"token": &val},
		Logs:      []scriptruntime.ScriptLog{{Type: "info", Message: "pre", Timestamp: 42, ScriptType: "prerequest"}},
	}, nil
}

func startTestGRPC(t *testing.T, register func(*grpc.Server)) (*grpc.ClientConn, context.Context) {
	t.Helper()
	const token = "test-secret"
	srv := NewServer(nil, token)
	register(srv)
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(func() {
		srv.Stop()
		_ = lis.Close()
	})
	conn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	ctx := metadata.NewOutgoingContext(context.Background(), metadata.Pairs("authorization", "Bearer "+token))
	return conn, ctx
}

func TestSlice1Services_RoundTripAndErrors(t *testing.T) {
	t.Parallel()
	stub := &slice1Stub{}
	conn, ctx := startTestGRPC(t, func(srv *grpc.Server) {
		apitesterv1.RegisterProjectServiceServer(srv, &ProjectHandler{usecase: stub})
		apitesterv1.RegisterEnvironmentServiceServer(srv, &EnvironmentHandler{usecase: stub})
		apitesterv1.RegisterTestSuiteServiceServer(srv, &TestSuiteHandler{usecase: stub})
		apitesterv1.RegisterTreeServiceServer(srv, &TreeHandler{usecase: stub})
		apitesterv1.RegisterRuntimeServiceServer(srv, &RuntimeHandler{usecase: stub, scriptUC: stub})
	})

	projClient := apitesterv1.NewProjectServiceClient(conn)
	listRes, err := projClient.ListProjects(ctx, &apitesterv1.ListProjectsRequest{})
	if err != nil || len(listRes.Projects) != 1 || listRes.Projects[0].CreatedAt == nil {
		t.Fatalf("ListProjects = (%+v, %v)", listRes, err)
	}
	if _, err := projClient.OpenProject(ctx, &apitesterv1.OpenProjectRequest{Name: "API", Path: "/tmp/api"}); err != nil {
		t.Fatalf("OpenProject error = %v", err)
	}
	if _, err := projClient.SelectProject(ctx, &apitesterv1.SelectProjectRequest{Id: "proj-1"}); err != nil || stub.selectedProjectID != "proj-1" {
		t.Fatalf("SelectProject err=%v id=%q", err, stub.selectedProjectID)
	}
	if _, err := projClient.DeleteProject(ctx, &apitesterv1.DeleteProjectRequest{Id: "proj-1"}); err != nil || stub.deletedProjectID != "proj-1" {
		t.Fatalf("DeleteProject err=%v id=%q", err, stub.deletedProjectID)
	}

	envClient := apitesterv1.NewEnvironmentServiceClient(conn)
	readEnv, err := envClient.ReadEnvironments(ctx, &apitesterv1.ReadEnvironmentsRequest{CollectionId: "col-1"})
	if err != nil || stub.envReadID != "col-1" || len(readEnv.Environments) != 1 {
		t.Fatalf("ReadEnvironments = (%+v, %v)", readEnv, err)
	}
	if _, err := envClient.WriteEnvironments(ctx, &apitesterv1.WriteEnvironmentsRequest{
		CollectionId: "col-1",
		Environments: []*apitesterv1.EnvironmentEntry{{Name: "prod", Variables: map[string]string{"url": "https://x"}}},
	}); err != nil || stub.envWriteID != "col-1" || stub.envWritten.Environments[0].Variables["url"] != "https://x" {
		t.Fatalf("WriteEnvironments err=%v written=%+v", err, stub.envWritten)
	}

	testClient := apitesterv1.NewTestSuiteServiceClient(conn)
	readTest, err := testClient.ReadTest(ctx, &apitesterv1.ReadTestRequest{CollectionId: "col-1", Name: "smoke"})
	if err != nil || len(readTest.GetContent().GetSteps()) != 1 {
		t.Fatalf("ReadTest = (%+v, %v)", readTest, err)
	}
	if _, err := testClient.WriteTest(ctx, &apitesterv1.WriteTestRequest{
		CollectionId: "col-1",
		Name:         "smoke",
		Content:      readTest.Content,
	}); err != nil || len(stub.testWritten.Steps) != 1 {
		t.Fatalf("WriteTest err=%v written=%+v", err, stub.testWritten)
	}

	treeClient := apitesterv1.NewTreeServiceClient(conn)
	treeRes, err := treeClient.GetRequestTree(ctx, &apitesterv1.GetRequestTreeRequest{})
	if err != nil || len(treeRes.Items) != 1 || len(treeRes.Items[0].Item) != 1 {
		t.Fatalf("GetRequestTree = (%+v, %v)", treeRes, err)
	}
	if _, err := treeClient.GetTestSuiteTree(ctx, &apitesterv1.GetTestSuiteTreeRequest{CollectionId: "col-9"}); err != nil || stub.treeCollectionID != "col-9" {
		t.Fatalf("GetTestSuiteTree err=%v col=%q", err, stub.treeCollectionID)
	}

	rtClient := apitesterv1.NewRuntimeServiceClient(conn)
	execRes, err := rtClient.Execute(ctx, &apitesterv1.ExecuteRequest{
		CollectionId: "col-1",
		Request: &apitesterv1.RequestResponse{
			Id: "req-1", Method: "POST",
			Url: &apitesterv1.RequestURL{Raw: "/users"},
			Body: &apitesterv1.RequestBody{
				Mode:    "graphql",
				Graphql: mustStructVal(t, map[string]any{"query": "{ users { id } }"}),
			},
			Auth: &apitesterv1.ReqAuth{AuthSource: "inherit"},
		},
	})
	if err != nil || !stub.execSawCtx || execRes.Response.StatusCode != 201 {
		t.Fatalf("Execute = (%+v, %v)", execRes, err)
	}
	if len(execRes.Mutations) != 2 || execRes.Mutations[0].Key != "removed" || execRes.Mutations[0].Value != nil || execRes.Mutations[1].GetValue() != "updated" {
		t.Fatalf("unexpected mutations: %+v", execRes.Mutations)
	}
	if m, ok := stub.execIn.Request.Body.GraphQL.(map[string]any); !ok || m["query"] != "{ users { id } }" {
		t.Fatalf("unexpected unmapped graphql body: %#v", stub.execIn.Request.Body)
	}

	resolved, err := rtClient.ResolveRequest(ctx, &apitesterv1.ResolveRequestRequest{
		CollectionId: "col-2",
		Request:      &apitesterv1.RequestResponse{Id: "req-sub", Method: "POST", Url: &apitesterv1.RequestURL{Raw: "/graphql"}},
	})
	if err != nil || stub.resolveIn.CollectionID != "col-2" || stub.resolveIn.Request.ID != "req-sub" {
		t.Fatalf("ResolveRequest err=%v in=%+v", err, stub.resolveIn)
	}
	if resolved.GetWebsocketUrl() != "wss://api.test/graphql" || len(resolved.GetHeaders()) != 1 || resolved.GetHeaders()[0].GetValue() != "Bearer t" || resolved.GetBody() == "" {
		t.Fatalf("ResolveRequest = %+v", resolved)
	}

	introspected, err := rtClient.IntrospectGraphQL(ctx, &apitesterv1.IntrospectGraphQLRequest{
		CollectionId: "col-3",
		Request:      &apitesterv1.RequestResponse{Id: "req-gql", Method: "POST", Url: &apitesterv1.RequestURL{Raw: "/graphql"}},
	})
	if err != nil || introspected.GetStatusCode() != 200 || introspected.GetSchema().GetRequestId() != "req-gql" || introspected.GetSchema().GetIntrospectionJson() == "" || introspected.GetSchema().GetFetchedAt() != 7 {
		t.Fatalf("IntrospectGraphQL = %+v, %v", introspected, err)
	}
	got, err := rtClient.GetGraphQLSchema(ctx, &apitesterv1.GetGraphQLSchemaRequest{CollectionId: "col-3", RequestId: "req-gql"})
	if err != nil || got.GetSchema().GetSource() != "file" || got.GetSchema().GetSdl() == "" {
		t.Fatalf("GetGraphQLSchema = %+v, %v", got, err)
	}
	none, err := rtClient.GetGraphQLSchema(ctx, &apitesterv1.GetGraphQLSchemaRequest{CollectionId: "col-3", RequestId: "none"})
	if err != nil || none.Schema != nil {
		t.Fatalf("GetGraphQLSchema(none) = %+v, %v, want no schema", none, err)
	}
	imported, err := rtClient.ImportGraphQLSchema(ctx, &apitesterv1.ImportGraphQLSchemaRequest{CollectionId: "col-3", RequestId: "req-gql", FilePath: "/tmp/s.graphql"})
	if err != nil || imported.GetSchema().GetOrigin() != "/tmp/s.graphql" || imported.GetWarning() != "w" {
		t.Fatalf("ImportGraphQLSchema = %+v, %v", imported, err)
	}
	if _, err := rtClient.ClearGraphQLSchema(ctx, &apitesterv1.ClearGraphQLSchemaRequest{CollectionId: "col-3", RequestId: "req-gql"}); err != nil || stub.cleared != "req-gql" {
		t.Fatalf("ClearGraphQLSchema err=%v cleared=%q", err, stub.cleared)
	}

	preRes, err := rtClient.RunPreScript(ctx, &apitesterv1.RunPreScriptRequest{
		Script:    "pm.variables.set('token', 'dry-run-val')",
		Request:   &apitesterv1.RequestResponse{Id: "mock", Method: "GET", Url: &apitesterv1.RequestURL{Raw: "/ping"}},
		Variables: map[string]string{"env": "dev"},
	})
	if err != nil || !stub.preSawCtx || !preRes.Ok || preRes.GetRequest().GetMethod() != "PUT" || preRes.GetResult().GetStringValue() != "ran" {
		t.Fatalf("RunPreScript = (%+v, %v)", preRes, err)
	}
	if len(preRes.Mutations) != 1 || preRes.Mutations[0].Key != "token" || preRes.Mutations[0].GetValue() != "dry-run-val" {
		t.Fatalf("unexpected RunPreScript mutations: %+v", preRes.Mutations)
	}

	stub.preOut = scriptruntime.PreRequestOutput{OK: false, Error: "ReferenceError: boom"}
	preFailRes, err := rtClient.RunPreScript(ctx, &apitesterv1.RunPreScriptRequest{Script: "boom"})
	if err != nil || preFailRes.Ok || preFailRes.Error != "ReferenceError: boom" {
		t.Fatalf("RunPreScript failure envelope = (%+v, %v)", preFailRes, err)
	}

	stub.err = localerror.InvalidData("bad request")
	if _, err := projClient.SelectProject(ctx, &apitesterv1.SelectProjectRequest{Id: "x"}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("error code = %v, want InvalidArgument", status.Code(err))
	}
	if _, err := rtClient.RunPreScript(ctx, &apitesterv1.RunPreScriptRequest{Script: "timeout"}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("RunPreScript error code = %v, want InvalidArgument", status.Code(err))
	}
}

func mustStructVal(t *testing.T, v any) *structpb.Value {
	t.Helper()
	val, err := anyToProtoValue(v)
	if err != nil {
		t.Fatal(err)
	}
	return val
}

package requestruntime

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rdhmuhammad/apitester/internal/service/collection"
	"github.com/rdhmuhammad/apitester/internal/service/restrequest"
	"github.com/rdhmuhammad/apitester/pkg/db"
	"github.com/rdhmuhammad/apitester/pkg/localerror"
)

const testSchemaObject = `{"queryType":{"name":"Query"},"mutationType":null,"subscriptionType":null,` +
	`"types":[{"kind":"OBJECT","name":"Query","fields":[{"name":"hello","args":[],"type":{"kind":"SCALAR","name":"String","ofType":null},` +
	`"isDeprecated":false,"deprecationReason":null}],"inputFields":null,"interfaces":[],"enumValues":null,"possibleTypes":null},` +
	`{"kind":"SCALAR","name":"String"}],"directives":[]}`

type memorySchemaStore struct {
	mu    sync.Mutex
	items map[string]GraphQLSchema
}

func newMemorySchemaStore() *memorySchemaStore {
	return &memorySchemaStore{items: map[string]GraphQLSchema{}}
}

func (m *memorySchemaStore) View(_ context.Context, id string) (*GraphQLSchema, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if item, ok := m.items[id]; ok {
		return &item, nil
	}
	return nil, nil
}

func (m *memorySchemaStore) Create(_ context.Context, id string, entity *GraphQLSchema) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.items[id] = *entity
	return nil
}

func (m *memorySchemaStore) Delete(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.items, id)
	return nil
}

func schemaTestDocs(baseURL string) collection.DocsContent {
	return collection.DocsContent{
		Info: collection.CollectionInfo{Name: "Schema"},
		Auth: &collection.CollectionAuth{
			Type:   "bearer",
			Bearer: []collection.Property{{Id: "b1", Key: "token", Value: "{{token}}"}},
		},
		Variable: []collection.CollectionVar{
			{ID: "v1", Key: "base_url", Value: baseURL, Category: "BASE_URL", IsSelected: true},
			{ID: "v2", Key: "token", Value: "schema-token"},
			{ID: "v3", Key: "tenant", Value: "acme"},
		},
	}
}

func schemaTestRequest() restrequest.RequestResponse {
	return restrequest.RequestResponse{
		ID:     "req-gql",
		Method: "POST",
		URL: collection.RequestURL{
			Raw:   "/graphql",
			Query: []collection.Property{{Id: "q1", Key: "tenant", Value: "{{tenant}}"}},
		},
		Headers: []collection.Header{{Id: "h1", Key: "X-Tenant", Value: "{{tenant}}"}},
		Auth:    &collection.ReqAuth{AuthSource: "inherit"},
		Body: &collection.RequestBody{Mode: "graphql", GraphQL: map[string]any{
			"query": "query Mine { hello }", "variables": "{}",
		}},
	}
}

func setupSchemaRuntime(t *testing.T, handler http.HandlerFunc) (*Usecase, string, *memorySchemaStore, *httptest.Server) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	uc, col := setupTestRuntime(t, schemaTestDocs(server.URL))
	store := newMemorySchemaStore()
	uc.schemas = store
	return uc, col.ID, store, server
}

func TestIntrospectGraphQL_SendsResolvedRequestAndCachesSchema(t *testing.T) {
	var seen struct {
		method, path, tenant, auth, header, contentType string
		body                                            map[string]any
	}
	uc, collectionID, store, server := setupSchemaRuntime(t, func(w http.ResponseWriter, r *http.Request) {
		seen.method, seen.path, seen.tenant = r.Method, r.URL.Path, r.URL.Query().Get("tenant")
		seen.auth, seen.header, seen.contentType = r.Header.Get("Authorization"), r.Header.Get("X-Tenant"), r.Header.Get("Content-Type")
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &seen.body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"__schema":` + testSchemaObject + `}}`))
	})

	res, err := uc.IntrospectGraphQL(context.Background(), ExecuteRequest{CollectionID: collectionID, Request: schemaTestRequest()})
	if err != nil {
		t.Fatalf("IntrospectGraphQL() error = %v", err)
	}
	if res.Error != "" || res.Schema == nil || res.StatusCode != 200 {
		t.Fatalf("IntrospectGraphQL() = %+v", res)
	}
	if seen.method != "POST" || seen.path != "/graphql" || seen.tenant != "acme" {
		t.Fatalf("request = %s %s ?tenant=%s", seen.method, seen.path, seen.tenant)
	}
	if seen.auth != "Bearer schema-token" || seen.header != "acme" || !strings.HasPrefix(seen.contentType, "application/json") {
		t.Fatalf("headers auth=%q x-tenant=%q content-type=%q", seen.auth, seen.header, seen.contentType)
	}
	if q, _ := seen.body["query"].(string); !strings.Contains(q, "__schema") || seen.body["operationName"] != "IntrospectionQuery" {
		t.Fatalf("body = %#v, want the introspection query (not the request's own query)", seen.body)
	}
	schema := res.Schema
	if schema.Source != SchemaSourceIntrospection || schema.Origin != server.URL+"/graphql?tenant=acme" || schema.FetchedAt == 0 || schema.SDL != "" {
		t.Fatalf("schema = %+v", schema)
	}
	var stored map[string]json.RawMessage
	if err := json.Unmarshal([]byte(schema.IntrospectionJSON), &stored); err != nil || len(stored["__schema"]) == 0 {
		t.Fatalf("introspectionJson = %q (%v), want {\"__schema\": ...}", schema.IntrospectionJSON, err)
	}
	cached, err := uc.GetGraphQLSchema(context.Background(), collectionID, "req-gql")
	if err != nil || cached == nil || cached.IntrospectionJSON != schema.IntrospectionJSON {
		t.Fatalf("GetGraphQLSchema() = %+v, %v", cached, err)
	}
	if len(store.items) != 1 {
		t.Fatalf("store has %d schemas, want 1", len(store.items))
	}
}

func TestIntrospectGraphQL_ReportsUnusableReplies(t *testing.T) {
	cases := []struct {
		name        string
		status      int
		contentType string
		body        string
		want        string
	}{
		{name: "introspection disabled", status: 200, contentType: "application/json",
			body: `{"errors":[{"message":"GraphQL introspection is not allowed"}]}`,
			want: "rejected the introspection query (GraphQL introspection is not allowed). Introspection may be disabled"},
		{name: "non-JSON reply", status: 200, contentType: "text/html", body: "<html><body>Login</body></html>",
			want: "did not return JSON (HTTP 200 OK): <html><body>Login</body></html>"},
		{name: "HTTP error with JSON", status: 401, contentType: "application/json", body: `{"message":"unauthorized"}`,
			want: "Introspection failed: HTTP 401 Unauthorized"},
		{name: "schema without types", status: 200, contentType: "application/json", body: `{"data":{"__schema":{"queryType":{"name":"Query"},"types":[]}}}`,
			want: "not a valid schema: __schema.types is empty"},
		{name: "not GraphQL", status: 200, contentType: "application/json", body: `{"ok":true}`,
			want: "no data.__schema"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			uc, collectionID, store, _ := setupSchemaRuntime(t, func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", tc.contentType)
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			})
			res, err := uc.IntrospectGraphQL(context.Background(), ExecuteRequest{CollectionID: collectionID, Request: schemaTestRequest()})
			if err != nil {
				t.Fatalf("IntrospectGraphQL() error = %v, want an isolated error", err)
			}
			if res.Schema != nil || !strings.Contains(res.Error, tc.want) || res.StatusCode != tc.status {
				t.Fatalf("IntrospectGraphQL() = %+v, want error containing %q", res, tc.want)
			}
			if len(store.items) != 0 {
				t.Fatal("a failed introspection must not be cached")
			}
		})
	}
}

func TestIntrospectGraphQL_TimeoutCancelAndUnreachable(t *testing.T) {
	release := make(chan struct{})
	uc, collectionID, _, _ := setupSchemaRuntime(t, func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	})
	// Registered after the server's Close, so it runs first and unblocks the
	// handlers Close waits for.
	t.Cleanup(func() { close(release) })

	previous := introspectionTimeout
	introspectionTimeout = 150 * time.Millisecond
	t.Cleanup(func() { introspectionTimeout = previous })
	res, err := uc.IntrospectGraphQL(context.Background(), ExecuteRequest{CollectionID: collectionID, Request: schemaTestRequest()})
	if err != nil || !strings.Contains(res.Error, "did not answer the introspection query within 150ms") {
		t.Fatalf("timeout: IntrospectGraphQL() = %+v, %v", res, err)
	}

	introspectionTimeout = 10 * time.Second
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)
	if _, err := uc.IntrospectGraphQL(ctx, ExecuteRequest{CollectionID: collectionID, Request: schemaTestRequest()}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: error = %v, want context.Canceled", err)
	}

	closed := httptest.NewServer(http.NotFoundHandler())
	closedURL := closed.URL
	closed.Close()
	unreachable, col := setupTestRuntime(t, schemaTestDocs(closedURL))
	unreachable.schemas = newMemorySchemaStore()
	res, err = unreachable.IntrospectGraphQL(context.Background(), ExecuteRequest{CollectionID: col.ID, Request: schemaTestRequest()})
	if err != nil || !strings.HasPrefix(res.Error, "Could not reach the server") {
		t.Fatalf("unreachable: IntrospectGraphQL() = %+v, %v", res, err)
	}
}

func TestIntrospectGraphQL_ImportedFileTakesPriority(t *testing.T) {
	var calls atomic.Int32
	uc, collectionID, store, _ := setupSchemaRuntime(t, func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte(`{"data":{"__schema":` + testSchemaObject + `}}`))
	})
	imported := &GraphQLSchema{CollectionID: collectionID, RequestID: "req-gql", Source: SchemaSourceFile, Origin: "/tmp/schema.graphql", SDL: "type Query { a: Int }"}
	_ = store.Create(context.Background(), schemaKey(collectionID, "req-gql"), imported)

	res, err := uc.IntrospectGraphQL(context.Background(), ExecuteRequest{CollectionID: collectionID, Request: schemaTestRequest()})
	if err != nil || res.Schema == nil || res.Schema.Source != SchemaSourceFile || !strings.Contains(res.Error, "imported schema file is in use") {
		t.Fatalf("IntrospectGraphQL() = %+v, %v", res, err)
	}
	if calls.Load() != 0 {
		t.Fatal("introspection must not be sent while an imported schema is in use")
	}

	if err := uc.ClearGraphQLSchema(context.Background(), collectionID, "req-gql"); err != nil {
		t.Fatal(err)
	}
	if cached, _ := uc.GetGraphQLSchema(context.Background(), collectionID, "req-gql"); cached != nil {
		t.Fatalf("schema after clear = %+v", cached)
	}
	res, err = uc.IntrospectGraphQL(context.Background(), ExecuteRequest{CollectionID: collectionID, Request: schemaTestRequest()})
	if err != nil || res.Schema == nil || res.Schema.Source != SchemaSourceIntrospection || calls.Load() != 1 {
		t.Fatalf("after clear: IntrospectGraphQL() = %+v, %v (calls %d)", res, err, calls.Load())
	}
}

func writeSchemaFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestImportGraphQLSchema(t *testing.T) {
	uc, collectionID, _, _ := setupSchemaRuntime(t, http.NotFound)
	ctx := context.Background()

	sdl := "\ufeff\"\"\"Root\"\"\"\ntype Query {\n  user(id: ID!): User\n}\n\ntype User { id: ID! name: String }\n"
	res, err := uc.ImportGraphQLSchema(ctx, collectionID, "req-gql", writeSchemaFile(t, "schema.graphql", sdl))
	if err != nil || res.Warning != "" || res.Schema == nil {
		t.Fatalf("SDL import = %+v, %v", res, err)
	}
	if res.Schema.Source != SchemaSourceFile || !strings.HasSuffix(res.Schema.Origin, "schema.graphql") || !strings.HasPrefix(res.Schema.SDL, "\"\"\"Root") || res.Schema.IntrospectionJSON != "" {
		t.Fatalf("SDL schema = %+v", res.Schema)
	}
	if cached, _ := uc.GetGraphQLSchema(ctx, collectionID, "req-gql"); cached == nil || cached.SDL != res.Schema.SDL {
		t.Fatalf("cached = %+v", cached)
	}

	res, err = uc.ImportGraphQLSchema(ctx, collectionID, "req-gql", writeSchemaFile(t, "partial.graphqls", "type Query { user: Missing }\n"))
	if err != nil || !strings.Contains(res.Warning, "line 1") || !strings.Contains(res.Warning, "Missing") {
		t.Fatalf("semantic problem should import with a warning: %+v, %v", res, err)
	}

	res, err = uc.ImportGraphQLSchema(ctx, collectionID, "req-gql", writeSchemaFile(t, "schema.json", `{"data":{"__schema":`+testSchemaObject+`}}`))
	if err != nil || res.Schema == nil || !strings.HasPrefix(res.Schema.IntrospectionJSON, `{"__schema":{"queryType"`) || res.Schema.SDL != "" {
		t.Fatalf("introspection JSON import = %+v, %v", res, err)
	}

	invalid := []struct{ name, file, content, want string }{
		{"SDL syntax error", "broken.graphql", "type Query {\n  user(: ID): User\n}\n", "Invalid GraphQL schema: line 2, column"},
		{"JSON syntax error", "broken.json", "{\n  \"__schema\": {,}\n}", "Invalid introspection JSON: line 2, column"},
		{"JSON without __schema", "other.json", `{"data":{"user":{}}}`, `no "__schema" object`},
		{"empty file", "empty.graphql", "  \n", "The schema file is empty"},
		{"no type definitions", "comment.graphql", "# just a comment\n", "no GraphQL type definitions"},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			_, err := uc.ImportGraphQLSchema(ctx, collectionID, "req-gql", writeSchemaFile(t, tc.file, tc.content))
			if !localerror.IsInvalidData(err) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want InvalidData containing %q", err, tc.want)
			}
		})
	}
	if _, err := uc.ImportGraphQLSchema(ctx, collectionID, "req-gql", filepath.Join(t.TempDir(), "missing.graphql")); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("missing file error = %v", err)
	}
	// A failed import keeps the previous schema.
	if cached, _ := uc.GetGraphQLSchema(ctx, collectionID, "req-gql"); cached == nil || cached.IntrospectionJSON == "" {
		t.Fatalf("cached after failed imports = %+v", cached)
	}
}

func TestGraphQLSchemaRoundTripsThroughBoltRepository(t *testing.T) {
	boltDB, err := db.NewBoltDB(filepath.Join(t.TempDir(), "schemas.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = boltDB.Close() })
	repo, err := db.NewRepository[GraphQLSchema](boltDB.DB(), db.WithBucketName("GraphQLSchema"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	in := GraphQLSchema{CollectionID: "c", RequestID: "r", Source: SchemaSourceIntrospection, Origin: "https://x/graphql", FetchedAt: 42, IntrospectionJSON: `{"__schema":{}}`}
	if err := repo.Create(ctx, schemaKey("c", "r"), &in); err != nil {
		t.Fatal(err)
	}
	out, err := repo.View(ctx, schemaKey("c", "r"))
	if err != nil || out == nil || *out != in {
		t.Fatalf("View() = %+v, %v", out, err)
	}
	if err := repo.Delete(ctx, schemaKey("c", "r")); err != nil {
		t.Fatal(err)
	}
	if out, _ := repo.View(ctx, schemaKey("c", "r")); out != nil {
		t.Fatalf("after delete = %+v", out)
	}
}

func TestSchemaRPCsWithoutStoreFailCleanly(t *testing.T) {
	uc, col := setupTestRuntime(t, schemaTestDocs("http://127.0.0.1:1"))
	if _, err := uc.GetGraphQLSchema(context.Background(), col.ID, "r"); err == nil {
		t.Fatal("GetGraphQLSchema without a store should fail")
	}
}

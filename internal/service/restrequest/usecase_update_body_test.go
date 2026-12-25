package restrequest

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/rdhmuhammad/apitester/internal/domain"
	collectionService "github.com/rdhmuhammad/apitester/internal/service/collection"
	"github.com/rdhmuhammad/apitester/pkg/db"
	"github.com/rdhmuhammad/apitester/pkg/logger"
)

func newBodyTestUsecase(t *testing.T, body *collectionService.RequestBody) (*Usecase, string, string) {
	t.Helper()
	t.Setenv("LOG_LEVEL", "disabled")
	tempDir := t.TempDir()
	collectionPath := filepath.Join(tempDir, "collection.json")
	docs := collectionService.DocsContent{
		Item: []collectionService.CollectionItem{
			{ID: "request-id", Name: "Req", Request: &collectionService.Request{Method: "POST", Body: body}},
		},
	}
	content, err := json.MarshalIndent(docs, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(collectionPath, content, 0644); err != nil {
		t.Fatal(err)
	}
	boltDB, err := db.NewBoltDB(filepath.Join(tempDir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = boltDB.Close() })

	lg := logger.DefaultLogger().Build()
	usecase := NewUsecase(&lg, boltDB.DB())
	collection := domain.Collection{ID: "collection-id", Path: collectionPath}
	if err := usecase.CollectionRepo.Create(context.Background(), collection.ID, &collection); err != nil {
		t.Fatal(err)
	}
	return usecase, collection.ID, collectionPath
}

func readSavedBody(t *testing.T, path string) *collectionService.RequestBody {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved collectionService.DocsContent
	if err := json.Unmarshal(content, &saved); err != nil {
		t.Fatal(err)
	}
	item := findRequest(saved.Item, "request-id")
	if item == nil || item.Request == nil {
		t.Fatal("request not found in saved collection")
	}
	return item.Request.Body
}

func gqlField(t *testing.T, body *collectionService.RequestBody, key string) (string, bool) {
	t.Helper()
	m, ok := body.GraphQL.(map[string]any)
	if !ok {
		t.Fatalf("body.graphql = %#v, want an object", body.GraphQL)
	}
	v, ok := m[key].(string)
	return v, ok
}

func TestUpdateGraphQLBodyPersistsAndRecordsHistory(t *testing.T) {
	usecase, collectionID, path := newBodyTestUsecase(t, &collectionService.RequestBody{Mode: "raw", Raw: `{"a":1}`})
	ctx := context.Background()

	res, err := usecase.UpdateGraphQLBody(ctx, collectionID, "request-id", UpdateGraphQLBodyRequest{
		Query:     "query Q($id: ID!) { user(id: $id) { name } }",
		Variables: `{"id": "{{userId}}"}`,
	})
	if err != nil {
		t.Fatalf("UpdateGraphQLBody() error = %v", err)
	}
	if res.Body == nil || res.Body.Mode != "graphql" {
		t.Fatalf("response body = %#v, want mode graphql", res.Body)
	}

	saved := readSavedBody(t, path)
	if saved.Mode != "graphql" {
		t.Fatalf("saved mode = %q, want graphql", saved.Mode)
	}
	if q, _ := gqlField(t, saved, "query"); q != "query Q($id: ID!) { user(id: $id) { name } }" {
		t.Fatalf("saved query = %q", q)
	}
	if v, _ := gqlField(t, saved, "variables"); v != `{"id": "{{userId}}"}` {
		t.Fatalf("saved variables = %q, want the raw string with the placeholder", v)
	}
	if saved.Raw != `{"a":1}` {
		t.Fatalf("saved raw = %q, want the JSON body kept as in Postman", saved.Raw)
	}

	history, err := usecase.HistoryRepo.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, h := range history {
		if h.Operation == "update_body_graphql" && h.RequestID == "request-id" && h.Field == "request.body" {
			found = true
		}
	}
	if !found {
		t.Fatalf("history = %#v, want an update_body_graphql entry", history)
	}
}

func TestBodyModeSwitchesKeepOtherModesContent(t *testing.T) {
	usecase, collectionID, path := newBodyTestUsecase(t, &collectionService.RequestBody{
		Mode:    "graphql",
		GraphQL: map[string]any{"query": "{ me { id } }", "variables": ""},
	})
	ctx := context.Background()

	if _, err := usecase.UpdateJSONBody(ctx, collectionID, "request-id", UpdateJSONBodyRequest{Raw: `{"x":true}`}); err != nil {
		t.Fatal(err)
	}
	saved := readSavedBody(t, path)
	if saved.Mode != "raw" || saved.Raw != `{"x":true}` {
		t.Fatalf("after JSON edit body = %#v", saved)
	}
	if q, _ := gqlField(t, saved, "query"); q != "{ me { id } }" {
		t.Fatalf("GraphQL query lost on switch to JSON: %q", q)
	}

	if _, err := usecase.UpdateFormDataBody(ctx, collectionID, "request-id", UpdateFormDataBodyRequest{
		FormData: []collectionService.Property{{Id: "f1", Key: "k", Value: "v", Type: "text"}},
	}); err != nil {
		t.Fatal(err)
	}
	saved = readSavedBody(t, path)
	if saved.Mode != "formdata" || len(saved.FormData) != 1 || saved.Raw != `{"x":true}` {
		t.Fatalf("after form-data edit body = %#v", saved)
	}

	if _, err := usecase.UpdateGraphQLBody(ctx, collectionID, "request-id", UpdateGraphQLBodyRequest{Query: "{ me { name } }"}); err != nil {
		t.Fatal(err)
	}
	saved = readSavedBody(t, path)
	if saved.Mode != "graphql" || saved.Raw != `{"x":true}` || len(saved.FormData) != 1 {
		t.Fatalf("after GraphQL edit body = %#v", saved)
	}
	if q, _ := gqlField(t, saved, "query"); q != "{ me { name } }" {
		t.Fatalf("saved query = %q", q)
	}
}

func TestUpdateGraphQLBodyOperationName(t *testing.T) {
	usecase, collectionID, path := newBodyTestUsecase(t, &collectionService.RequestBody{
		Mode:    "graphql",
		GraphQL: map[string]any{"query": "query A { a } query B { b }", "variables": "", "operationName": "B"},
	})
	ctx := context.Background()
	query := "query A { a } query B { b }"

	// Unset keeps the stored operation name.
	if _, err := usecase.UpdateGraphQLBody(ctx, collectionID, "request-id", UpdateGraphQLBodyRequest{Query: query}); err != nil {
		t.Fatal(err)
	}
	if op, _ := gqlField(t, readSavedBody(t, path), "operationName"); op != "B" {
		t.Fatalf("operationName = %q, want B kept", op)
	}

	a := "A"
	if _, err := usecase.UpdateGraphQLBody(ctx, collectionID, "request-id", UpdateGraphQLBodyRequest{Query: query, OperationName: &a}); err != nil {
		t.Fatal(err)
	}
	if op, _ := gqlField(t, readSavedBody(t, path), "operationName"); op != "A" {
		t.Fatalf("operationName = %q, want A", op)
	}

	empty := ""
	if _, err := usecase.UpdateGraphQLBody(ctx, collectionID, "request-id", UpdateGraphQLBodyRequest{Query: query, OperationName: &empty}); err != nil {
		t.Fatal(err)
	}
	if op, ok := gqlField(t, readSavedBody(t, path), "operationName"); ok {
		t.Fatalf("operationName = %q, want it cleared", op)
	}
}

func TestUpdateGraphQLBodyRejectsSocketRequest(t *testing.T) {
	usecase, collectionID, path := newBodyTestUsecase(t, nil)
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var docs collectionService.DocsContent
	if err := json.Unmarshal(content, &docs); err != nil {
		t.Fatal(err)
	}
	docs.Item[0].Request.Type = "websocket"
	content, _ = json.Marshal(docs)
	if err := os.WriteFile(path, content, 0644); err != nil {
		t.Fatal(err)
	}

	if _, err := usecase.UpdateGraphQLBody(context.Background(), collectionID, "request-id", UpdateGraphQLBodyRequest{Query: "{ a }"}); err == nil {
		t.Fatal("UpdateGraphQLBody() on a socket request error = nil, want an error")
	}
}

func TestUpdateGraphQLBodySubscriptionURL(t *testing.T) {
	usecase, collectionID, path := newBodyTestUsecase(t, &collectionService.RequestBody{
		Mode:    "graphql",
		GraphQL: map[string]any{"query": "subscription { tick }", "variables": "", "subscriptionUrl": "wss://rt.example.test/ws"},
	})
	ctx := context.Background()
	query := "subscription { tick }"

	if _, err := usecase.UpdateGraphQLBody(ctx, collectionID, "request-id", UpdateGraphQLBodyRequest{Query: query}); err != nil {
		t.Fatal(err)
	}
	if u, _ := gqlField(t, readSavedBody(t, path), "subscriptionUrl"); u != "wss://rt.example.test/ws" {
		t.Fatalf("subscriptionUrl = %q, want it kept", u)
	}

	next := " /subscriptions "
	if _, err := usecase.UpdateGraphQLBody(ctx, collectionID, "request-id", UpdateGraphQLBodyRequest{Query: query, SubscriptionURL: &next}); err != nil {
		t.Fatal(err)
	}
	if u, _ := gqlField(t, readSavedBody(t, path), "subscriptionUrl"); u != "/subscriptions" {
		t.Fatalf("subscriptionUrl = %q, want /subscriptions (trimmed)", u)
	}

	empty := ""
	if _, err := usecase.UpdateGraphQLBody(ctx, collectionID, "request-id", UpdateGraphQLBodyRequest{Query: query, SubscriptionURL: &empty}); err != nil {
		t.Fatal(err)
	}
	if u, ok := gqlField(t, readSavedBody(t, path), "subscriptionUrl"); ok {
		t.Fatalf("subscriptionUrl = %q, want it cleared", u)
	}
}

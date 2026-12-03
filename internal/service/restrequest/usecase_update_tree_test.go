package restrequest

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/rdhmuhammad/apitester/internal/domain"
	collectionService "github.com/rdhmuhammad/apitester/internal/service/collection"
	"github.com/rdhmuhammad/apitester/pkg/db"
	"github.com/rdhmuhammad/apitester/pkg/logger"
)

func setupUpdateTreeTestUsecase(t *testing.T, docs collectionService.DocsContent) (*Usecase, string, string) {
	t.Helper()
	t.Setenv("LOG_LEVEL", "disabled")
	tempDir := t.TempDir()
	collectionPath := filepath.Join(tempDir, "collection.json")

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
	t.Cleanup(func() {
		boltDB.Close()
	})

	lg := logger.DefaultLogger().Build()
	usecase := NewUsecase(&lg, boltDB.DB())
	collection := domain.Collection{ID: "col-1", Path: collectionPath}
	if err := usecase.CollectionRepo.Create(context.Background(), collection.ID, &collection); err != nil {
		t.Fatal(err)
	}

	return usecase, collection.ID, collectionPath
}

func TestMixedCollectionSurvivesSocketEditAndReorder(t *testing.T) {
	ws := collectionService.Request{
		Type:     "websocket",
		URL:      collectionService.RequestURL{Raw: "wss://echo.example/ws"},
		Header:   []collectionService.Header{{Key: "X-Trace", Value: "{{trace}}"}},
		Messages: []collectionService.SocketMessage{{Name: "Greeting", Format: "text", Payload: "Hello"}, {Name: "JSON", Format: "json", Payload: `{"hello":true}`}},
	}
	sio := collectionService.Request{
		Type:      "socketio",
		URL:       collectionService.RequestURL{Raw: "{{chatUrl}}", Host: []string{"{{chatUrl}}"}},
		Header:    []collectionService.Header{{Key: "Authorization", Value: "Bearer {{chatToken}}"}},
		Messages:  []collectionService.SocketMessage{{Name: "Send greeting", Event: "message", Args: []json.RawMessage{json.RawMessage(`{"text":"Hello"}`), json.RawMessage(`42`)}, Ack: true}},
		Listeners: []collectionService.SocketListener{{Event: "message", Enabled: true}, {Event: "typing", Enabled: false}},
	}
	docs := collectionService.DocsContent{Item: []collectionService.CollectionItem{{
		ID: "folder", Name: "Chat", Item: []collectionService.CollectionItem{
			{ID: "http", Name: "Health", Request: &collectionService.Request{Method: "GET", URL: collectionService.RequestURL{Raw: "https://example.com/health"}}},
			{ID: "ws", Name: "Echo", Request: &ws},
			{ID: "sio", Name: "User", Request: &sio},
		},
	}}}
	usecase, collectionID, path := setupUpdateTreeTestUsecase(t, docs)
	ctx := context.Background()

	read, err := usecase.Get(ctx, collectionID, "sio")
	if err != nil || read.Type != "socketio" || read.URL.Raw != sio.URL.Raw || !sameJSON(t, read.Messages, sio.Messages) || !reflect.DeepEqual(read.Listeners, sio.Listeners) || read.Auth != nil {
		t.Fatalf("Get socket request = %+v, %v", read, err)
	}

	sio.Messages[0].Ack = false
	sio.Messages[0].Args = append(sio.Messages[0].Args, json.RawMessage(`true`))
	sio.Listeners[1].Enabled = true
	updated, err := usecase.UpdateSocketRequest(ctx, collectionID, "sio", UpdateSocketRequestPayload{
		URL: sio.URL, Headers: sio.Header, Messages: sio.Messages, Listeners: sio.Listeners,
	})
	if err != nil || updated.Type != "socketio" || !sameJSON(t, updated.Messages, sio.Messages) {
		t.Fatalf("UpdateSocketRequest = %+v, %v", updated, err)
	}
	if _, err := usecase.UpdateMethod(ctx, collectionID, "ws", UpdateMethodRequest{Method: "POST"}); err == nil {
		t.Fatal("HTTP update unexpectedly accepted WebSocket request")
	}
	if _, err := usecase.RenameItem(ctx, collectionID, "http", UpdateNameRequest{Name: "Health check"}); err != nil {
		t.Fatal(err)
	}
	if _, err := usecase.UpdateTree(ctx, collectionID, []UpdateTreeItem{{ID: "folder", Item: []UpdateTreeItem{{ID: "sio"}, {ID: "http"}, {ID: "ws"}}}}); err != nil {
		t.Fatal(err)
	}

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved collectionService.DocsContent
	if err := json.Unmarshal(content, &saved); err != nil {
		t.Fatal(err)
	}
	items := saved.Item[0].Item
	if len(items) != 3 || items[0].ID != "sio" || items[1].ID != "http" || items[2].ID != "ws" || items[1].Name != "Health check" || items[1].Request.Type != "" {
		t.Fatalf("mixed tree changed unexpectedly: %+v", items)
	}
	if !sameJSON(t, items[0].Request, sio) || !sameJSON(t, items[2].Request, ws) {
		t.Fatalf("socket request fields changed during save: socketio=%+v websocket=%+v", items[0].Request, items[2].Request)
	}
	var raw map[string]any
	if err := json.Unmarshal(content, &raw); err != nil {
		t.Fatal(err)
	}
	children := raw["item"].([]any)[0].(map[string]any)["item"].([]any)
	if _, typed := children[1].(map[string]any)["request"].(map[string]any)["type"]; typed {
		t.Fatal("legacy HTTP request acquired a type field")
	}
}

func sameJSON(t *testing.T, got, want any) bool {
	t.Helper()
	gotJSON, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	wantJSON, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	return bytes.Equal(gotJSON, wantJSON)
}

func TestUpdateTree_ReorderAndPreserveFields(t *testing.T) {
	docs := collectionService.DocsContent{
		Item: []collectionService.CollectionItem{
			{
				ID:   "req-1",
				Name: "Request 1",
				Request: &collectionService.Request{
					Method: "GET",
					URL: collectionService.RequestURL{
						Raw: "https://api.example.com/1",
					},
				},
			},
			{
				ID:   "folder-1",
				Name: "Folder 1",
				Item: []collectionService.CollectionItem{
					{
						ID:   "req-2",
						Name: "Request 2",
						Request: &collectionService.Request{
							Method: "POST",
							URL: collectionService.RequestURL{
								Raw: "https://api.example.com/2",
							},
						},
					},
				},
			},
			{
				ID:   "req-3",
				Name: "Request 3",
				Request: &collectionService.Request{
					Method: "DELETE",
				},
			},
		},
	}

	usecase, colID, colPath := setupUpdateTreeTestUsecase(t, docs)

	// Move req-2 out of folder-1 to root, move req-1 into folder-1, and omit req-3 (pruning/delete)
	newTree := []UpdateTreeItem{
		{
			ID: "req-2",
		},
		{
			ID: "folder-1",
			Item: []UpdateTreeItem{
				{ID: "req-1"},
			},
		},
	}

	ctx := context.Background()
	res, err := usecase.UpdateTree(ctx, colID, newTree)
	if err != nil {
		t.Fatalf("UpdateTree failed: %v", err)
	}

	if len(res.Item) != 2 {
		t.Fatalf("expected 2 root items, got %d", len(res.Item))
	}
	if res.Version == "" {
		t.Errorf("expected version to be non-empty")
	}

	// First item: req-2
	if res.Item[0].ID != "req-2" || res.Item[0].Name != "Request 2" || res.Item[0].Request == nil || res.Item[0].Request.Method != "POST" {
		t.Errorf("req-2 not preserved correctly: %+v", res.Item[0])
	}

	// Second item: folder-1 containing req-1
	if res.Item[1].ID != "folder-1" || res.Item[1].Name != "Folder 1" {
		t.Errorf("folder-1 not preserved correctly: %+v", res.Item[1])
	}
	if len(res.Item[1].Item) != 1 || res.Item[1].Item[0].ID != "req-1" || res.Item[1].Item[0].Name != "Request 1" {
		t.Errorf("nested req-1 not preserved correctly: %+v", res.Item[1].Item)
	}

	// Verify file was written to disk
	savedBytes, err := os.ReadFile(colPath)
	if err != nil {
		t.Fatal(err)
	}
	var savedDocs collectionService.DocsContent
	if err := json.Unmarshal(savedBytes, &savedDocs); err != nil {
		t.Fatal(err)
	}
	if len(savedDocs.Item) != 2 {
		t.Fatalf("expected 2 saved items, got %d", len(savedDocs.Item))
	}
	if savedDocs.Item[0].ID != "req-2" {
		t.Errorf("expected first saved item to be req-2, got %s", savedDocs.Item[0].ID)
	}
	if savedDocs.Item[1].Item[0].ID != "req-1" {
		t.Errorf("expected folder child to be req-1, got %s", savedDocs.Item[1].Item[0].ID)
	}

	// Verify collection history recorded
	histories, err := usecase.HistoryRepo.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(histories) != 1 {
		t.Fatalf("expected 1 history record, got %d", len(histories))
	}
	if histories[0].Operation != "update_tree" || histories[0].Field != "item" {
		t.Errorf("unexpected history record: %+v", histories[0])
	}
}

func TestUpdateTree_ItemNotFound(t *testing.T) {
	docs := collectionService.DocsContent{
		Item: []collectionService.CollectionItem{
			{ID: "req-1", Name: "Request 1"},
		},
	}

	usecase, colID, _ := setupUpdateTreeTestUsecase(t, docs)

	newTree := []UpdateTreeItem{
		{ID: "unknown-id"},
	}

	_, err := usecase.UpdateTree(context.Background(), colID, newTree)
	if err == nil {
		t.Fatalf("expected error for unknown item id, got nil")
	}
}

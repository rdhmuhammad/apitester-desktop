package tree

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/rdhmuhammad/apitester/internal/domain"
	collectionService "github.com/rdhmuhammad/apitester/internal/service/collection"
	"github.com/rdhmuhammad/apitester/pkg/db"
	"github.com/rdhmuhammad/apitester/pkg/localerror"
	"github.com/rdhmuhammad/apitester/pkg/logger"
)

func setupTreeUsecase(t *testing.T) (*Usecase, string) {
	t.Helper()
	t.Setenv("LOG_LEVEL", "disabled")
	tempDir := t.TempDir()

	boltDB, err := db.NewBoltDB(filepath.Join(tempDir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = boltDB.Close() })

	lg := logger.DefaultLogger().Build()
	return NewUsecase(&lg, boltDB.DB()), tempDir
}

func TestGetRequestTree_NoActiveCollectionReturnsInvalidData(t *testing.T) {
	uc, _ := setupTreeUsecase(t)

	_, err := uc.GetRequestTree(context.Background())
	if !localerror.IsInvalidData(err) {
		t.Fatalf("expected InvalidDataError when no collection is active, got %v", err)
	}
}

func TestGetRequestTree_BuildsFolderAndRequestNodes(t *testing.T) {
	uc, tempDir := setupTreeUsecase(t)
	ctx := context.Background()

	colPath := filepath.Join(tempDir, "collection.json")
	docs := collectionService.DocsContent{
		Info: collectionService.CollectionInfo{Name: "API"},
		Item: []collectionService.CollectionItem{
			{
				ID:   "fold-1",
				Name: "Users",
				Item: []collectionService.CollectionItem{
					{
						ID:      "req-1",
						Name:    "Get User",
						Request: &collectionService.Request{Method: "get"},
					},
				},
			},
		},
	}
	data, _ := json.Marshal(docs)
	if err := os.WriteFile(colPath, data, 0644); err != nil {
		t.Fatal(err)
	}

	col := domain.Collection{ID: "col-1", Name: "API", Path: colPath, IsSelected: true}
	if err := uc.CollectionRepo.Create(ctx, col.ID, &col); err != nil {
		t.Fatal(err)
	}

	nodes, err := uc.GetRequestTree(ctx)
	if err != nil {
		t.Fatalf("GetRequestTree failed: %v", err)
	}
	if len(nodes) != 1 || nodes[0].Category != "FOLD" || len(nodes[0].Item) != 1 {
		t.Fatalf("unexpected tree nodes: %+v", nodes)
	}
	if nodes[0].Item[0].Category != "REQ" || nodes[0].Item[0].Method != "GET" {
		t.Fatalf("unexpected request node: %+v", nodes[0].Item[0])
	}
}

func TestGetTestSuiteTree_ReadsHttpFilesWithContext(t *testing.T) {
	uc, tempDir := setupTreeUsecase(t)
	ctx := context.Background()

	suiteDir := filepath.Join(tempDir, "tests")
	if err := os.MkdirAll(suiteDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(suiteDir, "auth.http"), []byte("### Login\nGET /login\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(suiteDir, "notes.txt"), []byte("ignore"), 0644); err != nil {
		t.Fatal(err)
	}

	suite := domain.TestSuite{ID: "suite-1", Path: suiteDir}
	if err := uc.testRepo.Create(ctx, suite.ID, &suite); err != nil {
		t.Fatal(err)
	}
	col := domain.Collection{ID: "col-1", TestSuiteID: suite.ID, IsSelected: true}
	if err := uc.CollectionRepo.Create(ctx, col.ID, &col); err != nil {
		t.Fatal(err)
	}

	nodes, err := uc.GetTestSuiteTree(ctx, col.ID)
	if err != nil {
		t.Fatalf("GetTestSuiteTree failed: %v", err)
	}
	if len(nodes) != 1 || nodes[0].ID != "auth.http" || nodes[0].Name != "auth" || nodes[0].Category != "TESTSUITE" {
		t.Fatalf("unexpected test suite nodes: %+v", nodes)
	}
}

func TestBuildRequestTree_BodyModeLabelsHTTPRequestsOnly(t *testing.T) {
	nodes := buildRequestTree([]collectionService.CollectionItem{
		{ID: "gql", Name: "GraphQL", Request: &collectionService.Request{Method: "post", Body: &collectionService.RequestBody{Mode: "graphql"}}},
		{ID: "raw", Name: "JSON", Request: &collectionService.Request{Method: "post", Body: &collectionService.RequestBody{Mode: "raw"}}},
		{ID: "nobody", Name: "No body", Request: &collectionService.Request{Method: "get"}},
		{ID: "ws", Name: "Socket", Request: &collectionService.Request{Type: "websocket", Body: &collectionService.RequestBody{Mode: "graphql"}}},
	})
	want := map[string]string{"gql": "graphql", "raw": "raw", "nobody": "", "ws": ""}
	for _, node := range nodes {
		if node.BodyMode != want[node.ID] {
			t.Fatalf("node %s bodyMode = %q, want %q", node.ID, node.BodyMode, want[node.ID])
		}
	}
}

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

func TestGet_ResponseWithoutOriginalRequestDoesNotPanic(t *testing.T) {
	t.Setenv("LOG_LEVEL", "disabled")
	tempDir := t.TempDir()
	colPath := filepath.Join(tempDir, "collection.json")

	docs := collectionService.DocsContent{
		Info: collectionService.CollectionInfo{Name: "API"},
		Item: []collectionService.CollectionItem{
			{
				ID:   "req-1",
				Name: "Health",
				Request: &collectionService.Request{
					Method: "GET",
					URL:    collectionService.RequestURL{Raw: "https://api.example.com/health", Host: []string{"https://api.example.com"}},
				},
				Response: []collectionService.CollectionResponse{
					{
						ID:              "resp-1",
						Name:            "200 OK",
						Status:          "OK",
						Code:            200,
						OriginalRequest: nil,
					},
				},
			},
		},
	}
	data, _ := json.MarshalIndent(docs, "", "  ")
	if err := os.WriteFile(colPath, data, 0644); err != nil {
		t.Fatal(err)
	}

	boltDB, err := db.NewBoltDB(filepath.Join(tempDir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = boltDB.Close() })

	lg := logger.DefaultLogger().Build()
	uc := NewUsecase(&lg, boltDB.DB())
	col := domain.Collection{ID: "col-1", Name: "API", Path: colPath, IsSelected: true}
	if err := uc.CollectionRepo.Create(context.Background(), col.ID, &col); err != nil {
		t.Fatal(err)
	}

	res, err := uc.Get(context.Background(), col.ID, "req-1")
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if len(res.Responses) != 1 || res.Responses[0].ID != "resp-1" {
		t.Fatalf("unexpected responses: %+v", res.Responses)
	}
}

package environment

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/rdhmuhammad/apitester/internal/domain"
	"github.com/rdhmuhammad/apitester/pkg/db"
	"github.com/rdhmuhammad/apitester/pkg/localerror"
	"github.com/rdhmuhammad/apitester/pkg/logger"
)

func setupEnvironmentUsecase(t *testing.T) (*Usecase, string, string) {
	t.Helper()
	t.Setenv("LOG_LEVEL", "disabled")
	tempDir := t.TempDir()

	boltDB, err := db.NewBoltDB(filepath.Join(tempDir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = boltDB.Close() })

	lg := logger.DefaultLogger().Build()
	uc := NewUsecase(&lg, boltDB.DB())

	colPath := filepath.Join(tempDir, "workspace", "collection.json")
	if err := os.MkdirAll(filepath.Dir(colPath), 0755); err != nil {
		t.Fatal(err)
	}
	col := domain.Collection{ID: "col-1", Name: "Test", Path: colPath}
	if err := uc.collectionRepo.Create(context.Background(), col.ID, &col); err != nil {
		t.Fatal(err)
	}
	return uc, col.ID, colPath
}

func TestWriteEnvironments_CreatesMissingDirectoryAndRoundTrips(t *testing.T) {
	uc, colID, colPath := setupEnvironmentUsecase(t)
	ctx := context.Background()

	// Write before ReadEnvironments — tests/ directory does not exist yet.
	req := WriteEnvironmentsRequest{
		Environments: []EnvironmentEntry{
			{
				Name:      "local",
				Variables: map[string]string{"baseUrl": "http://localhost:8080"},
			},
		},
	}
	if err := uc.WriteEnvironments(ctx, colID, req); err != nil {
		t.Fatalf("WriteEnvironments failed: %v", err)
	}

	if _, err := os.Stat(envFilePath(colPath)); err != nil {
		t.Fatalf("expected env file on disk: %v", err)
	}

	res, err := uc.ReadEnvironments(ctx, colID)
	if err != nil {
		t.Fatalf("ReadEnvironments failed: %v", err)
	}
	if len(res.Environments) != 1 || res.Environments[0].Name != "local" || res.Environments[0].Variables["baseUrl"] != "http://localhost:8080" {
		t.Fatalf("unexpected environments: %+v", res.Environments)
	}
}

func TestReadEnvironments_NotFoundAndCreatesDefaultFile(t *testing.T) {
	uc, colID, colPath := setupEnvironmentUsecase(t)
	ctx := context.Background()

	if _, err := uc.ReadEnvironments(ctx, "missing-col"); !localerror.IsInvalidData(err) {
		t.Fatalf("expected InvalidDataError for missing collection, got %v", err)
	}

	res, err := uc.ReadEnvironments(ctx, colID)
	if err != nil {
		t.Fatalf("ReadEnvironments failed: %v", err)
	}
	if len(res.Environments) != 0 {
		t.Fatalf("expected empty environments, got %+v", res.Environments)
	}
	if _, err := os.Stat(envFilePath(colPath)); err != nil {
		t.Fatalf("expected default env file created: %v", err)
	}
}

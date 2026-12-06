package collection

import (
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
	service "github.com/rdhmuhammad/apitester/internal/service/collection"
	"github.com/rdhmuhammad/apitester/pkg/cio"
	"github.com/rdhmuhammad/apitester/pkg/db"
	"github.com/rdhmuhammad/apitester/pkg/logger"
)

func TestCollectionRefreshPayload(t *testing.T) {
	payload := CollectionRefreshPayload{}
	payload.From(map[string]any{"refresh": true, "scope": "list", "selected_changed": true})
	if !payload.Refresh || payload.Scope != "list" || !payload.SelectedChanged {
		t.Fatalf("unexpected parsed payload: %+v", payload)
	}

	payload2 := CollectionRefreshPayload{}
	payload2.From(map[string]any{"refresh": false})
	if payload2.Refresh || payload2.Scope != "" || payload2.SelectedChanged {
		t.Fatalf("unexpected parsed payload2: %+v", payload2)
	}
}

func TestCollectionSocketCreationAndOnSpace(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")
	boltDB, err := db.NewBoltDB(dbPath)
	if err != nil {
		t.Fatalf("failed to create bolt db: %v", err)
	}
	defer boltDB.Close()

	lg := logger.DefaultLogger().Build()
	t.Cleanup(func() { service.SetOnListChange(nil) })
	sock := NewCollectionSocket(&lg, boltDB.DB())
	if sock == nil {
		t.Fatal("expected non-nil CollectionSocket")
	}

	gin.SetMode(gin.TestMode)
	engine := gin.New()
	io := cio.New(engine)
	sock.OnSpace(io.NewSpace)
	if sock.space == nil {
		t.Fatal("expected sock.space to be initialized after OnSpace")
	}

	// Should not panic when NotifyRefresh or NotifyListChange is called
	sock.NotifyRefresh(true)
	sock.NotifyListChange(service.ListChangeEvent{SelectedChanged: true})
}

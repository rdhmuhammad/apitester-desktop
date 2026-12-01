package docsocket

import (
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/rdhmuhammad/apitester/pkg/cio"
	"github.com/rdhmuhammad/apitester/pkg/db"
	"github.com/rdhmuhammad/apitester/pkg/logger"
)

func TestDocumentContentEditPayloadFrom(t *testing.T) {
	valid := DocumentContentEditPayload{}
	valid.From(map[string]any{
		"id":       "docs/readme.md",
		"content":  "hello",
		"startPos": 2,
		"length":   3,
	})
	if valid.decodeErr != nil {
		t.Fatalf("unexpected decodeErr: %v", valid.decodeErr)
	}
	if valid.ID != "docs/readme.md" || valid.Content != "hello" || valid.StartPos != 2 || valid.Length != 3 {
		t.Fatalf("unexpected decoded payload: %+v", valid.EditDocumentContentRequest)
	}

	invalid := DocumentContentEditPayload{}
	invalid.From(map[string]any{
		"id":       "docs/readme.md",
		"startPos": "not-an-int",
	})
	if invalid.decodeErr == nil {
		t.Fatal("expected decodeErr for malformed startPos, got nil")
	}

	empty := DocumentContentEditPayload{}
	empty.From()
	if empty.decodeErr != nil {
		t.Fatalf("expected nil decodeErr for empty message, got %v", empty.decodeErr)
	}
}

func TestDocumentRefreshPayloadFrom(t *testing.T) {
	p1 := DocumentRefreshPayload{}
	p1.From(true)
	if !p1.Refresh {
		t.Fatal("expected Refresh true from bool")
	}

	p2 := DocumentRefreshPayload{}
	p2.From(map[string]any{"refresh": true})
	if !p2.Refresh {
		t.Fatal("expected Refresh true from map")
	}
}

func TestDocumentationSocketCreationAndOnSpace(t *testing.T) {
	tmpDir := t.TempDir()
	boltDB, err := db.NewBoltDB(filepath.Join(tmpDir, "test.db"))
	if err != nil {
		t.Fatalf("failed to create bolt db: %v", err)
	}
	defer boltDB.Close()

	lg := logger.DefaultLogger().Build()
	sock := NewDocumentationSocket(&lg, boltDB.DB())
	if sock == nil {
		t.Fatal("expected non-nil DocumentationSocket")
	}

	gin.SetMode(gin.TestMode)
	engine := gin.New()
	io := cio.New(engine)
	sock.OnSpace(io.NewSpace)
	if sock.space == nil {
		t.Fatal("expected sock.space initialized after OnSpace")
	}

	sock.NotifyRefresh(true)
}

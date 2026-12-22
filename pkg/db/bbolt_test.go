package db

import (
	"path/filepath"
	"testing"
)

func TestNewBoltDB(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "nested", "collection.db")
	bolt, err := NewBoltDB(dbPath)
	if err != nil {
		t.Fatalf("NewBoltDB failed: %v", err)
	}
	if bolt.DB() == nil {
		t.Fatal("expected non-nil *bbolt.DB")
	}
	if err := bolt.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
}

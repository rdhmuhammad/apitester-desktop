package db

import (
	"context"
	"path/filepath"
	"testing"

	"go.etcd.io/bbolt"
)

type testItem struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func TestNewRepositoryNilDB(t *testing.T) {
	if _, err := NewRepository[testItem](nil); err == nil {
		t.Fatal("expected error for nil bbolt.DB")
	}
}

func TestRepositoryCRUDAndMissingBucket(t *testing.T) {
	boltDB, err := NewBoltDB(filepath.Join(t.TempDir(), "repo.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer boltDB.Close()

	repo, err := NewRepository[testItem](boltDB.DB(), WithBucketName("items"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	if err := repo.Create(ctx, "1", &testItem{ID: "1", Name: "alpha"}); err != nil {
		t.Fatal(err)
	}
	got, err := repo.View(ctx, "1")
	if err != nil || got == nil || got.Name != "alpha" {
		t.Fatalf("unexpected View result: got=%+v err=%v", got, err)
	}

	exists, err := repo.Exists(ctx, "1")
	if err != nil || !exists {
		t.Fatalf("expected Exists=true, got %v err=%v", exists, err)
	}

	list, err := repo.List(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("expected 1 item, got %d err=%v", len(list), err)
	}

	if err := repo.Delete(ctx, "1"); err != nil {
		t.Fatal(err)
	}
	exists, err = repo.Exists(ctx, "1")
	if err != nil || exists {
		t.Fatalf("expected Exists=false after delete, got %v err=%v", exists, err)
	}

	// Simulate dropped bucket: reads stay safe, writes return error instead of panicking.
	if err := boltDB.DB().Update(func(tx *bbolt.Tx) error {
		return tx.DeleteBucket([]byte("items"))
	}); err != nil {
		t.Fatal(err)
	}

	if v, err := repo.View(ctx, "1"); err != nil || v != nil {
		t.Fatalf("expected nil, nil on missing bucket View, got %+v, %v", v, err)
	}
	if items, err := repo.List(ctx); err != nil || len(items) != 0 {
		t.Fatalf("expected empty list on missing bucket, got %+v, %v", items, err)
	}
	if err := repo.Create(ctx, "2", &testItem{ID: "2"}); err == nil {
		t.Fatal("expected error writing to missing bucket")
	}

	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := repo.List(canceled); err == nil {
		t.Fatal("expected context canceled error")
	}
}

package collection

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/rdhmuhammad/apitester/internal/domain"
	"github.com/rdhmuhammad/apitester/pkg/db"
	"github.com/rdhmuhammad/apitester/pkg/logger"
	"github.com/rdhmuhammad/apitester/pkg/watcher"
)

func setupWatchTest(t *testing.T) (*TreeSync, *db.BoltDB, string, domain.Project) {
	t.Helper()
	t.Setenv("LOG_LEVEL", "disabled")
	tempDir := t.TempDir()

	boltDB, err := db.NewBoltDB(filepath.Join(tempDir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = boltDB.Close()
	})
	t.Cleanup(func() {
		_ = watcher.CloseDefault()
		SetOnListChange(nil)
	})

	projectDir := filepath.Join(tempDir, "project")
	if err := os.MkdirAll(projectDir, 0755); err != nil {
		t.Fatal(err)
	}

	lg := logger.DefaultLogger().Build()
	sync := NewTreeSync(&lg, boltDB.DB())

	project := domain.Project{
		ID:         "proj-watch",
		Name:       "Watch Project",
		Path:       projectDir,
		IsSelected: true,
	}
	if err := sync.projectRepo.Create(context.Background(), project.ID, &project); err != nil {
		t.Fatal(err)
	}

	return sync, boltDB, projectDir, project
}

func waitListChange(t *testing.T, ch <-chan ListChangeEvent, timeout time.Duration) ListChangeEvent {
	t.Helper()
	select {
	case ev := <-ch:
		return ev
	case <-time.After(timeout):
		t.Fatalf("timed out waiting for ListChangeEvent after %v", timeout)
		return ListChangeEvent{}
	}
}

func TestTreeSync_StartNoProjectAndIdempotentSameRoot(t *testing.T) {
	t.Setenv("LOG_LEVEL", "disabled")
	tempDir := t.TempDir()

	boltDB, err := db.NewBoltDB(filepath.Join(tempDir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = boltDB.Close() })
	t.Cleanup(func() {
		_ = watcher.CloseDefault()
		SetOnListChange(nil)
	})

	lg := logger.DefaultLogger().Build()
	sync := NewTreeSync(&lg, boltDB.DB())

	ctx := context.Background()
	status, err := sync.Start(ctx)
	if err != nil {
		t.Fatalf("Start without project failed: %v", err)
	}
	if status.Watching || status.ProjectID != "" {
		t.Fatalf("expected Watching=false when no selected project, got %+v", status)
	}

	projectDir := filepath.Join(tempDir, "proj")
	if err := os.MkdirAll(projectDir, 0755); err != nil {
		t.Fatal(err)
	}
	proj := domain.Project{ID: "p1", Name: "P1", Path: projectDir, IsSelected: true}
	if err := sync.projectRepo.Create(ctx, proj.ID, &proj); err != nil {
		t.Fatal(err)
	}

	status, err = sync.Start(ctx)
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	if !status.Watching || status.ProjectID != proj.ID {
		t.Fatalf("expected Watching=true for %s, got %+v", proj.ID, status)
	}
	watcher.DefaultTree(&lg).WaitReady()
	sync.WaitReconcile()

	// Drop an ignored file so watcher doesn't pick it up, then call Start again for same root:
	// because Start on the same root is a no-op, background reconcile must NOT run again.
	ignoredCol := filepath.Join(projectDir, "ignored.json")
	watcher.DefaultTree(&lg).Ignore(ignoredCol)
	b, _ := json.Marshal(NewDefaultDocsContent("Ignored"))
	if err := os.WriteFile(ignoredCol, b, 0644); err != nil {
		t.Fatal(err)
	}

	status2, err := sync.Start(ctx)
	if err != nil {
		t.Fatalf("second Start failed: %v", err)
	}
	if !status2.Watching || status2.ProjectID != proj.ID {
		t.Fatalf("expected Watching=true on second Start, got %+v", status2)
	}

	time.Sleep(150 * time.Millisecond)
	cols, err := sync.collectionRepo.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(cols) != 0 {
		t.Fatalf("expected second Start on same root not to re-reconcile, found %d collections", len(cols))
	}
}

func TestTreeSync_AddValidAndIgnoreInvalidJSON(t *testing.T) {
	sync, _, projectDir, project := setupWatchTest(t)
	ctx := context.Background()

	changes := make(chan ListChangeEvent, 8)
	SetOnListChange(func(ev ListChangeEvent) { changes <- ev })

	if _, err := sync.Start(ctx); err != nil {
		t.Fatal(err)
	}
	watcher.DefaultTree(sync.logger).WaitReady()
	sync.WaitReconcile()

	// Invalid JSON / non-collection JSON must be ignored
	if err := os.WriteFile(filepath.Join(projectDir, "package.json"), []byte(`{"name":"pkg"}`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projectDir, "broken.json"), []byte(`{invalid`), 0644); err != nil {
		t.Fatal(err)
	}

	select {
	case ev := <-changes:
		t.Fatalf("unexpected list change for invalid json: %+v", ev)
	case <-time.After(450 * time.Millisecond):
	}

	// Valid collection JSON creates a DB record
	validPath := filepath.Join(projectDir, "users.json")
	docs := NewDefaultDocsContent("Users API")
	b, _ := json.MarshalIndent(docs, "", "  ")
	if err := os.WriteFile(validPath, b, 0644); err != nil {
		t.Fatal(err)
	}

	ev := waitListChange(t, changes, 3*time.Second)
	if ev.SelectedChanged {
		t.Fatalf("expected SelectedChanged=false on add, got true")
	}

	cols, err := sync.collectionRepo.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(cols) != 1 {
		t.Fatalf("expected 1 collection in DB, got %d", len(cols))
	}
	if cols[0].ProjectID != project.ID || cols[0].Name != "Users API" || normalizeCollectionPath(cols[0].Path) != normalizeCollectionPath(validPath) {
		t.Fatalf("unexpected collection record: %+v", cols[0])
	}
}

func TestTreeSync_DeleteRemovesRecordAndTestSuite(t *testing.T) {
	sync, _, projectDir, project := setupWatchTest(t)
	ctx := context.Background()

	colPath := filepath.Join(projectDir, "orders.json")
	b, _ := json.MarshalIndent(NewDefaultDocsContent("Orders"), "", "  ")
	if err := os.WriteFile(colPath, b, 0644); err != nil {
		t.Fatal(err)
	}

	suite := domain.TestSuite{
		ID:           "suite-1",
		CollectionID: "col-1",
		Name:         "Orders Tests",
		Path:         filepath.Join(projectDir, "tests"),
	}
	if err := sync.testSuiteRepo.Create(ctx, suite.ID, &suite); err != nil {
		t.Fatal(err)
	}
	col := domain.Collection{
		ID:          "col-1",
		ProjectID:   project.ID,
		Name:        "Orders",
		Path:        colPath,
		IsSelected:  true,
		TestSuiteID: suite.ID,
	}
	if err := sync.collectionRepo.Create(ctx, col.ID, &col); err != nil {
		t.Fatal(err)
	}

	changes := make(chan ListChangeEvent, 8)
	SetOnListChange(func(ev ListChangeEvent) { changes <- ev })

	if _, err := sync.Start(ctx); err != nil {
		t.Fatal(err)
	}
	watcher.DefaultTree(sync.logger).WaitReady()
	sync.WaitReconcile()

	if err := os.Remove(colPath); err != nil {
		t.Fatal(err)
	}

	ev := waitListChange(t, changes, 3*time.Second)
	if !ev.SelectedChanged {
		t.Fatalf("expected SelectedChanged=true when selected collection removed")
	}

	if gotCol, _ := sync.collectionRepo.View(ctx, col.ID); gotCol != nil {
		t.Fatalf("expected collection deleted from DB, got %+v", gotCol)
	}
	if gotSuite, _ := sync.testSuiteRepo.View(ctx, suite.ID); gotSuite != nil {
		t.Fatalf("expected testSuite deleted from DB, got %+v", gotSuite)
	}
}

func TestTreeSync_RenamePreservesIdentityAndReDerivesName(t *testing.T) {
	sync, _, projectDir, project := setupWatchTest(t)
	ctx := context.Background()

	oldPath := filepath.Join(projectDir, "old-api.json")
	newPath := filepath.Join(projectDir, "renamed-api.json")
	// Empty info.name so CollectionName re-derives from filename without rewriting the file.
	docs := DocsContent{
		Info: CollectionInfo{
			PostmanID: "pm-1",
			Name:      "",
			Schema:    "https://schema.getpostman.com/json/collection/v2.1.0/collection.json",
		},
		Item: []CollectionItem{},
	}
	b, _ := json.MarshalIndent(docs, "", "  ")
	if err := os.WriteFile(oldPath, b, 0644); err != nil {
		t.Fatal(err)
	}

	suite := domain.TestSuite{
		ID:           "suite-rename",
		CollectionID: "col-rename",
		Name:         "Suite",
		Path:         filepath.Join(projectDir, "old-tests"),
	}
	if err := sync.testSuiteRepo.Create(ctx, suite.ID, &suite); err != nil {
		t.Fatal(err)
	}
	col := domain.Collection{
		ID:          "col-rename",
		ProjectID:   project.ID,
		Name:        "old-api",
		Path:        oldPath,
		IsSelected:  true,
		TestSuiteID: suite.ID,
	}
	if err := sync.collectionRepo.Create(ctx, col.ID, &col); err != nil {
		t.Fatal(err)
	}

	changes := make(chan ListChangeEvent, 8)
	SetOnListChange(func(ev ListChangeEvent) { changes <- ev })

	if _, err := sync.Start(ctx); err != nil {
		t.Fatal(err)
	}
	watcher.DefaultTree(sync.logger).WaitReady()
	sync.WaitReconcile()

	if err := os.Rename(oldPath, newPath); err != nil {
		t.Fatal(err)
	}

	ev := waitListChange(t, changes, 3*time.Second)
	if !ev.SelectedChanged {
		t.Fatalf("expected SelectedChanged=true when selected collection renamed")
	}

	updated, err := sync.collectionRepo.View(ctx, col.ID)
	if err != nil || updated == nil {
		t.Fatalf("expected collection %s to remain in DB, err=%v", col.ID, err)
	}
	if !updated.IsSelected || updated.TestSuiteID != suite.ID {
		t.Fatalf("expected ID/IsSelected/TestSuiteID preserved, got %+v", updated)
	}
	if normalizeCollectionPath(updated.Path) != normalizeCollectionPath(newPath) {
		t.Fatalf("expected updated path %q, got %q", newPath, updated.Path)
	}
	if updated.Name != "renamed-api" {
		t.Fatalf("expected re-derived name %q, got %q", "renamed-api", updated.Name)
	}

	updatedSuite, _ := sync.testSuiteRepo.View(ctx, suite.ID)
	if updatedSuite == nil || normalizeCollectionPath(updatedSuite.Path) != normalizeCollectionPath(filepath.Join(projectDir, "tests")) {
		t.Fatalf("expected testSuite path updated to %q, got %+v", filepath.Join(projectDir, "tests"), updatedSuite)
	}

	// Ensure info.name inside user's file was not rewritten
	rawDisk, err := os.ReadFile(newPath)
	if err != nil {
		t.Fatal(err)
	}
	var diskDocs DocsContent
	if err := json.Unmarshal(rawDisk, &diskDocs); err != nil {
		t.Fatal(err)
	}
	if diskDocs.Info.Name != "" {
		t.Fatalf("expected info.name not rewritten on disk, got %q", diskDocs.Info.Name)
	}
}

func TestTreeSync_IgnoreSuppressesEvent(t *testing.T) {
	sync, _, projectDir, _ := setupWatchTest(t)
	ctx := context.Background()

	changes := make(chan ListChangeEvent, 8)
	SetOnListChange(func(ev ListChangeEvent) { changes <- ev })

	if _, err := sync.Start(ctx); err != nil {
		t.Fatal(err)
	}
	watcher.DefaultTree(sync.logger).WaitReady()
	sync.WaitReconcile()

	p := filepath.Join(projectDir, "self-written.json")
	watcher.DefaultTree(sync.logger).Ignore(p)
	b, _ := json.MarshalIndent(NewDefaultDocsContent("Self"), "", "  ")
	if err := os.WriteFile(p, b, 0644); err != nil {
		t.Fatal(err)
	}

	select {
	case ev := <-changes:
		t.Fatalf("expected ignored write not to emit list change, got %+v", ev)
	case <-time.After(500 * time.Millisecond):
	}

	cols, _ := sync.collectionRepo.List(ctx)
	if len(cols) != 0 {
		t.Fatalf("expected 0 collections for ignored write, got %d", len(cols))
	}
}

func TestTreeSync_InitialReconcileOnStart(t *testing.T) {
	sync, _, projectDir, _ := setupWatchTest(t)
	ctx := context.Background()

	preExisting := filepath.Join(projectDir, "preexisting.json")
	b, _ := json.MarshalIndent(NewDefaultDocsContent("PreExisting"), "", "  ")
	if err := os.WriteFile(preExisting, b, 0644); err != nil {
		t.Fatal(err)
	}

	changes := make(chan ListChangeEvent, 8)
	SetOnListChange(func(ev ListChangeEvent) { changes <- ev })

	if _, err := sync.Start(ctx); err != nil {
		t.Fatal(err)
	}
	watcher.DefaultTree(sync.logger).WaitReady()
	sync.WaitReconcile()

	ev := waitListChange(t, changes, 3*time.Second)
	if ev.SelectedChanged {
		t.Fatalf("expected SelectedChanged=false on initial reconcile")
	}

	cols, err := sync.collectionRepo.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(cols) != 1 || cols[0].Name != "PreExisting" {
		t.Fatalf("expected PreExisting discovered on initial reconcile, got %+v", cols)
	}
}

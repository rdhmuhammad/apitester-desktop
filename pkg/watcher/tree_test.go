package watcher

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testTreeOptions() TreeOptions {
	return TreeOptions{
		SkipDir: func(name string) bool {
			switch strings.ToLower(name) {
			case ".git", "node_modules":
				return true
			default:
				return strings.HasPrefix(name, ".")
			}
		},
		Match: func(path string) bool {
			base := filepath.Base(path)
			return !strings.HasPrefix(base, ".") && strings.EqualFold(filepath.Ext(base), ".json")
		},
		Debounce:     40 * time.Millisecond,
		RenameWindow: 120 * time.Millisecond,
	}
}

func waitTreeEvent(t *testing.T, ch <-chan TreeEvent, timeout time.Duration) TreeEvent {
	t.Helper()
	select {
	case ev := <-ch:
		return ev
	case <-time.After(timeout):
		t.Fatalf("timed out waiting for TreeEvent after %v", timeout)
		return TreeEvent{}
	}
}

func assertNoTreeEvent(t *testing.T, ch <-chan TreeEvent, wait time.Duration) {
	t.Helper()
	select {
	case ev := <-ch:
		t.Fatalf("expected no TreeEvent, got %+v", ev)
	case <-time.After(wait):
	}
}

func TestTreeWatcher_AddModifyRemove(t *testing.T) {
	dir := t.TempDir()
	tw := NewTree(nil)
	t.Cleanup(func() { _ = tw.Stop() })

	events := make(chan TreeEvent, 16)
	if err := tw.Start(dir, testTreeOptions(), func(ev TreeEvent) { events <- ev }); err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	tw.WaitReady()

	filePath := filepath.Join(dir, "users.json")
	if err := os.WriteFile(filePath, []byte(`{"v":1}`), 0644); err != nil {
		t.Fatal(err)
	}
	ev := waitTreeEvent(t, events, 2*time.Second)
	if ev.Op != OpUpsert || normalizeTreePath(ev.Path) != normalizeTreePath(filePath) {
		t.Fatalf("expected OpUpsert for %s, got %+v", filePath, ev)
	}

	if err := os.WriteFile(filePath, []byte(`{"v":2}`), 0644); err != nil {
		t.Fatal(err)
	}
	ev = waitTreeEvent(t, events, 2*time.Second)
	if ev.Op != OpUpsert || normalizeTreePath(ev.Path) != normalizeTreePath(filePath) {
		t.Fatalf("expected OpUpsert on modify for %s, got %+v", filePath, ev)
	}

	if err := os.Remove(filePath); err != nil {
		t.Fatal(err)
	}
	ev = waitTreeEvent(t, events, 2*time.Second)
	if ev.Op != OpRemove || normalizeTreePath(ev.Path) != normalizeTreePath(filePath) {
		t.Fatalf("expected OpRemove for %s, got %+v", filePath, ev)
	}
}

func TestTreeWatcher_RenamePairedAndUnpaired(t *testing.T) {
	dir := t.TempDir()
	outsideDir := t.TempDir()
	tw := NewTree(nil)
	t.Cleanup(func() { _ = tw.Stop() })

	events := make(chan TreeEvent, 16)
	if err := tw.Start(dir, testTreeOptions(), func(ev TreeEvent) { events <- ev }); err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	tw.WaitReady()

	oldPath := filepath.Join(dir, "old.json")
	newPath := filepath.Join(dir, "new.json")
	if err := os.WriteFile(oldPath, []byte(`{"info":{"name":"Old"}}`), 0644); err != nil {
		t.Fatal(err)
	}
	_ = waitTreeEvent(t, events, 2*time.Second)

	if err := os.Rename(oldPath, newPath); err != nil {
		t.Fatal(err)
	}
	ev := waitTreeEvent(t, events, 2*time.Second)
	if ev.Op != OpRename || normalizeTreePath(ev.OldPath) != normalizeTreePath(oldPath) || normalizeTreePath(ev.Path) != normalizeTreePath(newPath) {
		t.Fatalf("expected OpRename %s -> %s, got %+v", oldPath, newPath, ev)
	}

	// Moving outside watched root produces an unpaired rename -> OpRemove.
	if err := os.Rename(newPath, filepath.Join(outsideDir, "moved-out.json")); err != nil {
		t.Fatal(err)
	}
	ev = waitTreeEvent(t, events, 2*time.Second)
	if ev.Op != OpRemove || normalizeTreePath(ev.Path) != normalizeTreePath(newPath) {
		t.Fatalf("expected OpRemove for %s after unpaired rename, got %+v", newPath, ev)
	}
}

func TestTreeWatcher_IgnoresNonJSONDotfilesAndSkippedDirs(t *testing.T) {
	dir := t.TempDir()
	for _, sub := range []string{".git", "node_modules", ".hidden"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0755); err != nil {
			t.Fatal(err)
		}
	}

	tw := NewTree(nil)
	t.Cleanup(func() { _ = tw.Stop() })

	events := make(chan TreeEvent, 16)
	if err := tw.Start(dir, testTreeOptions(), func(ev TreeEvent) { events <- ev }); err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	tw.WaitReady()

	_ = os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("hi"), 0644)
	_ = os.WriteFile(filepath.Join(dir, ".cache.json"), []byte(`{}`), 0644)
	_ = os.WriteFile(filepath.Join(dir, ".git", "ignored.json"), []byte(`{}`), 0644)
	_ = os.WriteFile(filepath.Join(dir, "node_modules", "pkg.json"), []byte(`{}`), 0644)
	_ = os.WriteFile(filepath.Join(dir, ".hidden", "secret.json"), []byte(`{}`), 0644)

	assertNoTreeEvent(t, events, 200*time.Millisecond)

	validPath := filepath.Join(dir, "valid.json")
	if err := os.WriteFile(validPath, []byte(`{"ok":true}`), 0644); err != nil {
		t.Fatal(err)
	}
	ev := waitTreeEvent(t, events, 2*time.Second)
	if ev.Op != OpUpsert || normalizeTreePath(ev.Path) != normalizeTreePath(validPath) {
		t.Fatalf("expected OpUpsert for valid.json, got %+v", ev)
	}
}

func TestTreeWatcher_NewSubdirectoryPickedUp(t *testing.T) {
	dir := t.TempDir()
	tw := NewTree(nil)
	t.Cleanup(func() { _ = tw.Stop() })

	events := make(chan TreeEvent, 16)
	if err := tw.Start(dir, testTreeOptions(), func(ev TreeEvent) { events <- ev }); err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	tw.WaitReady()

	sub := filepath.Join(dir, "services", "auth")
	if err := os.MkdirAll(sub, 0755); err != nil {
		t.Fatal(err)
	}
	// Give the watcher a moment to attach to the newly created directory, or drain OpDirChanged.
	deadline := time.After(2 * time.Second)
	for {
		select {
		case ev := <-events:
			if ev.Op == OpDirChanged {
				goto writeNested
			}
		case <-deadline:
			t.Fatal("timed out waiting for OpDirChanged")
		}
	}

writeNested:
	nested := filepath.Join(sub, "auth.json")
	if err := os.WriteFile(nested, []byte(`{"info":{"name":"Auth"}}`), 0644); err != nil {
		t.Fatal(err)
	}

	for {
		ev := waitTreeEvent(t, events, 2*time.Second)
		if ev.Op == OpUpsert && normalizeTreePath(ev.Path) == normalizeTreePath(nested) {
			return
		}
	}
}

func TestTreeWatcher_IgnoreSuppressesSelfWrite(t *testing.T) {
	dir := t.TempDir()
	tw := NewTree(nil)
	t.Cleanup(func() { _ = tw.Stop() })

	events := make(chan TreeEvent, 16)
	if err := tw.Start(dir, testTreeOptions(), func(ev TreeEvent) { events <- ev }); err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	tw.WaitReady()

	ignoredPath := filepath.Join(dir, "self.json")
	tw.Ignore(ignoredPath)
	if err := os.WriteFile(ignoredPath, []byte(`{"self":true}`), 0644); err != nil {
		t.Fatal(err)
	}

	assertNoTreeEvent(t, events, 200*time.Millisecond)
}

func TestTreeWatcher_StartIdempotentRestartAndCloseDefault(t *testing.T) {
	dir1 := t.TempDir()
	dir2 := t.TempDir()

	tw := DefaultTree(nil)
	t.Cleanup(func() { _ = CloseDefault() })

	events := make(chan TreeEvent, 16)
	if err := tw.Start(dir1, testTreeOptions(), func(ev TreeEvent) { events <- ev }); err != nil {
		t.Fatalf("Start dir1 failed: %v", err)
	}
	tw.WaitReady()

	if !tw.IsWatching(dir1) {
		t.Fatalf("expected IsWatching(%s) true", dir1)
	}

	// Idempotent no-op on same normalized root.
	if err := tw.Start(dir1+string(filepath.Separator), testTreeOptions(), func(ev TreeEvent) {
		t.Fatalf("idempotent Start should not replace handler")
	}); err != nil {
		t.Fatalf("idempotent Start failed: %v", err)
	}

	// Restarting with dir2 switches watched root.
	events2 := make(chan TreeEvent, 16)
	if err := tw.Start(dir2, testTreeOptions(), func(ev TreeEvent) { events2 <- ev }); err != nil {
		t.Fatalf("Start dir2 failed: %v", err)
	}
	tw.WaitReady()

	if tw.IsWatching(dir1) || !tw.IsWatching(dir2) {
		t.Fatalf("expected watching dir2 only, got watchingRoot=%q", tw.WatchingRoot())
	}

	// Events in dir1 must no longer fire; events in dir2 must fire.
	_ = os.WriteFile(filepath.Join(dir1, "old-root.json"), []byte(`{}`), 0644)
	assertNoTreeEvent(t, events, 150*time.Millisecond)

	p2 := filepath.Join(dir2, "new-root.json")
	if err := os.WriteFile(p2, []byte(`{}`), 0644); err != nil {
		t.Fatal(err)
	}
	ev := waitTreeEvent(t, events2, 2*time.Second)
	if ev.Op != OpUpsert || normalizeTreePath(ev.Path) != normalizeTreePath(p2) {
		t.Fatalf("expected OpUpsert in dir2, got %+v", ev)
	}

	if err := CloseDefault(); err != nil {
		t.Fatalf("CloseDefault failed: %v", err)
	}
	if tw.IsWatching(dir2) {
		t.Fatalf("expected DefaultTree stopped after CloseDefault")
	}
}

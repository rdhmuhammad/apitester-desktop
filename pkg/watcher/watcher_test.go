package watcher

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWatcherNilLoggerAndCloseSafety(t *testing.T) {
	fw := Default(nil)
	fw.Watch("") // no-op, must not watch "."

	if err := CloseDefault(); err != nil {
		t.Fatalf("CloseDefault failed: %v", err)
	}
	// Watch after Close must not block or panic.
	fw.Watch(filepath.Join(t.TempDir(), "a.json"))

	// Default re-initializes cleanly after CloseDefault.
	fw2 := Default(nil)
	defer func() { _ = CloseDefault() }()
	if fw2 == fw {
		t.Fatal("expected fresh watcher after CloseDefault")
	}
}

func TestWatcherOnChanges(t *testing.T) {
	dir := t.TempDir()
	filePath := filepath.Join(dir, "doc.json")
	if err := os.WriteFile(filePath, []byte(`{"v":1}`), 0644); err != nil {
		t.Fatal(err)
	}

	fw := New(nil)
	defer func() { _ = fw.Close() }()

	changed := make(chan string, 1)
	fw.OnChanges(func(data []byte) {
		select {
		case changed <- string(data):
		default:
		}
	})
	fw.Watch(filePath)
	time.Sleep(100 * time.Millisecond)

	if err := os.WriteFile(filePath, []byte(`{"v":2}`), 0644); err != nil {
		t.Fatal(err)
	}

	select {
	case got := <-changed:
		if got != `{"v":2}` {
			t.Fatalf("unexpected data: %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for file change callback")
	}
}

package restrequest

import (
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/rdhmuhammad/apitester/pkg/cio"
	"github.com/rdhmuhammad/apitester/pkg/db"
	"github.com/rdhmuhammad/apitester/pkg/logger"
)

type loggerSpy struct {
	errors []error
}

var _ logger.Logger = (*loggerSpy)(nil)

func (l *loggerSpy) Info(string)                 {}
func (l *loggerSpy) Infof(string, ...any)        {}
func (l *loggerSpy) Error(err error)             { l.errors = append(l.errors, err) }
func (l *loggerSpy) Errorf(string, ...any)       {}
func (l *loggerSpy) ErrorWithMsg(error, string)  {}
func (l *loggerSpy) Warn(string)                 {}
func (l *loggerSpy) Warnf(string, ...any)        {}
func (l *loggerSpy) Debug(string)                {}
func (l *loggerSpy) Debugf(string, ...any)       {}
func (l *loggerSpy) Fatal(string)                {}
func (l *loggerSpy) Fatalf(string, ...any)       {}
func (l *loggerSpy) Println(...any)              {}
func (l *loggerSpy) LoggingRequest(*gin.Context) {}

func TestDecodeRequestPayloadErrorTracking(t *testing.T) {
	p := RequestUpdateNamePayload{}
	p.From(map[string]any{
		"collectionId": "col-1",
		"requestId":    "req-1",
		"name":         12345, // invalid type for string
	})
	if p.DecodeErr() == nil {
		t.Fatal("expected decode error for non-string name, got nil")
	}

	valid := RequestUpdateNamePayload{}
	valid.From(map[string]any{
		"collectionId": "col-1",
		"requestId":    "req-1",
		"name":         "Valid Name",
	})
	if valid.DecodeErr() != nil {
		t.Fatalf("unexpected decode error: %v", valid.DecodeErr())
	}

	empty := RequestDeletePayload{}
	empty.From()
	if empty.DecodeErr() != nil {
		t.Fatalf("expected nil decode error for empty message, got %v", empty.DecodeErr())
	}
}

func TestRestRequestSocketCreationAndOnSpace(t *testing.T) {
	tmpDir := t.TempDir()
	boltDB, err := db.NewBoltDB(filepath.Join(tmpDir, "test.db"))
	if err != nil {
		t.Fatalf("failed to create bolt db: %v", err)
	}
	defer boltDB.Close()

	spy := &loggerSpy{}
	sock := NewRestRequestSocket(spy, boltDB.DB())
	if sock == nil {
		t.Fatal("expected non-nil RequestSocket")
	}

	gin.SetMode(gin.TestMode)
	engine := gin.New()
	io := cio.New(engine)
	sock.OnSpace(io.NewSpace)

	ns, ok := io.GetSpace("restrequest")
	if !ok || ns == nil {
		t.Fatal("expected restrequest namespace to be registered")
	}
}

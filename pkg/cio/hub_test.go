package cio

import (
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/zishang520/socket.io/servers/socket/v3"
)

type testPayload struct {
	Value string
}

func (p *testPayload) From(msg ...any) {
	if len(msg) > 0 {
		if s, ok := msg[0].(string); ok {
			p.Value = s
		}
	}
}

func TestIONamespaceAndSafetyGuards(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	io := New(engine)
	defer func() { _ = io.Close() }()

	ns := io.NewSpace("test-ns", nil)
	if _, ok := io.GetSpace("test-ns"); !ok {
		t.Fatal("expected namespace to be registered")
	}

	// Nil payload should not panic in Event or callback invocation.
	called := false
	ns.Event("ping", nil, func(_ *NS, _ *socket.Socket, _ MessagePayload) {
		called = true
	})
	ns.onEvent["ping"](ns, nil, "hello")
	if !called {
		t.Fatal("expected nil-payload event callback to run")
	}

	// Pointer payload allocates fresh instance and decodes msg.
	var decoded string
	ns.Event("echo", &testPayload{}, func(_ *NS, _ *socket.Socket, p MessagePayload) {
		decoded = p.(*testPayload).Value
	})
	ns.onEvent["echo"](ns, nil, "world")
	if decoded != "world" {
		t.Fatalf("expected decoded=world, got %q", decoded)
	}

	ns.Build()
}

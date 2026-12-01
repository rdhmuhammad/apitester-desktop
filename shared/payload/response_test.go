package payload

import (
	"errors"
	"testing"
)

func TestDefaultErrorResponseWithMessageNilErr(t *testing.T) {
	res := DefaultErrorResponseWithMessage("Internal failure", nil)
	if res == nil {
		t.Fatal("expected non-nil ErrorResponse")
	}
	if res.Success {
		t.Fatal("expected Success=false")
	}
	if res.Message != "Internal failure" || res.ErrorServer != "" {
		t.Fatalf("unexpected response meta: %+v", res.ResponseMeta)
	}

	resWithErr := DefaultErrorResponseWithMessage("Failed", errors.New("boom"))
	if resWithErr.ErrorServer != "boom" {
		t.Fatalf("expected ErrorServer=boom, got %q", resWithErr.ErrorServer)
	}
}

func TestSuccessAndInvalidDataResponses(t *testing.T) {
	inv := DefaultErrorInvalidDataWithMessage("invalid id")
	if inv.Success || inv.Message != "invalid id" {
		t.Fatalf("unexpected invalid data response: %+v", inv)
	}

	ok := NewSuccessResponse(map[string]int{"count": 1}, "done")
	if !ok.Success || ok.Message != "done" || ok.Data == nil {
		t.Fatalf("unexpected success response: %+v", ok)
	}
}

package localerror

import (
	"errors"
	"testing"
)

func TestIsNotFoundAndIsInvalidData(t *testing.T) {
	if IsNotFound(nil) {
		t.Fatal("expected IsNotFound(nil) to be false")
	}
	if IsInvalidData(nil) {
		t.Fatal("expected IsInvalidData(nil) to be false")
	}

	err := InvalidDataError{
		Msg:             "missing item",
		DataToTemplated: map[string]string{"id": "1"},
	}
	if !IsNotFound(err) {
		t.Fatal("expected IsNotFound to detect InvalidDataError with DataToTemplated")
	}
	if !IsInvalidData(err) {
		t.Fatal("expected IsInvalidData to detect InvalidDataError")
	}
}

func TestHandleErrorReturn(t *testing.T) {
	h := NewHandlerError(nil)

	if err := h.ErrorReturn(nil); err != nil {
		t.Fatalf("expected nil, got %v", err)
	}

	clientErr := InvalidData("bad input")
	gotClient := h.ErrorReturn(clientErr)
	var inv InvalidDataError
	if !errors.As(gotClient, &inv) || inv.Error() != "bad input" {
		t.Fatalf("expected InvalidDataError(\"bad input\") to pass through unchanged, got %#v", gotClient)
	}

	sysErr := errors.New("disk failure")
	got := h.ErrorReturn(sysErr)
	var internal InternalError
	if !errors.As(got, &internal) || internal.Error() != "disk failure" {
		t.Fatalf("expected InternalError(\"disk failure\"), got %#v", got)
	}
}

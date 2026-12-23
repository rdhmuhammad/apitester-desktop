package requestruntime

import (
	"testing"

	"github.com/rdhmuhammad/apitester/internal/service/collection"
)

func TestBuildQueryString_PreservesTableOrderAndEscapes(t *testing.T) {
	got := buildQueryString([]collection.Property{
		{Key: "z", Value: "last-but-first"},
		{Key: "a", Value: "1"},
		{Key: "skip", Value: "x", Disabled: true},
		{Key: "a", Value: "2"},
		{Key: "q", Value: "hello%20world"},
		{Key: "sp ace", Value: "a&b=c"},
	})
	want := "z=last-but-first&a=1&a=2&q=hello%20world&sp+ace=a%26b%3Dc"
	if got != want {
		t.Fatalf("buildQueryString = %q, want %q", got, want)
	}
}

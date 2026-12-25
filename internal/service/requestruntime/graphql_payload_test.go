package requestruntime

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestGraphQLPayload(t *testing.T) {
	vars := map[string]string{"userId": "42", "op": "GetUser"}
	cases := []struct {
		name string
		in   any
		want map[string]any
	}{
		{
			name: "variables resolved and parsed",
			in:   map[string]any{"query": "query($id: ID!) { user(id: $id) { name } }", "variables": `{"id": "{{userId}}"}`},
			want: map[string]any{"query": "query($id: ID!) { user(id: $id) { name } }", "variables": map[string]any{"id": "42"}},
		},
		{
			name: "object variables (set by a script) get {{vars}} resolved in their strings",
			in: map[string]any{"query": "{ a }", "variables": map[string]any{
				"id": "{{userId}}", "{{userId}}": "key kept", "list": []any{"{{op}}", float64(1), true, nil},
				"nested": map[string]any{"note": "user {{userId}}"},
			}},
			want: map[string]any{"query": "{ a }", "variables": map[string]any{
				"id": "42", "{{userId}}": "key kept", "list": []any{"GetUser", float64(1), true, nil},
				"nested": map[string]any{"note": "user 42"},
			}},
		},
		{
			name: "empty variables become an object",
			in:   map[string]any{"query": "{ me { id } }", "variables": "  "},
			want: map[string]any{"query": "{ me { id } }", "variables": map[string]any{}},
		},
		{
			name: "missing variables become an object",
			in:   map[string]any{"query": "{ me { id } }"},
			want: map[string]any{"query": "{ me { id } }", "variables": map[string]any{}},
		},
		{
			name: "invalid variables JSON is sent as the string",
			in:   map[string]any{"query": "{ a }", "variables": `{"id": }`},
			want: map[string]any{"query": "{ a }", "variables": `{"id": }`},
		},
		{
			name: "unquoted placeholder becomes valid JSON after resolution",
			in:   map[string]any{"query": "{ a }", "variables": `{"id": {{userId}}}`},
			want: map[string]any{"query": "{ a }", "variables": map[string]any{"id": float64(42)}},
		},
		{
			name: "operation name sent and resolved",
			in:   map[string]any{"query": "query GetUser { a } query Other { b }", "variables": "", "operationName": "{{op}}"},
			want: map[string]any{"query": "query GetUser { a } query Other { b }", "variables": map[string]any{}, "operationName": "GetUser"},
		},
		{
			name: "blank operation name omitted",
			in:   map[string]any{"query": "{ a }", "operationName": "  "},
			want: map[string]any{"query": "{ a }", "variables": map[string]any{}},
		},
		{
			name: "object variables passed through",
			in:   map[string]any{"query": "{ a }", "variables": map[string]any{"x": true}},
			want: map[string]any{"query": "{ a }", "variables": map[string]any{"x": true}},
		},
		{
			name: "no graphql object",
			in:   nil,
			want: map[string]any{"query": "", "variables": map[string]any{}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got map[string]any
			if err := json.Unmarshal([]byte(graphQLPayload(tc.in, vars)), &got); err != nil {
				t.Fatalf("payload is not JSON: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("payload = %#v, want %#v", got, tc.want)
			}
		})
	}
}

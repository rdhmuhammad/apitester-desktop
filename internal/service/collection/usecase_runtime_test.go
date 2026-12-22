package collection

import (
	"context"
	"encoding/json"
	"os"
	"testing"
)

func strPtr(s string) *string { return &s }

func TestLoadExecutionContext_And_ApplyVariableMutations(t *testing.T) {
	docs := DocsContent{
		Info: CollectionInfo{Name: "Runtime Col"},
		Auth: &CollectionAuth{
			Type:   "bearer",
			Bearer: []Property{{Id: "b1", Key: "token", Value: "col-jwt"}},
		},
		Event: []CollectionEvent{
			{
				Listen: "prerequest",
				Script: EventScript{
					Type: "text/javascript",
					Exec: []string{"pm.variables.set('fromPre', '1');"},
				},
			},
		},
		Variable: []CollectionVar{
			{ID: "v-base", Key: "base_url", Value: "https://api.example.com", Category: "BASE_URL", IsSelected: true},
			{ID: "v-keep", Key: "token", Value: "old"},
			{ID: "v-drop", Key: "stale", Value: "bye"},
		},
	}

	uc, col := setupTestCollectionUsecase(t, docs, true)

	execCtx, err := uc.LoadExecutionContext(context.Background(), "")
	if err != nil {
		t.Fatalf("LoadExecutionContext failed: %v", err)
	}
	if execCtx.CollectionID != col.ID || execCtx.SelectedBase != "https://api.example.com" {
		t.Fatalf("unexpected execCtx: %+v", execCtx)
	}
	if execCtx.PreScript != "pm.variables.set('fromPre', '1');" || execCtx.Auth == nil || execCtx.Auth.Type != "bearer" {
		t.Fatalf("unexpected preScript/auth in execCtx: %+v", execCtx)
	}

	// No-op empty map
	if err := uc.ApplyVariableMutations(context.Background(), col.ID, map[string]*string{}); err != nil {
		t.Fatalf("empty ApplyVariableMutations err = %v", err)
	}

	// Atomic create + update + delete
	mutations := map[string]*string{
		"token":  strPtr("new-jwt"),
		"stale":  nil,
		"added":  strPtr("hello"),
		"missing": nil,
	}
	if err := uc.ApplyVariableMutations(context.Background(), "", mutations); err != nil {
		t.Fatalf("ApplyVariableMutations failed: %v", err)
	}

	raw, err := os.ReadFile(col.Path)
	if err != nil {
		t.Fatal(err)
	}
	var saved DocsContent
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}

	gotMap := make(map[string]string, len(saved.Variable))
	for _, v := range saved.Variable {
		gotMap[v.Key] = v.Value
	}
	if gotMap["token"] != "new-jwt" || gotMap["added"] != "hello" || gotMap["base_url"] != "https://api.example.com" {
		t.Fatalf("unexpected persisted variables: %+v", gotMap)
	}
	if _, exists := gotMap["stale"]; exists {
		t.Fatalf("expected stale variable to be deleted, got %+v", gotMap)
	}
}

package requestruntime

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rdhmuhammad/apitester/internal/domain"
	"github.com/rdhmuhammad/apitester/internal/service/collection"
	"github.com/rdhmuhammad/apitester/internal/service/restrequest"
	"github.com/rdhmuhammad/apitester/internal/service/scriptruntime"
	"github.com/rdhmuhammad/apitester/pkg/db"
	"github.com/rdhmuhammad/apitester/pkg/logger"
)

func setupTestRuntime(t *testing.T, docs collection.DocsContent) (*Usecase, domain.Collection) {
	t.Helper()
	t.Setenv("LOG_LEVEL", "disabled")
	tmp := t.TempDir()
	colPath := filepath.Join(tmp, "collection.json")

	raw, err := json.MarshalIndent(docs, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(colPath, raw, 0644); err != nil {
		t.Fatal(err)
	}

	boltDB, err := db.NewBoltDB(filepath.Join(tmp, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = boltDB.Close()
	})

	lg := logger.DefaultLogger().Build()
	colUC := collection.NewUsecase(&lg, boltDB.DB())
	col := domain.Collection{
		ID:         "col-rt-1",
		Name:       "Runtime Test",
		Path:       colPath,
		IsSelected: true,
	}
	if err := colUC.CollectionRepo.Create(context.Background(), col.ID, &col); err != nil {
		t.Fatal(err)
	}

	scriptUC := scriptruntime.NewUsecase(&lg)
	t.Cleanup(func() {
		_ = scriptUC.Close(context.Background())
	})

	return NewUsecase(&lg, colUC, scriptUC), col
}

func TestExecute_ForbiddenHeadersPathVarsAndQueryEscapes(t *testing.T) {
	var gotHost, gotUA, gotCookie, gotPath, gotRawQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHost = r.Host
		gotUA = r.Header.Get("User-Agent")
		gotCookie = r.Header.Get("Cookie")
		gotPath = r.URL.Path
		gotRawQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	uc, col := setupTestRuntime(t, collection.DocsContent{
		Info: collection.CollectionInfo{Name: "Test"},
		Variable: []collection.CollectionVar{
			{ID: "v1", Key: "base_url", Value: srv.URL, Category: "BASE_URL", IsSelected: true},
			{ID: "v2", Key: "uid", Value: "42"},
		},
	})

	res, err := uc.Execute(context.Background(), ExecuteRequest{
		CollectionID: col.ID,
		Request: restrequest.RequestResponse{
			ID:     "req-1",
			Name:   "Get Profile",
			Method: "GET",
			URL: collection.RequestURL{
				Raw: "/users/:id/profile",
				Variable: []collection.PathVariable{
					{ID: "pv-1", Key: "id", Value: "{{uid}}"},
				},
			},
			Headers: []collection.Header{
				{Id: "h1", Key: "Host", Value: "custom.api.internal"},
				{Id: "h2", Key: "User-Agent", Value: "Apitester-Custom/3.0"},
				{Id: "h3", Key: "Cookie", Value: "sid=xyz123"},
			},
			Query: []collection.Property{
				{Id: "q1", Key: "q", Value: "hello%20world"},
			},
		},
	})
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if res.Error != "" || res.Response == nil || res.Response.StatusCode != 200 {
		t.Fatalf("unexpected response: %+v", res)
	}
	if gotHost != "custom.api.internal" || gotUA != "Apitester-Custom/3.0" || gotCookie != "sid=xyz123" {
		t.Fatalf("forbidden headers mismatch: host=%q ua=%q cookie=%q", gotHost, gotUA, gotCookie)
	}
	if gotPath != "/users/42/profile" {
		t.Fatalf("path = %q, want /users/42/profile", gotPath)
	}
	if gotRawQuery != "q=hello%20world" {
		t.Fatalf("rawQuery = %q, want q=hello%%20world", gotRawQuery)
	}
}

func TestExecute_BodyModesMultipartFileAndMock(t *testing.T) {
	var gotCT, gotField, gotFileName, gotFileData, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCT = r.Header.Get("Content-Type")
		if strings.Contains(gotCT, "multipart/form-data") {
			if err := r.ParseMultipartForm(4 << 20); err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			gotField = r.FormValue("firstName")
			f, hdr, err := r.FormFile("doc")
			if err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			defer f.Close()
			gotFileName = hdr.Filename
			b, _ := io.ReadAll(f)
			gotFileData = string(b)
		} else {
			b, _ := io.ReadAll(r.Body)
			gotBody = string(b)
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()

	tmpFile := filepath.Join(t.TempDir(), "upload.txt")
	if err := os.WriteFile(tmpFile, []byte("file-content-ok"), 0644); err != nil {
		t.Fatal(err)
	}

	uc, col := setupTestRuntime(t, collection.DocsContent{
		Info: collection.CollectionInfo{Name: "Test"},
		Variable: []collection.CollectionVar{
			{ID: "v1", Key: "base_url", Value: srv.URL, Category: "BASE_URL", IsSelected: true},
		},
	})

	// 1. Multipart file upload + mock.* resolution
	mpRes, err := uc.Execute(context.Background(), ExecuteRequest{
		CollectionID: col.ID,
		Request: restrequest.RequestResponse{
			ID:     "req-mp",
			Method: "POST",
			URL:    collection.RequestURL{Raw: "/upload"},
			Body: &collection.RequestBody{
				Mode: "formdata",
				FormData: []collection.Property{
					{Id: "f1", Key: "firstName", Value: "{{mock.firstName}}", Type: "text"},
					{Id: "f2", Key: "doc", Type: "file", Src: tmpFile},
				},
			},
		},
	})
	if err != nil || mpRes.Error != "" || mpRes.Response.StatusCode != 201 {
		t.Fatalf("multipart failed: err=%v res=%+v", err, mpRes)
	}
	if gotField == "" || strings.Contains(gotField, "{{mock.") || gotFileName != "upload.txt" || gotFileData != "file-content-ok" {
		t.Fatalf("unexpected multipart server view: field=%q file=%q data=%q", gotField, gotFileName, gotFileData)
	}

	// 2. Missing file returns validation outcome (err == nil)
	missingRes, err := uc.Execute(context.Background(), ExecuteRequest{
		CollectionID: col.ID,
		Request: restrequest.RequestResponse{
			ID:     "req-missing",
			Method: "POST",
			URL:    collection.RequestURL{Raw: "/upload"},
			Body: &collection.RequestBody{
				Mode: "formdata",
				FormData: []collection.Property{
					{Id: "f1", Key: "avatar", Type: "file", Src: ""},
				},
			},
		},
	})
	if err != nil || !strings.Contains(missingRes.Error, "File not attached") {
		t.Fatalf("expected missing file outcome, got err=%v res=%+v", err, missingRes)
	}

	// 3. GraphQL body
	gqlRes, err := uc.Execute(context.Background(), ExecuteRequest{
		CollectionID: col.ID,
		Request: restrequest.RequestResponse{
			ID:     "req-gql",
			Method: "POST",
			URL:    collection.RequestURL{Raw: "/graphql"},
			Body: &collection.RequestBody{
				Mode: "graphql",
				GraphQL: map[string]any{
					"query":     "{ user(id: 1) { name } }",
					"variables": `{"id":1}`,
				},
			},
		},
	})
	if err != nil || gqlRes.Error != "" || !strings.Contains(gotBody, `"query":"{ user(id: 1) { name } }"`) {
		t.Fatalf("graphql failed: err=%v res=%+v body=%q", err, gqlRes, gotBody)
	}
}

func TestExecute_AuthModesAndInherit(t *testing.T) {
	var gotAuth, gotAPIKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotAPIKey = r.URL.Query().Get("api_key")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	uc, col := setupTestRuntime(t, collection.DocsContent{
		Info: collection.CollectionInfo{Name: "Test"},
		Auth: &collection.CollectionAuth{
			Type:   "bearer",
			Bearer: []collection.Property{{Id: "b1", Key: "token", Value: "{{colToken}}"}},
		},
		Variable: []collection.CollectionVar{
			{ID: "v1", Key: "base_url", Value: srv.URL, Category: "BASE_URL", IsSelected: true},
			{ID: "v2", Key: "colToken", Value: "inherited-secret"},
		},
	})

	// Inherited auth
	inhRes, err := uc.Execute(context.Background(), ExecuteRequest{
		CollectionID: col.ID,
		Request: restrequest.RequestResponse{
			ID:     "req-inh",
			Method: "GET",
			URL:    collection.RequestURL{Raw: "/me"},
			Auth:   &collection.ReqAuth{AuthSource: "inherit"},
		},
	})
	if err != nil || inhRes.Error != "" || gotAuth != "Bearer inherited-secret" {
		t.Fatalf("inherit auth failed: err=%v res=%+v auth=%q", err, inhRes, gotAuth)
	}

	// API Key in query
	akRes, err := uc.Execute(context.Background(), ExecuteRequest{
		CollectionID: col.ID,
		Request: restrequest.RequestResponse{
			ID:     "req-ak",
			Method: "GET",
			URL:    collection.RequestURL{Raw: "/me"},
			Auth: &collection.ReqAuth{
				Type:       "apikey",
				AuthSource: "onrequest",
				APIKey: []collection.Property{
					{Key: "key", Value: "api_key"},
					{Key: "value", Value: "k-999"},
					{Key: "in", Value: "query"},
				},
			},
		},
	})
	if err != nil || akRes.Error != "" || gotAPIKey != "k-999" {
		t.Fatalf("apikey query auth failed: err=%v res=%+v api_key=%q", err, akRes, gotAPIKey)
	}
}

func TestExecute_BinaryTLSCancelAndNetworkErrorIsolation(t *testing.T) {
	// Self-signed TLS server returning binary PNG
	tlsSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow" {
			select {
			case <-r.Context().Done():
				return
			case <-time.After(5 * time.Second):
				w.WriteHeader(200)
			}
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte{0x89, 0x50, 0x4E, 0x47})
	}))
	defer tlsSrv.Close()

	uc, col := setupTestRuntime(t, collection.DocsContent{
		Info: collection.CollectionInfo{Name: "TLS"},
		Variable: []collection.CollectionVar{
			{ID: "v1", Key: "base_url", Value: tlsSrv.URL, Category: "BASE_URL", IsSelected: true},
		},
	})

	// 1. Binary + self-signed TLS
	binRes, err := uc.Execute(context.Background(), ExecuteRequest{
		CollectionID: col.ID,
		Request: restrequest.RequestResponse{
			ID:     "req-bin",
			Method: "GET",
			URL:    collection.RequestURL{Raw: "/img"},
		},
	})
	if err != nil || binRes.Error != "" || !binRes.Response.IsBinary {
		t.Fatalf("binary TLS failed: err=%v res=%+v", err, binRes)
	}
	if !strings.Contains(string(binRes.Response.Data), "data:image/png;base64,") {
		t.Fatalf("expected data URL, got %s", string(binRes.Response.Data))
	}

	// 2. Context cancellation
	cancelCtx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()
	// Wait: cancelCtx returns DeadlineExceeded, whereas explicit user abort returns Canceled.
	userCtx, userCancel := context.WithCancel(context.Background())
	go func() {
		<-cancelCtx.Done()
		userCancel()
	}()
	cancelRes, err := uc.Execute(userCtx, ExecuteRequest{
		CollectionID: col.ID,
		Request: restrequest.RequestResponse{
			ID:     "req-slow",
			Method: "GET",
			URL:    collection.RequestURL{Raw: "/slow"},
		},
	})
	if err != nil || !cancelRes.Canceled || cancelRes.Response == nil || cancelRes.Response.StatusText != "Canceled" {
		t.Fatalf("expected Canceled outcome, got err=%v res=%+v", err, cancelRes)
	}

	// 3. Unreachable port returns StatusCode 0 with err == nil (error isolation)
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	deadAddr := ln.Addr().String()
	_ = ln.Close()

	deadRes, err := uc.Execute(context.Background(), ExecuteRequest{
		CollectionID: col.ID,
		Request: restrequest.RequestResponse{
			ID:     "req-dead",
			Method: "GET",
			URL:    collection.RequestURL{Raw: "http://" + deadAddr + "/ping"},
		},
	})
	if err != nil || deadRes.Error == "" || deadRes.Response == nil || deadRes.Response.StatusCode != 0 {
		t.Fatalf("expected isolated network failure outcome, got err=%v res=%+v", err, deadRes)
	}
}

func TestExecute_FullScriptPipelineMutationAndSkip(t *testing.T) {
	var hits atomic.Int32
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":"srv2-99","hdr":"` + r.Header.Get("X-Pre") + `"}`))
	}))
	defer srv2.Close()

	uc, col := setupTestRuntime(t, collection.DocsContent{
		Info: collection.CollectionInfo{Name: "Scripts"},
		Variable: []collection.CollectionVar{
			{ID: "v1", Key: "base_url", Value: "http://127.0.0.1:1", Category: "BASE_URL", IsSelected: true},
		},
	})

	// 1. Pre-script mutates BASE_URL to srv2 + adds header; post-script parses response & saves variable
	res, err := uc.Execute(context.Background(), ExecuteRequest{
		CollectionID: col.ID,
		Request: restrequest.RequestResponse{
			ID:     "req-pipe",
			Method: "GET",
			URL:    collection.RequestURL{Raw: "/item"},
			PreScript: `
				pm.variables.set('BASE_URL', ` + "`" + srv2.URL + "`" + `);
				pm.request.headers.add({ key: 'X-Pre', value: 'from-wasm' });
				return 'pre-ok';
			`,
			Script: `
				pm.test('from srv2', () => {
					pm.response.to.have.status(200);
					pm.expect(pm.response.json().hdr).to.equal('from-wasm');
				});
				pm.variables.set('savedId', pm.response.json().id);
			`,
		},
	})
	if err != nil {
		t.Fatalf("pipeline Execute err = %v", err)
	}
	if res.PreScriptError != "" || res.PostScriptError != "" || res.Error != "" {
		t.Fatalf("unexpected script/http errors: %+v", res)
	}
	if hits.Load() != 1 || res.Response == nil || res.Response.StatusCode != 200 {
		t.Fatalf("expected 1 hit on srv2 and 200 response, got hits=%d res=%+v", hits.Load(), res)
	}
	if res.Mutations["savedId"] == nil || *res.Mutations["savedId"] != "srv2-99" {
		t.Fatalf("expected persisted mutation savedId=srv2-99, got %+v", res.Mutations)
	}
	if len(res.Tests) != 1 || !res.Tests[0].Passed {
		t.Fatalf("expected passing post test, got %+v", res.Tests)
	}

	// Verify savedId persisted to collection.json
	raw, err := os.ReadFile(col.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"savedId"`) || !strings.Contains(string(raw), `"srv2-99"`) {
		t.Fatalf("expected savedId persisted in collection.json:\n%s", string(raw))
	}

	// 2. skipRequest() prevents HTTP dispatch
	prevHits := hits.Load()
	skipRes, err := uc.Execute(context.Background(), ExecuteRequest{
		CollectionID: col.ID,
		Request: restrequest.RequestResponse{
			ID:        "req-skip",
			Method:    "GET",
			URL:       collection.RequestURL{Raw: "/skip"},
			PreScript: `pm.execution.skipRequest();`,
		},
	})
	if err != nil || !skipRes.Skipped || skipRes.Response != nil || hits.Load() != prevHits {
		t.Fatalf("expected skipped without HTTP call, got err=%v hits=%d/%d res=%+v",
			err, hits.Load(), prevHits, skipRes)
	}
}

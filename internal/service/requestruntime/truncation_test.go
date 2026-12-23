package requestruntime

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rdhmuhammad/apitester/internal/service/collection"
	"github.com/rdhmuhammad/apitester/internal/service/restrequest"
)

func TestExecute_ReportsTruncatedBody(t *testing.T) {
	orig := maxResponseBodyBytes
	maxResponseBodyBytes = 32
	t.Cleanup(func() { maxResponseBodyBytes = orig })

	exact := strings.Repeat("a", 32)
	big := strings.Repeat("b", 256) // gzips to well under 32 bytes, decodes past the cap
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		switch r.URL.Path {
		case "/exact":
			_, _ = w.Write([]byte(exact))
		case "/big":
			_, _ = w.Write([]byte(big))
		case "/gzip-expands":
			w.Header().Set("Content-Encoding", "gzip")
			_, _ = w.Write(gzipBytes(t, []byte(big)))
		}
	}))
	defer srv.Close()

	uc, col := setupTestRuntime(t, collection.DocsContent{
		Info: collection.CollectionInfo{Name: "Test"},
		Variable: []collection.CollectionVar{
			{ID: "v1", Key: "base_url", Value: srv.URL, Category: "BASE_URL", IsSelected: true},
		},
	})

	cases := []struct {
		path          string
		headers       []collection.Header
		wantTruncated bool
		wantBody      string
	}{
		{path: "/exact", wantTruncated: false, wantBody: exact},
		{path: "/big", wantTruncated: true, wantBody: big[:32]},
		{
			path:          "/gzip-expands",
			headers:       []collection.Header{{Id: "h1", Key: "Accept-Encoding", Value: "gzip"}},
			wantTruncated: true,
			wantBody:      big[:32],
		},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			res, err := uc.Execute(context.Background(), ExecuteRequest{
				CollectionID: col.ID,
				Request: restrequest.RequestResponse{
					ID: "req" + tc.path, Name: tc.path, Method: "GET",
					URL:     collection.RequestURL{Raw: tc.path},
					Headers: tc.headers,
				},
			})
			if err != nil || res.Response == nil || res.Error != "" {
				t.Fatalf("Execute: err=%v res=%+v", err, res)
			}
			if res.Response.BodyTruncated != tc.wantTruncated {
				t.Fatalf("BodyTruncated = %v, want %v", res.Response.BodyTruncated, tc.wantTruncated)
			}
			if res.Response.RawText != tc.wantBody {
				t.Fatalf("RawText = %q, want %q", res.Response.RawText, tc.wantBody)
			}
		})
	}
}

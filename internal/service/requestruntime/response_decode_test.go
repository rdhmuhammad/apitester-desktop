package requestruntime

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"compress/zlib"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/andybalholm/brotli"
	"github.com/rdhmuhammad/apitester/internal/service/collection"
	"github.com/rdhmuhammad/apitester/internal/service/restrequest"
)

const decodeTestPayload = `{"message":"hello compressed world"}`

func gzipBytes(t *testing.T, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func zlibBytes(t *testing.T, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zlib.NewWriter(&buf)
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func rawDeflateBytes(t *testing.T, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w, err := flate.NewWriter(&buf, flate.DefaultCompression)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func brotliBytes(t *testing.T, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := brotli.NewWriter(&buf)
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestDecodeContentEncoding(t *testing.T) {
	plain := []byte(decodeTestPayload)
	cases := []struct {
		name     string
		encoding []string
		body     []byte
		want     []byte
	}{
		{name: "gzip", encoding: []string{"gzip"}, body: gzipBytes(t, plain), want: plain},
		{name: "x-gzip uppercase", encoding: []string{"X-GZIP"}, body: gzipBytes(t, plain), want: plain},
		{name: "deflate zlib-wrapped", encoding: []string{"deflate"}, body: zlibBytes(t, plain), want: plain},
		{name: "deflate raw", encoding: []string{"deflate"}, body: rawDeflateBytes(t, plain), want: plain},
		{name: "brotli", encoding: []string{"br"}, body: brotliBytes(t, plain), want: plain},
		{name: "stacked gzip then br", encoding: []string{"gzip, br"}, body: brotliBytes(t, gzipBytes(t, plain)), want: plain},
		{name: "identity", encoding: []string{"identity"}, body: plain, want: plain},
		{name: "no header", encoding: nil, body: plain, want: plain},
		{name: "unsupported keeps original", encoding: []string{"zstd"}, body: []byte("opaque"), want: []byte("opaque")},
		{name: "corrupt gzip keeps original", encoding: []string{"gzip"}, body: []byte("not gzip"), want: []byte("not gzip")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := &http.Response{Header: http.Header{}}
			for _, v := range tc.encoding {
				resp.Header.Add("Content-Encoding", v)
			}
			if got := decodeContentEncoding(resp, tc.body); !bytes.Equal(got, tc.want) {
				t.Fatalf("decoded = %q, want %q", got, tc.want)
			}
		})
	}

	t.Run("already uncompressed by transport", func(t *testing.T) {
		resp := &http.Response{Header: http.Header{"Content-Encoding": {"gzip"}}, Uncompressed: true}
		if got := decodeContentEncoding(resp, plain); !bytes.Equal(got, plain) {
			t.Fatalf("decoded = %q, want untouched body", got)
		}
	})
}

func TestExecute_UserAcceptEncodingResponseIsDecoded(t *testing.T) {
	var gotAcceptEncoding string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAcceptEncoding = r.Header.Get("Accept-Encoding")
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Encoding", "gzip")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(gzipBytes(t, []byte(decodeTestPayload)))
	}))
	defer srv.Close()

	uc, col := setupTestRuntime(t, collection.DocsContent{
		Info: collection.CollectionInfo{Name: "Test"},
		Variable: []collection.CollectionVar{
			{ID: "v1", Key: "base_url", Value: srv.URL, Category: "BASE_URL", IsSelected: true},
		},
	})

	res, err := uc.Execute(context.Background(), ExecuteRequest{
		CollectionID: col.ID,
		Request: restrequest.RequestResponse{
			ID:     "req-gzip",
			Name:   "Compressed",
			Method: "GET",
			URL:    collection.RequestURL{Raw: "/compressed"},
			Headers: []collection.Header{
				{Id: "h1", Key: "Accept-Encoding", Value: "gzip, deflate, br"},
			},
		},
	})
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if res.Error != "" || res.Response == nil {
		t.Fatalf("unexpected response: %+v", res)
	}
	if gotAcceptEncoding != "gzip, deflate, br" {
		t.Fatalf("Accept-Encoding on wire = %q, want user value preserved", gotAcceptEncoding)
	}
	if res.Response.RawText != decodeTestPayload {
		t.Fatalf("RawText = %q, want decoded JSON", res.Response.RawText)
	}
	if string(res.Response.Data) != decodeTestPayload {
		t.Fatalf("Data = %s, want decoded JSON", res.Response.Data)
	}
	if res.Response.Headers["content-encoding"] != "gzip" {
		t.Fatalf("content-encoding header should still be reported, got %q", res.Response.Headers["content-encoding"])
	}
}

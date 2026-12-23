package requestruntime

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"compress/zlib"
	"io"
	"net/http"
	"strings"

	"github.com/andybalholm/brotli"
)

// decodeContentEncoding undoes Content-Encoding when net/http did not decompress the body itself.
// net/http only decompresses transparently when it added Accept-Encoding on its own; once the user
// sets Accept-Encoding (common in imported Postman collections) the body arrives still encoded.
// Encodings are undone in reverse order of application. On any decode failure, or an encoding this
// runtime does not support, the original bytes are returned unchanged.
func decodeContentEncoding(resp *http.Response, body []byte) []byte {
	if resp.Uncompressed || len(body) == 0 {
		return body
	}
	encodings := parseContentEncodings(resp.Header.Values("Content-Encoding"))
	decoded := body
	for i := len(encodings) - 1; i >= 0; i-- {
		next, ok := decodeOne(encodings[i], decoded)
		if !ok {
			return body
		}
		decoded = next
	}
	return decoded
}

func parseContentEncodings(values []string) []string {
	var out []string
	for _, v := range values {
		for _, part := range strings.Split(v, ",") {
			enc := strings.ToLower(strings.TrimSpace(part))
			if enc != "" && enc != "identity" {
				out = append(out, enc)
			}
		}
	}
	return out
}

func decodeOne(encoding string, data []byte) ([]byte, bool) {
	switch encoding {
	case "gzip", "x-gzip":
		r, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, false
		}
		return readLimited(r)
	case "deflate":
		return decodeDeflate(data)
	case "br":
		return readLimited(brotli.NewReader(bytes.NewReader(data)))
	default:
		return nil, false
	}
}

// decodeDeflate accepts both zlib-wrapped deflate (RFC 9110) and the raw deflate some servers send.
func decodeDeflate(data []byte) ([]byte, bool) {
	if zr, err := zlib.NewReader(bytes.NewReader(data)); err == nil {
		if out, ok := readLimited(zr); ok {
			return out, true
		}
	}
	return readLimited(flate.NewReader(bytes.NewReader(data)))
}

func readLimited(r io.Reader) ([]byte, bool) {
	if c, ok := r.(io.Closer); ok {
		defer c.Close()
	}
	out, err := io.ReadAll(io.LimitReader(r, int64(maxResponseBodyBytes)+1))
	if err != nil {
		return nil, false
	}
	return out, true
}

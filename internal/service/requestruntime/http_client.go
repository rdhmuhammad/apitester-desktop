package requestruntime

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/rdhmuhammad/apitester/internal/service/scriptruntime"
)

// maxResponseBodyBytes caps response bodies (50 MiB); a var only so tests can lower it.
var maxResponseBodyBytes = 50 << 20

var httpHeaderNameRegex = regexp.MustCompile("^[!#$%&'*+\\-.^_`|~0-9A-Za-z]+$")

var (
	strictTransport   = newBaseTransport(false)
	insecureTransport = newBaseTransport(true)
)

func newBaseTransport(insecure bool) *http.Transport {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: insecure}
	return tr
}

func validateHeaders(headers []collectionHeaderAlias) string {
	for _, h := range headers {
		if h.Disabled {
			continue
		}
		if !httpHeaderNameRegex.MatchString(h.Key) {
			name := h.Key
			if name == "" {
				name = "(empty)"
			}
			return fmt.Sprintf(
				`Invalid header name %q. Header names cannot contain spaces or other invalid characters. Use a name such as "X-Request-ID"; if this is a value, move it to the Value column.`,
				name,
			)
		}
	}
	return ""
}

type collectionHeaderAlias struct {
	Key      string
	Value    string
	Disabled bool
}

func validatePreparedHeaders(cfg preparedConfig) string {
	list := make([]collectionHeaderAlias, 0, len(cfg.Headers))
	for _, h := range cfg.Headers {
		list = append(list, collectionHeaderAlias{Key: h.Key, Value: h.Value, Disabled: h.Disabled})
	}
	return validateHeaders(list)
}

func buildRequestBody(cfg preparedConfig) (io.Reader, string, string) {
	isMultipart := strings.Contains(strings.ToLower(cfg.ContentType), "multipart/form-data")
	if isMultipart {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		var missing []string

		for _, item := range cfg.FormData {
			if item.Disabled || item.Key == "" {
				continue
			}
			if item.Type == "file" {
				if strings.TrimSpace(item.Src) == "" {
					missing = append(missing, item.Key)
					continue
				}
				if err := writeMultipartFile(mw, item.Key, item.Src); err != nil {
					missing = append(missing, item.Key)
				}
				continue
			}
			if err := mw.WriteField(item.Key, item.Value); err != nil {
				return nil, "", fmt.Sprintf("Failed to write form field %q: %v", item.Key, err)
			}
		}
		if len(missing) > 0 {
			return nil, "", fmt.Sprintf("File not attached for multipart field(s): %s. Please select the file again.", strings.Join(missing, ", "))
		}
		if err := mw.Close(); err != nil {
			return nil, "", fmt.Sprintf("Failed to finalize multipart body: %v", err)
		}
		return &buf, mw.FormDataContentType(), ""
	}

	if cfg.BodyMode == "file" && strings.TrimSpace(cfg.FileSrc) != "" {
		data, err := os.ReadFile(cfg.FileSrc)
		if err != nil {
			return nil, "", fmt.Sprintf("Unable to read body file %q: %v", cfg.FileSrc, err)
		}
		ct := cfg.ContentType
		if ct == "" {
			ct = "application/octet-stream"
		}
		return bytes.NewReader(data), ct, ""
	}

	if cfg.RawBody == "" {
		return nil, cfg.ContentType, ""
	}
	return strings.NewReader(cfg.RawBody), cfg.ContentType, ""
}

func writeMultipartFile(mw *multipart.Writer, fieldName, srcPath string) error {
	f, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer f.Close()

	part, err := mw.CreateFormFile(fieldName, filepath.Base(srcPath))
	if err != nil {
		return err
	}
	_, err = io.Copy(part, f)
	return err
}

func executeHTTP(ctx context.Context, cfg preparedConfig) ExecuteResponse {
	res := newExecuteResponse()
	if errMsg := validatePreparedHeaders(cfg); errMsg != "" {
		res.Error = errMsg
		return res
	}

	targetURL, err := buildTargetURL(cfg)
	if err != nil {
		res.Error = err.Error()
		return res
	}

	bodyReader, contentType, bodyErr := buildRequestBody(cfg)
	if bodyErr != "" {
		res.Error = bodyErr
		return res
	}

	rawReq := buildRawRequest(cfg, targetURL)
	httpReq, err := http.NewRequestWithContext(ctx, cfg.Method, targetURL, bodyReader)
	if err != nil {
		res.Error = err.Error()
		return res
	}

	applyWireHeaders(httpReq, cfg, contentType)

	tr := strictTransport
	if cfg.InsecureSkipVerify {
		tr = insecureTransport
	}
	client := &http.Client{Transport: tr}

	started := time.Now()
	resp, doErr := client.Do(httpReq)
	elapsedMs := time.Since(started).Milliseconds()

	if doErr != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			res.Canceled = true
			res.Response = canceledResponse(rawReq)
			return res
		}
		res.Error = doErr.Error()
		res.Response = failureResponse(rawReq, elapsedMs, doErr.Error())
		return res
	}
	defer resp.Body.Close()

	parsedResp, readErr := parseHTTPResponse(resp, rawReq, elapsedMs)
	if readErr != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			res.Canceled = true
			res.Response = canceledResponse(rawReq)
			return res
		}
		res.Error = readErr.Error()
		res.Response = failureResponse(rawReq, elapsedMs, readErr.Error())
		return res
	}

	res.Response = &parsedResp
	return res
}

func applyWireHeaders(httpReq *http.Request, cfg preparedConfig, effectiveCT string) {
	if effectiveCT != "" {
		httpReq.Header.Set("Content-Type", effectiveCT)
	}
	for _, h := range cfg.Headers {
		if h.Disabled {
			continue
		}
		switch strings.ToLower(h.Key) {
		case "host":
			httpReq.Host = h.Value
		case "content-length":
			if n, err := strconv.ParseInt(strings.TrimSpace(h.Value), 10, 64); err == nil && n >= 0 {
				httpReq.ContentLength = n
			}
		case "user-agent":
			httpReq.Header.Set("User-Agent", h.Value)
		default:
			httpReq.Header.Add(h.Key, h.Value)
		}
	}
}

func parseHTTPResponse(resp *http.Response, rawReq string, elapsedMs int64) (scriptruntime.ScriptResponseInput, error) {
	// Read one byte past the cap so an oversized body can be reported instead of silently cut.
	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, int64(maxResponseBodyBytes)+1))
	if err != nil {
		return scriptruntime.ScriptResponseInput{}, err
	}
	truncated := len(bodyBytes) > maxResponseBodyBytes
	if !truncated {
		bodyBytes = decodeContentEncoding(resp, bodyBytes)
	}
	if len(bodyBytes) > maxResponseBodyBytes {
		truncated = true
		bodyBytes = bodyBytes[:maxResponseBodyBytes]
	}

	headers := make(map[string]string, len(resp.Header))
	for k, vals := range resp.Header {
		headers[strings.ToLower(k)] = strings.Join(vals, ", ")
	}

	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	isJSONOrText := ct == "" || strings.Contains(ct, "application/json") || strings.Contains(ct, "+json") || strings.Contains(ct, "text/")
	isBinary := ct != "" && !isJSONOrText

	var data json.RawMessage
	rawText := ""
	if isBinary {
		mimeType := strings.SplitN(ct, ";", 2)[0]
		dataURL := "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(bodyBytes)
		data, _ = json.Marshal(dataURL)
	} else {
		rawText = string(bodyBytes)
		trimmed := bytes.TrimSpace(bodyBytes)
		if len(trimmed) > 0 && json.Valid(trimmed) {
			data = json.RawMessage(trimmed)
		} else {
			data, _ = json.Marshal(rawText)
		}
	}

	byteLen := int64(len(bodyBytes))
	return scriptruntime.ScriptResponseInput{
		RawRequest:        rawReq,
		ResponseTime:      elapsedMs,
		ResponseSize:      fmt.Sprintf("%.2f", float64(byteLen)/1024.0),
		ResponseSizeBytes: byteLen,
		Protocol:          resp.Proto,
		StatusCode:        resp.StatusCode,
		StatusText:        cleanStatusText(resp.StatusCode, resp.Status),
		Data:              data,
		RawText:           rawText,
		ContentType:       ct,
		IsBinary:          isBinary,
		Headers:           headers,
		BodyTruncated:     truncated,
	}, nil
}

func cleanStatusText(code int, rawStatus string) string {
	prefix := strconv.Itoa(code) + " "
	trimmed := strings.TrimSpace(strings.TrimPrefix(rawStatus, prefix))
	if trimmed != "" {
		return trimmed
	}
	if text := http.StatusText(code); text != "" {
		return text
	}
	return "UNKNOWN"
}

func canceledResponse(rawReq string) *scriptruntime.ScriptResponseInput {
	return &scriptruntime.ScriptResponseInput{
		RawRequest:   rawReq,
		Protocol:     "HTTP/1.1",
		ResponseSize: "0",
		StatusText:   "Canceled",
		Headers:      map[string]string{},
	}
}

func failureResponse(rawReq string, elapsedMs int64, msg string) *scriptruntime.ScriptResponseInput {
	return &scriptruntime.ScriptResponseInput{
		RawRequest:   rawReq,
		Protocol:     "HTTP/1.1",
		ResponseTime: elapsedMs,
		ResponseSize: "0",
		StatusText:   msg,
		Headers:      map[string]string{},
	}
}

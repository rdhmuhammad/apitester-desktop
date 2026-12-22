package scriptruntime

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/rdhmuhammad/apitester/internal/service/restrequest"
)

type parityScenario struct {
	Name      string                       `json:"name"`
	Mode      string                       `json:"mode"`
	Script    string                       `json:"script"`
	Request   *restrequest.RequestResponse `json:"request,omitempty"`
	Response  *ScriptResponseInput         `json:"response,omitempty"`
	Variables map[string]string            `json:"variables"`
}

type oracleEnvelope struct {
	Name   string `json:"name"`
	Output struct {
		OK          bool                         `json:"ok"`
		Error       string                       `json:"error,omitempty"`
		Result      json.RawMessage              `json:"result,omitempty"`
		Request     *restrequest.RequestResponse `json:"request,omitempty"`
		Mutations   map[string]*string           `json:"mutations"`
		Logs        []ScriptLog                  `json:"logs"`
		Tests       []ScriptTestResult           `json:"tests"`
		SkipRequest bool                         `json:"skipRequest"`
		NextRequest *string                      `json:"nextRequest"`
	} `json:"output"`
}

func loadGoldenOracle(t *testing.T) map[string]oracleEnvelope {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "golden_oracle.json"))
	if err != nil {
		t.Fatalf("read golden oracle: %v", err)
	}
	var rows []oracleEnvelope
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatalf("unmarshal golden oracle: %v", err)
	}
	out := make(map[string]oracleEnvelope, len(rows))
	for _, row := range rows {
		out[row.Name] = row
	}
	return out
}

func normalizeLogs(logs []ScriptLog) []ScriptLog {
	out := make([]ScriptLog, len(logs))
	for i, l := range logs {
		out[i] = ScriptLog{
			Type:       l.Type,
			Message:    l.Message,
			ScriptType: l.ScriptType,
		}
	}
	return out
}

func normalizeRawJSON(t *testing.T, raw json.RawMessage) any {
	t.Helper()
	if len(bytes.TrimSpace(raw)) == 0 {
		return "__UNDEFINED__"
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("unmarshal json %q: %v", string(raw), err)
	}
	return v
}

func scrubRandomIDs(v any) any {
	switch val := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(val))
		for k, item := range val {
			if k == "id" {
				if s, ok := item.(string); ok && s != "req-1" && s != "q-1" && s != "h-1" {
					out[k] = "__SYNTHETIC_ID__"
					continue
				}
			}
			out[k] = scrubRandomIDs(item)
		}
		return out
	case []any:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = scrubRandomIDs(item)
		}
		return out
	default:
		return val
	}
}

func normalizeRequestForParity(t *testing.T, req restrequest.RequestResponse) any {
	t.Helper()
	raw, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	var m any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return scrubRandomIDs(m)
}

func derefMutations(m map[string]*string) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		if v == nil {
			out[k] = "<nil>"
		} else {
			out[k] = *v
		}
	}
	return out
}

func TestUsecase_GoldenParityWithWebWorker(t *testing.T) {
	uc := newTestUsecase(t)
	baseReq := sampleRequest()

	scenarios := []parityScenario{
		{
			Name:    "pre_variables_and_cryptojs_and_btoa",
			Mode:    "prerequest",
			Request: &baseReq,
			Variables: map[string]string{
				"token": "old",
				"drop":  "remove-me",
				"host":  "api.example.com",
			},
			Script: `
				const CryptoJS = require('crypto-js');
				const sig = CryptoJS.HmacSHA256('payload', 'secret');
				pm.variables.set('hmac', sig);
				pm.environment.set('num', 42);
				pm.collectionVariables.set('obj', { nested: true });
				pm.globals.unset('drop');
				const basic = btoa('alice:pass');
				const decoded = atob(basic);
				const tpl = pm.variables.replaceIn('https://{{host}}/items?n={{num}}');
				return {
					hasToken: pm.variables.has('token'),
					hasDrop: pm.variables.has('drop'),
					numType: typeof pm.variables.get('num'),
					basic,
					decoded,
					tpl,
					hmacHex: sig.toString()
				};
			`,
		},
		{
			Name:      "pre_url_and_headers_mutations",
			Mode:      "prerequest",
			Request:   &baseReq,
			Variables: map[string]string{},
			Script: `
				const { Url } = require('postman-collection');
				const parsed = Url.parse('https://next.example.org:8443/v2/orders?page=2#top');
				pm.request.url.update(parsed.raw);
				pm.request.url.addQueryParams({ sort: 'desc' });
				pm.request.url.removeQueryParams('page');
				pm.request.headers.upsert({ key: 'Accept', value: 'application/xml' });
				pm.request.headers.add({ key: 'X-Trace', value: 'trace-99' });
				pm.request.method = 'POST';
				return {
					raw: pm.request.url.toString(),
					firstHeaderKey: pm.request.headers[0].key,
					trace: pm.request.headers.get('x-trace'),
					hasAccept: pm.request.headers.has('accept', 'application/xml')
				};
			`,
		},
		{
			Name:      "pre_body_and_auth_mutations",
			Mode:      "prerequest",
			Request:   &baseReq,
			Variables: map[string]string{},
			Script: `
				pm.request.body.update({ mode: 'urlencoded', urlencoded: [{ key: 'grant_type', value: 'client_credentials' }] });
				pm.request.auth.use('bearer', { token: 'jwt-abc' });
				pm.request.auth.parameters().upsert({ key: 'prefix', value: 'Bearer' });
				return {
					bodyStr: pm.request.body.toString(),
					isEmpty: pm.request.body.isEmpty(),
					authType: pm.request.auth.type
				};
			`,
		},
		{
			Name:      "pre_skip_and_next_request_and_null_return",
			Mode:      "prerequest",
			Request:   &baseReq,
			Variables: map[string]string{},
			Script: `
				console.log('skipping', { id: pm.info.requestId });
				pm.execution.skipRequest();
				pm.execution.setNextRequest('Fallback Step');
				return null;
			`,
		},
		{
			Name:      "pre_undefined_return",
			Mode:      "prerequest",
			Request:   &baseReq,
			Variables: map[string]string{},
			Script:    `pm.variables.set('sideEffect', 'done');`,
		},
		{
			Name:    "post_response_assertions_and_tests",
			Mode:    "postrequest",
			Request: &baseReq,
			Response: &ScriptResponseInput{
				RawRequest:        "GET https://api.example.com/v1/users HTTP/1.1",
				ResponseTime:      123,
				ResponseSize:      "0.08 KB",
				ResponseSizeBytes: 82,
				Protocol:          "HTTP/1.1",
				StatusCode:        201,
				StatusText:        "Created",
				Data:              json.RawMessage(`{"id":7,"email":"dev@example.com","tags":["go","wasm"]}`),
				RawText:           `{"id":7,"email":"dev@example.com","tags":["go","wasm"]}`,
				ContentType:       "application/json",
				Headers:           map[string]string{"Content-Type": "application/json", "X-Env": "staging"},
			},
			Variables: map[string]string{},
			Script: `
				pm.test('status and headers', () => {
					pm.response.to.have.status(201);
					pm.response.to.be.success;
					pm.response.to.be.json;
					pm.response.to.have.header('content-type', 'application/json');
					pm.expect(pm.response.headers.get('x-env')).to.equal('staging');
					pm.expect(pm.response.headers['X-Env']).to.equal('staging');
				});
				pm.test('json schema and expect chains', () => {
					const body = pm.response.json();
					pm.expect(body).to.have.keys('id', 'email', 'tags');
					pm.expect(body).to.have.property('email', 'dev@example.com');
					pm.expect(body.id).to.be.above(5).and.not.below(7);
					pm.expect(body.tags).to.be.a('array').and.have.lengthOf(2).and.include('wasm');
					pm.expect(body.email).to.match(/@example\.com$/);
					pm.response.to.have.body(/dev@example\.com/);
					pm.response.to.have.jsonBody({ id: 7, email: 'dev@example.com', tags: ['go', 'wasm'] });
					pm.response.to.have.jsonSchema({
						type: 'object',
						required: ['id', 'email'],
						properties: {
							id: { type: 'integer', minimum: 1 },
							email: { type: 'string', format: 'email' }
						}
					});
				});
				pm.variables.set('createdId', pm.response.json().id);
			`,
		},
		{
			Name:    "post_failing_test_and_readonly_body_and_not_chains",
			Mode:    "postrequest",
			Request: &baseReq,
			Response: &ScriptResponseInput{
				StatusCode:        404,
				StatusText:        "Not Found",
				ResponseTime:      15,
				ResponseSizeBytes: 24,
				Data:              json.RawMessage(`{"error":"missing"}`),
				RawText:           `{"error":"missing"}`,
				Headers:           map[string]string{"X-Req": "1"},
			},
			Variables: map[string]string{},
			Script: `
				pm.request.body.update('mutated-should-ignore');
				pm.test('client error assertions', () => {
					pm.response.to.be.clientError;
					pm.response.to.be.error;
					pm.response.to.not.be.ok;
					pm.expect([]).to.be.empty;
					pm.expect(false).to.be.false;
					pm.expect(null).to.be.null;
					pm.expect(undefined).to.be.undefined;
				});
				pm.test('intentional fail', () => {
					pm.expect(pm.response.code).to.equal(200);
				});
				return { rawBody: pm.request.body.raw, info: pm.info.eventName };
			`,
		},
		{
			Name:    "post_uncaught_error",
			Mode:    "postrequest",
			Request: &baseReq,
			Response: &ScriptResponseInput{
				StatusCode: 500,
				StatusText: "Internal Server Error",
			},
			Variables: map[string]string{},
			Script: `
				console.warn('about to fail');
				throw new Error('unexpected failure');
			`,
		},
	}

	oracleMap := loadGoldenOracle(t)

	for _, sc := range scenarios {
		t.Run(sc.Name, func(t *testing.T) {
			want := oracleMap[sc.Name].Output
			if sc.Mode == "prerequest" {
				got, err := uc.RunPreRequest(context.Background(), PreRequestInput{
					Script:    sc.Script,
					Request:   *sc.Request,
					Variables: sc.Variables,
				})
				if err != nil {
					t.Fatalf("RunPreRequest err = %v", err)
				}
				if got.OK != want.OK || got.Error != want.Error || got.SkipRequest != want.SkipRequest {
					t.Fatalf("status mismatch: got=(%v,%q,%v) want=(%v,%q,%v)",
						got.OK, got.Error, got.SkipRequest, want.OK, want.Error, want.SkipRequest)
				}
				if !reflect.DeepEqual(got.NextRequest, want.NextRequest) {
					t.Fatalf("NextRequest mismatch: got=%v want=%v", got.NextRequest, want.NextRequest)
				}
				if !reflect.DeepEqual(normalizeRawJSON(t, got.Result), normalizeRawJSON(t, want.Result)) {
					t.Fatalf("Result mismatch:\ngot =%s\nwant=%s", string(got.Result), string(want.Result))
				}
				if !reflect.DeepEqual(got.Mutations, want.Mutations) {
					t.Fatalf("Mutations mismatch: got=%+v want=%+v", derefMutations(got.Mutations), derefMutations(want.Mutations))
				}
				if !reflect.DeepEqual(normalizeLogs(got.Logs), normalizeLogs(want.Logs)) {
					t.Fatalf("Logs mismatch: got=%+v want=%+v", got.Logs, want.Logs)
				}
				if !reflect.DeepEqual(got.Tests, want.Tests) {
					t.Fatalf("Tests mismatch: got=%+v want=%+v", got.Tests, want.Tests)
				}
				if want.Request != nil {
					gotReqNorm := normalizeRequestForParity(t, got.Request)
					wantReqNorm := normalizeRequestForParity(t, *want.Request)
					if !reflect.DeepEqual(gotReqNorm, wantReqNorm) {
						t.Fatalf("Request mismatch:\ngot =%#v\nwant=%#v", gotReqNorm, wantReqNorm)
					}
				}
				return
			}

			got, err := uc.RunPostRequest(context.Background(), PostRequestInput{
				Script:    sc.Script,
				Response:  *sc.Response,
				Request:   sc.Request,
				Variables: sc.Variables,
			})
			if err != nil {
				t.Fatalf("RunPostRequest err = %v", err)
			}
			if got.OK != want.OK || got.Error != want.Error {
				t.Fatalf("status mismatch: got=(%v,%q) want=(%v,%q)", got.OK, got.Error, want.OK, want.Error)
			}
			if !reflect.DeepEqual(got.NextRequest, want.NextRequest) {
				t.Fatalf("NextRequest mismatch: got=%v want=%v", got.NextRequest, want.NextRequest)
			}
			if !reflect.DeepEqual(normalizeRawJSON(t, got.Result), normalizeRawJSON(t, want.Result)) {
				t.Fatalf("Result mismatch:\ngot =%s\nwant=%s", string(got.Result), string(want.Result))
			}
			if !reflect.DeepEqual(got.Mutations, want.Mutations) {
				t.Fatalf("Mutations mismatch: got=%+v want=%+v", derefMutations(got.Mutations), derefMutations(want.Mutations))
			}
			if !reflect.DeepEqual(normalizeLogs(got.Logs), normalizeLogs(want.Logs)) {
				t.Fatalf("Logs mismatch: got=%+v want=%+v", got.Logs, want.Logs)
			}
			if !reflect.DeepEqual(got.Tests, want.Tests) {
				t.Fatalf("Tests mismatch: got=%+v want=%+v", got.Tests, want.Tests)
			}
		})
	}
}

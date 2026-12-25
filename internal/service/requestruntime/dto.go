package requestruntime

import (
	"context"
	"encoding/json"

	"github.com/rdhmuhammad/apitester/internal/service/collection"
	"github.com/rdhmuhammad/apitester/internal/service/restrequest"
	"github.com/rdhmuhammad/apitester/internal/service/scriptruntime"
)

type CollectionPort interface {
	LoadExecutionContext(ctx context.Context, collectionID string) (collection.ExecutionContext, error)
	ApplyVariableMutations(ctx context.Context, collectionID string, mutations map[string]*string) error
}

type ScriptPort interface {
	RunPreRequest(ctx context.Context, in scriptruntime.PreRequestInput) (scriptruntime.PreRequestOutput, error)
	RunPostRequest(ctx context.Context, in scriptruntime.PostRequestInput) (scriptruntime.PostRequestOutput, error)
}

type ExecuteRequest struct {
	CollectionID       string                      `json:"collectionId"`
	Request            restrequest.RequestResponse `json:"request"`
	InsecureSkipVerify *bool                       `json:"insecureSkipVerify,omitempty"`
}

// ResolvedRequest is a request resolved the way Execute would send it, for
// callers that open their own connection (GraphQL subscriptions).
type ResolvedRequest struct {
	Method             string              `json:"method"`
	URL                string              `json:"url"`
	Headers            []collection.Header `json:"headers"`
	ContentType        string              `json:"contentType,omitempty"`
	Body               string              `json:"body,omitempty"`
	WebSocketURL       string              `json:"websocketUrl,omitempty"`
	InsecureSkipVerify bool                `json:"insecureSkipVerify"`
	Error              string              `json:"error,omitempty"`
}

type ScriptResultEntry struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data,omitempty"`
}

type ExecuteResponse struct {
	Response        *scriptruntime.ScriptResponseInput `json:"response,omitempty"`
	Results         []ScriptResultEntry                `json:"results,omitempty"`
	Mutations       map[string]*string                 `json:"mutations"`
	Logs            []scriptruntime.ScriptLog          `json:"logs"`
	Tests           []scriptruntime.ScriptTestResult   `json:"tests,omitempty"`
	Skipped         bool                               `json:"skipped,omitempty"`
	Canceled        bool                               `json:"canceled,omitempty"`
	NextRequest     *string                            `json:"nextRequest,omitempty"`
	Error           string                             `json:"error,omitempty"`
	PreScriptError  string                             `json:"preScriptError,omitempty"`
	PostScriptError string                             `json:"postScriptError,omitempty"`
}

func newExecuteResponse() ExecuteResponse {
	return ExecuteResponse{
		Mutations: map[string]*string{},
		Logs:      []scriptruntime.ScriptLog{},
	}
}

func (r *ExecuteResponse) MergeMutations(mutations map[string]*string) {
	if len(mutations) == 0 {
		return
	}
	if r.Mutations == nil {
		r.Mutations = map[string]*string{}
	}
	for k, v := range mutations {
		r.Mutations[k] = v
	}
}

func (r *ExecuteResponse) AppendPreOutcome(out scriptruntime.PreRequestOutput) {
	r.MergeMutations(out.Mutations)
	r.Logs = append(r.Logs, out.Logs...)
	r.Tests = append(r.Tests, out.Tests...)
	if len(out.Result) > 0 {
		r.Results = append(r.Results, ScriptResultEntry{Type: "prerequest", Data: out.Result})
	}
	if out.NextRequest != nil {
		r.NextRequest = out.NextRequest
	}
	r.Skipped = out.SkipRequest
}

func (r *ExecuteResponse) AppendPostOutcome(out scriptruntime.PostRequestOutput) {
	r.MergeMutations(out.Mutations)
	r.Logs = append(r.Logs, out.Logs...)
	r.Tests = append(r.Tests, out.Tests...)
	if len(out.Result) > 0 {
		r.Results = append(r.Results, ScriptResultEntry{Type: "postrequest", Data: out.Result})
	}
	if out.NextRequest != nil {
		r.NextRequest = out.NextRequest
	}
}

func (r *ExecuteResponse) SetPreError(msg string) {
	r.PreScriptError = msg
	r.Logs = append(r.Logs, scriptruntime.ScriptLog{
		Type:       "error",
		Message:    "Pre-request script error: " + msg,
		ScriptType: "prerequest",
	})
}

func (r *ExecuteResponse) SetPostError(msg string) {
	r.PostScriptError = msg
	r.Logs = append(r.Logs, scriptruntime.ScriptLog{
		Type:       "error",
		Message:    "Post-request script error: " + msg,
		ScriptType: "postrequest",
	})
}

type preparedConfig struct {
	BaseURL            string
	Endpoint           string
	Method             string
	Headers            []collection.Header
	QueryParams        []collection.Property
	ContentType        string
	BodyMode           string
	RawBody            string
	FormData           []collection.Property
	FileSrc            string
	InsecureSkipVerify bool
}

type executionState struct {
	config       preparedConfig
	executedReq  restrequest.RequestResponse
	baseEndpoint string
	initialURL   string
}

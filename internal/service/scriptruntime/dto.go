package scriptruntime

import (
	"encoding/json"

	"github.com/rdhmuhammad/apitester/internal/service/restrequest"
)

type ScriptLog struct {
	Type       string `json:"type"`
	Message    string `json:"message"`
	Timestamp  int64  `json:"timestamp"`
	ScriptType string `json:"scriptType,omitempty"`
}

type ScriptTestResult struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Error  string `json:"error,omitempty"`
}

type ScriptResponseInput struct {
	RawRequest        string            `json:"rawRequest"`
	ResponseTime      int64             `json:"responseTime"`
	ResponseSize      string            `json:"responseSize"`
	ResponseSizeBytes int64             `json:"responseSizeBytes,omitempty"`
	Protocol          string            `json:"protocol"`
	StatusCode        int               `json:"statusCode"`
	StatusText        string            `json:"statusText"`
	Data              json.RawMessage   `json:"data,omitempty"`
	RawText           string            `json:"rawText,omitempty"`
	ContentType       string            `json:"contentType,omitempty"`
	IsBinary          bool              `json:"isBinary,omitempty"`
	Headers           map[string]string `json:"headers,omitempty"`
	BodyTruncated     bool              `json:"bodyTruncated,omitempty"`
}

type PreRequestInput struct {
	Script    string                      `json:"script"`
	Request   restrequest.RequestResponse `json:"request"`
	Variables map[string]string           `json:"variables"`
}

type PreRequestOutput struct {
	OK          bool                        `json:"ok"`
	Error       string                      `json:"error,omitempty"`
	Result      json.RawMessage             `json:"result,omitempty"`
	Request     restrequest.RequestResponse `json:"request"`
	Mutations   map[string]*string          `json:"mutations"`
	Logs        []ScriptLog                 `json:"logs"`
	Tests       []ScriptTestResult          `json:"tests,omitempty"`
	SkipRequest bool                        `json:"skipRequest,omitempty"`
	NextRequest *string                     `json:"nextRequest,omitempty"`
}

type PostRequestInput struct {
	Script    string                       `json:"script"`
	Response  ScriptResponseInput          `json:"response"`
	Request   *restrequest.RequestResponse `json:"request,omitempty"`
	Variables map[string]string            `json:"variables"`
}

type PostRequestOutput struct {
	OK          bool               `json:"ok"`
	Error       string             `json:"error,omitempty"`
	Result      json.RawMessage    `json:"result,omitempty"`
	Mutations   map[string]*string `json:"mutations"`
	Logs        []ScriptLog        `json:"logs"`
	Tests       []ScriptTestResult `json:"tests,omitempty"`
	NextRequest *string            `json:"nextRequest,omitempty"`
}

type guestInput struct {
	Mode      string                       `json:"mode"`
	Script    string                       `json:"script"`
	Request   *restrequest.RequestResponse `json:"request,omitempty"`
	Response  *ScriptResponseInput         `json:"response,omitempty"`
	Variables map[string]string            `json:"variables"`
}

func (g *guestInput) SetPreRequest(in PreRequestInput) {
	reqCopy := in.Request
	g.Mode = "prerequest"
	g.Script = in.Script
	g.Request = &reqCopy
	g.Variables = nonNilVars(in.Variables)
}

func (g *guestInput) SetPostRequest(in PostRequestInput) {
	respCopy := in.Response
	g.Mode = "postrequest"
	g.Script = in.Script
	g.Request = in.Request
	g.Response = &respCopy
	g.Variables = nonNilVars(in.Variables)
}

type guestOutput struct {
	OK          bool                         `json:"ok"`
	Error       string                       `json:"error,omitempty"`
	Result      json.RawMessage              `json:"result,omitempty"`
	Request     *restrequest.RequestResponse `json:"request,omitempty"`
	Mutations   map[string]*string           `json:"mutations,omitempty"`
	Logs        []ScriptLog                  `json:"logs,omitempty"`
	Tests       []ScriptTestResult           `json:"tests,omitempty"`
	SkipRequest bool                         `json:"skipRequest,omitempty"`
	NextRequest *string                      `json:"nextRequest,omitempty"`
}

func (o guestOutput) ToPreOutput(fallbackReq restrequest.RequestResponse) PreRequestOutput {
	req := fallbackReq
	if o.Request != nil {
		req = *o.Request
	}
	return PreRequestOutput{
		OK:          o.OK,
		Error:       o.Error,
		Result:      o.Result,
		Request:     req,
		Mutations:   nonNilMutations(o.Mutations),
		Logs:        nonNilLogs(o.Logs),
		Tests:       o.Tests,
		SkipRequest: o.SkipRequest,
		NextRequest: o.NextRequest,
	}
}

func (o guestOutput) ToPostOutput() PostRequestOutput {
	return PostRequestOutput{
		OK:          o.OK,
		Error:       o.Error,
		Result:      o.Result,
		Mutations:   nonNilMutations(o.Mutations),
		Logs:        nonNilLogs(o.Logs),
		Tests:       o.Tests,
		NextRequest: o.NextRequest,
	}
}

func nonNilVars(vars map[string]string) map[string]string {
	if vars == nil {
		return map[string]string{}
	}
	return vars
}

func nonNilMutations(m map[string]*string) map[string]*string {
	if m == nil {
		return map[string]*string{}
	}
	return m
}

func nonNilLogs(logs []ScriptLog) []ScriptLog {
	if logs == nil {
		return []ScriptLog{}
	}
	return logs
}

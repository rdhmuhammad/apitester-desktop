package restrequest

import (
	"encoding/json"

	service "github.com/rdhmuhammad/apitester/internal/service/restrequest"
)

type RequestEvent string

func (receiver RequestEvent) Name() string {
	return string(receiver)
}

const (
	RequestUpdateUrl                RequestEvent = "request:update:url"
	RequestUpdateHeaders            RequestEvent = "request:update:headers"
	RequestUpdateAuth               RequestEvent = "request:update:auth"
	RequestUpdateMethod             RequestEvent = "request:update:method"
	RequestUpdateName               RequestEvent = "request:update:name"
	RequestUpdateQuery              RequestEvent = "request:update:query"
	RequestUpdateBodyJson           RequestEvent = "request:update:body:json"
	RequestUpdateBodyFormdata       RequestEvent = "request:update:body:formdata"
	RequestUpdateScript             RequestEvent = "request:update:script"
	RequestDelete                   RequestEvent = "request:delete"
	RequestSaveResponse             RequestEvent = "request:save:response"
	RequestSaveScript               RequestEvent = "request:save:script"
	RequestSavePostRequestScriptEvt RequestEvent = "request:save:post:request:script"
	RequestError                    RequestEvent = "request:error"
	RequestSuccess                  RequestEvent = "request:success"
	RequestEditPathVariable         RequestEvent = "request:edit:path:variable"
)

type RequestIdentity struct {
	CollectionID string `json:"collectionId"`
	RequestID    string `json:"requestId"`
	decodeErr    error
}

func (r RequestIdentity) DecodeErr() error {
	return r.decodeErr
}

func (r *RequestIdentity) setDecodeErr(err error) {
	r.decodeErr = err
}

type RequestGetPayload struct {
	RequestIdentity
}

type RequestUpdateURLPayload struct {
	RequestIdentity
	service.UpdateURLRequest
}

type RequestEditPathVariablePayload struct {
	RequestIdentity
	service.EditPathVariableRequest
}

type RequestUpdateHeadersPayload struct {
	RequestIdentity
	service.UpdateHeadersRequest
}

type RequestUpdateAuthPayload struct {
	RequestIdentity
	service.UpdateAuthRequest
}

type RequestUpdateMethodPayload struct {
	RequestIdentity
	service.UpdateMethodRequest
}

type RequestUpdateNamePayload struct {
	RequestIdentity
	service.UpdateNameRequest
}

type RequestUpdateQueryPayload struct {
	RequestIdentity
	service.UpdateQueryRequest
}

type RequestUpdateJSONBodyPayload struct {
	RequestIdentity
	service.UpdateJSONBodyRequest
}

type RequestUpdateFormDataBodyPayload struct {
	RequestIdentity
	service.UpdateFormDataBodyRequest
}

type RequestUpdateScriptPayload struct {
	RequestIdentity
	service.UpdatePostRequestScriptRequest
}

type RequestDeletePayload struct {
	RequestIdentity
}

type RequestSaveResponsePayload struct {
	RequestIdentity
	service.SaveResponseRequest
}

type RequestSaveScriptPayload struct {
	RequestIdentity
	service.SavePostRequestScriptRequest
}

type decodeErrorSetter interface {
	setDecodeErr(error)
}

func decodeRequestPayload(msg []any, target decodeErrorSetter) {
	if len(msg) == 0 || msg[0] == nil {
		return
	}
	encoded, err := json.Marshal(msg[0])
	if err != nil {
		target.setDecodeErr(err)
		return
	}
	if err := json.Unmarshal(encoded, target); err != nil {
		target.setDecodeErr(err)
	}
}

func (p *RequestGetPayload) From(msg ...any) {
	decodeRequestPayload(msg, p)
}

func (p *RequestUpdateURLPayload) From(msg ...any) {
	decodeRequestPayload(msg, p)
}

func (p *RequestEditPathVariablePayload) From(msg ...any) {
	decodeRequestPayload(msg, p)
}

func (p *RequestUpdateHeadersPayload) From(msg ...any) {
	decodeRequestPayload(msg, p)
}

func (p *RequestUpdateAuthPayload) From(msg ...any) {
	decodeRequestPayload(msg, p)
}

func (p *RequestUpdateMethodPayload) From(msg ...any) {
	decodeRequestPayload(msg, p)
}

func (p *RequestUpdateNamePayload) From(msg ...any) {
	decodeRequestPayload(msg, p)
}

func (p *RequestUpdateQueryPayload) From(msg ...any) {
	decodeRequestPayload(msg, p)
}

func (p *RequestUpdateJSONBodyPayload) From(msg ...any) {
	decodeRequestPayload(msg, p)
}

func (p *RequestUpdateFormDataBodyPayload) From(msg ...any) {
	decodeRequestPayload(msg, p)
}

func (p *RequestUpdateScriptPayload) From(msg ...any) {
	decodeRequestPayload(msg, p)
}

func (p *RequestDeletePayload) From(msg ...any) {
	decodeRequestPayload(msg, p)
}

func (p *RequestSaveResponsePayload) From(msg ...any) {
	decodeRequestPayload(msg, p)
}

func (p *RequestSaveScriptPayload) From(msg ...any) {
	decodeRequestPayload(msg, p)
}

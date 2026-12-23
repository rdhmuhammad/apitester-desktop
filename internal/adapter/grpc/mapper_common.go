package grpcadapter

import (
	"bytes"
	"encoding/json"
	"maps"
	"time"

	apitesterv1 "github.com/rdhmuhammad/apitester/internal/adapter/grpc/gen/apitester/v1"
	"github.com/rdhmuhammad/apitester/internal/domain"
	collectionSvc "github.com/rdhmuhammad/apitester/internal/service/collection"
	projSvc "github.com/rdhmuhammad/apitester/internal/service/project"
	restSvc "github.com/rdhmuhammad/apitester/internal/service/restrequest"
	"github.com/rdhmuhammad/apitester/internal/service/scriptruntime"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func sliceMap[A, B any](in []A, fn func(A) B) []B {
	out := make([]B, 0, len(in))
	for _, item := range in {
		out = append(out, fn(item))
	}
	return out
}

func sliceMapErr[A, B any](in []A, fn func(A) (B, error)) ([]B, error) {
	out := make([]B, 0, len(in))
	for _, item := range in {
		mapped, err := fn(item)
		if err != nil {
			return nil, err
		}
		out = append(out, mapped)
	}
	return out, nil
}

func timeToProto(t time.Time) *timestamppb.Timestamp {
	if t.IsZero() {
		return nil
	}
	return timestamppb.New(t)
}

func anyToProtoValue(v any) (*structpb.Value, error) {
	if v == nil {
		return nil, nil
	}
	if val, err := structpb.NewValue(v); err == nil {
		return val, nil
	}
	encoded, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return rawToProtoValue(encoded)
}

func rawToProtoValue(raw json.RawMessage) (*structpb.Value, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil, nil
	}
	var decoded any
	if err := json.Unmarshal(trimmed, &decoded); err != nil {
		return nil, err
	}
	return structpb.NewValue(decoded)
}

func protoValueToAny(v *structpb.Value) any {
	if v == nil {
		return nil
	}
	return v.AsInterface()
}

func protoValueToRaw(v *structpb.Value) json.RawMessage {
	if v == nil {
		return nil
	}
	encoded, err := json.Marshal(v.AsInterface())
	if err != nil {
		return nil
	}
	return json.RawMessage(encoded)
}

func mapToProtoStruct(m map[string]any) (*structpb.Struct, error) {
	if len(m) == 0 {
		return nil, nil
	}
	if st, err := structpb.NewStruct(m); err == nil {
		return st, nil
	}
	encoded, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	var normalized map[string]any
	if err := json.Unmarshal(encoded, &normalized); err != nil {
		return nil, err
	}
	return structpb.NewStruct(normalized)
}

func protoStructToMap(s *structpb.Struct) map[string]any {
	if s == nil {
		return nil
	}
	return s.AsMap()
}

func projectRespToProto(p projSvc.ProjectResponse) *apitesterv1.Project {
	return &apitesterv1.Project{
		Id:         p.ID,
		Name:       p.Name,
		IsSelected: p.IsSelected,
		Path:       p.Path,
		UpdatedAt:  timeToProto(p.UpdatedAt),
		CreatedAt:  timeToProto(p.CreatedAt),
	}
}

func collectionDomainToProto(c domain.Collection) *apitesterv1.Collection {
	return &apitesterv1.Collection{
		Id:          c.ID,
		ProjectId:   c.ProjectID,
		Name:        c.Name,
		IsSelected:  c.IsSelected,
		Path:        c.Path,
		TestsuiteId: c.TestSuiteID,
		UpdatedAt:   timeToProto(c.UpdatedAt),
		CreatedAt:   timeToProto(c.CreatedAt),
	}
}

func activeCollectionToProto(c collectionSvc.ActiveCollectionResponse) *apitesterv1.ActiveCollection {
	return &apitesterv1.ActiveCollection{
		Id:          c.ID,
		ProjectId:   c.ProjectID,
		Name:        c.Name,
		Description: c.Description,
		Version:     c.Version,
		Path:        c.Path,
		IsSelected:  c.IsSelected,
		TestsuiteId: c.TestSuiteID,
		UpdatedAt:   timeToProto(c.UpdatedAt),
		CreatedAt:   timeToProto(c.CreatedAt),
	}
}

func collectionVarToProto(v collectionSvc.CollectionVar) *apitesterv1.CollectionVar {
	return &apitesterv1.CollectionVar{
		Id:         v.ID,
		Key:        v.Key,
		Category:   v.Category,
		Value:      v.Value,
		Type:       v.Type,
		IsSelected: v.IsSelected,
	}
}

func propertyToProto(p collectionSvc.Property) *apitesterv1.Property {
	return &apitesterv1.Property{
		Id:          p.Id,
		Key:         p.Key,
		Value:       p.Value,
		Type:        p.Type,
		Src:         p.Src,
		Description: p.Description,
		Disabled:    p.Disabled,
	}
}

func protoToProperty(p *apitesterv1.Property) collectionSvc.Property {
	if p == nil {
		return collectionSvc.Property{}
	}
	return collectionSvc.Property{
		Id:          p.Id,
		Key:         p.Key,
		Value:       p.Value,
		Type:        p.Type,
		Src:         p.Src,
		Description: p.Description,
		Disabled:    p.Disabled,
	}
}

func headerToProto(h collectionSvc.Header) *apitesterv1.Header {
	return &apitesterv1.Header{
		Id:          h.Id,
		Key:         h.Key,
		Value:       h.Value,
		Description: h.Description,
		Disabled:    h.Disabled,
	}
}

func protoToHeader(h *apitesterv1.Header) collectionSvc.Header {
	if h == nil {
		return collectionSvc.Header{}
	}
	return collectionSvc.Header{
		Id:          h.Id,
		Key:         h.Key,
		Value:       h.Value,
		Description: h.Description,
		Disabled:    h.Disabled,
	}
}

func pathVarToProto(v collectionSvc.PathVariable) *apitesterv1.PathVariable {
	return &apitesterv1.PathVariable{Id: v.ID, Key: v.Key, Value: v.Value}
}

func protoToPathVar(v *apitesterv1.PathVariable) collectionSvc.PathVariable {
	if v == nil {
		return collectionSvc.PathVariable{}
	}
	return collectionSvc.PathVariable{ID: v.Id, Key: v.Key, Value: v.Value}
}

func requestURLToProto(u collectionSvc.RequestURL) *apitesterv1.RequestURL {
	var auth *apitesterv1.URLAuth
	if u.Auth != nil {
		auth = &apitesterv1.URLAuth{User: u.Auth.User, Password: u.Auth.Password}
	}
	return &apitesterv1.RequestURL{
		Raw:      u.Raw,
		Protocol: u.Protocol,
		Host:     append([]string{}, u.Host...),
		Port:     u.Port,
		Path:     append([]string{}, u.Path...),
		Query:    sliceMap(u.Query, propertyToProto),
		Hash:     u.Hash,
		Auth:     auth,
		Variable: sliceMap(u.Variable, pathVarToProto),
	}
}

func protoToRequestURL(u *apitesterv1.RequestURL) collectionSvc.RequestURL {
	if u == nil {
		return collectionSvc.RequestURL{
			Host:  []string{},
			Path:  []string{},
			Query: []collectionSvc.Property{},
		}
	}
	var auth *collectionSvc.URLAuth
	if u.Auth != nil {
		auth = &collectionSvc.URLAuth{User: u.Auth.User, Password: u.Auth.Password}
	}
	return collectionSvc.RequestURL{
		Raw:      u.Raw,
		Protocol: u.Protocol,
		Host:     append([]string{}, u.Host...),
		Port:     u.Port,
		Path:     append([]string{}, u.Path...),
		Query:    sliceMap(u.Query, protoToProperty),
		Hash:     u.Hash,
		Auth:     auth,
		Variable: sliceMap(u.Variable, protoToPathVar),
	}
}

func collectionAuthToProto(a *collectionSvc.CollectionAuth) *apitesterv1.CollectionAuth {
	if a == nil {
		return nil
	}
	return &apitesterv1.CollectionAuth{
		Type:   a.Type,
		Bearer: sliceMap(a.Bearer, propertyToProto),
	}
}

func reqAuthToProto(a *collectionSvc.ReqAuth) *apitesterv1.ReqAuth {
	if a == nil {
		return nil
	}
	return &apitesterv1.ReqAuth{
		Id:         a.ID,
		Name:       a.Name,
		Type:       a.Type,
		Disabled:   a.Disabled,
		Bearer:     sliceMap(a.Bearer, propertyToProto),
		Basic:      sliceMap(a.Basic, propertyToProto),
		Apikey:     sliceMap(a.APIKey, propertyToProto),
		Oauth2:     sliceMap(a.OAuth2, propertyToProto),
		AuthSource: a.AuthSource,
	}
}

func protoToReqAuth(a *apitesterv1.ReqAuth) *collectionSvc.ReqAuth {
	if a == nil {
		return nil
	}
	return &collectionSvc.ReqAuth{
		ID:         a.Id,
		Name:       a.Name,
		Type:       a.Type,
		Disabled:   a.Disabled,
		Bearer:     sliceMap(a.Bearer, protoToProperty),
		Basic:      sliceMap(a.Basic, protoToProperty),
		APIKey:     sliceMap(a.Apikey, protoToProperty),
		OAuth2:     sliceMap(a.Oauth2, protoToProperty),
		AuthSource: a.AuthSource,
	}
}

func socketMessageToProto(m collectionSvc.SocketMessage) (*apitesterv1.SocketMessage, error) {
	args, err := sliceMapErr(m.Args, rawToProtoValue)
	if err != nil {
		return nil, err
	}
	return &apitesterv1.SocketMessage{
		Id:      m.ID,
		Name:    m.Name,
		Format:  m.Format,
		Payload: m.Payload,
		Event:   m.Event,
		Args:    args,
		Ack:     m.Ack,
	}, nil
}

func protoToSocketMessage(m *apitesterv1.SocketMessage) collectionSvc.SocketMessage {
	if m == nil {
		return collectionSvc.SocketMessage{}
	}
	return collectionSvc.SocketMessage{
		ID:      m.Id,
		Name:    m.Name,
		Format:  m.Format,
		Payload: m.Payload,
		Event:   m.Event,
		Args:    sliceMap(m.Args, protoValueToRaw),
		Ack:     m.Ack,
	}
}

func socketListenerToProto(l collectionSvc.SocketListener) *apitesterv1.SocketListener {
	return &apitesterv1.SocketListener{Id: l.ID, Event: l.Event, Enabled: l.Enabled}
}

func protoToSocketListener(l *apitesterv1.SocketListener) collectionSvc.SocketListener {
	if l == nil {
		return collectionSvc.SocketListener{}
	}
	return collectionSvc.SocketListener{ID: l.Id, Event: l.Event, Enabled: l.Enabled}
}

func requestBodyToProto(b *collectionSvc.RequestBody) (*apitesterv1.RequestBody, error) {
	if b == nil {
		return nil, nil
	}
	fileVal, err := anyToProtoValue(b.File)
	if err != nil {
		return nil, err
	}
	gqlVal, err := anyToProtoValue(b.GraphQL)
	if err != nil {
		return nil, err
	}
	optsStruct, err := mapToProtoStruct(b.Options)
	if err != nil {
		return nil, err
	}
	return &apitesterv1.RequestBody{
		Mode:       b.Mode,
		Raw:        b.Raw,
		Formdata:   sliceMap(b.FormData, propertyToProto),
		Urlencoded: sliceMap(b.URLEncoded, propertyToProto),
		File:       fileVal,
		Graphql:    gqlVal,
		Options:    optsStruct,
		Disabled:   b.Disabled,
	}, nil
}

func protoToRequestBody(b *apitesterv1.RequestBody) *collectionSvc.RequestBody {
	if b == nil {
		return nil
	}
	return &collectionSvc.RequestBody{
		Mode:       b.Mode,
		Raw:        b.Raw,
		FormData:   sliceMap(b.Formdata, protoToProperty),
		URLEncoded: sliceMap(b.Urlencoded, protoToProperty),
		File:       protoValueToAny(b.File),
		GraphQL:    protoValueToAny(b.Graphql),
		Options:    protoStructToMap(b.Options),
		Disabled:   b.Disabled,
	}
}

func responseCookieToProto(c collectionSvc.ResponseCookie) *apitesterv1.ResponseCookie {
	return &apitesterv1.ResponseCookie{
		Key: c.Key, Value: c.Value, Domain: c.Domain, Path: c.Path, Secure: c.Secure, HttpOnly: c.HTTPOnly,
	}
}

func protoToResponseCookie(c *apitesterv1.ResponseCookie) collectionSvc.ResponseCookie {
	if c == nil {
		return collectionSvc.ResponseCookie{}
	}
	return collectionSvc.ResponseCookie{
		Key: c.Key, Value: c.Value, Domain: c.Domain, Path: c.Path, Secure: c.Secure, HTTPOnly: c.HttpOnly,
	}
}

func requestToProto(r *collectionSvc.Request) (*apitesterv1.Request, error) {
	if r == nil {
		return nil, nil
	}
	body, err := requestBodyToProto(r.Body)
	if err != nil {
		return nil, err
	}
	msgs, err := sliceMapErr(r.Messages, socketMessageToProto)
	if err != nil {
		return nil, err
	}
	return &apitesterv1.Request{
		FunIden:     r.FunIden,
		Type:        r.Type,
		Method:      r.Method,
		Auth:        reqAuthToProto(r.Auth),
		Header:      sliceMap(r.Header, headerToProto),
		Body:        body,
		Url:         requestURLToProto(r.URL),
		Messages:    msgs,
		Listeners:   sliceMap(r.Listeners, socketListenerToProto),
		Description: r.Description,
	}, nil
}

func protoToRequest(r *apitesterv1.Request) *collectionSvc.Request {
	if r == nil {
		return nil
	}
	return &collectionSvc.Request{
		FunIden:     r.FunIden,
		Type:        r.Type,
		Method:      r.Method,
		Auth:        protoToReqAuth(r.Auth),
		Header:      sliceMap(r.Header, protoToHeader),
		Body:        protoToRequestBody(r.Body),
		URL:         protoToRequestURL(r.Url),
		Messages:    sliceMap(r.Messages, protoToSocketMessage),
		Listeners:   sliceMap(r.Listeners, protoToSocketListener),
		Description: r.Description,
	}
}

func collectionResponseToProto(r collectionSvc.CollectionResponse) (*apitesterv1.CollectionResponse, error) {
	origReq, err := requestToProto(r.OriginalRequest)
	if err != nil {
		return nil, err
	}
	return &apitesterv1.CollectionResponse{
		Id:                    r.ID,
		Name:                  r.Name,
		OriginalRequest:       origReq,
		Status:                r.Status,
		Code:                  int32(r.Code),
		PostmanPreviewlanguage: r.PreviewLanguage,
		Header:                sliceMap(r.Header, headerToProto),
		Cookie:                sliceMap(r.Cookie, responseCookieToProto),
		Body:                  r.Body,
	}, nil
}

func protoToCollectionResponse(r *apitesterv1.CollectionResponse) collectionSvc.CollectionResponse {
	if r == nil {
		return collectionSvc.CollectionResponse{}
	}
	return collectionSvc.CollectionResponse{
		ID:              r.Id,
		Name:            r.Name,
		OriginalRequest: protoToRequest(r.OriginalRequest),
		Status:          r.Status,
		Code:            int(r.Code),
		PreviewLanguage: r.PostmanPreviewlanguage,
		Header:          sliceMap(r.Header, protoToHeader),
		Cookie:          sliceMap(r.Cookie, protoToResponseCookie),
		Body:            r.Body,
	}
}

func collectionEventToProto(ev collectionSvc.CollectionEvent) (*apitesterv1.CollectionEvent, error) {
	srcVal, err := anyToProtoValue(ev.Script.Src)
	if err != nil {
		return nil, err
	}
	return &apitesterv1.CollectionEvent{
		Id:       ev.ID,
		Listen:   ev.Listen,
		Disabled: ev.Disabled,
		Script: &apitesterv1.EventScript{
			Id:   ev.Script.ID,
			Name: ev.Script.Name,
			Exec: append([]string{}, ev.Script.Exec...),
			Type: ev.Script.Type,
			Src:  srcVal,
		},
	}, nil
}

func collectionItemToProto(item collectionSvc.CollectionItem) (*apitesterv1.CollectionItem, error) {
	children, err := sliceMapErr(item.Item, collectionItemToProto)
	if err != nil {
		return nil, err
	}
	req, err := requestToProto(item.Request)
	if err != nil {
		return nil, err
	}
	resps, err := sliceMapErr(item.Response, collectionResponseToProto)
	if err != nil {
		return nil, err
	}
	events, err := sliceMapErr(item.Event, collectionEventToProto)
	if err != nil {
		return nil, err
	}
	return &apitesterv1.CollectionItem{
		FunIden:     item.FunIden,
		Name:        item.Name,
		Item:        children,
		Request:     req,
		Response:    resps,
		Event:       events,
		ApiTester:   item.ApiTester,
		Id:          item.ID,
		Description: item.Description,
	}, nil
}

func restRequestResponseToProto(r restSvc.RequestResponse) (*apitesterv1.RequestResponse, error) {
	body, err := requestBodyToProto(r.Body)
	if err != nil {
		return nil, err
	}
	resps, err := sliceMapErr(r.Responses, collectionResponseToProto)
	if err != nil {
		return nil, err
	}
	msgs, err := sliceMapErr(r.Messages, socketMessageToProto)
	if err != nil {
		return nil, err
	}
	return &apitesterv1.RequestResponse{
		Id:        r.ID,
		Name:      r.Name,
		Type:      r.Type,
		Method:    r.Method,
		Url:       requestURLToProto(r.URL),
		Headers:   sliceMap(r.Headers, headerToProto),
		Query:     sliceMap(r.Query, propertyToProto),
		Body:      body,
		Auth:      reqAuthToProto(r.Auth),
		PreScript: r.PreScript,
		Script:    r.Script,
		Responses: resps,
		Messages:  msgs,
		Listeners: sliceMap(r.Listeners, socketListenerToProto),
		Version:   r.Version,
	}, nil
}

func protoToRestRequestResponse(r *apitesterv1.RequestResponse) restSvc.RequestResponse {
	if r == nil {
		return restSvc.RequestResponse{}
	}
	return restSvc.RequestResponse{
		ID:        r.Id,
		Name:      r.Name,
		Type:      r.Type,
		Method:    r.Method,
		URL:       protoToRequestURL(r.Url),
		Headers:   sliceMap(r.Headers, protoToHeader),
		Query:     sliceMap(r.Query, protoToProperty),
		Body:      protoToRequestBody(r.Body),
		Auth:      protoToReqAuth(r.Auth),
		PreScript: r.PreScript,
		Script:    r.Script,
		Responses: sliceMap(r.Responses, protoToCollectionResponse),
		Messages:  sliceMap(r.Messages, protoToSocketMessage),
		Listeners: sliceMap(r.Listeners, protoToSocketListener),
		Version:   r.Version,
	}
}

func scriptResponseInputToProto(r *scriptruntime.ScriptResponseInput) (*apitesterv1.ScriptResponseInput, error) {
	if r == nil {
		return nil, nil
	}
	dataVal, err := rawToProtoValue(r.Data)
	if err != nil {
		return nil, err
	}
	return &apitesterv1.ScriptResponseInput{
		RawRequest:        r.RawRequest,
		ResponseTime:      r.ResponseTime,
		ResponseSize:      r.ResponseSize,
		ResponseSizeBytes: r.ResponseSizeBytes,
		Protocol:          r.Protocol,
		StatusCode:        int32(r.StatusCode),
		StatusText:        r.StatusText,
		Data:              dataVal,
		RawText:           r.RawText,
		ContentType:       r.ContentType,
		IsBinary:          r.IsBinary,
		Headers:           maps.Clone(r.Headers),
		BodyTruncated:     r.BodyTruncated,
	}, nil
}

package requestruntime

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/rdhmuhammad/apitester/internal/service/collection"
	"github.com/rdhmuhammad/apitester/internal/service/restrequest"
)

func resolveTestDocs() collection.DocsContent {
	return collection.DocsContent{
		Info: collection.CollectionInfo{Name: "Resolve"},
		Auth: &collection.CollectionAuth{
			Type:   "bearer",
			Bearer: []collection.Property{{Id: "b1", Key: "token", Value: "{{token}}"}},
		},
		Variable: []collection.CollectionVar{
			{ID: "v1", Key: "base_url", Value: "https://api.example.test/v1", Category: "BASE_URL", IsSelected: true},
			{ID: "v2", Key: "token", Value: "secret-token"},
			{ID: "v3", Key: "userId", Value: "42"},
			{ID: "v4", Key: "tenant", Value: "acme"},
		},
	}
}

func graphqlSubscriptionRequest(gql map[string]any) restrequest.RequestResponse {
	return restrequest.RequestResponse{
		ID:     "req-sub",
		Method: "POST",
		URL: collection.RequestURL{
			Raw:   "/graphql",
			Query: []collection.Property{{Id: "q1", Key: "tenant", Value: "{{tenant}}"}},
		},
		Headers: []collection.Header{
			{Id: "h1", Key: "X-Tenant", Value: "{{tenant}}"},
			{Id: "h2", Key: "X-Off", Value: "x", Disabled: true},
			{Id: "h3", Key: "Content-Type", Value: "application/json"},
		},
		Auth: &collection.ReqAuth{AuthSource: "inherit"},
		Body: &collection.RequestBody{Mode: "graphql", GraphQL: gql},
	}
}

func TestResolveRequest_GraphQLSubscription(t *testing.T) {
	uc, col := setupTestRuntime(t, resolveTestDocs())
	res, err := uc.ResolveRequest(context.Background(), ExecuteRequest{
		CollectionID: col.ID,
		Request: graphqlSubscriptionRequest(map[string]any{
			"query":     "subscription OnUser($id: ID!) { userChanged(id: $id) { name } }",
			"variables": `{"id": "{{userId}}"}`,
		}),
	})
	if err != nil {
		t.Fatalf("ResolveRequest() error = %v", err)
	}
	if res.Error != "" {
		t.Fatalf("ResolveRequest() isolated error = %q", res.Error)
	}
	if res.Method != "POST" || res.URL != "https://api.example.test/v1/graphql?tenant=acme" {
		t.Fatalf("method/url = %s %s", res.Method, res.URL)
	}
	if res.WebSocketURL != "wss://api.example.test/v1/graphql?tenant=acme" {
		t.Fatalf("websocket url = %q", res.WebSocketURL)
	}
	if res.ContentType != "application/json" {
		t.Fatalf("content type = %q", res.ContentType)
	}
	headers := map[string]string{}
	for _, h := range res.Headers {
		headers[h.Key] = h.Value
	}
	want := map[string]string{"X-Tenant": "acme", "Authorization": "Bearer secret-token"}
	if !reflect.DeepEqual(headers, want) {
		t.Fatalf("headers = %#v, want %#v (disabled and Content-Type headers excluded, inherited auth applied)", headers, want)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(res.Body), &payload); err != nil {
		t.Fatalf("body is not JSON: %v (%q)", err, res.Body)
	}
	if payload["query"] != "subscription OnUser($id: ID!) { userChanged(id: $id) { name } }" ||
		!reflect.DeepEqual(payload["variables"], map[string]any{"id": "42"}) {
		t.Fatalf("payload = %#v", payload)
	}
	if !res.InsecureSkipVerify {
		t.Fatal("InsecureSkipVerify should default to true, as for Execute")
	}
}

func TestResolveRequest_SubscriptionURL(t *testing.T) {
	uc, col := setupTestRuntime(t, resolveTestDocs())
	cases := []struct {
		name, subscriptionURL, want, wantErr string
	}{
		{name: "relative to base URL", subscriptionURL: "/subscriptions", want: "wss://api.example.test/v1/subscriptions"},
		{name: "absolute ws kept", subscriptionURL: "ws://localhost:4000/{{tenant}}", want: "ws://localhost:4000/acme"},
		{name: "http mapped to ws", subscriptionURL: "http://localhost:4000/graphql", want: "ws://localhost:4000/graphql"},
		{name: "unsupported scheme", subscriptionURL: "ftp://example.test/x", wantErr: "unsupported scheme"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := uc.ResolveRequest(context.Background(), ExecuteRequest{
				CollectionID: col.ID,
				Request: graphqlSubscriptionRequest(map[string]any{
					"query":           "subscription { tick }",
					"subscriptionUrl": tc.subscriptionURL,
				}),
			})
			if err != nil {
				t.Fatalf("ResolveRequest() error = %v", err)
			}
			if tc.wantErr != "" {
				if !strings.Contains(res.Error, tc.wantErr) {
					t.Fatalf("error = %q, want it to contain %q", res.Error, tc.wantErr)
				}
				return
			}
			if res.Error != "" || res.WebSocketURL != tc.want {
				t.Fatalf("websocket url = %q (error %q), want %q", res.WebSocketURL, res.Error, tc.want)
			}
		})
	}
}

func TestResolveRequest_IsolatesInvalidURL(t *testing.T) {
	docs := resolveTestDocs()
	docs.Variable = docs.Variable[1:] // no base URL
	uc, col := setupTestRuntime(t, docs)
	res, err := uc.ResolveRequest(context.Background(), ExecuteRequest{
		CollectionID: col.ID,
		Request:      graphqlSubscriptionRequest(map[string]any{"query": "subscription { tick }"}),
	})
	if err != nil {
		t.Fatalf("ResolveRequest() error = %v, want the problem isolated in the response", err)
	}
	if res.Error == "" || res.URL != "" || res.WebSocketURL != "" {
		t.Fatalf("res = %+v, want an isolated invalid URL error", res)
	}
}

func TestResolveRequest_NonGraphQLHasNoWebSocketURL(t *testing.T) {
	uc, col := setupTestRuntime(t, resolveTestDocs())
	req := graphqlSubscriptionRequest(nil)
	req.Body = &collection.RequestBody{Mode: "raw", Raw: `{"a":"{{userId}}"}`}
	res, err := uc.ResolveRequest(context.Background(), ExecuteRequest{CollectionID: col.ID, Request: req})
	if err != nil || res.Error != "" {
		t.Fatalf("ResolveRequest() = %+v, %v", res, err)
	}
	if res.WebSocketURL != "" || res.Body != `{"a":"42"}` {
		t.Fatalf("res = %+v", res)
	}
}

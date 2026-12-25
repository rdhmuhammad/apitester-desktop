package requestruntime

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/rdhmuhammad/apitester/internal/service/collection"
	"github.com/rdhmuhammad/apitester/internal/service/restrequest"
)

// Scripts see GraphQL requests and responses the Postman way: a pre-request
// script can read and replace pm.request.body.graphql, and tests read
// pm.response.json().errors, also when the HTTP status is 200.
func TestExecute_GraphQLBodyAndErrorsInScripts(t *testing.T) {
	var received []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var payload map[string]any
		_ = json.Unmarshal(raw, &payload)
		received = append(received, payload)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"user":null},"errors":[{"message":"User not found","path":["user"],"locations":[{"line":1,"column":30}]}]}`))
	}))
	defer srv.Close()

	uc, col := setupTestRuntime(t, collection.DocsContent{
		Info: collection.CollectionInfo{Name: "GraphQL scripts"},
		Variable: []collection.CollectionVar{
			{ID: "v1", Key: "base_url", Value: srv.URL, Category: "BASE_URL", IsSelected: true},
			{ID: "v2", Key: "userId", Value: "u-42"},
		},
	})

	request := func(preScript string) restrequest.RequestResponse {
		return restrequest.RequestResponse{
			ID:      "req-gql-scripts",
			Method:  "POST",
			URL:     collection.RequestURL{Raw: "/graphql"},
			Headers: []collection.Header{{Id: "h1", Key: "Content-Type", Value: "application/json"}},
			Body: &collection.RequestBody{Mode: "graphql", GraphQL: map[string]any{
				"query": "query Original { me { id } }", "variables": "",
			}},
			PreScript: preScript,
			Script: `
				pm.test('reads GraphQL errors on HTTP 200', () => {
					pm.response.to.have.status(200);
					const body = pm.response.json();
					pm.expect(body.errors.length).to.equal(1);
					pm.expect(body.errors[0].message).to.equal('User not found');
					pm.expect(body.errors[0].path).to.eql(['user']);
					pm.expect(body.data.user).to.equal(null);
				});
			`,
		}
	}

	cases := []struct {
		name      string
		preScript string
		want      map[string]any
	}{
		{
			name: "object variables",
			preScript: `
				if (pm.request.body.mode !== 'graphql') throw new Error('mode is ' + pm.request.body.mode);
				if (pm.request.body.graphql.query !== 'query Original { me { id } }') throw new Error('query is ' + pm.request.body.graphql.query);
				pm.request.body.update({
					mode: 'graphql',
					graphql: { query: 'query Changed($id: ID!) { user(id: $id) { name } }', variables: { id: '{{userId}}' } },
				});
			`,
			want: map[string]any{"query": "query Changed($id: ID!) { user(id: $id) { name } }", "variables": map[string]any{"id": "u-42"}},
		},
		{
			name: "string variables and operationName",
			preScript: `
				pm.request.body.update({
					mode: 'graphql',
					graphql: {
						query: 'query A { a } query B($id: ID!) { user(id: $id) { name } }',
						variables: '{"id": "{{userId}}"}',
						operationName: 'B',
					},
				});
			`,
			want: map[string]any{
				"query":         "query A { a } query B($id: ID!) { user(id: $id) { name } }",
				"variables":     map[string]any{"id": "u-42"},
				"operationName": "B",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			received = nil
			res, err := uc.Execute(context.Background(), ExecuteRequest{CollectionID: col.ID, Request: request(tc.preScript)})
			if err != nil {
				t.Fatalf("Execute() error = %v", err)
			}
			if res.PreScriptError != "" || res.PostScriptError != "" || res.Error != "" {
				t.Fatalf("Execute() = pre %q, post %q, error %q", res.PreScriptError, res.PostScriptError, res.Error)
			}
			if len(received) != 1 || !reflect.DeepEqual(received[0], tc.want) {
				t.Fatalf("server received %#v, want %#v", received, tc.want)
			}
			if len(res.Tests) != 1 || !res.Tests[0].Passed {
				t.Fatalf("tests = %+v, want one passing test", res.Tests)
			}
		})
	}
}

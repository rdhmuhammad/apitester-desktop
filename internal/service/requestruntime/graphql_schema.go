package requestruntime

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rdhmuhammad/apitester/pkg/localerror"
	"github.com/vektah/gqlparser/v2"
	"github.com/vektah/gqlparser/v2/ast"
	"github.com/vektah/gqlparser/v2/gqlerror"
	"github.com/vektah/gqlparser/v2/parser"
)

const (
	// SchemaSourceIntrospection marks a schema fetched from the server.
	SchemaSourceIntrospection = "introspection"
	// SchemaSourceFile marks a schema imported from an SDL or introspection JSON file.
	SchemaSourceFile = "file"

	maxSchemaFileBytes = 50 << 20
)

// introspectionTimeout bounds an introspection fetch (a variable so tests can shorten it).
var introspectionTimeout = 30 * time.Second

// GraphQLSchema is the cached schema of one GraphQL request. Exactly one of
// IntrospectionJSON ({"__schema": ...}) and SDL is set.
type GraphQLSchema struct {
	CollectionID      string `json:"collectionId"`
	RequestID         string `json:"requestId"`
	Source            string `json:"source"`
	Origin            string `json:"origin"`
	FetchedAt         int64  `json:"fetchedAt"`
	IntrospectionJSON string `json:"introspectionJson,omitempty"`
	SDL               string `json:"sdl,omitempty"`
}

// SchemaStore persists GraphQL schemas (a BoltDB bucket in production).
type SchemaStore interface {
	View(ctx context.Context, id string) (*GraphQLSchema, error)
	Create(ctx context.Context, id string, entity *GraphQLSchema) error
	Delete(ctx context.Context, id string) error
}

// IntrospectResult is the outcome of IntrospectGraphQL: a schema, or an
// isolated error the user can act on (unreachable server, HTTP error,
// introspection disabled, non-JSON reply, timeout).
type IntrospectResult struct {
	Schema     *GraphQLSchema
	StatusCode int
	Error      string
}

// ImportResult is the outcome of ImportGraphQLSchema. Warning reports
// semantic schema problems that do not prevent using it.
type ImportResult struct {
	Schema  *GraphQLSchema
	Warning string
}

// Option configures the request runtime.
type Option func(*Usecase)

// WithSchemaStore enables the GraphQL schema cache.
func WithSchemaStore(store SchemaStore) Option {
	return func(u *Usecase) { u.schemas = store }
}

func schemaKey(collectionID, requestID string) string {
	return collectionID + "/" + requestID
}

// introspectionQuery is graphql-js's classic getIntrospectionQuery({descriptions: true}):
// it avoids the newer optional fields (isRepeatable, specifiedByURL,
// deprecated arguments) that older servers reject.
const introspectionQuery = `query IntrospectionQuery {
  __schema {
    queryType { name }
    mutationType { name }
    subscriptionType { name }
    types { ...FullType }
    directives { name description locations args { ...InputValue } }
  }
}
fragment FullType on __Type {
  kind
  name
  description
  fields(includeDeprecated: true) {
    name
    description
    args { ...InputValue }
    type { ...TypeRef }
    isDeprecated
    deprecationReason
  }
  inputFields { ...InputValue }
  interfaces { ...TypeRef }
  enumValues(includeDeprecated: true) { name description isDeprecated deprecationReason }
  possibleTypes { ...TypeRef }
}
fragment InputValue on __InputValue {
  name
  description
  type { ...TypeRef }
  defaultValue
}
fragment TypeRef on __Type {
  kind
  name
  ofType { kind name ofType { kind name ofType { kind name ofType { kind name ofType { kind name ofType { kind name ofType { kind name } } } } } } }
}`

var introspectionPayload = func() string {
	raw, _ := json.Marshal(map[string]string{"query": introspectionQuery, "operationName": "IntrospectionQuery"})
	return string(raw)
}()

func (u *Usecase) schemaStore() (SchemaStore, error) {
	if u.schemas == nil {
		return nil, errors.New("the GraphQL schema store is not configured")
	}
	return u.schemas, nil
}

// IntrospectGraphQL sends the standard introspection query with the
// request's resolved URL, auth, headers and TLS setting (no scripts, no
// variable changes) and caches the schema. An imported schema file takes
// priority: it is returned without fetching until it is cleared.
func (u *Usecase) IntrospectGraphQL(ctx context.Context, in ExecuteRequest) (IntrospectResult, error) {
	store, err := u.schemaStore()
	if err != nil {
		return IntrospectResult{}, u.errHandler.ErrorReturn(err)
	}
	requestID := strings.TrimSpace(in.Request.ID)
	if strings.TrimSpace(in.CollectionID) == "" || requestID == "" {
		return IntrospectResult{}, localerror.InvalidData("Collection and request ids are required")
	}
	key := schemaKey(in.CollectionID, requestID)
	cached, err := store.View(ctx, key)
	if err != nil {
		return IntrospectResult{}, u.errHandler.ErrorReturn(err)
	}
	if cached != nil && cached.Source == SchemaSourceFile {
		return IntrospectResult{
			Schema: cached,
			Error:  "An imported schema file is in use. Clear it to fetch the schema from the server.",
		}, nil
	}

	execCtx, err := u.collection.LoadExecutionContext(ctx, in.CollectionID)
	if err != nil {
		return IntrospectResult{}, err
	}
	vars := buildVarsMap(execCtx.Variables, execCtx.SelectedBase)
	resolveMockTokens(in.Request, vars)
	cfg := introspectionConfig(prepareInitialState(in, execCtx, vars).config)
	target, urlErr := buildTargetURL(cfg)
	if urlErr != nil {
		return IntrospectResult{Error: urlErr.Error()}, nil
	}

	fetchCtx, cancel := context.WithTimeout(ctx, introspectionTimeout)
	defer cancel()
	httpRes := executeHTTP(fetchCtx, cfg)
	if errors.Is(ctx.Err(), context.Canceled) {
		return IntrospectResult{}, ctx.Err()
	}
	if errors.Is(fetchCtx.Err(), context.DeadlineExceeded) {
		return IntrospectResult{Error: fmt.Sprintf("The server did not answer the introspection query within %s", introspectionTimeout)}, nil
	}
	schemaJSON, status, msg := interpretIntrospection(httpRes)
	if msg != "" {
		return IntrospectResult{StatusCode: status, Error: msg}, nil
	}

	schema := &GraphQLSchema{
		CollectionID:      in.CollectionID,
		RequestID:         requestID,
		Source:            SchemaSourceIntrospection,
		Origin:            target,
		FetchedAt:         time.Now().UnixMilli(),
		IntrospectionJSON: schemaJSON,
	}
	if err := store.Create(ctx, key, schema); err != nil {
		return IntrospectResult{}, u.errHandler.ErrorReturn(err)
	}
	return IntrospectResult{Schema: schema, StatusCode: status}, nil
}

func introspectionConfig(cfg preparedConfig) preparedConfig {
	out := cfg
	out.Method = http.MethodPost
	out.ContentType = "application/json"
	out.BodyMode = "raw"
	out.RawBody = introspectionPayload
	out.FormData = nil
	out.FileSrc = ""
	return out
}

// interpretIntrospection returns the normalized {"__schema": ...} JSON, the
// HTTP status, and a user-facing message when the reply is not a schema.
func interpretIntrospection(res ExecuteResponse) (string, int, string) {
	resp := res.Response
	if resp == nil || (res.Error != "" && resp.StatusCode == 0) {
		msg := res.Error
		if msg == "" {
			msg = "no response"
		}
		return "", 0, "Could not reach the server: " + msg
	}
	status := resp.StatusCode
	if resp.BodyTruncated {
		return "", status, "The schema is larger than 50 MiB and cannot be used"
	}
	if resp.IsBinary {
		return "", status, fmt.Sprintf("The server replied with %s instead of JSON (HTTP %d)", resp.ContentType, status)
	}
	body := strings.TrimSpace(resp.RawText)
	var reply struct {
		Data *struct {
			Schema json.RawMessage `json:"__schema"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if body == "" || json.Unmarshal([]byte(body), &reply) != nil {
		return "", status, fmt.Sprintf("The server did not return JSON (HTTP %d %s): %s", status, resp.StatusText, snippet(body, 200))
	}
	if reply.Data != nil && len(reply.Data.Schema) > 0 && string(reply.Data.Schema) != "null" {
		normalized, err := normalizeSchemaObject(reply.Data.Schema)
		if err != nil {
			return "", status, "The introspection reply is not a valid schema: " + err.Error()
		}
		return normalized, status, ""
	}
	if len(reply.Errors) > 0 {
		messages := make([]string, 0, len(reply.Errors))
		for _, e := range reply.Errors {
			if m := strings.TrimSpace(e.Message); m != "" {
				messages = append(messages, m)
			}
		}
		return "", status, fmt.Sprintf("The server rejected the introspection query (%s). Introspection may be disabled on this server: import a schema file instead.", strings.Join(messages, "; "))
	}
	if status >= 400 {
		return "", status, fmt.Sprintf("Introspection failed: HTTP %d %s", status, resp.StatusText)
	}
	return "", status, "The reply has no data.__schema. Is this a GraphQL endpoint?"
}

// normalizeSchemaObject checks the minimal shape buildClientSchema needs
// and returns compact {"__schema": ...} JSON.
func normalizeSchemaObject(raw json.RawMessage) (string, error) {
	var shape struct {
		QueryType *struct {
			Name string `json:"name"`
		} `json:"queryType"`
		Types []json.RawMessage `json:"types"`
	}
	if err := json.Unmarshal(raw, &shape); err != nil {
		return "", fmt.Errorf("__schema is not an object: %w", err)
	}
	if len(shape.Types) == 0 {
		return "", errors.New("__schema.types is empty")
	}
	if shape.QueryType == nil || strings.TrimSpace(shape.QueryType.Name) == "" {
		return "", errors.New("__schema.queryType.name is missing")
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, raw); err != nil {
		return "", err
	}
	return `{"__schema":` + compact.String() + `}`, nil
}

// GetGraphQLSchema returns the cached schema of a request, or nil.
func (u *Usecase) GetGraphQLSchema(ctx context.Context, collectionID, requestID string) (*GraphQLSchema, error) {
	store, err := u.schemaStore()
	if err != nil {
		return nil, u.errHandler.ErrorReturn(err)
	}
	if strings.TrimSpace(collectionID) == "" || strings.TrimSpace(requestID) == "" {
		return nil, localerror.InvalidData("Collection and request ids are required")
	}
	schema, err := store.View(ctx, schemaKey(collectionID, requestID))
	if err != nil {
		return nil, u.errHandler.ErrorReturn(err)
	}
	return schema, nil
}

// ClearGraphQLSchema removes the cached schema of a request.
func (u *Usecase) ClearGraphQLSchema(ctx context.Context, collectionID, requestID string) error {
	store, err := u.schemaStore()
	if err != nil {
		return u.errHandler.ErrorReturn(err)
	}
	if strings.TrimSpace(collectionID) == "" || strings.TrimSpace(requestID) == "" {
		return localerror.InvalidData("Collection and request ids are required")
	}
	if err := store.Delete(ctx, schemaKey(collectionID, requestID)); err != nil {
		return u.errHandler.ErrorReturn(err)
	}
	return nil
}

// ImportGraphQLSchema reads an SDL (.graphql/.graphqls) or introspection JSON
// file, validates its syntax (errors carry line and column), and caches it
// with source "file". Semantic problems are returned as a warning.
func (u *Usecase) ImportGraphQLSchema(ctx context.Context, collectionID, requestID, filePath string) (ImportResult, error) {
	store, err := u.schemaStore()
	if err != nil {
		return ImportResult{}, u.errHandler.ErrorReturn(err)
	}
	if strings.TrimSpace(collectionID) == "" || strings.TrimSpace(requestID) == "" {
		return ImportResult{}, localerror.InvalidData("Collection and request ids are required")
	}
	filePath = strings.TrimSpace(filePath)
	if filePath == "" {
		return ImportResult{}, localerror.InvalidData("Choose a schema file to import")
	}
	info, err := os.Stat(filePath)
	if err != nil || info.IsDir() {
		return ImportResult{}, localerror.InvalidData(fmt.Sprintf("Schema file not found: %s", filePath))
	}
	if info.Size() > maxSchemaFileBytes {
		return ImportResult{}, localerror.InvalidData("The schema file is larger than 50 MiB")
	}
	content, err := os.ReadFile(filePath)
	if err != nil {
		return ImportResult{}, localerror.InvalidData(fmt.Sprintf("Unable to read the schema file: %v", err))
	}
	schema, warning, err := parseSchemaFile(filePath, content)
	if err != nil {
		return ImportResult{}, err
	}
	schema.CollectionID = collectionID
	schema.RequestID = requestID
	schema.Source = SchemaSourceFile
	schema.Origin = filePath
	schema.FetchedAt = time.Now().UnixMilli()
	if err := store.Create(ctx, schemaKey(collectionID, requestID), schema); err != nil {
		return ImportResult{}, u.errHandler.ErrorReturn(err)
	}
	return ImportResult{Schema: schema, Warning: warning}, nil
}

// parseSchemaFile accepts introspection JSON ({"data": {"__schema"}} or
// {"__schema"}) or SDL. Syntax errors are InvalidData with line and column.
func parseSchemaFile(name string, content []byte) (*GraphQLSchema, string, error) {
	if !utf8.Valid(content) {
		return nil, "", localerror.InvalidData("The schema file is not UTF-8 text")
	}
	text := strings.TrimPrefix(string(content), "\ufeff")
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return nil, "", localerror.InvalidData("The schema file is empty")
	}
	if strings.HasPrefix(trimmed, "{") {
		normalized, err := parseIntrospectionFile(trimmed)
		if err != nil {
			return nil, "", localerror.InvalidData("Invalid introspection JSON: " + err.Error())
		}
		return &GraphQLSchema{IntrospectionJSON: normalized}, "", nil
	}

	source := &ast.Source{Name: name, Input: text}
	doc, err := parser.ParseSchema(source)
	if err != nil {
		return nil, "", localerror.InvalidData("Invalid GraphQL schema: " + formatGraphQLError(err))
	}
	if !hasTypeDefinitions(doc) {
		return nil, "", localerror.InvalidData("The file has no GraphQL type definitions")
	}
	warning := ""
	if _, err := gqlparser.LoadSchema(source); err != nil {
		warning = "The schema has problems, so autocomplete may be incomplete: " + formatGraphQLError(err)
	}
	return &GraphQLSchema{SDL: text}, warning, nil
}

func parseIntrospectionFile(text string) (string, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal([]byte(text), &top); err != nil {
		return "", describeJSONError(text, err)
	}
	raw, ok := top["__schema"]
	if !ok {
		if data, hasData := top["data"]; hasData {
			var inner map[string]json.RawMessage
			if json.Unmarshal(data, &inner) == nil {
				raw, ok = inner["__schema"]
			}
		}
	}
	if !ok || len(raw) == 0 || string(raw) == "null" {
		return "", errors.New(`no "__schema" object: export the result of an introspection query`)
	}
	return normalizeSchemaObject(raw)
}

func hasTypeDefinitions(doc *ast.SchemaDocument) bool {
	if doc == nil {
		return false
	}
	return len(doc.Definitions) > 0 || len(doc.Extensions) > 0 || len(doc.Schema) > 0
}

func formatGraphQLError(err error) string {
	var list gqlerror.List
	if errors.As(err, &list) && len(list) > 0 {
		parts := make([]string, 0, len(list))
		for _, e := range list {
			parts = append(parts, formatOneGraphQLError(e))
		}
		return strings.Join(parts, "; ")
	}
	var one *gqlerror.Error
	if errors.As(err, &one) {
		return formatOneGraphQLError(one)
	}
	return err.Error()
}

func formatOneGraphQLError(e *gqlerror.Error) string {
	if e == nil {
		return ""
	}
	if len(e.Locations) > 0 {
		return fmt.Sprintf("line %d, column %d: %s", e.Locations[0].Line, e.Locations[0].Column, e.Message)
	}
	return e.Message
}

func describeJSONError(text string, err error) error {
	var syntax *json.SyntaxError
	if errors.As(err, &syntax) {
		line, col := lineAndColumn(text, int(syntax.Offset))
		return fmt.Errorf("line %d, column %d: %s", line, col, syntax.Error())
	}
	var typeErr *json.UnmarshalTypeError
	if errors.As(err, &typeErr) {
		return errors.New("the file must contain a JSON object")
	}
	return err
}

func lineAndColumn(text string, offset int) (int, int) {
	if offset > len(text) {
		offset = len(text)
	}
	line, col := 1, 1
	for _, r := range text[:offset] {
		if r == '\n' {
			line++
			col = 1
			continue
		}
		col++
	}
	return line, col
}

func snippet(text string, max int) string {
	text = strings.Join(strings.Fields(text), " ")
	if utf8.RuneCountInString(text) <= max {
		return text
	}
	return string([]rune(text)[:max]) + "…"
}

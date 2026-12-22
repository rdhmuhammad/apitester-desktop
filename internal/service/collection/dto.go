package collection

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

type ActiveCollectionResponse struct {
	ID           string    `json:"id"`
	ProjectID    string    `json:"project_id"`
	Name         string    `json:"name"`
	Description  string    `json:"description"`
	Version      string    `json:"version"`
	Path         string    `json:"path"`
	IsSelected   bool      `json:"is_selected"`
	TestSuiteID  string    `json:"testsuite_id"`
	UpdatedAt    time.Time `json:"updated_at"`
	CreatedAt    time.Time `json:"created_at"`
}

type DocsContent struct {
	Info     CollectionInfo    `json:"info"`
	Item     []CollectionItem  `json:"item"`
	Auth     *CollectionAuth   `json:"auth,omitempty"`
	Variable []CollectionVar   `json:"variable"`
	Event    []CollectionEvent `json:"event"`
}

func NewDefaultDocsContent(name string) DocsContent {
	return DocsContent{
		Info: CollectionInfo{
			PostmanID: uuid.NewString(),
			Name:      strings.TrimSpace(name),
			Schema:    "https://schema.getpostman.com/json/collection/v2.1.0/collection.json",
		},
		Item:     []CollectionItem{},
		Variable: []CollectionVar{},
		Event:    []CollectionEvent{},
	}
}

func (d *DocsContent) IsValidCollection() bool {
	return strings.TrimSpace(d.Info.Schema) != "" || (strings.TrimSpace(d.Info.Name) != "" && d.Item != nil)
}

func (d *DocsContent) CollectionName(filePath string) string {
	if name := strings.TrimSpace(d.Info.Name); name != "" {
		return name
	}
	base := filepath.Base(filePath)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

type CollectionInfo struct {
	PostmanID   string `json:"_postman_id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Schema      string `json:"schema"`
}

type CollectionItem struct {
	FunIden     string               `json:"funIden"`
	Name        string               `json:"name"`
	Item        []CollectionItem     `json:"item,omitempty"`
	Request     *Request             `json:"request,omitempty"`
	Response    []CollectionResponse `json:"response,omitempty"`
	Event       []CollectionEvent    `json:"event,omitempty"`
	ApiTester   bool                 `json:"apiTester,omitempty"`
	ID          string               `json:"id"`
	Description string               `json:"description,omitempty"`
}

type CollectionResponse struct {
	ID              string           `json:"id,omitempty"`
	Name            string           `json:"name"`
	OriginalRequest *Request         `json:"originalRequest,omitempty"`
	Status          string           `json:"status"`
	Code            int              `json:"code"`
	PreviewLanguage *string          `json:"_postman_previewlanguage,omitempty"`
	Header          []Header         `json:"header,omitempty"`
	Cookie          []ResponseCookie `json:"cookie,omitempty"`
	Body            string           `json:"body"`
}

type ResponseCookie struct {
	Key      string `json:"key"`
	Value    string `json:"value"`
	Domain   string `json:"domain,omitempty"`
	Path     string `json:"path,omitempty"`
	Secure   bool   `json:"secure,omitempty"`
	HTTPOnly bool   `json:"httpOnly,omitempty"`
}

type Request struct {
	FunIden     string           `json:"funIden"`
	// An absent type keeps legacy HTTP requests compatible with existing collections.
	Type        string           `json:"type,omitempty"`
	Method      string           `json:"method,omitempty"`
	Auth        *ReqAuth         `json:"auth,omitempty"`
	Header      []Header         `json:"header"`
	Body        *RequestBody     `json:"body,omitempty"`
	URL         RequestURL       `json:"url"`
	Messages    []SocketMessage  `json:"messages,omitempty"`
	Listeners   []SocketListener `json:"listeners,omitempty"`
	Description string           `json:"description,omitempty"`
}

type SocketMessage struct {
	ID      string            `json:"id,omitempty"`
	Name    string            `json:"name"`
	Format  string            `json:"format,omitempty"`
	Payload string            `json:"payload,omitempty"`
	Event   string            `json:"event,omitempty"`
	Args    []json.RawMessage `json:"args,omitempty"`
	Ack     bool              `json:"ack,omitempty"`
}

type SocketListener struct {
	ID      string `json:"id,omitempty"`
	Event   string `json:"event"`
	Enabled bool   `json:"enabled"`
}

type Header struct {
	Id          string `json:"id"`
	Key         string `json:"key"`
	Value       string `json:"value"`
	Description string `json:"description,omitempty"`
	Disabled    bool   `json:"disabled"`
}

type RequestBody struct {
	Mode       string         `json:"mode"`
	Raw        string         `json:"raw"`
	FormData   []Property     `json:"formdata,omitempty"`
	URLEncoded []Property     `json:"urlencoded,omitempty"`
	File       any            `json:"file,omitempty"`
	GraphQL    any            `json:"graphql,omitempty"`
	Options    map[string]any `json:"options,omitempty"`
	Disabled   bool           `json:"disabled,omitempty"`
}

type PathVariable struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Value string `json:"value"`
}

type URLAuth struct {
	User     string `json:"user,omitempty"`
	Password string `json:"password,omitempty"`
}

type RequestURL struct {
	Raw      string         `json:"raw"`
	Protocol string         `json:"protocol,omitempty"`
	Host     []string       `json:"host"`
	Port     string         `json:"port,omitempty"`
	Path     []string       `json:"path"`
	Query    []Property     `json:"query"`
	Hash     string         `json:"hash,omitempty"`
	Auth     *URLAuth       `json:"auth,omitempty"`
	Variable []PathVariable `json:"variable,omitempty"`
}

var pathVariablePattern = regexp.MustCompile(`^:(\w+)$`)

// ResolvePath rebuilds Path from Raw, ignoring host, query string and fragment.
func (r *RequestURL) ResolvePath() {
	endpoint := strings.Replace(r.Raw, r.GetSelectedHost(), "", 1)
	endpoint = strings.SplitN(endpoint, "#", 2)[0]
	endpoint = strings.SplitN(endpoint, "?", 2)[0]

	r.Path = []string{}
	for _, segment := range strings.Split(endpoint, "/") {
		if segment != "" {
			r.Path = append(r.Path, segment)
		}
	}
}

// SyncVariables makes Variable mirror the unique `:word` segments of Path.
// Values of keys found in existing are kept, orphans are dropped, new keys are added.
func (r *RequestURL) SyncVariables(existing []PathVariable) {
	r.Variable = []PathVariable{}
	seen := map[string]bool{}
	for _, segment := range r.Path {
		match := pathVariablePattern.FindStringSubmatch(segment)
		if match == nil || seen[match[1]] {
			continue
		}
		seen[match[1]] = true
		r.Variable = append(r.Variable, findOrNewPathVariable(existing, match[1]))
	}
}

func findOrNewPathVariable(existing []PathVariable, key string) PathVariable {
	for _, variable := range existing {
		if variable.Key == key {
			return variable
		}
	}
	return PathVariable{ID: uuid.NewString(), Key: key}
}

func (r *RequestURL) HasVariable(key string) bool {
	return slices.ContainsFunc(r.Variable, func(v PathVariable) bool { return v.Key == key })
}

func (r *RequestURL) SetVariableValue(key, value string) {
	for i := range r.Variable {
		if r.Variable[i].Key == key {
			r.Variable[i].Value = value
		}
	}
}

func (r *RequestURL) GetSelectedHost() string {
	var host string
	if len(r.Host) > 0 {
		host = r.Host[0]
	}

	return host
}

func (r *RequestURL) OnlyEndpoint() {
	r.Raw = strings.Replace(r.Raw, r.GetSelectedHost(), "", -1)
}

func (r *RequestURL) FormatEndpoint() {
	var host string
	if len(r.Host) > 0 {
		host = r.Host[0]
	}

	if !strings.Contains(r.Raw, host) {
		r.Raw = fmt.Sprintf("%s%s", host, r.Raw)
	}
}

type CollectionAuth struct {
	Type   string     `json:"type"`
	Bearer []Property `json:"bearer,omitempty"`
}

type UpdateCollectionAuthRequest struct {
	Type   string     `json:"type"`
	Bearer []Property `json:"bearer,omitempty"`
}

type Property struct {
	Id          string `json:"id"`
	Key         string `json:"key"`
	Value       string `json:"value"`
	Type        string `json:"type,omitempty"`
	Src         string `json:"src,omitempty"`
	Description string `json:"description,omitempty"`
	Disabled    bool   `json:"disabled,omitempty"`
}

type ReqAuth struct {
	ID         string     `json:"id,omitempty"`
	Name       string     `json:"name,omitempty"`
	Type       string     `json:"type"`
	Disabled   bool       `json:"disabled,omitempty"`
	Bearer     []Property `json:"bearer,omitempty"`
	Basic      []Property `json:"basic,omitempty"`
	APIKey     []Property `json:"apikey,omitempty"`
	OAuth2     []Property `json:"oauth2,omitempty"`
	AuthSource string     `json:"authSource" binding:"omitempty,oneof=inherit onrequest none"`
}

func (r *ReqAuth) SetType(auth string) {
	if auth == "" {
		r.Type = "bearer"
		return
	}
	r.Type = auth
}

type CollectionEvent struct {
	ID       string      `json:"id,omitempty"`
	Listen   string      `json:"listen"`
	Disabled bool        `json:"disabled,omitempty"`
	Script   EventScript `json:"script"`
}

type EventScript struct {
	ID   string   `json:"id,omitempty"`
	Name string   `json:"name,omitempty"`
	Exec []string `json:"exec"`
	Type string   `json:"type"`
	Src  any      `json:"src,omitempty"`
}

type UpdatePreScriptRequest struct {
	Exec []string `json:"exec"`
	Type string   `json:"type"`
}

type UpdatePreScriptResponse struct {
	Script  string `json:"script"`
	Version string `json:"version"`
}

type CreateCollectionRequest struct {
	ProjectID string `json:"project_id"`
	Name      string `json:"name" binding:"required"`
	Path      string `json:"path" binding:"required"`
}

type UpdateCollectionRequest struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type CollectionVar struct {
	ID         string `json:"id"`
	Key        string `json:"key"`
	Category   string `json:"category"`
	Value      string `json:"value"`
	Type       string `json:"type"`
	IsSelected bool   `json:"isSelected"`
}

type CreateVariableRequest struct {
	Key      string `json:"key" binding:"required"`
	Value    string `json:"value"`
	Category string `json:"category"`
}

type CreateVariableResponse struct {
	Variable CollectionVar `json:"variable"`
	Version  string        `json:"version"`
}

type UpdateVariableRequest struct {
	Key   string `json:"key" binding:"required"`
	Value string `json:"value"`
	Type  string `json:"type"`
}

type SelectBaseURLRequest struct {
	ID    string `json:"id,omitempty"`
	Key   string `json:"key,omitempty"`
	Value string `json:"value,omitempty"`
}

type SelectBaseURLResponse struct {
	Variable CollectionVar `json:"variable"`
	Version  string        `json:"version"`
}

type VariableSearchDTO struct {
	Key  string `json:"key"`
	Type string `json:"type"`
}

type ExecutionContext struct {
	CollectionID string
	Variables    []CollectionVar
	SelectedBase string
	PreScript    string
	Auth         *CollectionAuth
}

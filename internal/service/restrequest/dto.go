package restrequest

import (
	"strings"

	"github.com/google/uuid"
	collectionService "github.com/rdhmuhammad/apitester/internal/service/collection"
)

type CreateRequestPayload struct {
	Name     string `json:"name"`
	ParentID string `json:"parentId"`
	Type     string `json:"type,omitempty"`
}

type CreateFolderPayload struct {
	Name     string `json:"name"`
	ParentID string `json:"parentId"`
}

type FolderResponse struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version"`
}

func NewCollectionRequestItem(name string) collectionService.CollectionItem {
	return collectionService.CollectionItem{
		ID:   uuid.NewString(),
		Name: strings.TrimSpace(name),
		Request: &collectionService.Request{
			Header: []collectionService.Header{},
			Body: &collectionService.RequestBody{
				FormData: []collectionService.Property{},
			},
			URL: collectionService.RequestURL{
				Host:  []string{},
				Path:  []string{},
				Query: []collectionService.Property{},
			},
			Auth: &collectionService.ReqAuth{
				Type:       "",
				AuthSource: "none",
			},
		},
	}
}

func NewCollectionFolderItem(name string) collectionService.CollectionItem {
	return collectionService.CollectionItem{
		ID:   uuid.NewString(),
		Name: strings.TrimSpace(name),
		Item: []collectionService.CollectionItem{},
	}
}

type RequestResponse struct {
	ID        string                                 `json:"id"`
	Name      string                                 `json:"name"`
	Type      string                                 `json:"type,omitempty"`
	Method    string                                 `json:"method"`
	URL       collectionService.RequestURL           `json:"url"`
	Headers   []collectionService.Header             `json:"headers"`
	Query     []collectionService.Property           `json:"query"`
	Body      *collectionService.RequestBody         `json:"body,omitempty"`
	Auth      *collectionService.ReqAuth             `json:"auth,omitempty"`
	PreScript string                                 `json:"preScript,omitempty"`
	Script    string                                 `json:"script"`
	Responses []collectionService.CollectionResponse `json:"responses,omitempty"`
	Messages  []collectionService.SocketMessage      `json:"messages,omitempty"`
	Listeners []collectionService.SocketListener     `json:"listeners,omitempty"`
	Version   string                                 `json:"version"`
}

type UpdateSocketRequestPayload struct {
	URL       collectionService.RequestURL       `json:"url"`
	Headers   []collectionService.Header         `json:"headers"`
	Messages  []collectionService.SocketMessage  `json:"messages"`
	Listeners []collectionService.SocketListener `json:"listeners,omitempty"`
}

type UpdateTreeItem struct {
	ID   string           `json:"id"`
	Item []UpdateTreeItem `json:"item,omitempty"`
}

type UpdateTreeResponse struct {
	Item    []collectionService.CollectionItem `json:"item"`
	Version string                             `json:"version"`
}

type UpdateAuthRequest struct {
	Type       string                       `json:"type"`
	Bearer     []collectionService.Property `json:"bearer,omitempty"`
	AuthSource string                       `json:"authSource"`
}

type UpdateURLRequest struct {
	URL collectionService.RequestURL `json:"url"`
}

type EditPathVariableRequest struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type UpdateHeadersRequest struct {
	Headers []collectionService.Header `json:"headers"`
}

type UpdateAuthorizationRequest struct {
	Type  string `json:"type"`
	Token string `json:"token,omitempty"`
}

type UpdateMethodRequest struct {
	Method string `json:"method"`
}

type UpdateNameRequest struct {
	Name string `json:"name"`
}

type UpdateQueryRequest struct {
	Query []collectionService.Property `json:"query"`
}

type UpdateJSONBodyRequest struct {
	Raw string `json:"raw"`
}

type UpdateFormDataBodyRequest struct {
	FormData []collectionService.Property `json:"formdata"`
}

// UpdateGraphQLBodyRequest stores a GraphQL body. A nil OperationName or
// SubscriptionURL keeps the stored value; an empty string clears it.
type UpdateGraphQLBodyRequest struct {
	Query           string  `json:"query"`
	Variables       string  `json:"variables"`
	OperationName   *string `json:"operationName,omitempty"`
	SubscriptionURL *string `json:"subscriptionUrl,omitempty"`
}

type UpdatePostRequestScriptRequest struct {
	Exec []string `json:"exec"`
	Type string   `json:"type"`
}

type SavePostRequestScriptRequest struct {
	Exec   []string `json:"exec,omitempty"`
	Script string   `json:"script,omitempty"`
	Type   string   `json:"type,omitempty"`
}

type SaveScriptRequest = SavePostRequestScriptRequest

type SaveResponseRequest struct {
	ID              string                                 `json:"id,omitempty"`
	Action          string                                 `json:"action,omitempty"`
	Responses       []collectionService.CollectionResponse `json:"responses,omitempty"`
	Response        *collectionService.CollectionResponse  `json:"response,omitempty"`
	Name            string                                 `json:"name,omitempty"`
	OriginalRequest *collectionService.Request             `json:"originalRequest,omitempty"`
	Status          string                                 `json:"status,omitempty"`
	Code            int                                    `json:"code,omitempty"`
	PreviewLanguage *string                                `json:"_postman_previewlanguage,omitempty"`
	Header          []collectionService.Header             `json:"header,omitempty"`
	Cookie          []collectionService.ResponseCookie     `json:"cookie,omitempty"`
	Body            string                                 `json:"body,omitempty"`
}

func (r SaveResponseRequest) ToCollectionResponse(req *collectionService.Request) collectionService.CollectionResponse {
	var resp collectionService.CollectionResponse
	if r.Response != nil {
		resp = *r.Response
	} else {
		resp = collectionService.CollectionResponse{
			ID:              r.ID,
			Name:            r.Name,
			OriginalRequest: r.OriginalRequest,
			Status:          r.Status,
			Code:            r.Code,
			PreviewLanguage: r.PreviewLanguage,
			Header:          r.Header,
			Cookie:          r.Cookie,
			Body:            r.Body,
		}
	}
	if resp.ID == "" && r.ID != "" {
		resp.ID = r.ID
	}
	if resp.OriginalRequest == nil && req != nil {
		resp.OriginalRequest = req
	}
	if resp.Name == "" {
		if resp.Status != "" {
			resp.Name = resp.Status
		} else {
			resp.Name = "Response"
		}
	}
	if resp.Header == nil {
		resp.Header = []collectionService.Header{}
	}
	if resp.Cookie == nil {
		resp.Cookie = []collectionService.ResponseCookie{}
	}
	return resp
}

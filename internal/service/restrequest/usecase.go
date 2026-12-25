package restrequest

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"

	"github.com/google/uuid"
	"github.com/rdhmuhammad/apitester/internal/domain"
	collectionService "github.com/rdhmuhammad/apitester/internal/service/collection"
	"github.com/rdhmuhammad/apitester/pkg/localerror"
	"github.com/rdhmuhammad/apitester/pkg/logger"
	"github.com/rdhmuhammad/apitester/shared/base"
	"go.etcd.io/bbolt"
)

type Usecase struct {
	*base.Port
}

func NewUsecase(lg logger.Logger, database *bbolt.DB) *Usecase {
	return &Usecase{
		Port: base.NewPort(lg, database),
	}
}

func (u *Usecase) CreateRequest(ctx context.Context, collectionID string, opts ...CreateRequestPayload) (RequestResponse, error) {
	u.WriteMu.Lock()
	defer u.WriteMu.Unlock()

	collection, docs, content, err := u.loadCollection(ctx, collectionID)
	if err != nil {
		return RequestResponse{}, u.ErrHandler.ErrorReturn(err)
	}

	item, err := appendNewRequestToDocs(docs, opts...)
	if err != nil {
		return RequestResponse{}, err
	}

	updated, err := u.saveAndRecord(ctx, collection, docs, item.ID, "create_request", "request", nil, item, content)
	if err != nil {
		return RequestResponse{}, u.ErrHandler.ErrorReturn(err)
	}

	return u.requestResponse(updated, &item), nil
}

func (u *Usecase) CreateFolder(ctx context.Context, collectionID string, req CreateFolderPayload) (FolderResponse, error) {
	u.WriteMu.Lock()
	defer u.WriteMu.Unlock()

	if strings.TrimSpace(req.Name) == "" {
		return FolderResponse{}, localerror.InvalidData("Folder name is required")
	}

	collection, docs, content, err := u.loadCollection(ctx, collectionID)
	if err != nil {
		return FolderResponse{}, u.ErrHandler.ErrorReturn(err)
	}

	folder, err := appendNewFolderToDocs(docs, req)
	if err != nil {
		return FolderResponse{}, err
	}

	updated, err := u.saveAndRecord(ctx, collection, docs, folder.ID, "create_folder", "item", nil, folder, content)
	if err != nil {
		return FolderResponse{}, u.ErrHandler.ErrorReturn(err)
	}

	return FolderResponse{ID: folder.ID, Name: folder.Name, Version: u.Version(updated)}, nil
}

func (u *Usecase) RenameItem(ctx context.Context, collectionID, itemID string, req UpdateNameRequest) (FolderResponse, error) {
	u.WriteMu.Lock()
	defer u.WriteMu.Unlock()

	if strings.TrimSpace(req.Name) == "" {
		return FolderResponse{}, localerror.InvalidData("Name is required")
	}

	collection, docs, content, err := u.loadCollection(ctx, collectionID)
	if err != nil {
		return FolderResponse{}, u.ErrHandler.ErrorReturn(err)
	}

	oldName, err := renameItemInDocs(docs, itemID, req.Name)
	if err != nil {
		return FolderResponse{}, err
	}

	updated, err := u.saveAndRecord(ctx, collection, docs, itemID, "rename_item", "name", oldName, strings.TrimSpace(req.Name), content)
	if err != nil {
		return FolderResponse{}, u.ErrHandler.ErrorReturn(err)
	}

	return FolderResponse{ID: itemID, Name: strings.TrimSpace(req.Name), Version: u.Version(updated)}, nil
}

func (u *Usecase) Get(ctx context.Context, collectionID, requestID string) (RequestResponse, error) {
	_, docs, content, err := u.loadCollection(ctx, collectionID)
	if err != nil {
		return RequestResponse{}, u.ErrHandler.ErrorReturn(err)
	}

	item := findRequest(docs.Item, requestID, docs.Auth)
	if item == nil || item.Request == nil {
		return RequestResponse{}, localerror.InvalidData("Request not found")
	}

	return u.requestResponse(content, item), nil
}

func (u *Usecase) UpdateURL(ctx context.Context, collectionID, requestID string, req UpdateURLRequest) (RequestResponse, error) {
	req.URL.ResolvePath()
	req.URL.FormatEndpoint()
	req.URL.Query = resolveQueryParams(req.URL.Raw)

	return u.update(ctx, updateReq{
		CollectionID: collectionID,
		RequestID:    requestID,
		Operation:    "update_url",
		Field:        "request.url",
		NewValue:     req.URL,
		Apply: func(item *collectionService.CollectionItem) any {
			old := item.Request.URL
			item.Request.URL = req.URL
			item.Request.URL.SyncVariables(old.Variable)
			item.Request.URL.OnlyEndpoint()
			return old
		},
	})
}

func (u *Usecase) EditPathVariable(ctx context.Context, collectionID, requestID string, req EditPathVariableRequest) (RequestResponse, error) {
	return u.update(ctx, updateReq{
		CollectionID: collectionID,
		RequestID:    requestID,
		Operation:    "edit_path_variable",
		Field:        "request.url.variable",
		NewValue:     req,
		Validate: func(item *collectionService.CollectionItem) error {
			if !item.Request.URL.HasVariable(req.Key) {
				return localerror.InvalidData("Path variable not found")
			}
			return nil
		},
		Apply: func(item *collectionService.CollectionItem) any {
			old := append([]collectionService.PathVariable(nil), item.Request.URL.Variable...)
			item.Request.URL.SetVariableValue(req.Key, req.Value)
			return old
		},
	})
}

func (u *Usecase) UpdateHeaders(ctx context.Context, collectionID, requestID string, req UpdateHeadersRequest) (RequestResponse, error) {
	return u.update(ctx, updateReq{
		CollectionID: collectionID,
		RequestID:    requestID,
		Operation:    "update_headers",
		Field:        "request.headers",
		NewValue:     req.Headers,
		Apply: func(item *collectionService.CollectionItem) any {
			old := append([]collectionService.Header(nil), item.Request.Header...)
			item.Request.Header = req.Headers
			return old
		},
	})
}

func (u *Usecase) UpdateSocketRequest(ctx context.Context, collectionID, requestID string, req UpdateSocketRequestPayload) (RequestResponse, error) {
	return u.update(ctx, updateReq{
		CollectionID: collectionID,
		RequestID:    requestID,
		Operation:    "update_socket_request",
		Field:        "request",
		NewValue:     req,
		AllowSocket:  true,
		Validate: func(item *collectionService.CollectionItem) error {
			if item.Request.Type != "websocket" && item.Request.Type != "socketio" {
				return localerror.InvalidData("Request is not a WebSocket or Socket.IO request")
			}
			return nil
		},
		Apply: func(item *collectionService.CollectionItem) any {
			old := *item.Request
			item.Request.URL = req.URL
			item.Request.Header = req.Headers
			item.Request.Messages = req.Messages
			item.Request.Listeners = req.Listeners
			return old
		},
	})
}

func (u *Usecase) UpdateAuth(ctx context.Context, collectionID, requestID string, req UpdateAuthRequest) (RequestResponse, error) {
	auth := buildReqAuth(req)

	return u.update(ctx, updateReq{
		CollectionID: collectionID,
		RequestID:    requestID,
		Operation:    "update_auth",
		Field:        "request.auth",
		NewValue:     auth,
		Apply: func(item *collectionService.CollectionItem) any {
			old := item.Request.Auth
			item.Request.Auth = auth
			return old
		},
	})
}

func (u *Usecase) UpdateMethod(ctx context.Context, collectionID, requestID string, req UpdateMethodRequest) (RequestResponse, error) {
	return u.update(ctx, updateReq{
		CollectionID: collectionID,
		RequestID:    requestID,
		Operation:    "update_method",
		Field:        "request.method",
		NewValue:     req.Method,
		Apply: func(item *collectionService.CollectionItem) any {
			old := item.Request.Method
			item.Request.Method = req.Method
			return old
		},
	})
}

func (u *Usecase) UpdateName(ctx context.Context, collectionID, requestID string, req UpdateNameRequest) (RequestResponse, error) {
	return u.update(ctx, updateReq{
		CollectionID: collectionID,
		RequestID:    requestID,
		Operation:    "update_name",
		Field:        "name",
		NewValue:     req.Name,
		AllowSocket:  true,
		Apply: func(item *collectionService.CollectionItem) any {
			old := item.Name
			item.Name = req.Name
			return old
		},
	})
}

func (u *Usecase) UpdateQuery(ctx context.Context, collectionID, requestID string, req UpdateQueryRequest) (RequestResponse, error) {
	return u.update(ctx, updateReq{
		CollectionID: collectionID,
		RequestID:    requestID,
		Operation:    "update_query",
		Field:        "request.url.query",
		NewValue:     req.Query,
		Apply: func(item *collectionService.CollectionItem) any {
			old := item.Request.URL.Query
			for i := range req.Query {
				if req.Query[i].Id == "" {
					req.Query[i].Id = uuid.NewString()
				}
			}
			item.Request.URL.Query = req.Query
			item.Request.URL.Raw = updateRawURLQuery(item.Request.URL.Raw, req.Query)
			return old
		},
	})
}

// nextBody returns a copy of the stored body switched to mode. The other
// modes' content stays in the file, as in Postman, so switching between JSON,
// form-data and GraphQL loses nothing. Editing a body also re-enables it.
func nextBody(old *collectionService.RequestBody, mode string) *collectionService.RequestBody {
	next := collectionService.RequestBody{}
	if old != nil {
		next = *old
	}
	next.Mode = mode
	next.Disabled = false
	return &next
}

func (u *Usecase) updateBody(ctx context.Context, collectionID, requestID, operation, mode string, fill func(next, old *collectionService.RequestBody)) (RequestResponse, error) {
	var body *collectionService.RequestBody
	return u.update(ctx, updateReq{
		CollectionID: collectionID,
		RequestID:    requestID,
		Operation:    operation,
		Field:        "request.body",
		NewValue:     func() any { return body },
		Apply: func(item *collectionService.CollectionItem) any {
			old := item.Request.Body
			body = nextBody(old, mode)
			fill(body, old)
			item.Request.Body = body
			return old
		},
	})
}

func (u *Usecase) UpdateJSONBody(ctx context.Context, collectionID, requestID string, req UpdateJSONBodyRequest) (RequestResponse, error) {
	return u.updateBody(ctx, collectionID, requestID, "update_body_json", "raw", func(next, _ *collectionService.RequestBody) {
		next.Raw = req.Raw
	})
}

func (u *Usecase) UpdateFormDataBody(ctx context.Context, collectionID, requestID string, req UpdateFormDataBodyRequest) (RequestResponse, error) {
	return u.updateBody(ctx, collectionID, requestID, "update_body_formdata", "formdata", func(next, _ *collectionService.RequestBody) {
		next.FormData = req.FormData
	})
}

// UpdateGraphQLBody stores {query, variables[, operationName]} in Postman's
// body.graphql shape and switches the body to GraphQL mode.
func (u *Usecase) UpdateGraphQLBody(ctx context.Context, collectionID, requestID string, req UpdateGraphQLBodyRequest) (RequestResponse, error) {
	return u.updateBody(ctx, collectionID, requestID, "update_body_graphql", "graphql", func(next, old *collectionService.RequestBody) {
		next.GraphQL = graphQLBodyValue(old, req)
	})
}

func graphQLBodyValue(old *collectionService.RequestBody, req UpdateGraphQLBodyRequest) map[string]any {
	gql := map[string]any{"query": req.Query, "variables": req.Variables}
	var prev map[string]any
	if old != nil {
		prev, _ = old.GraphQL.(map[string]any)
	}
	// Optional fields: nil keeps the stored value, "" clears it.
	for key, update := range map[string]*string{"operationName": req.OperationName, "subscriptionUrl": req.SubscriptionURL} {
		value := ""
		if update != nil {
			value = strings.TrimSpace(*update)
		} else if prev != nil {
			value, _ = prev[key].(string)
		}
		if value != "" {
			gql[key] = value
		}
	}
	return gql
}

func (u *Usecase) UpdatePostRequestScript(ctx context.Context, collectionID, requestID string, req UpdatePostRequestScriptRequest) (RequestResponse, error) {
	script := collectionService.EventScript{Exec: req.Exec, Type: req.Type}
	if script.Type == "" {
		script.Type = "text/javascript"
	}
	return u.update(ctx, updateReq{
		CollectionID: collectionID,
		RequestID:    requestID,
		Operation:    "update_post_request_script",
		Field:        "event.script",
		NewValue:     script,
		Apply: func(item *collectionService.CollectionItem) any {
			for i := range item.Event {
				if strings.EqualFold(item.Event[i].Listen, "test") || strings.EqualFold(item.Event[i].Listen, "post-request") {
					old := item.Event[i].Script
					item.Event[i].Script = script
					return old
				}
			}
			item.Event = append(item.Event, collectionService.CollectionEvent{Listen: "test", Script: script})
			return nil
		},
	})
}

func (u *Usecase) SavePostRequestScript(ctx context.Context, collectionID, requestID string, req SavePostRequestScriptRequest) (RequestResponse, error) {
	script := buildEventScript(req)
	return u.update(ctx, updateReq{
		CollectionID: collectionID,
		RequestID:    requestID,
		Operation:    "save_post_request_script",
		Field:        "event.script",
		NewValue:     script,
		Apply: func(item *collectionService.CollectionItem) any {
			for i := range item.Event {
				if strings.EqualFold(item.Event[i].Listen, "test") || strings.EqualFold(item.Event[i].Listen, "post-request") {
					old := item.Event[i].Script
					item.Event[i].Listen = "test"
					item.Event[i].Script = script
					return old
				}
			}
			item.Event = append(item.Event, collectionService.CollectionEvent{Listen: "test", Script: script})
			return nil
		},
	})
}

func (u *Usecase) SaveScript(ctx context.Context, collectionID, requestID string, req SavePostRequestScriptRequest) (RequestResponse, error) {
	return u.SavePostRequestScript(ctx, collectionID, requestID, req)
}

func (u *Usecase) SaveResponse(ctx context.Context, collectionID, requestID string, req SaveResponseRequest) (RequestResponse, error) {
	var newResponse collectionService.CollectionResponse
	return u.update(ctx, updateReq{
		CollectionID: collectionID,
		RequestID:    requestID,
		Operation:    "save_response",
		Field:        "response",
		NewValue:     func() any { return newResponse },
		Apply: func(item *collectionService.CollectionItem) any {
			old := append([]collectionService.CollectionResponse(nil), item.Response...)

			for i := range item.Response {
				if item.Response[i].ID == "" {
					item.Response[i].ID = uuid.NewString()
				}
			}

			if req.Responses != nil {
				item.Response = req.Responses
				for i := range item.Response {
					if item.Response[i].ID == "" {
						item.Response[i].ID = uuid.NewString()
					}
				}
				newResponse = collectionService.CollectionResponse{Name: "bulk_update"}
				return old
			}

			targetID := req.ID
			if targetID == "" && req.Response != nil {
				targetID = req.Response.ID
			}

			if strings.EqualFold(req.Action, "delete") || strings.EqualFold(req.Action, "remove") {
				if targetID != "" {
					filtered := make([]collectionService.CollectionResponse, 0, len(item.Response))
					for _, resp := range item.Response {
						if resp.ID != targetID {
							filtered = append(filtered, resp)
						}
					}
					item.Response = filtered
				}
				newResponse = collectionService.CollectionResponse{ID: targetID, Name: "deleted"}
				return old
			}

			if targetID != "" {
				for i, existing := range item.Response {
					if existing.ID == targetID {
						updated := req.ToCollectionResponse(item.Request)
						updated.ID = targetID
						if req.OriginalRequest == nil && (req.Response == nil || req.Response.OriginalRequest == nil) {
							updated.OriginalRequest = existing.OriginalRequest
						}
						item.Response[i] = updated
						newResponse = updated
						return old
					}
				}
			}

			newResponse = req.ToCollectionResponse(item.Request)
			if newResponse.ID == "" {
				newResponse.ID = uuid.NewString()
			}
			item.Response = append(item.Response, newResponse)
			return old
		},
	})
}

func (u *Usecase) Delete(ctx context.Context, collectionID, requestID string) (RequestResponse, error) {
	return u.update(ctx, updateReq{
		CollectionID: collectionID,
		RequestID:    requestID,
		Operation:    "delete_request",
		Field:        "request",
		Remove:       true,
	})
}

func (u *Usecase) UpdateTree(ctx context.Context, collectionID string, req []UpdateTreeItem) (UpdateTreeResponse, error) {
	return u.updateTree(ctx, updateTreeReq{
		CollectionID: collectionID,
		Tree:         req,
	})
}

func (u *Usecase) RecordHistory(ctx context.Context, collection *domain.Collection, requestID, operation, field string, oldValue, newValue any, oldContent, newContent []byte) error {
	return u.Port.RecordHistory(ctx, collection, requestID, operation, field, oldValue, newValue, oldContent, newContent)
}

type updateReq struct {
	CollectionID string
	RequestID    string
	Operation    string
	Field        string
	NewValue     any
	Remove       bool
	AllowSocket  bool
	Validate     func(*collectionService.CollectionItem) error
	Apply        func(*collectionService.CollectionItem) any
}

func (u *Usecase) update(ctx context.Context, req updateReq) (RequestResponse, error) {
	u.WriteMu.Lock()
	defer u.WriteMu.Unlock()

	collection, docs, content, err := u.loadCollection(ctx, req.CollectionID)
	if err != nil {
		return RequestResponse{}, u.ErrHandler.ErrorReturn(err)
	}

	var item *collectionService.CollectionItem
	var oldValue any
	if req.Remove {
		docs.Item, item = removeRequest(docs.Item, req.RequestID)
		if item == nil || item.Request == nil {
			return RequestResponse{}, localerror.InvalidData("Request not found")
		}
		oldValue = *item
	} else {
		item = findRequest(docs.Item, req.RequestID)
		if item == nil || item.Request == nil {
			return RequestResponse{}, localerror.InvalidData("Request not found")
		}
		if item.Request.Type != "" && !req.AllowSocket {
			return RequestResponse{}, localerror.InvalidData("HTTP editor cannot update a socket request")
		}
		if req.Validate != nil {
			if err := req.Validate(item); err != nil {
				return RequestResponse{}, err
			}
		}
		if req.Apply != nil {
			oldValue = req.Apply(item)
		}
	}

	contentToSave, err := json.MarshalIndent(docs, "", "  ")
	if err != nil {
		return RequestResponse{}, u.ErrHandler.ErrorReturn(err)
	}

	newValue := req.NewValue
	if fn, ok := newValue.(func() any); ok {
		newValue = fn()
	}

	if err := u.RecordHistory(ctx, collection, req.RequestID, req.Operation, req.Field, oldValue, newValue, content, contentToSave); err != nil {
		return RequestResponse{}, u.ErrHandler.ErrorReturn(err)
	}

	updated, err := u.Port.SaveCollection(ctx, collection, contentToSave)
	if err != nil {
		return RequestResponse{}, u.ErrHandler.ErrorReturn(err)
	}

	if item.Request.Type == "" {
		item.Request.URL.OnlyEndpoint()
	}
	res := u.requestResponse(updated, item)

	return res, nil
}

type updateTreeReq struct {
	CollectionID string
	Tree         []UpdateTreeItem
}

func (u *Usecase) updateTree(ctx context.Context, req updateTreeReq) (UpdateTreeResponse, error) {
	u.WriteMu.Lock()
	defer u.WriteMu.Unlock()

	collection, docs, content, err := u.loadCollection(ctx, req.CollectionID)
	if err != nil {
		return UpdateTreeResponse{}, u.ErrHandler.ErrorReturn(err)
	}

	newItems, err := buildCollectionTree(docs.Item, req.Tree)
	if err != nil {
		return UpdateTreeResponse{}, u.ErrHandler.ErrorReturn(err)
	}

	oldItems := docs.Item
	docs.Item = newItems

	contentToSave, err := json.MarshalIndent(docs, "", "  ")
	if err != nil {
		return UpdateTreeResponse{}, u.ErrHandler.ErrorReturn(err)
	}

	if err := u.RecordHistory(ctx, collection, "", "update_tree", "item", oldItems, newItems, content, contentToSave); err != nil {
		return UpdateTreeResponse{}, u.ErrHandler.ErrorReturn(err)
	}

	updated, err := u.Port.SaveCollection(ctx, collection, contentToSave)
	if err != nil {
		return UpdateTreeResponse{}, u.ErrHandler.ErrorReturn(err)
	}

	return UpdateTreeResponse{
		Item:    docs.Item,
		Version: u.Version(updated),
	}, nil
}

func (u *Usecase) loadCollection(ctx context.Context, id string) (*domain.Collection, *collectionService.DocsContent, []byte, error) {
	collection, content, err := u.Port.LoadCollection(ctx, id)
	if err != nil {
		return nil, nil, nil, err
	}

	var docs collectionService.DocsContent
	if err := json.Unmarshal(content, &docs); err != nil {
		return nil, nil, nil, localerror.InvalidData("Invalid collection.json file")
	}

	return collection, &docs, content, nil
}

func (u *Usecase) saveAndRecord(
	ctx context.Context,
	collection *domain.Collection,
	docs *collectionService.DocsContent,
	itemID, operation, field string,
	oldValue, newValue any,
	oldContent []byte,
) ([]byte, error) {
	content, err := json.MarshalIndent(docs, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := u.RecordHistory(ctx, collection, itemID, operation, field, oldValue, newValue, oldContent, content); err != nil {
		return nil, err
	}
	updated, err := u.Port.SaveCollection(ctx, collection, content)
	if err != nil {
		return nil, err
	}
	return updated, nil
}

func appendNewRequestToDocs(docs *collectionService.DocsContent, opts ...CreateRequestPayload) (collectionService.CollectionItem, error) {
	var opt CreateRequestPayload
	if len(opts) > 0 {
		opt = opts[0]
	}
	item := NewCollectionRequestItem(opt.Name)
	switch opt.Type {
	case "":
	case "websocket", "socketio":
		item.Request.Type = opt.Type
		item.Request.Body = nil
		item.Request.Auth = nil
	case "graphql":
		// GraphQL is a body mode of an HTTP request (as in Postman), not a
		// request type: a POST with a JSON content type and an empty query.
		item.Request.Method = "POST"
		item.Request.Header = []collectionService.Header{{Id: uuid.NewString(), Key: "Content-Type", Value: "application/json"}}
		item.Request.Body.Mode = "graphql"
		item.Request.Body.GraphQL = map[string]any{"query": "", "variables": ""}
	default:
		return collectionService.CollectionItem{}, localerror.InvalidData("Unsupported request type")
	}
	nextItems, ok := insertItemIntoParent(docs.Item, opt.ParentID, item)
	if !ok {
		return collectionService.CollectionItem{}, localerror.InvalidData("Target folder not found")
	}
	docs.Item = nextItems
	return item, nil
}

func appendNewFolderToDocs(docs *collectionService.DocsContent, req CreateFolderPayload) (collectionService.CollectionItem, error) {
	folder := NewCollectionFolderItem(req.Name)
	nextItems, ok := insertItemIntoParent(docs.Item, req.ParentID, folder)
	if !ok {
		return collectionService.CollectionItem{}, localerror.InvalidData("Target folder not found")
	}
	docs.Item = nextItems
	return folder, nil
}

func insertItemIntoParent(items []collectionService.CollectionItem, parentID string, child collectionService.CollectionItem) ([]collectionService.CollectionItem, bool) {
	if strings.TrimSpace(parentID) == "" {
		return append(items, child), true
	}
	for i := range items {
		if items[i].ID == parentID && items[i].Request == nil {
			items[i].Item = append(items[i].Item, child)
			return items, true
		}
		if updated, ok := insertItemIntoParent(items[i].Item, parentID, child); ok {
			items[i].Item = updated
			return items, true
		}
	}
	return items, false
}

func renameItemInDocs(docs *collectionService.DocsContent, itemID, newName string) (string, error) {
	item := findCollectionItem(docs.Item, itemID)
	if item == nil {
		return "", localerror.InvalidData("Item not found")
	}
	oldName := item.Name
	item.Name = strings.TrimSpace(newName)
	return oldName, nil
}

func findCollectionItem(items []collectionService.CollectionItem, id string) *collectionService.CollectionItem {
	for i := range items {
		if items[i].ID == id {
			return &items[i]
		}
		if found := findCollectionItem(items[i].Item, id); found != nil {
			return found
		}
	}
	return nil
}

func findRequest(items []collectionService.CollectionItem, id string, auth ...*collectionService.CollectionAuth) *collectionService.CollectionItem {
	var skipAuth = false
	if auth == nil {
		skipAuth = true
	}

	for i := range items {
		if items[i].ID == id {
			if items[i].Request != nil {
				if !skipAuth {
					resolveAuth(items[i].Request, auth[0])
				}
				if items[i].Request.Type == "" {
					items[i].Request.URL.OnlyEndpoint()
				}
				if items[i].Response != nil {
					for j, _ := range items[i].Response {
						if !skipAuth {
							resolveAuth(items[i].Response[j].OriginalRequest, auth[0])
						}
						if items[i].Response[j].OriginalRequest != nil && items[i].Response[j].OriginalRequest.Type == "" {
							items[i].Response[j].OriginalRequest.URL.OnlyEndpoint()
						}
					}
				}
			}

			return &items[i]
		}
		if item := findRequest(items[i].Item, id, auth...); item != nil {
			return item
		}
	}
	return nil
}

func resolveAuth(request *collectionService.Request, collectionAuth *collectionService.CollectionAuth) {
	if request == nil || request.Type != "" {
		return
	}

	// 1. Inherit from collectionAuth ONLY when explicitly set to "inherit"
	if request.Auth != nil && strings.EqualFold(strings.TrimSpace(request.Auth.AuthSource), "inherit") {
		if collectionAuth != nil {
			var bearer []collectionService.Property
			if collectionAuth.Bearer != nil {
				bearer = make([]collectionService.Property, len(collectionAuth.Bearer))
				copy(bearer, collectionAuth.Bearer)
			}
			request.Auth.Type = collectionAuth.Type
			request.Auth.Bearer = bearer
			request.Auth.AuthSource = "inherit"
		} else {
			request.Auth.Type = ""
			request.Auth.Bearer = nil
			request.Auth.AuthSource = "inherit"
		}
		return
	}

	// 2. Check for active Authorization header
	var authHeader *collectionService.Header
	for i := range request.Header {
		if strings.EqualFold(strings.TrimSpace(request.Header[i].Key), "Authorization") &&
			!request.Header[i].Disabled &&
			strings.TrimSpace(request.Header[i].Value) != "" {
			authHeader = &request.Header[i]
			break
		}
	}

	if authHeader != nil {
		token := strings.TrimSpace(authHeader.Value)
		if strings.HasPrefix(strings.ToLower(token), "bearer ") {
			token = strings.TrimSpace(token[7:])
		}
		id := authHeader.Id
		if id == "" {
			id = uuid.NewString()
		}
		request.Auth = &collectionService.ReqAuth{
			Type: "bearer",
			Bearer: []collectionService.Property{
				{
					Id:    id,
					Key:   "token",
					Value: token,
					Type:  "string",
				},
			},
			AuthSource: "onrequest",
		}
		return
	}

	// 3. Preserve explicit onrequest auth if already configured
	if request.Auth != nil && strings.EqualFold(strings.TrimSpace(request.Auth.AuthSource), "onrequest") && len(request.Auth.Bearer) > 0 {
		return
	}

	// 4. Default all other cases (Auth == nil, AuthSource == "none", unconfigured) to "none"
	request.Auth = &collectionService.ReqAuth{
		Type:       "",
		Bearer:     nil,
		AuthSource: "none",
	}
}

func removeRequest(items []collectionService.CollectionItem, id string) ([]collectionService.CollectionItem, *collectionService.CollectionItem) {
	for i := range items {
		if items[i].ID == id && items[i].Request != nil {
			deleted := items[i]
			return append(items[:i], items[i+1:]...), &deleted
		}
		if deletedItems, deleted := removeRequest(items[i].Item, id); deleted != nil {
			items[i].Item = deletedItems
			return items, deleted
		}
	}
	return items, nil
}

func (u *Usecase) requestResponse(content []byte, item *collectionService.CollectionItem) RequestResponse {
	script := ""
	preScript := ""
	for _, event := range item.Event {
		if event.Disabled {
			continue
		}
		if strings.EqualFold(event.Listen, "test") || strings.EqualFold(event.Listen, "post-request") {
			script = strings.Join(event.Script.Exec, "\n")
		} else if strings.EqualFold(event.Listen, "prerequest") || strings.EqualFold(event.Listen, "pre-request") {
			preScript = strings.Join(event.Script.Exec, "\n")
		}
	}
	return RequestResponse{
		ID:        item.ID,
		Name:      item.Name,
		Type:      item.Request.Type,
		Method:    item.Request.Method,
		URL:       item.Request.URL,
		Headers:   item.Request.Header,
		Query:     item.Request.URL.Query,
		Body:      item.Request.Body,
		Auth:      item.Request.Auth,
		PreScript: preScript,
		Script:    script,
		Responses: item.Response,
		Messages:  item.Request.Messages,
		Listeners: item.Request.Listeners,
		Version:   u.Version(content),
	}
}

func resolveQueryParams(rawURL string) []collectionService.Property {
	cleanURL := rawURL
	if hashIdx := strings.Index(cleanURL, "#"); hashIdx != -1 {
		cleanURL = cleanURL[:hashIdx]
	}

	queryIdx := strings.Index(cleanURL, "?")
	if queryIdx == -1 {
		return []collectionService.Property{}
	}

	queryString := cleanURL[queryIdx+1:]
	if queryString == "" {
		return []collectionService.Property{}
	}

	pairs := strings.Split(queryString, "&")
	properties := make([]collectionService.Property, 0, len(pairs))
	for _, pair := range pairs {
		if pair == "" {
			continue
		}
		key, value, _ := strings.Cut(pair, "=")
		if key == "" && value == "" {
			continue
		}
		if unescapedKey, err := url.QueryUnescape(key); err == nil {
			key = unescapedKey
		}
		if unescapedValue, err := url.QueryUnescape(value); err == nil {
			value = unescapedValue
		}
		properties = append(properties, collectionService.Property{
			Id:    uuid.NewString(),
			Key:   key,
			Value: value,
		})
	}

	return properties
}

func buildQueryString(properties []collectionService.Property) string {
	var parts []string
	for _, p := range properties {
		if p.Disabled {
			continue
		}
		if p.Key == "" && p.Value == "" {
			continue
		}
		if p.Key == "" {
			parts = append(parts, "="+p.Value)
		} else if p.Value == "" {
			parts = append(parts, p.Key)
		} else {
			parts = append(parts, p.Key+"="+p.Value)
		}
	}
	return strings.Join(parts, "&")
}

func updateRawURLQuery(rawURL string, properties []collectionService.Property) string {
	base := rawURL
	fragment := ""
	if hashIdx := strings.Index(rawURL, "#"); hashIdx != -1 {
		base = rawURL[:hashIdx]
		fragment = rawURL[hashIdx:]
	}

	if qIdx := strings.Index(base, "?"); qIdx != -1 {
		base = base[:qIdx]
	}

	queryString := buildQueryString(properties)
	if queryString != "" {
		return base + "?" + queryString + fragment
	}
	return base + fragment
}

func buildReqAuth(req UpdateAuthRequest) *collectionService.ReqAuth {
	authSource := strings.TrimSpace(req.AuthSource)
	if strings.EqualFold(authSource, "inherit") {
		authSource = "inherit"
	} else {
		authSource = strings.ToLower(authSource)
	}

	auth := &collectionService.ReqAuth{
		AuthSource: authSource,
	}

	if authSource == "onrequest" {
		auth.SetType(req.Type)
		if req.Bearer != nil {
			bearer := make([]collectionService.Property, len(req.Bearer))
			copy(bearer, req.Bearer)
			for i := range bearer {
				if bearer[i].Id == "" {
					bearer[i].Id = uuid.NewString()
				}
			}
			auth.Bearer = bearer
		} else {
			auth.Bearer = []collectionService.Property{}
		}
	} else {
		auth.Type = ""
		auth.Bearer = nil
	}

	return auth
}

func buildEventScript(req SavePostRequestScriptRequest) collectionService.EventScript {
	exec := req.Exec
	if len(exec) == 0 && req.Script != "" {
		exec = strings.Split(req.Script, "\n")
	}
	if exec == nil {
		exec = []string{}
	}
	scriptType := req.Type
	if scriptType == "" {
		scriptType = "text/javascript"
	}
	return collectionService.EventScript{Exec: exec, Type: scriptType}
}

func buildCollectionTree(existingItems []collectionService.CollectionItem, treeItems []UpdateTreeItem) ([]collectionService.CollectionItem, error) {
	existingMap := make(map[string]collectionService.CollectionItem)
	indexItems(existingItems, existingMap)
	return buildTreeRecursive(treeItems, existingMap)
}

func indexItems(items []collectionService.CollectionItem, existingMap map[string]collectionService.CollectionItem) {
	for _, item := range items {
		if item.ID != "" {
			existingMap[item.ID] = item
		}
		if len(item.Item) > 0 {
			indexItems(item.Item, existingMap)
		}
	}
}

func buildTreeRecursive(treeItems []UpdateTreeItem, existingMap map[string]collectionService.CollectionItem) ([]collectionService.CollectionItem, error) {
	result := make([]collectionService.CollectionItem, 0, len(treeItems))
	for _, reqItem := range treeItems {
		existingItem, exists := existingMap[reqItem.ID]
		if !exists {
			return nil, localerror.InvalidData("Item not found: " + reqItem.ID)
		}

		itemCopy := existingItem
		if len(reqItem.Item) > 0 {
			children, err := buildTreeRecursive(reqItem.Item, existingMap)
			if err != nil {
				return nil, err
			}
			itemCopy.Item = children
		} else {
			if existingItem.Request == nil {
				itemCopy.Item = []collectionService.CollectionItem{}
			} else {
				itemCopy.Item = nil
			}
		}
		result = append(result, itemCopy)
	}
	return result, nil
}

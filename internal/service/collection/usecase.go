package collection

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/rdhmuhammad/apitester/internal/domain"
	"github.com/rdhmuhammad/apitester/internal/mockdata"
	"github.com/rdhmuhammad/apitester/pkg/db"
	"github.com/rdhmuhammad/apitester/pkg/elog"
	"github.com/rdhmuhammad/apitester/pkg/localerror"
	"github.com/rdhmuhammad/apitester/pkg/logger"
	"github.com/rdhmuhammad/apitester/pkg/watcher"
	"github.com/rdhmuhammad/apitester/shared/base"
	"go.etcd.io/bbolt"
)

var (
	baseURLRegex = regexp.MustCompile(`(?i)(base.*url|url.*base)`)
	rawHostRegex = regexp.MustCompile(`^((?:https?://)?)\{\{([^}]+)\}\}`)
)

type RefreshListener func(refresh bool)

type Usecase struct {
	*base.Port
	projectRepo   db.RepositoryInterface[domain.Project]
	testSuiteRepo db.RepositoryInterface[domain.TestSuite]
	treeSync      *TreeSync
	refreshMu     sync.RWMutex
	onRefresh     RefreshListener
}

func (u *Usecase) SetOnRefresh(listener RefreshListener) {
	u.refreshMu.Lock()
	defer u.refreshMu.Unlock()
	u.onRefresh = listener
}

func NewUsecase(
	lg logger.Logger,
	database *bbolt.DB,
) *Usecase {
	port := base.NewPort(lg, database)

	projectRepo, err := db.NewRepository[domain.Project](database, db.WithBucketName("Project"))
	if err != nil {
		elog.Panicf(elog.EIDGenericError, "failed to initialize project repo for collection usecase: %v", err)
	}
	testSuiteRepo, err := db.NewRepository[domain.TestSuite](database, db.WithBucketName("TestSuite"))
	if err != nil {
		elog.Panicf(elog.EIDGenericError, "failed to initialize test suite repo for collection usecase: %v", err)
	}

	u := &Usecase{
		Port:          port,
		projectRepo:   projectRepo,
		testSuiteRepo: testSuiteRepo,
		treeSync:      NewTreeSync(lg, database),
	}

	if u.Watcher != nil {
		u.Watcher.OnChanges(u.NotifyChanges)
	}
	return u
}

func (u *Usecase) NotifyChanges(data []byte) {
	currentHash := u.Version(data)

	u.WriteMu.Lock()
	defer u.WriteMu.Unlock()

	selected := u.FindSelectedCollection(context.Background())
	if selected == nil {
		return
	}

	latest, err := u.LatestHistory(context.Background(), selected.ID)
	if err != nil {
		return
	}

	if latest == nil || latest.NewHash != currentHash {
		u.refreshMu.RLock()
		listener := u.onRefresh
		u.refreshMu.RUnlock()
		if listener != nil {
			listener(true)
		}
	}
}

// ListCollections returns the collections of the currently selected project.
// When rescan is true, it reconciles the project folder before reading from the database.
func (u *Usecase) ListCollections(ctx context.Context, rescan bool) ([]domain.Collection, error) {
	project, err := u.selectedProject(ctx)
	if err != nil {
		return nil, u.ErrHandler.ErrorReturn(err)
	}
	if project == nil {
		return []domain.Collection{}, nil
	}

	if rescan {
		if _, err := u.treeSync.rescanProjectCollections(ctx, project); err != nil {
			return nil, u.ErrHandler.ErrorReturn(err)
		}
	}

	all, err := u.CollectionRepo.List(ctx)
	if err != nil {
		return nil, u.ErrHandler.ErrorReturn(err)
	}

	return filterCollectionsByProject(all, project.ID), nil
}

func normalizeCollectionPath(path string) string {
	return strings.ToLower(filepath.Clean(strings.TrimSpace(path)))
}

func shouldSkipDir(name string) bool {
	switch strings.ToLower(name) {
	case ".git", "node_modules":
		return true
	default:
		return strings.HasPrefix(name, ".")
	}
}

func (u *Usecase) selectedProject(ctx context.Context) (*domain.Project, error) {
	if u.projectRepo == nil {
		return nil, nil
	}
	projects, err := u.projectRepo.List(ctx)
	if err != nil {
		return nil, err
	}
	for _, p := range projects {
		if p.IsSelected {
			return &p, nil
		}
	}
	return nil, nil
}

func filterCollectionsByProject(all []domain.Collection, projectID string) []domain.Collection {
	result := make([]domain.Collection, 0)
	if projectID == "" {
		return result
	}
	for _, c := range all {
		if c.ProjectID == projectID {
			result = append(result, c)
		}
	}
	return result
}

func (u *Usecase) CreateCollection(ctx context.Context, req CreateCollectionRequest) (domain.Collection, error) {
	filePath, err := resolveNewCollectionFilePath(req)
	if err != nil {
		return domain.Collection{}, err
	}

	watcher.DefaultTree(nil).Ignore(filePath)
	updatedContent, err := writeDefaultCollectionFile(filePath, req.Name)
	if err != nil {
		return domain.Collection{}, u.ErrHandler.ErrorReturn(err)
	}

	collection := u.newCollectionEntity(req, filePath)
	if err := u.CollectionRepo.Create(ctx, collection.ID, &collection); err != nil {
		return domain.Collection{}, u.ErrHandler.ErrorReturn(err)
	}

	u.NotifyWatcher(filePath, updatedContent)

	return collection, nil
}

func (u *Usecase) UpdateCollectionByID(ctx context.Context, id string, req UpdateCollectionRequest) (domain.Collection, error) {
	collection, err := u.CollectionRepo.View(ctx, id)
	if err != nil {
		return domain.Collection{}, u.ErrHandler.ErrorReturn(err)
	}

	if collection == nil {
		return domain.Collection{}, localerror.InvalidData("Collection not found")
	}

	if trimmed := strings.TrimSpace(req.Path); trimmed != "" && normalizeCollectionPath(trimmed) != normalizeCollectionPath(collection.Path) {
		watcher.DefaultTree(nil).Ignore(collection.Path)
		watcher.DefaultTree(nil).Ignore(trimmed)
	}
	collection.Update(req.Name, req.Path)

	if err := u.updateModulePaths(ctx, collection); err != nil {
		return domain.Collection{}, u.ErrHandler.ErrorReturn(err)
	}

	if err := u.CollectionRepo.Update(ctx, id, collection); err != nil {
		return domain.Collection{}, u.ErrHandler.ErrorReturn(err)
	}

	return *collection, nil
}

func (u *Usecase) DeleteCollection(ctx context.Context, id string) error {
	collection, err := u.CollectionRepo.View(ctx, id)
	if err != nil {
		return u.ErrHandler.ErrorReturn(err)
	}

	if collection == nil {
		return localerror.InvalidData("Collection not found")
	}

	if err := u.deleteModules(ctx, collection); err != nil {
		return u.ErrHandler.ErrorReturn(err)
	}

	watcher.DefaultTree(nil).Ignore(collection.Path)
	if err := removeCollectionFile(collection.Path); err != nil {
		return u.ErrHandler.ErrorReturn(err)
	}

	if err := u.CollectionRepo.Delete(ctx, id); err != nil {
		return u.ErrHandler.ErrorReturn(err)
	}

	return nil
}

func (u *Usecase) SelectCollection(ctx context.Context, id string) (domain.Collection, error) {
	all, err := u.CollectionRepo.List(ctx)
	if err != nil {
		return domain.Collection{}, u.ErrHandler.ErrorReturn(err)
	}

	selected, err := u.markCollectionSelected(ctx, all, id)
	if err != nil {
		return domain.Collection{}, u.ErrHandler.ErrorReturn(err)
	}

	if err := u.markProjectSelected(ctx, selected.ProjectID); err != nil {
		return domain.Collection{}, u.ErrHandler.ErrorReturn(err)
	}

	if u.Watcher != nil {
		u.Watcher.Watch(selected.Path)
	}

	return *selected, nil
}

func (u *Usecase) GetActiveCollection(ctx context.Context) (ActiveCollectionResponse, error) {
	selected := u.FindSelectedCollection(ctx)
	if selected == nil {
		return ActiveCollectionResponse{}, localerror.InvalidData("No active collection")
	}

	fileBytes, err := os.ReadFile(selected.Path)
	if err != nil {
		return ActiveCollectionResponse{}, u.ErrHandler.ErrorReturn(err)
	}

	content := strings.TrimPrefix(string(fileBytes), "\uFEFF")
	var docsContent DocsContent
	if err := json.Unmarshal([]byte(content), &docsContent); err != nil {
		return ActiveCollectionResponse{}, localerror.InvalidData("Invalid collection.json file")
	}

	return ActiveCollectionResponse{
		ID:           selected.ID,
		ProjectID:    selected.ProjectID,
		Name:         selected.Name,
		Description:  docsContent.Info.Description,
		Version:      u.Version([]byte(content)),
		Path:         selected.Path,
		IsSelected:   selected.IsSelected,
		TestSuiteID: selected.TestSuiteID,
		UpdatedAt:   selected.UpdatedAt,
		CreatedAt:    selected.CreatedAt,
	}, nil
}

func (u *Usecase) GetVariables(ctx context.Context) ([]CollectionVar, error) {
	selected := u.FindSelectedCollection(ctx)
	if selected == nil {
		return nil, localerror.InvalidData("No active collection")
	}

	fileBytes, err := os.ReadFile(selected.Path)
	if err != nil {
		return nil, u.ErrHandler.ErrorReturn(err)
	}

	content := strings.TrimPrefix(string(fileBytes), "\uFEFF")
	var docsContent DocsContent
	if err := json.Unmarshal([]byte(content), &docsContent); err != nil {
		return nil, localerror.InvalidData("Invalid collection.json file")
	}

	docsContent.PrepareVariables()

	if docsContent.Variable == nil {
		return []CollectionVar{}, nil
	}

	return docsContent.Variable, nil
}

func (u *Usecase) SearchVariables(ctx context.Context, key string) ([]VariableSearchDTO, error) {
	variables, err := u.GetVariables(ctx)
	if err != nil {
		return nil, err
	}

	searchKey := strings.ToLower(strings.TrimSpace(key))
	seen := make(map[string]bool)
	var result []VariableSearchDTO
	for _, v := range variables {
		trimmed := strings.TrimSpace(v.Key)
		if trimmed == "" || seen[trimmed] {
			continue
		}
		if searchKey == "" || strings.Contains(strings.ToLower(trimmed), searchKey) {
			seen[trimmed] = true
			result = append(result, VariableSearchDTO{
				Key:  trimmed,
				Type: "variable",
			})
		}
	}

	for _, m := range mockdata.AvailableMocks {
		if searchKey == "" || strings.Contains(strings.ToLower(m), searchKey) {
			result = append(result, VariableSearchDTO{
				Key:  m,
				Type: "mock",
			})
		}
	}

	if result == nil {
		result = []VariableSearchDTO{}
	}
	return result, nil
}

func (u *Usecase) ResolveVariable(ctx context.Context, key string) (string, error) {
	if strings.HasPrefix(key, "mock.") {
		// Mock data previews don't have to be generated here since the tooltip just says "calculate during send request",
		// or we can generate it for preview. Let's return a generated string just for preview, or empty since tooltip shows text.
		val := mockdata.GenerateMockData(key)
		return fmt.Sprintf("%v", val), nil
	}

	variables, err := u.GetVariables(ctx)
	if err != nil {
		return "", err
	}

	for _, v := range variables {
		if v.Key == key {
			return v.Value, nil
		}
	}
	return "", nil
}

func (u *Usecase) GetPreScript(ctx context.Context) (string, error) {
	selected := u.FindSelectedCollection(ctx)
	if selected == nil {
		return "", localerror.InvalidData("No active collection")
	}

	fileBytes, err := os.ReadFile(selected.Path)
	if err != nil {
		return "", u.ErrHandler.ErrorReturn(err)
	}

	content := strings.TrimPrefix(string(fileBytes), "\uFEFF")
	var docsContent DocsContent
	if err := json.Unmarshal([]byte(content), &docsContent); err != nil {
		return "", localerror.InvalidData("Invalid collection.json file")
	}

	return docsContent.ExtractPreScript(), nil
}

func (u *Usecase) GetAuth(ctx context.Context) (*CollectionAuth, error) {
	selected := u.FindSelectedCollection(ctx)
	if selected == nil {
		return nil, localerror.InvalidData("No active collection")
	}

	fileBytes, err := os.ReadFile(selected.Path)
	if err != nil {
		return nil, u.ErrHandler.ErrorReturn(err)
	}

	content := strings.TrimPrefix(string(fileBytes), "\uFEFF")
	var docsContent DocsContent
	if err := json.Unmarshal([]byte(content), &docsContent); err != nil {
		return nil, localerror.InvalidData("Invalid collection.json file")
	}

	return docsContent.Auth, nil
}

func (u *Usecase) UpdateAuth(ctx context.Context, req UpdateCollectionAuthRequest) (*CollectionAuth, error) {
	selected := u.FindSelectedCollection(ctx)
	if selected == nil {
		return nil, localerror.InvalidData("No active collection")
	}

	var newAuth *CollectionAuth
	_, err := u.Update(ctx, selected.ID, "", "update_collection_auth", "auth", func(oldContent []byte) (any, any, []byte, error) {
		var docs DocsContent
		if err := json.Unmarshal(oldContent, &docs); err != nil {
			return nil, nil, nil, localerror.InvalidData("Invalid collection.json file")
		}

		oldAuth := docs.Auth
		docs.SetAuth(req)
		newAuth = docs.Auth

		newContent, err := json.MarshalIndent(docs, "", "  ")
		if err != nil {
			return nil, nil, nil, err
		}
		return oldAuth, newAuth, newContent, nil
	})
	if err != nil {
		return nil, u.ErrHandler.ErrorReturn(err)
	}

	return newAuth, nil
}

func (u *Usecase) UpdatePreScript(ctx context.Context, req UpdatePreScriptRequest) (UpdatePreScriptResponse, error) {
	selected := u.FindSelectedCollection(ctx)
	if selected == nil {
		return UpdatePreScriptResponse{}, localerror.InvalidData("No active collection")
	}

	var newScript EventScript
	saved, err := u.Update(ctx, selected.ID, "", "update_pre_request_script", "event.script", func(oldContent []byte) (any, any, []byte, error) {
		var docs DocsContent
		if err := json.Unmarshal(oldContent, &docs); err != nil {
			return nil, nil, nil, localerror.InvalidData("Invalid collection.json file")
		}

		oldScript := docs.SetPreScript(req)
		newScript = docs.ExtractPreScriptEvent()

		newContent, err := json.MarshalIndent(docs, "", "  ")
		if err != nil {
			return nil, nil, nil, err
		}
		return oldScript, newScript, newContent, nil
	})
	if err != nil {
		return UpdatePreScriptResponse{}, u.ErrHandler.ErrorReturn(err)
	}

	return UpdatePreScriptResponse{
		Script:  strings.Join(newScript.Exec, "\n"),
		Version: u.Version(saved),
	}, nil
}

func (u *Usecase) CreateVariable(ctx context.Context, req CreateVariableRequest) (CreateVariableResponse, error) {
	if strings.TrimSpace(req.Key) == "" {
		return CreateVariableResponse{}, localerror.InvalidData("Variable key is required")
	}

	selected := u.FindSelectedCollection(ctx)
	if selected == nil {
		return CreateVariableResponse{}, localerror.InvalidData("No active collection")
	}

	var newVar CollectionVar
	saved, err := u.Update(ctx, selected.ID, "", "create_variable", "variable", func(oldContent []byte) (any, any, []byte, error) {
		var docs DocsContent
		if err := json.Unmarshal(oldContent, &docs); err != nil {
			return nil, nil, nil, localerror.InvalidData("Invalid collection.json file")
		}

		var errCreate error
		newVar, errCreate = docs.AddVariable(req)
		if errCreate != nil {
			return nil, nil, nil, errCreate
		}

		newContent, err := json.MarshalIndent(docs, "", "  ")
		if err != nil {
			return nil, nil, nil, err
		}
		return nil, newVar, newContent, nil
	})
	if err != nil {
		return CreateVariableResponse{}, u.ErrHandler.ErrorReturn(err)
	}

	return CreateVariableResponse{
		Variable: newVar,
		Version:  u.Version(saved),
	}, nil
}

func (u *Usecase) UpdateVariable(ctx context.Context, variableID string, req UpdateVariableRequest) (CreateVariableResponse, error) {
	if strings.TrimSpace(variableID) == "" || strings.TrimSpace(req.Key) == "" {
		return CreateVariableResponse{}, localerror.InvalidData("Variable ID and key are required")
	}

	selected := u.FindSelectedCollection(ctx)
	if selected == nil {
		return CreateVariableResponse{}, localerror.InvalidData("No active collection")
	}

	var updatedVar CollectionVar
	saved, err := u.Update(ctx, selected.ID, variableID, "update_variable", "variable", func(oldContent []byte) (any, any, []byte, error) {
		var docs DocsContent
		if err := json.Unmarshal(oldContent, &docs); err != nil {
			return nil, nil, nil, localerror.InvalidData("Invalid collection.json file")
		}

		oldVar, updVar, errUpd := docs.UpdateVariable(variableID, req)
		if errUpd != nil {
			return nil, nil, nil, errUpd
		}
		updatedVar = updVar

		newContent, err := json.MarshalIndent(docs, "", "  ")
		if err != nil {
			return nil, nil, nil, err
		}
		return oldVar, updatedVar, newContent, nil
	})
	if err != nil {
		return CreateVariableResponse{}, u.ErrHandler.ErrorReturn(err)
	}

	return CreateVariableResponse{Variable: updatedVar, Version: u.Version(saved)}, nil
}

func (u *Usecase) DeleteVariable(ctx context.Context, variableID string) (CreateVariableResponse, error) {
	if strings.TrimSpace(variableID) == "" {
		return CreateVariableResponse{}, localerror.InvalidData("Variable ID is required")
	}

	selected := u.FindSelectedCollection(ctx)
	if selected == nil {
		return CreateVariableResponse{}, localerror.InvalidData("No active collection")
	}

	var deleted CollectionVar
	saved, err := u.Update(ctx, selected.ID, variableID, "delete_variable", "variable", func(oldContent []byte) (any, any, []byte, error) {
		var docs DocsContent
		if err := json.Unmarshal(oldContent, &docs); err != nil {
			return nil, nil, nil, localerror.InvalidData("Invalid collection.json file")
		}

		delVar, errDel := docs.RemoveVariable(variableID)
		if errDel != nil {
			return nil, nil, nil, errDel
		}
		deleted = delVar

		newContent, err := json.MarshalIndent(docs, "", "  ")
		if err != nil {
			return nil, nil, nil, err
		}
		return deleted, nil, newContent, nil
	})
	if err != nil {
		return CreateVariableResponse{}, u.ErrHandler.ErrorReturn(err)
	}

	return CreateVariableResponse{Variable: deleted, Version: u.Version(saved)}, nil
}

func (u *Usecase) SelectBaseURL(ctx context.Context, req SelectBaseURLRequest) (SelectBaseURLResponse, error) {
	if strings.TrimSpace(req.ID) == "" && strings.TrimSpace(req.Key) == "" && strings.TrimSpace(req.Value) == "" {
		return SelectBaseURLResponse{}, localerror.InvalidData("Base URL ID, key, or value is required")
	}

	selected := u.FindSelectedCollection(ctx)
	if selected == nil {
		return SelectBaseURLResponse{}, localerror.InvalidData("No active collection")
	}

	var selectedVar CollectionVar
	saved, err := u.Update(ctx, selected.ID, "", "select_base_url", "variable", func(oldContent []byte) (any, any, []byte, error) {
		var docs DocsContent
		if err := json.Unmarshal(oldContent, &docs); err != nil {
			return nil, nil, nil, localerror.InvalidData("Invalid collection.json file")
		}

		docs.PrepareVariables()

		var errSelect error
		selectedVar, errSelect = docs.SelectBaseURL(req)
		if errSelect != nil {
			return nil, nil, nil, errSelect
		}

		newContent, err := json.MarshalIndent(docs, "", "  ")
		if err != nil {
			return nil, nil, nil, err
		}
		return nil, selectedVar, newContent, nil
	})
	if err != nil {
		return SelectBaseURLResponse{}, u.ErrHandler.ErrorReturn(err)
	}

	return SelectBaseURLResponse{
		Variable: selectedVar,
		Version:  u.Version(saved),
	}, nil
}

func (u *Usecase) LoadExecutionContext(ctx context.Context, collectionID string) (ExecutionContext, error) {
	col, content, err := u.LoadCollection(ctx, collectionID)
	if err != nil {
		return ExecutionContext{}, err
	}

	var docs DocsContent
	if err := json.Unmarshal(content, &docs); err != nil {
		return ExecutionContext{}, localerror.InvalidData("Invalid collection.json file")
	}

	return docs.ToExecutionContext(col.ID), nil
}

func (u *Usecase) ApplyVariableMutations(ctx context.Context, collectionID string, mutations map[string]*string) error {
	if len(mutations) == 0 {
		return nil
	}

	targetID, err := u.resolveCollectionID(ctx, collectionID)
	if err != nil {
		return err
	}

	_, err = u.Update(ctx, targetID, "", "script_variables", "variable", func(oldContent []byte) (any, any, []byte, error) {
		return applyMutationsToContent(oldContent, mutations)
	})
	if err != nil {
		return u.ErrHandler.ErrorReturn(err)
	}

	return nil
}

func (u *Usecase) resolveCollectionID(ctx context.Context, collectionID string) (string, error) {
	if trimmed := strings.TrimSpace(collectionID); trimmed != "" {
		return trimmed, nil
	}
	selected := u.FindSelectedCollection(ctx)
	if selected == nil {
		return "", localerror.InvalidData("No active collection")
	}
	return selected.ID, nil
}

func applyMutationsToContent(oldContent []byte, mutations map[string]*string) (any, any, []byte, error) {
	var docs DocsContent
	if err := json.Unmarshal(oldContent, &docs); err != nil {
		return nil, nil, nil, localerror.InvalidData("Invalid collection.json file")
	}

	oldVars := slices.Clone(docs.Variable)
	if err := docs.ApplyMutations(mutations); err != nil {
		return nil, nil, nil, err
	}

	newContent, err := json.MarshalIndent(docs, "", "  ")
	if err != nil {
		return nil, nil, nil, err
	}
	return oldVars, docs.Variable, newContent, nil
}

// ================================ Helper Function ================================

func setId(item []CollectionItem) []CollectionItem {
	for i := range item {
		if item[i].ID == "" {
			item[i].ID = uuid.NewString()
		}

		setRequestIDs(item[i].Request)
		for j := range item[i].Response {
			if item[i].Response[j].ID == "" {
				item[i].Response[j].ID = uuid.NewString()
			}
			for k := range item[i].Response[j].Header {
				if item[i].Response[j].Header[k].Id == "" {
					item[i].Response[j].Header[k].Id = uuid.NewString()
				}
			}
			setRequestIDs(item[i].Response[j].OriginalRequest)
		}

		if item[i].Item != nil {
			item[i].Item = setId(item[i].Item)
		}
	}

	return item
}

func setRequestIDs(request *Request) {
	if request == nil {
		return
	}

	for i := range request.Header {
		if request.Header[i].Id == "" {
			request.Header[i].Id = uuid.NewString()
		}
	}
	for i := range request.URL.Query {
		if request.URL.Query[i].Id == "" {
			request.URL.Query[i].Id = uuid.NewString()
		}
	}
	if request.Body != nil {
		for i := range request.Body.FormData {
			if request.Body.FormData[i].Id == "" {
				request.Body.FormData[i].Id = uuid.NewString()
			}
		}
	}
}

func setContentType(request *Request) {
	if request == nil || request.Body == nil {
		return
	}

	if contentType := contentTypeForBodyMode(request.Body.Mode); contentType != "" {
		found := false
		for j := range request.Header {
			if strings.EqualFold(strings.TrimSpace(request.Header[j].Key), "Content-Type") {
				request.Header[j].Value = contentType
				found = true
			}
		}
		if !found {
			request.Header = append(request.Header, Header{Key: "Content-Type", Value: contentType})
		}

	}
}

func contentTypeForBodyMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "raw", "graphql":
		return "application/json"
	case "formdata", "form-data":
		return "multipart/form-data"
	case "urlencoded":
		return "application/x-www-form-urlencoded"
	case "file":
		return "application/octet-stream"
	default:
		return ""
	}
}

func rearrangeRequest(items []CollectionItem, collAuth *CollectionAuth) []CollectionItem {
	for i, _ := range items {
		setContentType(items[i].Request)
		setBearerAuthorization(items[i].Request, collAuth)
		if items[i].Response != nil {
			for j, _ := range items[i].Response {
				setContentType(items[i].Response[j].OriginalRequest)
				setBearerAuthorization(items[i].Response[j].OriginalRequest, collAuth)

			}
		}
		if items[i].Item != nil {
			items[i].Item = rearrangeRequest(items[i].Item, collAuth)
		}
	}

	return items
}

func setBearerAuthorization(request *Request, auth *CollectionAuth) {
	if request != nil && request.Type != "" {
		return
	}
	if auth == nil || !strings.EqualFold(strings.TrimSpace(auth.Type), "bearer") {
		return
	}

	token := ""
	for _, property := range auth.Bearer {
		if strings.EqualFold(strings.TrimSpace(property.Key), "token") {
			token = property.Value
			break
		}
		if token == "" && property.Value != "" {
			token = property.Value
		}
	}
	if token == "" {
		return
	}

	if request == nil {
		return
	}

	hasAuthorization := false
	for _, header := range request.Header {
		if strings.EqualFold(strings.TrimSpace(header.Key), "Authorization") {
			hasAuthorization = true
			break
		}
	}
	if !hasAuthorization {
		request.Header = append(request.Header, Header{
			Key:   "Authorization",
			Value: "Bearer " + token,
		})
	}

}

func isBaseURLVar(s string) bool {
	return baseURLRegex.MatchString(s)
}

func updateItemRequestHosts(items []CollectionItem, newHost string) []CollectionItem {
	for i := range items {
		if items[i].Request != nil {
			updateRequestHostAndRaw(items[i].Request, newHost)
		}
		for j := range items[i].Response {
			if items[i].Response[j].OriginalRequest != nil {
				updateRequestHostAndRaw(items[i].Response[j].OriginalRequest, newHost)
			}
		}
		if items[i].Item != nil {
			items[i].Item = updateItemRequestHosts(items[i].Item, newHost)
		}
	}
	return items
}

func updateRequestHostAndRaw(req *Request, newHost string) {
	if req == nil || req.Type != "" {
		return
	}

	var oldHost string
	if len(req.URL.Host) == 1 {
		oldHost = req.URL.Host[0]
	} else if len(req.URL.Host) > 1 {
		oldHost = strings.Join(req.URL.Host, ".")
	}

	if oldHost != "" {
		oldKey := strings.TrimSuffix(strings.TrimPrefix(oldHost, "{{"), "}}")
		oldTag := "{{" + oldKey + "}}"
		if strings.Contains(req.URL.Raw, oldTag) {
			req.URL.Raw = strings.Replace(req.URL.Raw, oldTag, newHost, 1)
		} else if strings.Contains(req.URL.Raw, oldHost) {
			req.URL.Raw = strings.Replace(req.URL.Raw, oldHost, newHost, 1)
		} else if rawHostRegex.MatchString(req.URL.Raw) {
			req.URL.Raw = rawHostRegex.ReplaceAllString(req.URL.Raw, "${1}"+newHost)
		}
	} else if rawHostRegex.MatchString(req.URL.Raw) {
		req.URL.Raw = rawHostRegex.ReplaceAllString(req.URL.Raw, "${1}"+newHost)
	}

	req.URL.Host = []string{newHost}
}

func resolveNewCollectionFilePath(req CreateCollectionRequest) (string, error) {
	if strings.TrimSpace(req.Name) == "" {
		return "", localerror.InvalidData("Collection name is required")
	}
	if strings.TrimSpace(req.Path) == "" {
		return "", localerror.InvalidData("Local path is empty")
	}

	info, err := os.Stat(req.Path)
	if err != nil {
		return "", localerror.InvalidData("Folder path is not valid: " + err.Error())
	}
	if !info.IsDir() {
		return "", localerror.InvalidData("Path must be a directory")
	}

	filePath := filepath.Join(req.Path, sanitizeCollectionFileName(req.Name))
	if _, err := os.Stat(filePath); err == nil {
		return "", localerror.InvalidData("Collection file already exists")
	}
	return filePath, nil
}

var invalidCollectionFileChars = strings.NewReplacer("/", "_", "\\", "_", ":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_")

func sanitizeCollectionFileName(name string) string {
	cleaned := invalidCollectionFileChars.Replace(strings.TrimSpace(name))
	if !strings.HasSuffix(strings.ToLower(cleaned), ".json") {
		cleaned += ".json"
	}
	return cleaned
}

func writeDefaultCollectionFile(filePath, name string) ([]byte, error) {
	docsContent := NewDefaultDocsContent(name)
	docsContent.PrepareCreate()

	updatedContent, err := json.MarshalIndent(docsContent, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filePath, updatedContent, 0644); err != nil {
		return nil, err
	}
	return updatedContent, nil
}

func removeCollectionFile(path string) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (u *Usecase) newCollectionEntity(req CreateCollectionRequest, filePath string) domain.Collection {
	now := time.Now().UTC()
	return domain.Collection{
		ID:           uuid.NewString(),
		ProjectID:    req.ProjectID,
		Name:         strings.TrimSpace(req.Name),
		Path:         filePath,
		IsSelected:   false,
		CreatedAt:   now,
		UpdatedAt:   now,
		TestSuiteID: uuid.NewString(),
	}
}

func (u *Usecase) updateModulePaths(ctx context.Context, collection *domain.Collection) error {
	if collection.TestSuiteID != "" {
		module, err := u.testSuiteRepo.View(ctx, collection.TestSuiteID)
		if err != nil {
			return err
		}
		if module != nil {
			module.Path = filepath.Join(filepath.Dir(collection.Path), "tests")
			module.UpdatedAt = time.Now().UTC()
			if err := u.testSuiteRepo.Update(ctx, module.ID, module); err != nil {
				return err
			}
		}
	}
	return nil
}

func (u *Usecase) deleteModules(ctx context.Context, collection *domain.Collection) error {
	if collection.TestSuiteID != "" {
		if err := u.testSuiteRepo.Delete(ctx, collection.TestSuiteID); err != nil {
			return err
		}
	}
	return nil
}

func (u *Usecase) markCollectionSelected(ctx context.Context, all []domain.Collection, id string) (*domain.Collection, error) {
	var selected *domain.Collection
	for _, c := range all {
		c.IsSelected = false
		if c.ID == id {
			c.IsSelected = true
			selected = &c
		}
		if err := u.CollectionRepo.Update(ctx, c.ID, &c); err != nil {
			return nil, err
		}
	}
	if selected == nil {
		return nil, localerror.InvalidData("Collection not found")
	}
	return selected, nil
}

func (u *Usecase) markProjectSelected(ctx context.Context, projectID string) error {
	if u.projectRepo == nil || strings.TrimSpace(projectID) == "" {
		return nil
	}
	projects, err := u.projectRepo.List(ctx)
	if err != nil {
		return err
	}
	for _, p := range projects {
		p.IsSelected = (p.ID == projectID)
		if err := u.projectRepo.Update(ctx, p.ID, &p); err != nil {
			return err
		}
	}
	return nil
}

// Struct methods for DocsContent

func (d *DocsContent) PrepareCreate() {
	d.Item = setId(d.Item)
	for i := range d.Variable {
		if d.Variable[i].ID == "" {
			d.Variable[i].ID = uuid.NewString()
		}
		if isBaseURLVar(d.Variable[i].Key) {
			d.Variable[i].Category = "BASE_URL"
		}
	}
	d.PrepareVariables()
	d.Item = rearrangeRequest(d.Item, d.Auth)
}

func (d *DocsContent) PrepareVariables() {
	hasSelectedBaseURL := false
	var selectedBaseURL *CollectionVar

	for i := range d.Variable {
		if isBaseURLVar(d.Variable[i].Key) && d.Variable[i].Category == "" {
			d.Variable[i].Category = "BASE_URL"
		}
		if d.Variable[i].Category == "BASE_URL" && d.Variable[i].IsSelected {
			hasSelectedBaseURL = true
			selectedBaseURL = &d.Variable[i]
		}
	}

	if !hasSelectedBaseURL {
		for i := range d.Variable {
			if d.Variable[i].Category == "BASE_URL" {
				d.Variable[i].IsSelected = true
				selectedBaseURL = &d.Variable[i]
				hasSelectedBaseURL = true
				break
			}
		}
		if !hasSelectedBaseURL {
			return
		}
	}

	if selectedBaseURL != nil && strings.TrimSpace(selectedBaseURL.Key) != "" {
		key := strings.TrimSpace(selectedBaseURL.Key)
		newHost := "{{" + strings.TrimSuffix(strings.TrimPrefix(key, "{{"), "}}") + "}}"
		d.Item = updateItemRequestHosts(d.Item, newHost)
	}
}

func (d *DocsContent) ExtractPreScript() string {
	for _, event := range d.Event {
		if strings.EqualFold(event.Listen, "prerequest") {
			return strings.Join(event.Script.Exec, "\n")
		}
	}
	return ""
}

func (d *DocsContent) ExtractPreScriptEvent() EventScript {
	for _, event := range d.Event {
		if strings.EqualFold(event.Listen, "prerequest") {
			return event.Script
		}
	}
	return EventScript{}
}

func (d *DocsContent) SetAuth(req UpdateCollectionAuthRequest) {
	if strings.EqualFold(strings.TrimSpace(req.Type), "none") || strings.TrimSpace(req.Type) == "" {
		d.Auth = nil
	} else {
		bearer := make([]Property, len(req.Bearer))
		copy(bearer, req.Bearer)
		for i := range bearer {
			if bearer[i].Id == "" {
				bearer[i].Id = uuid.NewString()
			}
			if bearer[i].Key == "" {
				bearer[i].Key = "token"
			}
			if bearer[i].Type == "" {
				bearer[i].Type = "string"
			}
		}
		d.Auth = &CollectionAuth{
			Type:   strings.ToLower(strings.TrimSpace(req.Type)),
			Bearer: bearer,
		}
	}
}

func (d *DocsContent) SetPreScript(req UpdatePreScriptRequest) EventScript {
	script := EventScript{Exec: req.Exec, Type: req.Type}
	if script.Type == "" {
		script.Type = "text/javascript"
	}

	var oldScript EventScript
	found := false
	for i := range d.Event {
		if strings.EqualFold(d.Event[i].Listen, "prerequest") {
			oldScript = d.Event[i].Script
			d.Event[i].Script = script
			found = true
			break
		}
	}
	if !found {
		d.Event = append(d.Event, CollectionEvent{Listen: "prerequest", Script: script})
	}
	return oldScript
}

func (d *DocsContent) AddVariable(req CreateVariableRequest) (CollectionVar, error) {
	for _, v := range d.Variable {
		if v.Key == req.Key {
			return CollectionVar{}, localerror.InvalidData("Variable key already exists")
		}
	}

	newVar := CollectionVar{
		ID:    uuid.NewString(),
		Key:   strings.TrimSpace(req.Key),
		Value: req.Value,
		Type:  req.Category,
	}
	if isBaseURLVar(newVar.Key) {
		newVar.Category = "BASE_URL"
	}
	if newVar.Type == "" {
		newVar.Type = "string"
	}

	d.Variable = append(d.Variable, newVar)
	return newVar, nil
}

func (d *DocsContent) UpdateVariable(variableID string, req UpdateVariableRequest) (CollectionVar, CollectionVar, error) {
	var updatedVar *CollectionVar
	for i := range d.Variable {
		if d.Variable[i].ID == variableID {
			updatedVar = &d.Variable[i]
			break
		}
	}
	if updatedVar == nil {
		return CollectionVar{}, CollectionVar{}, localerror.InvalidData("Variable not found")
	}

	for _, variable := range d.Variable {
		if variable.ID != variableID && variable.Key == strings.TrimSpace(req.Key) {
			return CollectionVar{}, CollectionVar{}, localerror.InvalidData("Variable key already exists")
		}
	}

	oldVar := *updatedVar
	updatedVar.Key = strings.TrimSpace(req.Key)
	updatedVar.Value = req.Value
	updatedVar.Type = req.Type
	if updatedVar.Type == "" {
		updatedVar.Type = "string"
	}
	updatedVar.Category = ""
	if isBaseURLVar(updatedVar.Key) {
		updatedVar.Category = "BASE_URL"
	}

	return oldVar, *updatedVar, nil
}

func (d *DocsContent) RemoveVariable(variableID string) (CollectionVar, error) {
	var deleted CollectionVar
	found := false
	filtered := make([]CollectionVar, 0, len(d.Variable))
	for _, variable := range d.Variable {
		if variable.ID == variableID {
			deleted = variable
			found = true
			continue
		}
		filtered = append(filtered, variable)
	}
	if !found {
		return CollectionVar{}, localerror.InvalidData("Variable not found")
	}
	d.Variable = filtered
	return deleted, nil
}

func (d *DocsContent) SelectBaseURL(req SelectBaseURLRequest) (CollectionVar, error) {
	targetIdx := -1
	for i := range d.Variable {
		if req.ID != "" && d.Variable[i].ID == req.ID {
			targetIdx = i
			break
		}
		if req.Key != "" && d.Variable[i].Key == req.Key {
			targetIdx = i
			break
		}
		if req.Value != "" && (d.Variable[i].Value == req.Value || strings.TrimRight(d.Variable[i].Value, "/") == strings.TrimRight(req.Value, "/")) {
			targetIdx = i
			break
		}
	}

	if targetIdx == -1 {
		return CollectionVar{}, localerror.InvalidData("Base URL variable not found")
	}

	if d.Variable[targetIdx].Category == "" && isBaseURLVar(d.Variable[targetIdx].Key) {
		d.Variable[targetIdx].Category = "BASE_URL"
	}
	if d.Variable[targetIdx].Category != "BASE_URL" {
		return CollectionVar{}, localerror.InvalidData("Variable is not a base URL")
	}

	for i := range d.Variable {
		if d.Variable[i].Category == "BASE_URL" {
			d.Variable[i].IsSelected = (i == targetIdx)
		}
	}

	d.PrepareVariables()

	return d.Variable[targetIdx], nil
}

func (d *DocsContent) ToExecutionContext(collectionID string) ExecutionContext {
	d.PrepareVariables()
	selectedBase := ""
	for _, v := range d.Variable {
		if v.Category == "BASE_URL" && v.IsSelected {
			selectedBase = v.Value
			break
		}
	}
	return ExecutionContext{
		CollectionID: collectionID,
		Variables:    d.Variable,
		SelectedBase: selectedBase,
		PreScript:    d.ExtractPreScript(),
		Auth:         d.Auth,
	}
}

func (d *DocsContent) ApplyMutations(mutations map[string]*string) error {
	for _, key := range slices.Sorted(maps.Keys(mutations)) {
		if err := d.applySingleMutation(key, mutations[key]); err != nil {
			return err
		}
	}
	d.PrepareVariables()
	return nil
}

func (d *DocsContent) applySingleMutation(key string, value *string) error {
	trimmed := strings.TrimSpace(key)
	if trimmed == "" {
		return nil
	}
	for _, existing := range d.Variable {
		if existing.Key != trimmed {
			continue
		}
		if value == nil {
			_, err := d.RemoveVariable(existing.ID)
			return err
		}
		_, _, err := d.UpdateVariable(existing.ID, UpdateVariableRequest{
			Key:   existing.Key,
			Value: *value,
			Type:  existing.Type,
		})
		return err
	}
	if value == nil {
		return nil
	}
	_, err := d.AddVariable(CreateVariableRequest{
		Key:   trimmed,
		Value: *value,
	})
	return err
}

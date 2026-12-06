package collection

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/rdhmuhammad/apitester/internal/domain"
	"github.com/rdhmuhammad/apitester/pkg/db"
	"github.com/rdhmuhammad/apitester/pkg/elog"
	"github.com/rdhmuhammad/apitester/pkg/localerror"
	"github.com/rdhmuhammad/apitester/pkg/logger"
	"github.com/rdhmuhammad/apitester/pkg/watcher"
	"go.etcd.io/bbolt"
)

type WatchStatus struct {
	Watching  bool   `json:"watching"`
	ProjectID string `json:"project_id"`
}

type ListChangeEvent struct {
	SelectedChanged bool
}

type ListChangeListener func(ev ListChangeEvent)

type rescanResult struct {
	Changed         bool
	SelectedRemoved bool
}

var (
	listChangeMu sync.RWMutex
	onListChange ListChangeListener
	treeSyncMu   sync.Mutex
)

func SetOnListChange(listener ListChangeListener) {
	listChangeMu.Lock()
	defer listChangeMu.Unlock()
	onListChange = listener
}

func emitListChange(ev ListChangeEvent) {
	listChangeMu.RLock()
	listener := onListChange
	listChangeMu.RUnlock()
	if listener != nil {
		listener(ev)
	}
}

type TreeSync struct {
	logger         logger.Logger
	errHandler     localerror.HandleError
	projectRepo    db.RepositoryInterface[domain.Project]
	collectionRepo db.RepositoryInterface[domain.Collection]
	testSuiteRepo  db.RepositoryInterface[domain.TestSuite]
	reconcileWg    sync.WaitGroup
}

func NewTreeSync(lg logger.Logger, database *bbolt.DB) *TreeSync {
	projectRepo, err := db.NewRepository[domain.Project](database, db.WithBucketName("Project"))
	if err != nil {
		elog.Panicf(elog.EIDGenericError, "failed to initialize project repo for tree sync: %v", err)
	}

	collectionRepo, err := db.NewRepository[domain.Collection](database)
	if err != nil {
		elog.Panicf(elog.EIDGenericError, "failed to initialize collection repo for tree sync: %v", err)
	}

	testSuiteRepo, err := db.NewRepository[domain.TestSuite](database, db.WithBucketName("TestSuite"))
	if err != nil {
		elog.Panicf(elog.EIDGenericError, "failed to initialize test suite repo for tree sync: %v", err)
	}

	return &TreeSync{
		logger:         lg,
		errHandler:     localerror.NewHandlerError(lg),
		projectRepo:    projectRepo,
		collectionRepo: collectionRepo,
		testSuiteRepo:  testSuiteRepo,
	}
}

func (s *TreeSync) Start(ctx context.Context) (WatchStatus, error) {
	project, err := selectedProjectFromRepo(ctx, s.projectRepo)
	if err != nil {
		return WatchStatus{}, s.errHandler.ErrorReturn(err)
	}

	if !isWatchableProject(project) {
		_ = s.Stop(ctx)
		return WatchStatus{Watching: false, ProjectID: ""}, nil
	}

	tw := watcher.DefaultTree(s.logger)
	if tw.IsWatching(project.Path) {
		return WatchStatus{Watching: true, ProjectID: project.ID}, nil
	}

	if err := tw.Start(project.Path, collectionTreeOptions(), s.applyTreeEvent); err != nil {
		return WatchStatus{}, s.errHandler.ErrorReturn(err)
	}

	s.reconcileWg.Add(1)
	go s.reconcileProject(*project)

	return WatchStatus{Watching: true, ProjectID: project.ID}, nil
}

func (s *TreeSync) WaitReconcile() {
	if s != nil {
		s.reconcileWg.Wait()
	}
}

func (s *TreeSync) Stop(_ context.Context) error {
	err := watcher.DefaultTree(s.logger).Stop()
	s.reconcileWg.Wait()
	if err != nil {
		return s.errHandler.ErrorReturn(err)
	}
	return nil
}

func (s *TreeSync) reconcileProject(project domain.Project) {
	defer s.reconcileWg.Done()

	treeSyncMu.Lock()
	defer treeSyncMu.Unlock()

	if !watcher.DefaultTree(s.logger).IsWatching(project.Path) {
		return
	}

	res, err := s.rescanProjectCollections(context.Background(), &project)
	if err != nil {
		_ = s.errHandler.ErrorReturn(err)
		return
	}

	if res.Changed {
		emitListChange(ListChangeEvent{SelectedChanged: res.SelectedRemoved})
	}
}

func (s *TreeSync) applyTreeEvent(ev watcher.TreeEvent) {
	treeSyncMu.Lock()
	defer treeSyncMu.Unlock()

	ctx := context.Background()
	project, err := selectedProjectFromRepo(ctx, s.projectRepo)
	if err != nil {
		_ = s.errHandler.ErrorReturn(err)
		return
	}
	if !isEventInProject(project, ev) {
		return
	}

	switch ev.Op {
	case watcher.OpUpsert:
		s.handleUpsert(ctx, project, ev.Path)
	case watcher.OpRemove:
		s.handleRemove(ctx, project, ev.Path)
	case watcher.OpRename:
		s.handleRename(ctx, project, ev.OldPath, ev.Path)
	case watcher.OpDirChanged:
		s.handleDirChanged(ctx, project)
	}
}

func (s *TreeSync) handleUpsert(ctx context.Context, project *domain.Project, filePath string) {
	existing, err := s.findCollectionByPath(ctx, project.ID, filePath)
	if err != nil {
		_ = s.errHandler.ErrorReturn(err)
		return
	}
	if existing != nil {
		return
	}

	docs, ok := readValidCollectionDocs(filePath)
	if !ok {
		return
	}

	newCol := s.persistDiscoveredCollection(ctx, project.ID, filePath, &docs)
	if newCol == nil {
		return
	}

	emitListChange(ListChangeEvent{SelectedChanged: false})
}

func (s *TreeSync) handleRemove(ctx context.Context, project *domain.Project, filePath string) {
	col, err := s.findCollectionByPath(ctx, project.ID, filePath)
	if err != nil {
		_ = s.errHandler.ErrorReturn(err)
		return
	}
	if col == nil {
		return
	}

	s.deleteCollectionRecord(ctx, col)

	emitListChange(ListChangeEvent{SelectedChanged: col.IsSelected})
}

func (s *TreeSync) handleRename(ctx context.Context, project *domain.Project, oldPath, newPath string) {
	col, err := s.findCollectionByPath(ctx, project.ID, oldPath)
	if err != nil {
		_ = s.errHandler.ErrorReturn(err)
		return
	}

	docs, valid := readValidCollectionDocs(newPath)
	switch {
	case col != nil && valid:
		s.applyCollectionRename(ctx, col, newPath, &docs)
	case col != nil && !valid:
		s.deleteCollectionRecord(ctx, col)
		emitListChange(ListChangeEvent{SelectedChanged: col.IsSelected})
	case col == nil && valid:
		s.handleUpsert(ctx, project, newPath)
	}
}

func (s *TreeSync) applyCollectionRename(ctx context.Context, col *domain.Collection, newPath string, docs *DocsContent) {
	col.Update(docs.CollectionName(newPath), newPath)

	if err := syncTestSuitePath(ctx, s.testSuiteRepo, col); err != nil {
		_ = s.errHandler.ErrorReturn(err)
		return
	}

	if err := s.collectionRepo.Update(ctx, col.ID, col); err != nil {
		_ = s.errHandler.ErrorReturn(err)
		return
	}

	if col.IsSelected {
		watcher.Default(s.logger).Watch(newPath)
	}

	emitListChange(ListChangeEvent{SelectedChanged: col.IsSelected})
}

func (s *TreeSync) handleDirChanged(ctx context.Context, project *domain.Project) {
	res, err := s.rescanProjectCollections(ctx, project)
	if err != nil {
		_ = s.errHandler.ErrorReturn(err)
		return
	}

	if res.Changed {
		emitListChange(ListChangeEvent{SelectedChanged: res.SelectedRemoved})
	}
}

func (s *TreeSync) rescanProjectCollections(ctx context.Context, project *domain.Project) (rescanResult, error) {
	if !isWatchableProject(project) {
		return rescanResult{}, nil
	}

	all, err := s.collectionRepo.List(ctx)
	if err != nil {
		return rescanResult{}, err
	}

	projectCols := filterCollectionsByProject(all, project.ID)
	existingByPath := indexCollectionsByPath(projectCols)
	foundPaths := make(map[string]bool)
	var result rescanResult

	if err := s.walkAndCreateCollections(ctx, project, existingByPath, foundPaths, &result); err != nil {
		return rescanResult{}, err
	}

	s.cleanupMissingCollections(ctx, projectCols, foundPaths, &result)

	return result, nil
}

func (s *TreeSync) walkAndCreateCollections(
	ctx context.Context,
	project *domain.Project,
	existingByPath map[string]domain.Collection,
	foundPaths map[string]bool,
	result *rescanResult,
) error {
	return filepath.WalkDir(project.Path, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.IsDir() {
			if path != project.Path && shouldSkipDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !isCandidateCollectionJSON(path) {
			return nil
		}

		norm := normalizeCollectionPath(path)
		foundPaths[norm] = true
		if _, exists := existingByPath[norm]; exists {
			return nil
		}

		docs, ok := readValidCollectionDocs(path)
		if !ok {
			return nil
		}

		if col := s.persistDiscoveredCollection(ctx, project.ID, path, &docs); col != nil {
			result.Changed = true
		}
		return nil
	})
}

func (s *TreeSync) cleanupMissingCollections(
	ctx context.Context,
	projectCols []domain.Collection,
	foundPaths map[string]bool,
	result *rescanResult,
) {
	for i := range projectCols {
		c := &projectCols[i]
		norm := normalizeCollectionPath(c.Path)
		if foundPaths[norm] || strings.TrimSpace(c.Path) == "" {
			continue
		}
		if _, statErr := os.Stat(c.Path); os.IsNotExist(statErr) {
			if s.deleteCollectionRecord(ctx, c) {
				result.Changed = true
				if c.IsSelected {
					result.SelectedRemoved = true
				}
			}
		}
	}
}

func (s *TreeSync) persistDiscoveredCollection(ctx context.Context, projectID, path string, docs *DocsContent) *domain.Collection {
	docs.PrepareCreate()
	if updatedContent, mErr := json.MarshalIndent(docs, "", "  "); mErr == nil {
		watcher.DefaultTree(s.logger).Ignore(path)
		if wErr := os.WriteFile(path, updatedContent, 0644); wErr != nil {
			_ = s.errHandler.ErrorReturn(wErr)
		}
	}

	newCol := newDiscoveredCollection(projectID, path, docs)
	if cErr := s.collectionRepo.Create(ctx, newCol.ID, &newCol); cErr != nil {
		_ = s.errHandler.ErrorReturn(cErr)
		return nil
	}
	return &newCol
}

func (s *TreeSync) deleteCollectionRecord(ctx context.Context, col *domain.Collection) bool {
	if col.TestSuiteID != "" {
		if dErr := s.testSuiteRepo.Delete(ctx, col.TestSuiteID); dErr != nil {
			_ = s.errHandler.ErrorReturn(dErr)
		}
	}
	if dErr := s.collectionRepo.Delete(ctx, col.ID); dErr != nil {
		_ = s.errHandler.ErrorReturn(dErr)
		return false
	}
	return true
}

func (s *TreeSync) findCollectionByPath(ctx context.Context, projectID, filePath string) (*domain.Collection, error) {
	all, err := s.collectionRepo.List(ctx)
	if err != nil {
		return nil, err
	}
	target := normalizeCollectionPath(filePath)
	for i := range all {
		if all[i].ProjectID == projectID && normalizeCollectionPath(all[i].Path) == target {
			return &all[i], nil
		}
	}
	return nil, nil
}

func newDiscoveredCollection(projectID, filePath string, docs *DocsContent) domain.Collection {
	now := time.Now().UTC()
	return domain.Collection{
		ID:          uuid.NewString(),
		ProjectID:   projectID,
		Name:        docs.CollectionName(filePath),
		Path:        filePath,
		IsSelected:  false,
		CreatedAt:   now,
		UpdatedAt:   now,
		TestSuiteID: uuid.NewString(),
	}
}

func syncTestSuitePath(ctx context.Context, repo db.RepositoryInterface[domain.TestSuite], col *domain.Collection) error {
	if col.TestSuiteID == "" {
		return nil
	}
	module, err := repo.View(ctx, col.TestSuiteID)
	if err != nil || module == nil {
		return err
	}
	module.Path = filepath.Join(filepath.Dir(col.Path), "tests")
	module.UpdatedAt = time.Now().UTC()
	return repo.Update(ctx, module.ID, module)
}

func readValidCollectionDocs(path string) (DocsContent, bool) {
	fileBytes, err := os.ReadFile(path)
	if err != nil {
		return DocsContent{}, false
	}
	content := strings.TrimPrefix(string(fileBytes), "\uFEFF")
	var docs DocsContent
	if err := json.Unmarshal([]byte(content), &docs); err != nil || !docs.IsValidCollection() {
		return DocsContent{}, false
	}
	return docs, true
}

func collectionTreeOptions() watcher.TreeOptions {
	return watcher.TreeOptions{
		SkipDir: shouldSkipDir,
		Match:   isCandidateCollectionJSON,
	}
}

func isCandidateCollectionJSON(path string) bool {
	base := filepath.Base(path)
	return !strings.HasPrefix(base, ".") && strings.EqualFold(filepath.Ext(base), ".json")
}

func selectedProjectFromRepo(ctx context.Context, repo db.RepositoryInterface[domain.Project]) (*domain.Project, error) {
	if repo == nil {
		return nil, nil
	}
	projects, err := repo.List(ctx)
	if err != nil {
		return nil, err
	}
	for i := range projects {
		if projects[i].IsSelected {
			return &projects[i], nil
		}
	}
	return nil, nil
}

func isWatchableProject(project *domain.Project) bool {
	if project == nil || strings.TrimSpace(project.Path) == "" {
		return false
	}
	info, err := os.Stat(project.Path)
	return err == nil && info.IsDir()
}

func isEventInProject(project *domain.Project, ev watcher.TreeEvent) bool {
	if project == nil {
		return false
	}
	return isPathUnderRoot(project.Path, ev.Path) || (ev.OldPath != "" && isPathUnderRoot(project.Path, ev.OldPath))
}

func isPathUnderRoot(root, path string) bool {
	if strings.TrimSpace(root) == "" || strings.TrimSpace(path) == "" {
		return false
	}
	normRoot := normalizeCollectionPath(root)
	normPath := normalizeCollectionPath(path)
	return normPath == normRoot || strings.HasPrefix(normPath, normRoot+string(filepath.Separator))
}

func indexCollectionsByPath(cols []domain.Collection) map[string]domain.Collection {
	indexed := make(map[string]domain.Collection, len(cols))
	for _, c := range cols {
		indexed[normalizeCollectionPath(c.Path)] = c
	}
	return indexed
}

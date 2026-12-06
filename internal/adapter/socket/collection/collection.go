package collection

import (
	service "github.com/rdhmuhammad/apitester/internal/service/collection"
	"github.com/rdhmuhammad/apitester/pkg/cio"
	"github.com/rdhmuhammad/apitester/pkg/logger"
	"github.com/zishang520/socket.io/servers/socket/v3"
	"go.etcd.io/bbolt"
)

type Usecase interface {
	SetOnRefresh(listener service.RefreshListener)
}

type CollectionSocket struct {
	usecase Usecase
	logger  logger.Logger
	space   *cio.NS
}

func NewCollectionSocket(lg logger.Logger, dbBolt *bbolt.DB) *CollectionSocket {
	uc := service.NewUsecase(lg, dbBolt)
	s := &CollectionSocket{
		usecase: uc,
		logger:  lg,
	}
	uc.SetOnRefresh(s.NotifyRefresh)
	service.SetOnListChange(s.NotifyListChange)
	return s
}

const EventCollectionRefresh = "collection:refresh"

func (s *CollectionSocket) emitRefresh(payload map[string]any) {
	if s.space == nil {
		return
	}
	if err := s.space.Emit(EventCollectionRefresh, payload); err != nil && s.logger != nil {
		s.logger.Error(err)
	}
}

func (s *CollectionSocket) NotifyRefresh(refresh bool) {
	s.emitRefresh(map[string]any{"refresh": refresh})
}

func (s *CollectionSocket) NotifyListChange(ev service.ListChangeEvent) {
	s.emitRefresh(map[string]any{
		"refresh":          true,
		"scope":            "list",
		"selected_changed": ev.SelectedChanged,
	})
}

func (s *CollectionSocket) HandleRefresh(_ *cio.NS, _ *socket.Socket, _ cio.MessagePayload) {
	s.NotifyRefresh(true)
}

func (s *CollectionSocket) OnSpace(ns cio.NSInitiate) {
	s.space = ns("collection", nil).
		Event(EventCollectionRefresh, &CollectionRefreshPayload{}, s.HandleRefresh)
	s.space.Build()
}

type CollectionRefreshPayload struct {
	Refresh         bool   `json:"refresh"`
	Scope           string `json:"scope,omitempty"`
	SelectedChanged bool   `json:"selected_changed,omitempty"`
}

func (p *CollectionRefreshPayload) From(msg ...any) {
	if len(msg) > 0 {
		if m, ok := msg[0].(map[string]any); ok {
			if r, ok := m["refresh"].(bool); ok {
				p.Refresh = r
			}
			if s, ok := m["scope"].(string); ok {
				p.Scope = s
			}
			if sc, ok := m["selected_changed"].(bool); ok {
				p.SelectedChanged = sc
			}
		}
	}
}

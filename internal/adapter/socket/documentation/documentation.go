package docsocket

import (
	"context"
	"strings"
	"time"

	service "github.com/rdhmuhammad/apitester/internal/service/documentation"
	"github.com/rdhmuhammad/apitester/pkg/cio"
	"github.com/rdhmuhammad/apitester/pkg/localerror"
	"github.com/rdhmuhammad/apitester/pkg/logger"
	"github.com/zishang520/socket.io/servers/socket/v3"
	"go.etcd.io/bbolt"
)

type Usecase interface {
	SetOnRefresh(listener service.RefreshListener)
	EditContent(ctx context.Context, req service.EditDocumentContentRequest) (service.DocumentResponse, error)
}

type DocumentationSocket struct {
	usecase Usecase
	logger  logger.Logger
	space   *cio.NS
}

func NewDocumentationSocket(lg logger.Logger, dbBolt *bbolt.DB) *DocumentationSocket {
	uc := service.NewUsecase(lg, dbBolt)
	s := &DocumentationSocket{
		usecase: uc,
		logger:  lg,
	}
	uc.SetOnRefresh(s.NotifyRefresh)
	return s
}

func (s *DocumentationSocket) NotifyRefresh(refresh bool) {
	if s.space != nil {
		if err := s.space.Emit(EventDocumentRefresh, refresh); err != nil && s.logger != nil {
			s.logger.Error(err)
		}
	}
}

func (s *DocumentationSocket) HandleRefresh(_ *cio.NS, _ *socket.Socket, _ cio.MessagePayload) {
	s.NotifyRefresh(true)
}

func (s *DocumentationSocket) EditContent(_ *cio.NS, client *socket.Socket, message cio.MessagePayload) {
	payload, ok := message.(*DocumentContentEditPayload)
	if !ok {
		return
	}
	if payload.decodeErr != nil {
		s.emitError(client, EventDocumentContentEdit, payload.decodeErr.Error())
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	docID := strings.TrimSpace(payload.ID)
	if docID == "" {
		docID = strings.TrimSpace(client.Handshake().Query.Query().Get("id"))
	}
	if docID == "" {
		s.emitError(client, EventDocumentContentEdit, "Document id is required")
		return
	}

	req := payload.EditDocumentContentRequest
	req.ID = docID
	res, err := s.usecase.EditContent(ctx, req)
	if err != nil {
		if !localerror.IsInvalidData(err) && s.logger != nil {
			s.logger.Error(err)
		}
		s.emitError(client, EventDocumentContentEdit, err.Error())
		return
	}

	if err := client.Emit(EventDocumentSuccess, map[string]any{
		"operation": EventDocumentContentEdit,
		"document":  res,
	}); err != nil && s.logger != nil {
		s.logger.Error(err)
	}
}

func (s *DocumentationSocket) emitError(client *socket.Socket, operation, message string) {
	if err := client.Emit(EventDocumentError, map[string]string{
		"operation": operation,
		"message":   message,
	}); err != nil && s.logger != nil {
		s.logger.Error(err)
	}
}

func (s *DocumentationSocket) OnSpace(ns cio.NSInitiate) {
	s.space = ns("documentation", nil).
		Event(EventDocumentContentEdit, &DocumentContentEditPayload{}, s.EditContent).
		Event(EventDocumentRefresh, &DocumentRefreshPayload{}, s.HandleRefresh)
	s.space.Build()
}

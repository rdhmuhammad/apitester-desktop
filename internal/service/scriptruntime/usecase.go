package scriptruntime

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/rdhmuhammad/apitester/pkg/localerror"
	"github.com/rdhmuhammad/apitester/pkg/logger"
)

type Usecase struct {
	errHandler localerror.HandleError
	engine     *wasmEngine
}

func NewUsecase(lg logger.Logger) *Usecase {
	return newUsecaseWithConfig(lg, defaultScriptTimeout, defaultMaxMemoryPages)
}

func newUsecaseWithConfig(lg logger.Logger, timeout time.Duration, maxPages uint32) *Usecase {
	return &Usecase{
		errHandler: localerror.NewHandlerError(lg),
		engine:     newWasmEngine(timeout, maxPages),
	}
}

func (u *Usecase) Warmup(ctx context.Context) error {
	if _, err := u.engine.compile(ctx); err != nil {
		return u.errHandler.ErrorReturn(err)
	}
	return nil
}

func (u *Usecase) Close(ctx context.Context) error {
	if err := u.engine.close(ctx); err != nil {
		return u.errHandler.ErrorReturn(err)
	}
	return nil
}

func (u *Usecase) RunPreRequest(ctx context.Context, in PreRequestInput) (PreRequestOutput, error) {
	if strings.TrimSpace(in.Script) == "" {
		return guestOutput{OK: true}.ToPreOutput(in.Request), nil
	}

	payload, err := marshalPreInput(in)
	if err != nil {
		return PreRequestOutput{}, u.errHandler.ErrorReturn(err)
	}

	out, err := u.engine.execute(ctx, payload, "Pre-request script timed out (5s)")
	if err != nil {
		return PreRequestOutput{}, u.errHandler.ErrorReturn(err)
	}

	return out.ToPreOutput(in.Request), nil
}

func (u *Usecase) RunPostRequest(ctx context.Context, in PostRequestInput) (PostRequestOutput, error) {
	if strings.TrimSpace(in.Script) == "" {
		return guestOutput{OK: true}.ToPostOutput(), nil
	}

	payload, err := marshalPostInput(in)
	if err != nil {
		return PostRequestOutput{}, u.errHandler.ErrorReturn(err)
	}

	out, err := u.engine.execute(ctx, payload, "Script timed out (5s)")
	if err != nil {
		return PostRequestOutput{}, u.errHandler.ErrorReturn(err)
	}

	return out.ToPostOutput(), nil
}

func marshalPreInput(in PreRequestInput) ([]byte, error) {
	var envelope guestInput
	envelope.SetPreRequest(in)
	return json.Marshal(envelope)
}

func marshalPostInput(in PostRequestInput) ([]byte, error) {
	var envelope guestInput
	envelope.SetPostRequest(in)
	return json.Marshal(envelope)
}

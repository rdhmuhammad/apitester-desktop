package requestruntime

import (
	"context"
	"strings"

	"github.com/rdhmuhammad/apitester/internal/service/collection"
	"github.com/rdhmuhammad/apitester/internal/service/restrequest"
	"github.com/rdhmuhammad/apitester/internal/service/scriptruntime"
	"github.com/rdhmuhammad/apitester/pkg/localerror"
	"github.com/rdhmuhammad/apitester/pkg/logger"
)

type Usecase struct {
	errHandler localerror.HandleError
	collection CollectionPort
	scripts    ScriptPort
	schemas    SchemaStore
}

func NewUsecase(lg logger.Logger, col CollectionPort, scripts ScriptPort, opts ...Option) *Usecase {
	u := &Usecase{
		errHandler: localerror.NewHandlerError(lg),
		collection: col,
		scripts:    scripts,
	}
	for _, opt := range opts {
		opt(u)
	}
	return u
}

func (u *Usecase) Execute(ctx context.Context, in ExecuteRequest) (ExecuteResponse, error) {
	execCtx, err := u.collection.LoadExecutionContext(ctx, in.CollectionID)
	if err != nil {
		return ExecuteResponse{}, err
	}

	vars := buildVarsMap(execCtx.Variables, execCtx.SelectedBase)
	resolveMockTokens(in.Request, vars)

	res := newExecuteResponse()
	state, done, err := u.runPreScriptPhase(ctx, in, execCtx, vars, &res)
	if err != nil {
		return ExecuteResponse{}, u.errHandler.ErrorReturn(err)
	}
	if done {
		return res, nil
	}

	applyHTTPResult(&res, executeHTTP(ctx, state.config))
	if !res.Canceled && res.Response != nil && strings.TrimSpace(in.Request.Script) != "" {
		if err := u.runPostScriptPhase(ctx, execCtx.CollectionID, postCallPayload{req: in.Request, executed: state.executedReq, vars: vars}, &res); err != nil {
			return ExecuteResponse{}, u.errHandler.ErrorReturn(err)
		}
	}

	return res, nil
}

type postCallPayload struct {
	req      restrequest.RequestResponse
	executed restrequest.RequestResponse
	vars     map[string]string
}

func (u *Usecase) runPreScriptPhase(
	ctx context.Context,
	in ExecuteRequest,
	execCtx collection.ExecutionContext,
	vars map[string]string,
	res *ExecuteResponse,
) (executionState, bool, error) {
	state := prepareInitialState(in, execCtx, vars)
	combinedPre := combineScripts(execCtx.PreScript, in.Request.PreScript)
	if combinedPre == "" {
		state.config = buildPreparedConfig(state.config.BaseURL, state.baseEndpoint, state.executedReq, vars, "", state.config.InsecureSkipVerify)
		return state, false, nil
	}

	preOut, err := u.scripts.RunPreRequest(ctx, buildPreInput(combinedPre, state, vars))
	if err != nil {
		return state, false, err
	}

	res.AppendPreOutcome(preOut)
	if err := u.persistMutations(ctx, execCtx.CollectionID, vars, preOut.Mutations); err != nil {
		return state, false, err
	}
	if !preOut.OK {
		res.SetPreError(preOut.Error)
		return state, true, nil
	}

	baseURL := resolveUpdatedBaseURL(state.config.BaseURL, preOut.Mutations)
	state.executedReq = preOut.Request
	state.config = buildPreparedConfig(baseURL, state.baseEndpoint, preOut.Request, vars, state.initialURL, state.config.InsecureSkipVerify)
	return state, preOut.SkipRequest, nil
}

func (u *Usecase) runPostScriptPhase(
	ctx context.Context,
	collectionID string,
	payload postCallPayload,
	res *ExecuteResponse,
) error {
	postOut, err := u.scripts.RunPostRequest(ctx, scriptruntime.PostRequestInput{
		Script:    payload.req.Script,
		Response:  *res.Response,
		Request:   &payload.executed,
		Variables: payload.vars,
	})
	if err != nil {
		return err
	}

	res.AppendPostOutcome(postOut)
	if err := u.persistMutations(ctx, collectionID, payload.vars, postOut.Mutations); err != nil {
		return err
	}
	if !postOut.OK {
		res.SetPostError(postOut.Error)
	}
	return nil
}

func (u *Usecase) persistMutations(
	ctx context.Context,
	collectionID string,
	vars map[string]string,
	mutations map[string]*string,
) error {
	applyRuntimeVarsToMap(vars, mutations)
	if len(mutations) == 0 {
		return nil
	}
	return u.collection.ApplyVariableMutations(ctx, collectionID, mutations)
}

func applyHTTPResult(dst *ExecuteResponse, httpRes ExecuteResponse) {
	dst.Response = httpRes.Response
	dst.Canceled = httpRes.Canceled
	if httpRes.Error != "" {
		dst.Error = httpRes.Error
	}
}

func combineScripts(collectionPre, requestPre string) string {
	c := strings.TrimSpace(collectionPre)
	r := strings.TrimSpace(requestPre)
	switch {
	case c != "" && r != "":
		return c + "\n" + r
	case c != "":
		return c
	default:
		return r
	}
}

func buildPreInput(script string, state executionState, vars map[string]string) scriptruntime.PreRequestInput {
	reqCopy := state.executedReq
	reqCopy.URL.Raw = state.initialURL
	return scriptruntime.PreRequestInput{
		Script:    script,
		Request:   reqCopy,
		Variables: vars,
	}
}

func resolveUpdatedBaseURL(current string, mutations map[string]*string) string {
	if ptr, ok := mutations["BASE_URL"]; ok && ptr != nil && *ptr != "" {
		return *ptr
	}
	return current
}

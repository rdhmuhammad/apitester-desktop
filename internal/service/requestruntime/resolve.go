package requestruntime

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/rdhmuhammad/apitester/internal/service/collection"
)

// ResolveRequest resolves a request exactly as Execute would prepare it
// (variables, mock tokens, base URL, path variables, query params, inherited
// auth, headers, body) without running scripts or sending anything.
// Resolution problems are isolated in ResolvedRequest.Error.
func (u *Usecase) ResolveRequest(ctx context.Context, in ExecuteRequest) (ResolvedRequest, error) {
	execCtx, err := u.collection.LoadExecutionContext(ctx, in.CollectionID)
	if err != nil {
		return ResolvedRequest{}, err
	}
	vars := buildVarsMap(execCtx.Variables, execCtx.SelectedBase)
	resolveMockTokens(in.Request, vars)
	state := prepareInitialState(in, execCtx, vars)
	return resolvePrepared(state.config, in.Request.Body, vars), nil
}

func resolvePrepared(cfg preparedConfig, body *collection.RequestBody, vars map[string]string) ResolvedRequest {
	out := ResolvedRequest{
		Method:             cfg.Method,
		ContentType:        cfg.ContentType,
		Body:               cfg.RawBody,
		InsecureSkipVerify: cfg.InsecureSkipVerify,
		Headers:            make([]collection.Header, 0, len(cfg.Headers)),
	}
	for _, h := range cfg.Headers {
		if !h.Disabled && strings.TrimSpace(h.Key) != "" {
			out.Headers = append(out.Headers, collection.Header{Key: h.Key, Value: h.Value})
		}
	}
	if msg := validatePreparedHeaders(cfg); msg != "" {
		out.Error = msg
		return out
	}
	target, err := buildTargetURL(cfg)
	if err != nil {
		out.Error = err.Error()
		return out
	}
	out.URL = target
	if body != nil && !body.Disabled && strings.EqualFold(strings.TrimSpace(body.Mode), "graphql") {
		wsURL, err := graphQLSubscriptionURL(cfg.BaseURL, target, body.GraphQL, vars)
		if err != nil {
			out.Error = err.Error()
			return out
		}
		out.WebSocketURL = wsURL
	}
	return out
}

// graphQLSubscriptionURL returns the WebSocket URL for a GraphQL
// subscription: body.graphql.subscriptionUrl when set (absolute, or relative
// to the base URL), otherwise the request URL. http becomes ws and https
// becomes wss; ws and wss are kept.
func graphQLSubscriptionURL(baseURL, targetURL string, graphql any, vars map[string]string) (string, error) {
	raw := ""
	if m, ok := graphql.(map[string]any); ok {
		if s, ok := m["subscriptionUrl"].(string); ok {
			raw = strings.TrimSpace(resolveVars(s, vars))
		}
	}
	candidate := targetURL
	if raw != "" {
		switch {
		case strings.Contains(raw, "://"):
			candidate = raw // absolute: the scheme is checked below
		case baseURL != "":
			candidate = strings.TrimRight(baseURL, "/") + "/" + strings.TrimLeft(raw, "/")
		default:
			return "", fmt.Errorf("invalid subscription URL %q: use an absolute ws(s):// or http(s):// URL, or select a base URL", raw)
		}
	}
	parsed, err := url.Parse(candidate)
	if err != nil || parsed.Host == "" {
		return "", fmt.Errorf("invalid subscription URL %q", candidate)
	}
	switch strings.ToLower(parsed.Scheme) {
	case "http":
		parsed.Scheme = "ws"
	case "https":
		parsed.Scheme = "wss"
	case "ws", "wss":
		parsed.Scheme = strings.ToLower(parsed.Scheme)
	default:
		return "", fmt.Errorf("invalid subscription URL %q: unsupported scheme %q", candidate, parsed.Scheme)
	}
	return parsed.String(), nil
}

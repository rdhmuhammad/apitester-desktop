package requestruntime

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/rdhmuhammad/apitester/internal/mockdata"
	"github.com/rdhmuhammad/apitester/internal/service/collection"
	"github.com/rdhmuhammad/apitester/internal/service/restrequest"
)

var (
	templateVarRegex = regexp.MustCompile(`\{\{([^{}]+)\}\}`)
	mockVarRegex     = regexp.MustCompile(`\{\{(mock\.[^{}]+)\}\}`)
	percent25Regex   = regexp.MustCompile(`%25(?i:[0-9a-f]{2})`)
	wordParamRegex   = regexp.MustCompile(`^\w+$`)
)

func buildVarsMap(vars []collection.CollectionVar, selectedBase string) map[string]string {
	out := make(map[string]string, len(vars)+1)
	for _, v := range vars {
		out[v.Key] = v.Value
	}
	for _, v := range vars {
		if v.IsSelected && v.Category == "BASE_URL" {
			out["BASE_URL"] = v.Value
			out[v.Key] = v.Value
			return out
		}
	}
	if selectedBase != "" {
		out["BASE_URL"] = selectedBase
	}
	return out
}

func resolveMockTokens(req restrequest.RequestResponse, vars map[string]string) {
	raw, err := json.Marshal(req)
	if err != nil {
		return
	}
	seen := make(map[string]bool)
	for _, m := range mockVarRegex.FindAllSubmatch(raw, -1) {
		key := string(m[1])
		if seen[key] {
			continue
		}
		seen[key] = true
		val := mockdata.GenerateMockData(key)
		vars[key] = fmt.Sprintf("%v", val)
	}
}

func resolveVars(input string, vars map[string]string) string {
	if input == "" || !strings.Contains(input, "{{") {
		return input
	}
	return templateVarRegex.ReplaceAllStringFunc(input, func(match string) string {
		inner := match[2 : len(match)-2]
		trimmed := strings.TrimSpace(inner)
		if val, ok := vars[trimmed]; ok {
			return val
		}
		return match
	})
}

func resolvePathVariables(endpoint string, pathVars []collection.PathVariable, vars map[string]string) string {
	basePart := strings.SplitN(endpoint, "?", 2)[0]
	if !strings.Contains(basePart, ":") || len(pathVars) == 0 {
		return basePart
	}

	hashSplit := strings.SplitN(basePart, "#", 2)
	segments := strings.Split(hashSplit[0], "/")
	for i, seg := range segments {
		if len(seg) <= 1 || seg[0] != ':' {
			continue
		}
		key := seg[1:]
		if !wordParamRegex.MatchString(key) {
			continue
		}
		for _, pv := range pathVars {
			if pv.Key == key {
				resolved := resolveVars(pv.Value, vars)
				if resolved != "" {
					segments[i] = url.PathEscape(resolved)
				}
				break
			}
		}
	}
	out := strings.Join(segments, "/")
	if len(hashSplit) == 2 {
		out += "#" + hashSplit[1]
	}
	return out
}

func joinBaseAndEndpoint(baseURL, endpoint string) string {
	if baseURL == "" {
		return endpoint
	}
	if endpoint == "" {
		return baseURL
	}
	if strings.HasPrefix(endpoint, "http://") || strings.HasPrefix(endpoint, "https://") {
		return endpoint
	}
	return strings.TrimRight(baseURL, "/") + "/" + strings.TrimLeft(endpoint, "/")
}

func hydrateInheritedAuth(req *restrequest.RequestResponse, colAuth *collection.CollectionAuth) {
	if req.Auth == nil || colAuth == nil {
		return
	}
	if !strings.EqualFold(strings.TrimSpace(req.Auth.AuthSource), "inherit") {
		return
	}
	if req.Auth.Type != "" && len(req.Auth.Bearer) > 0 {
		return
	}
	req.Auth.Type = colAuth.Type
	req.Auth.Bearer = slices.Clone(colAuth.Bearer)
}

func applyRuntimeVarsToMap(vars map[string]string, mutations map[string]*string) {
	for k, v := range mutations {
		if v == nil {
			delete(vars, k)
		} else {
			vars[k] = *v
		}
	}
}

func prepareInitialState(in ExecuteRequest, execCtx collection.ExecutionContext, vars map[string]string) executionState {
	req := in.Request
	hydrateInheritedAuth(&req, execCtx.Auth)

	insecure := true
	if in.InsecureSkipVerify != nil {
		insecure = *in.InsecureSkipVerify
	}

	selectedBase := execCtx.SelectedBase
	if selectedBase == "" {
		selectedBase = vars["BASE_URL"]
	}

	initialURL := joinBaseAndEndpoint(selectedBase, req.URL.Raw)
	cfg := buildPreparedConfig(selectedBase, req.URL.Raw, req, vars, "", insecure)
	return executionState{
		config:       cfg,
		executedReq:  req,
		baseEndpoint: req.URL.Raw,
		initialURL:   initialURL,
	}
}

func buildPreparedConfig(baseURL, baseEndpoint string, req restrequest.RequestResponse, vars map[string]string, initialURL string, insecure bool) preparedConfig {
	method := strings.ToUpper(strings.TrimSpace(req.Method))
	if method == "" {
		method = "GET"
	}

	rawHeaders := normalizeHeaders(req.Headers, vars)
	extraAuthQuery := applyAuth(&rawHeaders, req.Auth, vars)

	contentType := detectContentType(rawHeaders, req.Body)
	filteredHeaders := make([]collection.Header, 0, len(rawHeaders))
	for _, h := range rawHeaders {
		if !h.Disabled && !strings.EqualFold(h.Key, "content-type") {
			filteredHeaders = append(filteredHeaders, h)
		}
	}

	queryParams := normalizeQueryParams(req, extraAuthQuery, vars)
	resolvedBase, resolvedEndpoint := resolveRequestURL(baseURL, baseEndpoint, req, vars, initialURL)

	cfg := preparedConfig{
		BaseURL:            resolvedBase,
		Endpoint:           resolvedEndpoint,
		Method:             method,
		Headers:            filteredHeaders,
		QueryParams:        queryParams,
		ContentType:        resolveVars(contentType, vars),
		InsecureSkipVerify: insecure,
	}
	applyBodyToConfig(&cfg, req.Body, vars)
	return cfg
}

func normalizeHeaders(headers []collection.Header, vars map[string]string) []collection.Header {
	out := make([]collection.Header, 0, len(headers))
	for _, h := range headers {
		out = append(out, collection.Header{
			Id:          h.Id,
			Key:         resolveVars(h.Key, vars),
			Value:       resolveVars(h.Value, vars),
			Description: h.Description,
			Disabled:    h.Disabled,
		})
	}
	return out
}

func upsertHeader(headers *[]collection.Header, key, value string) {
	for i := range *headers {
		if !(*headers)[i].Disabled && strings.EqualFold((*headers)[i].Key, key) {
			(*headers)[i].Value = value
			return
		}
	}
	*headers = append(*headers, collection.Header{Key: key, Value: value})
}

func findPropValue(props []collection.Property, key string, vars map[string]string) string {
	for _, p := range props {
		if p.Key == key {
			return resolveVars(p.Value, vars)
		}
	}
	return ""
}

func applyAuth(headers *[]collection.Header, auth *collection.ReqAuth, vars map[string]string) []collection.Property {
	if auth == nil || auth.Disabled || auth.AuthSource == "none" || auth.Type == "" || auth.Type == "noauth" {
		return nil
	}

	switch strings.ToLower(auth.Type) {
	case "bearer":
		token := findPropValue(auth.Bearer, "token", vars)
		if token == "" && len(auth.Bearer) > 0 {
			token = resolveVars(auth.Bearer[0].Value, vars)
		}
		if token != "" {
			if len(token) >= 7 && strings.EqualFold(token[:7], "bearer ") {
				upsertHeader(headers, "Authorization", token)
			} else {
				upsertHeader(headers, "Authorization", "Bearer "+token)
			}
		}
	case "basic":
		user := findPropValue(auth.Basic, "username", vars)
		pass := findPropValue(auth.Basic, "password", vars)
		if user != "" || pass != "" {
			encoded := base64.StdEncoding.EncodeToString([]byte(user + ":" + pass))
			upsertHeader(headers, "Authorization", "Basic "+encoded)
		}
	case "apikey":
		k := findPropValue(auth.APIKey, "key", vars)
		v := findPropValue(auth.APIKey, "value", vars)
		where := findPropValue(auth.APIKey, "in", vars)
		if k != "" {
			if strings.EqualFold(where, "query") {
				return []collection.Property{{Key: k, Value: v}}
			}
			upsertHeader(headers, k, v)
		}
	}
	return nil
}

func detectContentType(headers []collection.Header, body *collection.RequestBody) string {
	for _, h := range headers {
		if strings.EqualFold(h.Key, "content-type") {
			if h.Disabled {
				return ""
			}
			return h.Value
		}
	}
	if body != nil && !body.Disabled {
		switch strings.ToLower(body.Mode) {
		case "formdata":
			return "multipart/form-data"
		case "urlencoded":
			return "application/x-www-form-urlencoded"
		case "graphql":
			return "application/json"
		}
	}
	return ""
}

func normalizeQueryParams(req restrequest.RequestResponse, extra []collection.Property, vars map[string]string) []collection.Property {
	src := req.URL.Query
	if len(src) == 0 {
		src = req.Query
	}
	out := make([]collection.Property, 0, len(src)+len(extra))
	for _, q := range src {
		if q.Disabled {
			continue
		}
		out = append(out, collection.Property{
			Id:    q.Id,
			Key:   resolveVars(q.Key, vars),
			Value: resolveVars(q.Value, vars),
		})
	}
	return append(out, extra...)
}

func resolveRequestURL(baseURL, baseEndpoint string, req restrequest.RequestResponse, vars map[string]string, initialURL string) (string, string) {
	resolvedBase := resolveVars(baseURL, vars)
	pathVars := req.URL.Variable
	rawURL := req.URL.Raw

	if initialURL == "" || rawURL == "" || rawURL == initialURL {
		resolvedEndpoint := resolvePathVariables(resolveVars(baseEndpoint, vars), pathVars, vars)
		return resolvedBase, resolvedEndpoint
	}

	resolvedRaw := resolveVars(rawURL, vars)
	if strings.HasPrefix(strings.ToLower(resolvedRaw), "http://") || strings.HasPrefix(strings.ToLower(resolvedRaw), "https://") {
		if parsed, err := url.Parse(resolvedRaw); err == nil && parsed.Host != "" {
			origin := parsed.Scheme + "://" + parsed.Host
			endpoint := resolvePathVariables(parsed.Path, pathVars, vars)
			if parsed.RawQuery != "" {
				endpoint += "?" + parsed.RawQuery
			}
			if parsed.Fragment != "" {
				endpoint += "#" + parsed.Fragment
			}
			return origin, endpoint
		}
	}
	return resolvedBase, resolvePathVariables(strings.SplitN(resolvedRaw, "?", 2)[0], pathVars, vars)
}

func applyBodyToConfig(cfg *preparedConfig, body *collection.RequestBody, vars map[string]string) {
	if body == nil || body.Disabled {
		return
	}
	mode := strings.ToLower(strings.TrimSpace(body.Mode))
	if mode == "" {
		mode = "raw"
	}
	cfg.BodyMode = mode

	switch mode {
	case "urlencoded":
		vals := url.Values{}
		for _, item := range body.URLEncoded {
			if !item.Disabled && item.Key != "" {
				vals.Add(resolveVars(item.Key, vars), resolveVars(item.Value, vars))
			}
		}
		cfg.RawBody = vals.Encode()
		if cfg.ContentType == "" {
			cfg.ContentType = "application/x-www-form-urlencoded"
		}
	case "graphql":
		cfg.RawBody = graphQLPayload(body.GraphQL, vars)
		if cfg.ContentType == "" {
			cfg.ContentType = "application/json"
		}
	case "formdata":
		items := make([]collection.Property, 0, len(body.FormData))
		for _, item := range body.FormData {
			items = append(items, collection.Property{
				Id:       item.Id,
				Key:      resolveVars(item.Key, vars),
				Value:    resolveVars(item.Value, vars),
				Type:     item.Type,
				Src:      resolveVars(item.Src, vars),
				Disabled: item.Disabled,
			})
		}
		cfg.FormData = items
	case "file":
		if fileMap, ok := body.File.(map[string]any); ok {
			if src, ok := fileMap["src"].(string); ok {
				cfg.FileSrc = resolveVars(src, vars)
			}
		}
	default:
		cfg.RawBody = resolveVars(body.Raw, vars)
	}
}

// graphQLPayload builds the GraphQL-over-HTTP JSON body from Postman's
// body.graphql {query, variables[, operationName]}. variables is a JSON string
// with {{vars}} resolved first. Empty variables are sent as {} (as Postman
// does), because servers such as Apollo reject a string there. Variables that
// are still invalid JSON after resolution are sent as the string, so the
// server's error explains the problem.
func graphQLPayload(raw any, vars map[string]string) string {
	gqlMap, _ := raw.(map[string]any)
	query := ""
	var variables any = map[string]any{}
	payload := map[string]any{}
	if gqlMap != nil {
		if q, ok := gqlMap["query"].(string); ok {
			query = resolveVars(q, vars)
		}
		switch rawVars := gqlMap["variables"].(type) {
		case string:
			resolvedV := strings.TrimSpace(resolveVars(rawVars, vars))
			if resolvedV != "" {
				var parsed any
				if json.Unmarshal([]byte(resolvedV), &parsed) == nil {
					variables = parsed
				} else {
					variables = resolvedV
				}
			}
		case nil:
		default:
			// An object set by a script (pm.request.body.update) or an imported
			// collection: resolve {{vars}} in its string values.
			variables = resolveVarsDeep(rawVars, vars)
		}
		if op, ok := gqlMap["operationName"].(string); ok && strings.TrimSpace(op) != "" {
			payload["operationName"] = resolveVars(strings.TrimSpace(op), vars)
		}
	}
	payload["query"] = query
	payload["variables"] = variables
	b, _ := json.Marshal(payload)
	return string(b)
}

// resolveVarsDeep resolves {{vars}} in every string of a decoded JSON value
// (keys stay as they are) and returns a copy.
func resolveVarsDeep(value any, vars map[string]string) any {
	switch v := value.(type) {
	case string:
		return resolveVars(v, vars)
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, item := range v {
			out[key] = resolveVarsDeep(item, vars)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = resolveVarsDeep(item, vars)
		}
		return out
	default:
		return value
	}
}

func buildQueryString(params []collection.Property) string {
	if len(params) == 0 {
		return ""
	}
	// Encode pair by pair instead of url.Values.Encode, which sorts by key: the wire order must
	// match the Params table, since some APIs sign or interpret the query in order.
	pairs := make([]string, 0, len(params))
	for _, p := range params {
		if !p.Disabled {
			pairs = append(pairs, url.QueryEscape(p.Key)+"="+url.QueryEscape(p.Value))
		}
	}
	encoded := strings.Join(pairs, "&")
	return percent25Regex.ReplaceAllStringFunc(encoded, func(m string) string {
		return "%" + m[3:]
	})
}

func buildTargetURL(cfg preparedConfig) (string, error) {
	pathPart := strings.SplitN(strings.SplitN(cfg.Endpoint, "?", 2)[0], "#", 2)[0]
	qs := buildQueryString(cfg.QueryParams)

	var combined string
	switch {
	case strings.HasPrefix(strings.ToLower(pathPart), "http://") || strings.HasPrefix(strings.ToLower(pathPart), "https://"):
		combined = pathPart
	case cfg.BaseURL != "":
		if pathPart != "" {
			combined = strings.TrimRight(cfg.BaseURL, "/") + "/" + strings.TrimLeft(pathPart, "/")
		} else {
			combined = cfg.BaseURL
		}
	default:
		combined = pathPart
	}

	if qs != "" {
		if strings.Contains(combined, "?") {
			combined += "&" + qs
		} else {
			combined += "?" + qs
		}
	}

	parsed, err := url.Parse(combined)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", fmt.Errorf("invalid target URL %q", combined)
	}
	return combined, nil
}

func buildRawRequest(cfg preparedConfig, targetURL string) string {
	var headerLines []string
	if cfg.ContentType != "" {
		headerLines = append(headerLines, "Content-Type: "+cfg.ContentType)
	}
	hostValue := ""
	for _, h := range cfg.Headers {
		if h.Disabled {
			continue
		}
		if strings.EqualFold(h.Key, "host") {
			hostValue = h.Value
			continue
		}
		if h.Value != "" || strings.EqualFold(h.Key, "user-agent") {
			headerLines = append(headerLines, h.Key+": "+h.Value)
		}
	}
	if hostValue == "" {
		if parsed, err := url.Parse(targetURL); err == nil {
			hostValue = parsed.Host
		}
	}

	bodyStr := cfg.RawBody
	if strings.Contains(strings.ToLower(cfg.ContentType), "multipart/form-data") && len(cfg.FormData) > 0 {
		var parts []string
		for _, f := range cfg.FormData {
			if f.Disabled || f.Key == "" {
				continue
			}
			val := f.Value
			if f.Type == "file" {
				if f.Src != "" {
					val = f.Src
				} else if val == "" {
					val = "[File]"
				}
			}
			parts = append(parts, f.Key+": "+val)
		}
		bodyStr = strings.Join(parts, "\n")
	} else if cfg.BodyMode == "file" && cfg.FileSrc != "" {
		bodyStr = "[File: " + cfg.FileSrc + "]"
	}

	lines := []string{
		fmt.Sprintf("%s %s HTTP/1.1", cfg.Method, targetURL),
		"Host: " + hostValue,
		strings.Join(headerLines, "\n"),
		"",
		bodyStr,
	}
	return strings.Join(lines, "\n")
}

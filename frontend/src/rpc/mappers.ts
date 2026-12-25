import type {
    ActiveCollection as ProtoActiveCollection,
    Collection as ProtoCollection,
    CollectionAuth as ProtoCollectionAuth,
    CollectionResponse as ProtoCollectionResponse,
    CollectionVar as ProtoCollectionVar,
    Header as ProtoHeader,
    PathVariable as ProtoPathVariable,
    Project as ProtoProject,
    Property as ProtoProperty,
    ReqAuth as ProtoReqAuth,
    Request as ProtoRequest,
    RequestBody as ProtoRequestBody,
    RequestResponse as ProtoRequestResponse,
    RequestURL as ProtoRequestURL,
    ResponseCookie as ProtoResponseCookie,
    SocketListener as ProtoSocketListener,
    SocketMessage as ProtoSocketMessage,
} from "../../electron/rpc/gen/apitester/v1/types.js"
import type {
    ExecuteResponse as ProtoExecuteResponse,
    RunPreScriptResponse as ProtoRunPreScriptResponse,
} from "../../electron/rpc/gen/apitester/v1/runtime.js"
import type {UpdateTreeItem as ProtoUpdateTreeItem} from "../../electron/rpc/gen/apitester/v1/restrequest.js"
import type {RequestTree as ProtoRequestTree} from "../../electron/rpc/gen/apitester/v1/tree.js"
import type {
    DocumentResponse as ProtoDocumentResponse,
    DocumentTree as ProtoDocumentTree,
} from "../../electron/rpc/gen/apitester/v1/documentation.js"
import type {Collection, Project, RequestTree, UpdateTreeItem} from "@/layout/services/collection.ts"
import type {CollectionAuth, CollectionVar, ItemUrl, ReqAuth, Request, RequestBody, RequestURL, SocketListener, SocketMessage} from "@/pages/editor/types/api.ts"
import type {ExampleResponse, ExecuteRuntimeResponse, PreRequestScriptOutput, RestRequestResponse} from "@/pages/editor/services/requestConfig.ts"
import type {ScriptLog} from "@/types/response.ts"
import type {DocumentResponse, DocumentTree} from "@/pages/editor/services/documentation.ts"
import type {ScriptType} from "@/app/slices/index.ts"

const toIso = (d?: Date): string => (d instanceof Date ? d.toISOString() : d ? String(d) : "")

export const requireProtoField = <T>(value: T | undefined, field: string): T => {
    if (value === undefined) {
        throw new Error(`Missing required gRPC response field: ${field}`)
    }
    return value
}

export const toUiProject = (p: ProtoProject): Project => ({
    id: p.id,
    name: p.name,
    is_selected: p.isSelected,
    path: p.path,
    updated_at: toIso(p.updatedAt),
    created_at: toIso(p.createdAt),
})

export const toUiCollection = (c: ProtoCollection): Collection => ({
    id: c.id,
    project_id: c.projectId,
    name: c.name,
    is_selected: c.isSelected,
    description: "",
    version: "",
    path: c.path,
    testsuite_id: c.testsuiteId,
    updated_at: toIso(c.updatedAt),
    created_at: toIso(c.createdAt),
})

export const toUiActiveCollection = (c: ProtoActiveCollection): Collection => ({
    id: c.id,
    project_id: c.projectId,
    name: c.name,
    is_selected: c.isSelected,
    description: c.description,
    version: c.version,
    path: c.path,
    testsuite_id: c.testsuiteId,
    updated_at: toIso(c.updatedAt),
    created_at: toIso(c.createdAt),
})

export const toUiCollectionVar = (v: ProtoCollectionVar): CollectionVar => ({
    id: v.id,
    key: v.key,
    value: v.value,
    category: v.category,
    type: v.type,
    isSelected: v.isSelected,
})

export const toUiRequestTree = (node: ProtoRequestTree): RequestTree => ({
    id: node.id,
    name: node.name,
    isActive: node.isActive,
    category: (node.category as RequestTree["category"]) || "REQ",
    ...(node.method ? {method: node.method} : {}),
    ...(node.type ? {type: node.type as RequestTree["type"]} : {}),
    ...(node.bodyMode ? {bodyMode: node.bodyMode} : {}),
    ...(node.item.length > 0 ? {item: node.item.map(toUiRequestTree)} : {}),
})

export const toUiDocumentTree = (node: ProtoDocumentTree): DocumentTree => ({
    id: node.id,
    name: node.name,
    path: node.path,
    category: node.category,
    isActive: node.isActive,
    show: node.show,
    ...(node.item.length > 0 ? {item: node.item.map(toUiDocumentTree)} : {}),
})

export const toUiDocumentResponse = (doc: ProtoDocumentResponse): DocumentResponse => ({
    id: doc.id,
    name: doc.name,
    path: doc.path,
    content: doc.content,
    version: doc.version,
})

export const toUiCollectionAuth = (auth?: ProtoCollectionAuth): CollectionAuth | null =>
    auth
        ? {
              type: auth.type,
              bearer: auth.bearer.map((b) => ({key: b.key, value: b.value, type: b.type})),
          }
        : null

const toUiItemUrlFromProperty = (p: ProtoProperty): ItemUrl => ({
    ...(p.id ? {id: p.id} : {}),
    key: p.key,
    value: p.value,
    ...(p.type ? {type: p.type} : {}),
    ...(p.src ? {src: p.src} : {}),
    ...(p.description ? {description: p.description} : {}),
    ...(p.disabled ? {disabled: p.disabled} : {}),
})

const toUiItemUrlFromHeader = (h: ProtoHeader): ItemUrl => ({
    ...(h.id ? {id: h.id} : {}),
    key: h.key,
    value: h.value,
    ...(h.description ? {description: h.description} : {}),
    ...(h.disabled ? {disabled: h.disabled} : {}),
})

export const toProtoProperty = (p: ItemUrl): ProtoProperty => ({
    id: p.id ?? "",
    key: p.key ?? "",
    value: p.value ?? "",
    type: p.type ?? "",
    src: p.src ?? "",
    description: p.description ?? "",
    disabled: Boolean(p.disabled),
})

export const toProtoHeader = (h: ItemUrl): ProtoHeader => ({
    id: h.id ?? "",
    key: h.key ?? "",
    value: h.value ?? "",
    description: h.description ?? "",
    disabled: Boolean(h.disabled),
})

export const toProtoRequestURL = (u?: RequestURL): ProtoRequestURL => ({
    raw: u?.raw ?? "",
    protocol: u?.protocol ?? "",
    host: u?.host ?? [],
    port: u?.port ?? "",
    path: u?.path ?? [],
    query: (u?.query ?? []).map(toProtoProperty),
    hash: u?.hash ?? "",
    auth: u?.auth ? {user: u.auth.user ?? "", password: u.auth.password ?? ""} : undefined,
    variable: (u?.variable ?? []).map((v): ProtoPathVariable => ({id: v.id, key: v.key, value: v.value})),
})

const toUiRequestURL = (u?: ProtoRequestURL): RequestURL => ({
    raw: u?.raw ?? "",
    ...(u?.protocol ? {protocol: u.protocol} : {}),
    host: u?.host ?? [],
    ...(u?.port ? {port: u.port} : {}),
    path: u?.path ?? [],
    query: (u?.query ?? []).map(toUiItemUrlFromProperty),
    ...(u?.hash ? {hash: u.hash} : {}),
    ...(u?.auth ? {auth: {user: u.auth.user, password: u.auth.password}} : {}),
    ...(u?.variable?.length ? {variable: u.variable.map((v) => ({id: v.id, key: v.key, value: v.value}))} : {}),
})

export const toProtoReqAuth = (a?: ReqAuth): ProtoReqAuth | undefined =>
    a
        ? {
              id: a.id ?? "",
              name: a.name ?? "",
              type: a.type ?? "",
              disabled: Boolean(a.disabled),
              bearer: (a.bearer ?? []).map(toProtoProperty),
              basic: (a.basic ?? []).map(toProtoProperty),
              apikey: (a.apikey ?? []).map(toProtoProperty),
              oauth2: (a.oauth2 ?? []).map(toProtoProperty),
              authSource: a.authSource ?? "",
          }
        : undefined

const toUiReqAuth = (a?: ProtoReqAuth): ReqAuth | undefined =>
    a
        ? {
              ...(a.id ? {id: a.id} : {}),
              ...(a.name ? {name: a.name} : {}),
              type: a.type,
              ...(a.disabled ? {disabled: a.disabled} : {}),
              ...(a.bearer.length ? {bearer: a.bearer.map(toUiItemUrlFromProperty)} : {}),
              ...(a.basic.length ? {basic: a.basic.map(toUiItemUrlFromProperty)} : {}),
              ...(a.apikey.length ? {apikey: a.apikey.map(toUiItemUrlFromProperty)} : {}),
              ...(a.oauth2.length ? {oauth2: a.oauth2.map(toUiItemUrlFromProperty)} : {}),
              ...(a.authSource ? {authSource: a.authSource} : {}),
          }
        : undefined

export const toProtoRequestBody = (b?: RequestBody): ProtoRequestBody | undefined =>
    b
        ? {
              mode: b.mode ?? "",
              raw: b.raw ?? "",
              formdata: (b.formdata ?? []).map(toProtoProperty),
              urlencoded: (b.urlencoded ?? []).map(toProtoProperty),
              file: b.file,
              graphql: b.graphql,
              options: b.options,
              disabled: Boolean(b.disabled),
          }
        : undefined

const toUiRequestBody = (b?: ProtoRequestBody): RequestBody | undefined =>
    b
        ? {
              mode: (b.mode as RequestBody["mode"]) || "raw",
              ...(b.raw ? {raw: b.raw} : {}),
              ...(b.formdata.length ? {formdata: b.formdata.map(toUiItemUrlFromProperty)} : {}),
              ...(b.urlencoded.length ? {urlencoded: b.urlencoded.map(toUiItemUrlFromProperty)} : {}),
              ...(b.file !== undefined ? {file: b.file} : {}),
              ...(b.graphql !== undefined ? {graphql: b.graphql} : {}),
              ...(b.options !== undefined ? {options: b.options} : {}),
              ...(b.disabled ? {disabled: b.disabled} : {}),
          }
        : undefined

export const toProtoSocketMessage = (m: SocketMessage): ProtoSocketMessage => ({
    id: m.id ?? "",
    name: m.name ?? "",
    format: m.format ?? "",
    payload: m.payload ?? "",
    event: m.event ?? "",
    args: m.args ?? [],
    ack: Boolean(m.ack),
})

const toUiSocketMessage = (m: ProtoSocketMessage): SocketMessage => ({
    ...(m.id ? {id: m.id} : {}),
    name: m.name,
    ...(m.format ? {format: m.format as SocketMessage["format"]} : {}),
    ...(m.payload !== "" ? {payload: m.payload} : {}),
    ...(m.event ? {event: m.event} : {}),
    ...(m.args.length ? {args: m.args} : {}),
    ...(m.ack ? {ack: m.ack} : {}),
})

export const toProtoSocketListener = (l: SocketListener): ProtoSocketListener => ({
    id: l.id ?? "",
    event: l.event ?? "",
    enabled: Boolean(l.enabled),
})

const toUiSocketListener = (l: ProtoSocketListener): SocketListener => ({
    ...(l.id ? {id: l.id} : {}),
    event: l.event,
    enabled: l.enabled,
})

export const toProtoRequest = (r?: Request): ProtoRequest | undefined =>
    r
        ? {
              funIden: r.funIden ?? "",
              type: r.type ?? "",
              method: r.method ?? "",
              auth: toProtoReqAuth(r.auth),
              header: (r.header ?? []).map(toProtoHeader),
              body: toProtoRequestBody(r.body),
              url: toProtoRequestURL(r.url),
              messages: (r.messages ?? []).map(toProtoSocketMessage),
              listeners: (r.listeners ?? []).map(toProtoSocketListener),
              description: r.description ?? "",
          }
        : undefined

const toUiRequest = (r?: ProtoRequest): Request | undefined =>
    r
        ? {
              ...(r.funIden ? {funIden: r.funIden} : {}),
              ...(r.type ? {type: r.type as Request["type"]} : {}),
              method: r.method,
              auth: toUiReqAuth(r.auth),
              header: r.header.map(toUiItemUrlFromHeader),
              body: toUiRequestBody(r.body),
              url: toUiRequestURL(r.url),
              ...(r.messages.length ? {messages: r.messages.map(toUiSocketMessage)} : {}),
              ...(r.listeners.length ? {listeners: r.listeners.map(toUiSocketListener)} : {}),
              ...(r.description ? {description: r.description} : {}),
          }
        : undefined

export const toProtoCollectionResponse = (e: ExampleResponse): ProtoCollectionResponse => ({
    id: e.id ?? "",
    name: e.name ?? "",
    originalRequest: toProtoRequest(e.originalRequest),
    status: e.status ?? "",
    code: e.code ?? 0,
    postmanPreviewlanguage: e._postman_previewlanguage ?? undefined,
    header: (e.header ?? []).map((h) => toProtoHeader(h as ItemUrl)),
    cookie: (e.cookie ?? []).map((c): ProtoResponseCookie => ({
        key: c.key,
        value: c.value,
        domain: "",
        path: "",
        secure: false,
        httpOnly: false,
    })),
    body: e.body ?? "",
})

const toUiExampleResponse = (e: ProtoCollectionResponse): ExampleResponse => ({
    ...(e.id ? {id: e.id} : {}),
    name: e.name,
    ...(e.status ? {status: e.status} : {}),
    ...(e.code ? {code: e.code} : {}),
    ...(e.body !== undefined ? {body: e.body} : {}),
    header: e.header.map(toUiItemUrlFromHeader),
    cookie: e.cookie.map((c) => ({key: c.key, value: c.value})),
    originalRequest: toUiRequest(e.originalRequest),
    ...(e.postmanPreviewlanguage !== undefined ? {_postman_previewlanguage: e.postmanPreviewlanguage} : {}),
})

export const toProtoRequestResponse = (r: RestRequestResponse): ProtoRequestResponse => ({
    id: r.id,
    name: r.name,
    type: r.type ?? "",
    method: r.method,
    url: toProtoRequestURL(r.url),
    headers: (r.headers ?? []).map(toProtoHeader),
    query: (r.query ?? []).map(toProtoProperty),
    body: toProtoRequestBody(r.body),
    auth: toProtoReqAuth(r.auth),
    preScript: r.preScript ?? "",
    script: r.script ?? "",
    responses: (r.responses ?? []).map(toProtoCollectionResponse),
    messages: (r.messages ?? []).map(toProtoSocketMessage),
    listeners: (r.listeners ?? []).map(toProtoSocketListener),
    version: r.version,
})

export const toUiRequestResponse = (r: ProtoRequestResponse): RestRequestResponse => ({
    id: r.id,
    name: r.name,
    ...(r.type ? {type: r.type as RestRequestResponse["type"]} : {}),
    method: r.method,
    url: toUiRequestURL(r.url),
    headers: r.headers.map(toUiItemUrlFromHeader),
    query: r.query.map(toUiItemUrlFromProperty),
    body: toUiRequestBody(r.body),
    auth: toUiReqAuth(r.auth),
    ...(r.preScript ? {preScript: r.preScript} : {}),
    script: r.script,
    ...(r.responses.length ? {responses: r.responses.map(toUiExampleResponse)} : {}),
    ...(r.messages.length ? {messages: r.messages.map(toUiSocketMessage)} : {}),
    ...(r.listeners.length ? {listeners: r.listeners.map(toUiSocketListener)} : {}),
    version: r.version,
})

export const toProtoUpdateTreeItem = (item: UpdateTreeItem): ProtoUpdateTreeItem => ({
    id: item.id,
    item: item.item ? item.item.map(toProtoUpdateTreeItem) : [],
})

const toUiMutations = (entries: ProtoExecuteResponse["mutations"]): Record<string, string | null> => {
    const mutations: Record<string, string | null> = {}
    for (const m of entries) {
        mutations[m.key] = m.value ?? null
    }
    return mutations
}

const toUiLogs = (logs: ProtoExecuteResponse["logs"]): ScriptLog[] =>
    logs.map((l) => ({
        type: (l.type as "log" | "error" | "warn" | "info") || "log",
        message: l.message,
        timestamp: l.timestamp,
        ...(l.scriptType ? {scriptType: l.scriptType as ScriptType} : {}),
    }))

const toUiTests = (tests: ProtoExecuteResponse["tests"]) =>
    tests.map((t) => ({name: t.name, passed: t.passed, ...(t.error ? {error: t.error} : {})}))

export const toUiExecuteResponse = (res: ProtoExecuteResponse): ExecuteRuntimeResponse => ({
    ...(res.response
        ? {
              response: {
                  rawRequest: res.response.rawRequest,
                  responseTime: res.response.responseTime,
                  responseSize: res.response.responseSize,
                  responseSizeBytes: res.response.responseSizeBytes,
                  protocol: res.response.protocol,
                  statusCode: res.response.statusCode,
                  statusText: res.response.statusText,
                  data: res.response.data,
                  rawText: res.response.rawText,
                  contentType: res.response.contentType,
                  isBinary: res.response.isBinary,
                  headers: res.response.headers,
                  ...(res.response.bodyTruncated ? {bodyTruncated: true} : {}),
              },
          }
        : {}),
    results: res.results.map((r) => ({type: r.type as ScriptType, data: r.data})),
    mutations: toUiMutations(res.mutations),
    logs: toUiLogs(res.logs),
    tests: toUiTests(res.tests),
    skipped: res.skipped,
    canceled: res.canceled,
    ...(res.nextRequest !== undefined ? {nextRequest: res.nextRequest} : {}),
    ...(res.error ? {error: res.error} : {}),
    ...(res.preScriptError ? {preScriptError: res.preScriptError} : {}),
    ...(res.postScriptError ? {postScriptError: res.postScriptError} : {}),
})

export const toUiRunPreScriptResponse = (
    res: ProtoRunPreScriptResponse,
    fallbackRequest: RestRequestResponse,
): PreRequestScriptOutput => {
    if (!res.ok) {
        throw new Error(res.error || "Execution failed")
    }
    return {
        result: res.result,
        request: res.request ? toUiRequestResponse(res.request) : fallbackRequest,
        mutations: toUiMutations(res.mutations),
        logs: toUiLogs(res.logs),
        skipRequest: res.skipRequest,
        ...(res.nextRequest !== undefined ? {nextRequest: res.nextRequest} : {}),
        tests: toUiTests(res.tests),
    }
}

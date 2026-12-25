import {rpcInvoke} from "@/rpc/client.ts"
import {
    requireProtoField,
    toProtoCollectionResponse,
    toProtoHeader,
    toProtoProperty,
    toProtoRequest,
    toProtoRequestResponse,
    toProtoRequestURL,
    toProtoSocketListener,
    toProtoSocketMessage,
    toUiExecuteResponse,
    toUiRequestResponse,
    toUiRunPreScriptResponse,
} from "@/rpc/mappers.ts"
import type {ItemUrl, ReqAuth, Request, RequestBody, RequestURL, SocketMessage, SocketListener} from "@/pages/editor/types/api.ts"
import type {ScriptLog, SendResponse} from "@/types/response.ts"
import type {ScriptResultDto} from "@/app/slices/index.ts"

export interface ExampleResponse {
    id?: string
    name: string
    status?: string
    code?: number
    body?: string
    header?: ItemUrl[] | Array<{key: string; value: string}>
    cookie?: Array<{key: string; value: string}>
    originalRequest?: Request
    _postman_previewlanguage?: string | null
}

export interface RestRequestResponse {
    id: string
    name: string
    type?: "websocket" | "socketio"
    method: string
    url: RequestURL
    headers: ItemUrl[]
    query: ItemUrl[]
    body?: RequestBody
    auth?: ReqAuth
    preScript?: string
    script: string
    responses?: ExampleResponse[]
    messages?: SocketMessage[]
    listeners?: SocketListener[]
    version: string
}

export type Versioned = {baseVersion: string}

/** A request resolved by RuntimeService.ResolveRequest. */
export interface ResolvedRequest {
    method: string
    url: string
    headers: Array<{key: string; value: string}>
    contentType: string
    body: string
    websocketUrl: string
    insecureSkipVerify: boolean
    error: string
}

export interface ExecuteRequestPayload {
    collectionId: string
    request: RestRequestResponse
    insecureSkipVerify?: boolean
}

export interface ExecuteRuntimeResponse {
    response?: SendResponse
    results?: ScriptResultDto[]
    mutations: Record<string, string | null>
    logs: ScriptLog[]
    tests?: Array<{name: string; passed: boolean; error?: string}>
    skipped?: boolean
    canceled?: boolean
    nextRequest?: string | null
    error?: string
    preScriptError?: string
    postScriptError?: string
}

export interface PreRequestScriptOutput {
    result: unknown
    request: RestRequestResponse
    mutations: Record<string, string | null>
    logs: ScriptLog[]
    skipRequest?: boolean
    nextRequest?: string | null
    tests?: Array<{name: string; passed: boolean; error?: string}>
}

export const requestConfigQueryKey = (collectionId: string, requestId: string) =>
    ["request-config", collectionId, requestId] as const

export const RequestConfigServices = {
    getMockData: async (key: string): Promise<string> => {
        const res = await rpcInvoke("RestRequestService", "getMockData", {key})
        return String(res.value ?? "")
    },

    create: async (collectionId: string, data?: {name?: string; parentId?: string; type?: "websocket" | "socketio" | "graphql"}): Promise<RestRequestResponse> => {
        const res = await rpcInvoke("RestRequestService", "createRestRequest", {
            collectionId,
            name: data?.name ?? "",
            parentId: data?.parentId ?? "",
            type: data?.type ?? "",
        })
        return toUiRequestResponse(requireProtoField(res.request, "request"))
    },

    get: async (collectionId: string, requestId: string): Promise<RestRequestResponse> => {
        const res = await rpcInvoke("RestRequestService", "getRestRequest", {collectionId, requestId})
        return toUiRequestResponse(requireProtoField(res.request, "request"))
    },

    updateSocket: async (collectionId: string, requestId: string, data: {url: RequestURL; headers: ItemUrl[]; messages: SocketMessage[]; listeners?: SocketListener[]}): Promise<RestRequestResponse> => {
        const res = await rpcInvoke("RestRequestService", "updateSocketRequest", {
            collectionId,
            requestId,
            url: toProtoRequestURL(data.url),
            headers: data.headers.map(toProtoHeader),
            messages: data.messages.map(toProtoSocketMessage),
            listeners: (data.listeners ?? []).map(toProtoSocketListener),
        })
        return toUiRequestResponse(requireProtoField(res.request, "request"))
    },

    updateMethod: async (collectionId: string, requestId: string, data: Versioned & {method: string}) => {
        const res = await rpcInvoke("RestRequestService", "updateMethod", {collectionId, requestId, method: data.method})
        return toUiRequestResponse(requireProtoField(res.request, "request"))
    },

    updateName: async (collectionId: string, requestId: string, data: Versioned & {name: string}) => {
        const res = await rpcInvoke("RestRequestService", "updateName", {collectionId, requestId, name: data.name})
        return toUiRequestResponse(requireProtoField(res.request, "request"))
    },

    updateUrl: async (collectionId: string, requestId: string, data: Versioned & {url: RequestURL}) => {
        const res = await rpcInvoke("RestRequestService", "updateUrl", {collectionId, requestId, url: toProtoRequestURL(data.url)})
        return toUiRequestResponse(requireProtoField(res.request, "request"))
    },

    editPathVariable: async (collectionId: string, requestId: string, data: Versioned & {key: string; value: string}) => {
        const res = await rpcInvoke("RestRequestService", "editPathVariable", {collectionId, requestId, key: data.key, value: data.value})
        return toUiRequestResponse(requireProtoField(res.request, "request"))
    },

    updateHeaders: async (collectionId: string, requestId: string, data: Versioned & {headers: ItemUrl[]}) => {
        const res = await rpcInvoke("RestRequestService", "updateHeaders", {collectionId, requestId, headers: data.headers.map(toProtoHeader)})
        return toUiRequestResponse(requireProtoField(res.request, "request"))
    },

    updateAuth: async (collectionId: string, requestId: string, data: Versioned & {type: string; bearer?: ItemUrl[]; authSource: string}) => {
        const res = await rpcInvoke("RestRequestService", "updateRequestAuth", {
            collectionId,
            requestId,
            type: data.type,
            bearer: (data.bearer ?? []).map(toProtoProperty),
            authSource: data.authSource,
        })
        return toUiRequestResponse(requireProtoField(res.request, "request"))
    },

    updateQuery: async (collectionId: string, requestId: string, data: Versioned & {query: ItemUrl[]}) => {
        const res = await rpcInvoke("RestRequestService", "updateQuery", {collectionId, requestId, query: data.query.map(toProtoProperty)})
        return toUiRequestResponse(requireProtoField(res.request, "request"))
    },

    updateJsonBody: async (collectionId: string, requestId: string, data: Versioned & {raw: string}) => {
        const res = await rpcInvoke("RestRequestService", "updateJsonBody", {collectionId, requestId, raw: data.raw})
        return toUiRequestResponse(requireProtoField(res.request, "request"))
    },

    updateFormDataBody: async (collectionId: string, requestId: string, data: Versioned & {formdata: ItemUrl[]}) => {
        const res = await rpcInvoke("RestRequestService", "updateFormDataBody", {collectionId, requestId, formdata: data.formdata.map(toProtoProperty)})
        return toUiRequestResponse(requireProtoField(res.request, "request"))
    },

    updateGraphQLBody: async (
        collectionId: string,
        requestId: string,
        data: Versioned & {query: string; variables: string; operationName?: string; subscriptionUrl?: string},
    ) => {
        const res = await rpcInvoke("RestRequestService", "updateGraphQlBody", {
            collectionId,
            requestId,
            query: data.query,
            variables: data.variables,
            ...(data.operationName !== undefined ? {operationName: data.operationName} : {}),
            ...(data.subscriptionUrl !== undefined ? {subscriptionUrl: data.subscriptionUrl} : {}),
        })
        return toUiRequestResponse(requireProtoField(res.request, "request"))
    },

    updatePostRequestScript: async (collectionId: string, requestId: string, data: Versioned & {exec: string[]; type?: string}) => {
        const res = await rpcInvoke("RestRequestService", "updatePostRequestScript", {collectionId, requestId, exec: data.exec, type: data.type ?? ""})
        return toUiRequestResponse(requireProtoField(res.request, "request"))
    },

    saveResponse: async (
        collectionId: string,
        requestId: string,
        data: Versioned & {
            id?: string
            action?: string
            name?: string
            status?: string
            code?: number
            body?: string
            header?: ItemUrl[] | Array<{key: string; value: string}>
            cookie?: Array<{key: string; value: string}>
            originalRequest?: Request
            response?: ExampleResponse
            responses?: ExampleResponse[]
        },
    ) => {
        const res = await rpcInvoke("RestRequestService", "saveResponse", {
            collectionId,
            requestId,
            id: data.id ?? "",
            action: data.action ?? "",
            hasResponses: data.responses !== undefined,
            responses: (data.responses ?? []).map(toProtoCollectionResponse),
            response: data.response ? toProtoCollectionResponse(data.response) : undefined,
            name: data.name ?? "",
            originalRequest: toProtoRequest(data.originalRequest),
            status: data.status ?? "",
            code: data.code ?? 0,
            header: (data.header ?? []).map((h) => toProtoHeader(h as ItemUrl)),
            cookie: (data.cookie ?? []).map((c) => ({
                key: c.key,
                value: c.value,
                domain: "",
                path: "",
                secure: false,
                httpOnly: false,
            })),
            body: data.body ?? "",
        })
        return toUiRequestResponse(requireProtoField(res.request, "request"))
    },

    savePostRequestScript: async (
        collectionId: string,
        requestId: string,
        data: Versioned & {exec?: string[]; script?: string; type?: string},
    ) => {
        const res = await rpcInvoke("RestRequestService", "savePostRequestScript", {
            collectionId,
            requestId,
            exec: data.exec ?? [],
            script: data.script ?? "",
            type: data.type ?? "",
        })
        return toUiRequestResponse(requireProtoField(res.request, "request"))
    },

    executeRequest: async (payload: ExecuteRequestPayload, signal?: AbortSignal): Promise<ExecuteRuntimeResponse> => {
        const res = await rpcInvoke(
            "RuntimeService",
            "execute",
            {
                collectionId: payload.collectionId,
                request: toProtoRequestResponse(payload.request),
                ...(payload.insecureSkipVerify !== undefined ? {insecureSkipVerify: payload.insecureSkipVerify} : {}),
            },
            {signal},
        )
        return toUiExecuteResponse(res)
    },

    // Resolves a request the way Send would (variables, base URL, auth,
    // headers) without sending it. Used to open GraphQL subscriptions.
    resolveRequest: async (payload: ExecuteRequestPayload): Promise<ResolvedRequest> => {
        const res = await rpcInvoke("RuntimeService", "resolveRequest", {
            collectionId: payload.collectionId,
            request: toProtoRequestResponse(payload.request),
            ...(payload.insecureSkipVerify !== undefined ? {insecureSkipVerify: payload.insecureSkipVerify} : {}),
        })
        return {
            method: res.method,
            url: res.url,
            headers: res.headers.map((h) => ({key: h.key, value: h.value})),
            contentType: res.contentType,
            body: res.body,
            websocketUrl: res.websocketUrl,
            insecureSkipVerify: res.insecureSkipVerify,
            error: res.error,
        }
    },

    runPreScript: async (payload: {
        script: string
        request: RestRequestResponse
        variables: Record<string, string>
    }): Promise<PreRequestScriptOutput> => {
        const res = await rpcInvoke("RuntimeService", "runPreScript", {
            script: payload.script,
            request: toProtoRequestResponse(payload.request),
            variables: payload.variables,
        })
        return toUiRunPreScriptResponse(res, payload.request)
    },

    delete: async (collectionId: string, requestId: string, _data?: Versioned): Promise<RestRequestResponse> => {
        const res = await rpcInvoke("RestRequestService", "deleteRestRequest", {collectionId, requestId})
        return toUiRequestResponse(requireProtoField(res.request, "request"))
    },
}

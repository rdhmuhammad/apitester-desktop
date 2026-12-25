import {
    Client,
    connectivityState,
    credentials,
    Metadata,
    type CallOptions,
    type ChannelOptions,
    type ClientReadableStream,
    type ClientUnaryCall,
    type ServiceError,
} from "@grpc/grpc-js"
import type {IpcMain, WebContents} from "electron"
import {
    CollectionServiceService,
    CreateCollectionRequest,
    CreateVariableRequest,
    DeleteCollectionRequest,
    DeleteVariableRequest,
    GetActiveCollectionRequest,
    GetCollectionAuthRequest,
    GetPreScriptRequest,
    GetVariablesRequest,
    ListCollectionsRequest,
    ResolveVariableRequest,
    SearchVariablesRequest,
    SelectBaseURLRequest,
    SelectCollectionRequest,
    StartWatchingRequest,
    StopWatchingRequest,
    UpdateCollectionAuthRequest,
    UpdateCollectionRequest,
    UpdatePreScriptRequest,
    UpdateVariableRequest,
    WatchCollectionRefreshRequest,
} from "./rpc/gen/apitester/v1/collection.js"
import {
    CreateDocumentFolderRequest,
    CreateDocumentRequest,
    DeleteDocumentItemRequest,
    EditDocumentContentRequest,
    GetDocumentContentRequest,
    GetDocumentTreeRequest,
    MoveDocumentRequest,
    RenameDocumentRequest,
    WatchDocumentationRefreshRequest,
} from "./rpc/gen/apitester/v1/documentation.js"
import {
    EnvironmentServiceService,
    ReadEnvironmentsRequest,
    WriteEnvironmentsRequest,
} from "./rpc/gen/apitester/v1/environment.js"
import {
    DeleteProjectRequest,
    ListProjectsRequest,
    OpenProjectRequest,
    ProjectServiceService,
    SelectProjectRequest,
    UpdateProjectRequest,
} from "./rpc/gen/apitester/v1/project.js"
import {
    CreateRestFolderRequest,
    CreateRestRequestRequest,
    DeleteRestRequestRequest,
    EditPathVariableRequest,
    GetMockDataRequest,
    GetRestRequestRequest,
    RenameTreeItemRequest,
    RestRequestServiceService,
    SavePostRequestScriptRequest,
    SaveResponseRequest,
    UpdateFormDataBodyRequest,
    UpdateGraphQLBodyRequest,
    UpdateHeadersRequest,
    UpdateJSONBodyRequest,
    UpdateMethodRequest,
    UpdateNameRequest,
    UpdatePostRequestScriptRequest,
    UpdateQueryRequest,
    UpdateRequestAuthRequest,
    UpdateRequestTreeRequest,
    UpdateSocketRequestRequest,
    UpdateURLRequest,
} from "./rpc/gen/apitester/v1/restrequest.js"
import {
    ClearGraphQLSchemaRequest,
    ExecuteRequest,
    GetGraphQLSchemaRequest,
    ImportGraphQLSchemaRequest,
    IntrospectGraphQLRequest,
    ResolveRequestRequest,
    RunPreScriptRequest,
    RuntimeServiceService,
} from "./rpc/gen/apitester/v1/runtime.js"
import {
    DeleteTestRequest,
    ListTestsRequest,
    ReadTestRequest,
    TestSuiteServiceService,
    WriteTestRequest,
} from "./rpc/gen/apitester/v1/testsuits.js"
import {
    GetRequestTreeRequest,
    GetTestSuiteTreeRequest,
    TreeServiceService,
} from "./rpc/gen/apitester/v1/tree.js"
import {DocumentationServiceService} from "./rpc/gen/apitester/v1/documentation.js"

const MAX_GRPC_MESSAGE_BYTES = 32 * 1024 * 1024

export type RpcConnectionState = "connecting" | "connected" | "disconnected" | "error"

export interface RpcSerializedError {
    code: number
    message: string
    details: string
}

export type RpcInvokeResult<T = unknown> =
    | {ok: true; data: T}
    | {ok: false; error: RpcSerializedError}

interface RpcMethodSpec {
    path: string
    responseStream: boolean
    serialize: (value: unknown) => Buffer
    deserialize: (buf: Buffer) => unknown
    normalize: (raw: unknown) => unknown
}

function methodSpec<Req, Res>(
    def: {
        path: string
        responseStream: boolean
        requestSerialize: (value: Req) => Buffer
        responseDeserialize: (buf: Buffer) => Res
    },
    msg: {fromPartial(input: Partial<Req>): Req},
): RpcMethodSpec {
    return {
        path: def.path,
        responseStream: def.responseStream,
        serialize: (value) => def.requestSerialize(value as Req),
        deserialize: (buf) => def.responseDeserialize(buf),
        normalize: (raw) => msg.fromPartial((raw ?? {}) as Partial<Req>),
    }
}

export const RPC_METHODS = {
    ProjectService: {
        listProjects: methodSpec(ProjectServiceService.listProjects, ListProjectsRequest),
        openProject: methodSpec(ProjectServiceService.openProject, OpenProjectRequest),
        selectProject: methodSpec(ProjectServiceService.selectProject, SelectProjectRequest),
        updateProject: methodSpec(ProjectServiceService.updateProject, UpdateProjectRequest),
        deleteProject: methodSpec(ProjectServiceService.deleteProject, DeleteProjectRequest),
    },
    EnvironmentService: {
        readEnvironments: methodSpec(EnvironmentServiceService.readEnvironments, ReadEnvironmentsRequest),
        writeEnvironments: methodSpec(EnvironmentServiceService.writeEnvironments, WriteEnvironmentsRequest),
    },
    TestSuiteService: {
        listTests: methodSpec(TestSuiteServiceService.listTests, ListTestsRequest),
        readTest: methodSpec(TestSuiteServiceService.readTest, ReadTestRequest),
        writeTest: methodSpec(TestSuiteServiceService.writeTest, WriteTestRequest),
        deleteTest: methodSpec(TestSuiteServiceService.deleteTest, DeleteTestRequest),
    },
    TreeService: {
        getRequestTree: methodSpec(TreeServiceService.getRequestTree, GetRequestTreeRequest),
        getTestSuiteTree: methodSpec(TreeServiceService.getTestSuiteTree, GetTestSuiteTreeRequest),
    },
    RuntimeService: {
        execute: methodSpec(RuntimeServiceService.execute, ExecuteRequest),
        runPreScript: methodSpec(RuntimeServiceService.runPreScript, RunPreScriptRequest),
        resolveRequest: methodSpec(RuntimeServiceService.resolveRequest, ResolveRequestRequest),
        introspectGraphQl: methodSpec(RuntimeServiceService.introspectGraphQl, IntrospectGraphQLRequest),
        getGraphQlSchema: methodSpec(RuntimeServiceService.getGraphQlSchema, GetGraphQLSchemaRequest),
        importGraphQlSchema: methodSpec(RuntimeServiceService.importGraphQlSchema, ImportGraphQLSchemaRequest),
        clearGraphQlSchema: methodSpec(RuntimeServiceService.clearGraphQlSchema, ClearGraphQLSchemaRequest),
    },
    CollectionService: {
        listCollections: methodSpec(CollectionServiceService.listCollections, ListCollectionsRequest),
        startWatching: methodSpec(CollectionServiceService.startWatching, StartWatchingRequest),
        stopWatching: methodSpec(CollectionServiceService.stopWatching, StopWatchingRequest),
        getVariables: methodSpec(CollectionServiceService.getVariables, GetVariablesRequest),
        searchVariables: methodSpec(CollectionServiceService.searchVariables, SearchVariablesRequest),
        resolveVariable: methodSpec(CollectionServiceService.resolveVariable, ResolveVariableRequest),
        getPreScript: methodSpec(CollectionServiceService.getPreScript, GetPreScriptRequest),
        updatePreScript: methodSpec(CollectionServiceService.updatePreScript, UpdatePreScriptRequest),
        getCollectionAuth: methodSpec(CollectionServiceService.getCollectionAuth, GetCollectionAuthRequest),
        updateCollectionAuth: methodSpec(CollectionServiceService.updateCollectionAuth, UpdateCollectionAuthRequest),
        createCollection: methodSpec(CollectionServiceService.createCollection, CreateCollectionRequest),
        updateCollection: methodSpec(CollectionServiceService.updateCollection, UpdateCollectionRequest),
        deleteCollection: methodSpec(CollectionServiceService.deleteCollection, DeleteCollectionRequest),
        selectCollection: methodSpec(CollectionServiceService.selectCollection, SelectCollectionRequest),
        getActiveCollection: methodSpec(CollectionServiceService.getActiveCollection, GetActiveCollectionRequest),
        createVariable: methodSpec(CollectionServiceService.createVariable, CreateVariableRequest),
        updateVariable: methodSpec(CollectionServiceService.updateVariable, UpdateVariableRequest),
        deleteVariable: methodSpec(CollectionServiceService.deleteVariable, DeleteVariableRequest),
        selectBaseUrl: methodSpec(CollectionServiceService.selectBaseUrl, SelectBaseURLRequest),
        watchCollectionRefresh: methodSpec(CollectionServiceService.watchCollectionRefresh, WatchCollectionRefreshRequest),
    },
    RestRequestService: {
        getMockData: methodSpec(RestRequestServiceService.getMockData, GetMockDataRequest),
        createRestRequest: methodSpec(RestRequestServiceService.createRestRequest, CreateRestRequestRequest),
        createRestFolder: methodSpec(RestRequestServiceService.createRestFolder, CreateRestFolderRequest),
        renameTreeItem: methodSpec(RestRequestServiceService.renameTreeItem, RenameTreeItemRequest),
        getRestRequest: methodSpec(RestRequestServiceService.getRestRequest, GetRestRequestRequest),
        updateSocketRequest: methodSpec(RestRequestServiceService.updateSocketRequest, UpdateSocketRequestRequest),
        deleteRestRequest: methodSpec(RestRequestServiceService.deleteRestRequest, DeleteRestRequestRequest),
        updateRequestTree: methodSpec(RestRequestServiceService.updateRequestTree, UpdateRequestTreeRequest),
        updateMethod: methodSpec(RestRequestServiceService.updateMethod, UpdateMethodRequest),
        updateName: methodSpec(RestRequestServiceService.updateName, UpdateNameRequest),
        updateUrl: methodSpec(RestRequestServiceService.updateUrl, UpdateURLRequest),
        editPathVariable: methodSpec(RestRequestServiceService.editPathVariable, EditPathVariableRequest),
        updateHeaders: methodSpec(RestRequestServiceService.updateHeaders, UpdateHeadersRequest),
        updateRequestAuth: methodSpec(RestRequestServiceService.updateRequestAuth, UpdateRequestAuthRequest),
        updateQuery: methodSpec(RestRequestServiceService.updateQuery, UpdateQueryRequest),
        updateJsonBody: methodSpec(RestRequestServiceService.updateJsonBody, UpdateJSONBodyRequest),
        updateFormDataBody: methodSpec(RestRequestServiceService.updateFormDataBody, UpdateFormDataBodyRequest),
        updateGraphQlBody: methodSpec(RestRequestServiceService.updateGraphQlBody, UpdateGraphQLBodyRequest),
        updatePostRequestScript: methodSpec(RestRequestServiceService.updatePostRequestScript, UpdatePostRequestScriptRequest),
        saveResponse: methodSpec(RestRequestServiceService.saveResponse, SaveResponseRequest),
        savePostRequestScript: methodSpec(RestRequestServiceService.savePostRequestScript, SavePostRequestScriptRequest),
    },
    DocumentationService: {
        getDocumentTree: methodSpec(DocumentationServiceService.getDocumentTree, GetDocumentTreeRequest),
        getDocumentContent: methodSpec(DocumentationServiceService.getDocumentContent, GetDocumentContentRequest),
        createDocument: methodSpec(DocumentationServiceService.createDocument, CreateDocumentRequest),
        createDocumentFolder: methodSpec(DocumentationServiceService.createDocumentFolder, CreateDocumentFolderRequest),
        renameDocument: methodSpec(DocumentationServiceService.renameDocument, RenameDocumentRequest),
        moveDocument: methodSpec(DocumentationServiceService.moveDocument, MoveDocumentRequest),
        deleteDocumentItem: methodSpec(DocumentationServiceService.deleteDocumentItem, DeleteDocumentItemRequest),
        editDocumentContent: methodSpec(DocumentationServiceService.editDocumentContent, EditDocumentContentRequest),
        watchDocumentationRefresh: methodSpec(DocumentationServiceService.watchDocumentationRefresh, WatchDocumentationRefreshRequest),
    },
} as const

export type RpcServiceMap = typeof RPC_METHODS
export type RpcServiceName = keyof RpcServiceMap

function resolveMethodSpec(service: string, method: string): RpcMethodSpec {
    const svc = (RPC_METHODS as Record<string, Record<string, RpcMethodSpec> | undefined>)[service]
    const spec = svc?.[method]
    if (!spec) {
        throw new Error(`Unknown gRPC method: ${service}.${method}`)
    }
    return spec
}

function serializeServiceError(err: ServiceError | Error): RpcSerializedError {
    const se = err as Partial<ServiceError>
    const code = typeof se.code === "number" ? se.code : 2
    const details = typeof se.details === "string" && se.details ? se.details : err.message
    return {code, message: details, details}
}

function mapConnectivity(state: connectivityState): RpcConnectionState {
    switch (state) {
        case connectivityState.READY:
            return "connected"
        case connectivityState.TRANSIENT_FAILURE:
            return "error"
        case connectivityState.SHUTDOWN:
            return "disconnected"
        case connectivityState.CONNECTING:
        case connectivityState.IDLE:
        default:
            return "connecting"
    }
}

export interface GrpcRpcClient {
    invoke(service: string, method: string, payload?: unknown, callId?: string): Promise<RpcInvokeResult>
    cancel(callId: string): boolean
    openStream(
        service: string,
        method: string,
        payload: unknown,
        handlers: {
            onData: (data: unknown) => void
            onError: (err: RpcSerializedError) => void
            onEnd: () => void
        },
    ): () => void
    getState(): RpcConnectionState
    onStateChange(listener: (state: RpcConnectionState) => void): () => void
    close(): void
}

export function createGrpcRpcClient(opts: {target: string; token?: string}): GrpcRpcClient {
    const channelOptions: Partial<ChannelOptions> = {
        "grpc.max_receive_message_length": MAX_GRPC_MESSAGE_BYTES,
        "grpc.max_send_message_length": MAX_GRPC_MESSAGE_BYTES,
    }
    const client = new Client(opts.target, credentials.createInsecure(), channelOptions)
    const token = opts.token?.trim() ?? ""
    const inFlight = new Map<string, ClientUnaryCall>()
    const stateListeners = new Set<(state: RpcConnectionState) => void>()

    let closed = false
    let currentState: RpcConnectionState = mapConnectivity(client.getChannel().getConnectivityState(true))

    const emitState = (next: RpcConnectionState) => {
        if (next === currentState) return
        currentState = next
        for (const listener of stateListeners) {
            listener(next)
        }
    }

    const watchNext = (observed: connectivityState) => {
        if (closed || observed === connectivityState.SHUTDOWN) return
        client.getChannel().watchConnectivityState(observed, Infinity, (err) => {
            if (closed || err) return
            const nextRaw = client.getChannel().getConnectivityState(false)
            emitState(mapConnectivity(nextRaw))
            watchNext(nextRaw)
        })
    }
    watchNext(client.getChannel().getConnectivityState(false))

    const buildMetadata = () => {
        const meta = new Metadata()
        if (token) {
            meta.set("authorization", `Bearer ${token}`)
        }
        return meta
    }

    return {
        invoke(service, method, payload, callId) {
            let spec: RpcMethodSpec
            let reqObj: unknown
            try {
                spec = resolveMethodSpec(service, method)
                if (spec.responseStream) {
                    throw new Error(`Method ${service}.${method} is streaming; use stream()`)
                }
                reqObj = spec.normalize(payload)
            } catch (err) {
                const message = err instanceof Error ? err.message : String(err)
                return Promise.resolve({ok: false, error: {code: 3, message, details: message}})
            }

            return new Promise((resolve) => {
                const callOptions: CallOptions = {}
                const call = client.makeUnaryRequest(
                    spec.path,
                    spec.serialize,
                    spec.deserialize,
                    reqObj,
                    buildMetadata(),
                    callOptions,
                    (err, res) => {
                        if (callId) inFlight.delete(callId)
                        if (err) {
                            resolve({ok: false, error: serializeServiceError(err)})
                            return
                        }
                        resolve({ok: true, data: res})
                    },
                )
                if (callId) {
                    inFlight.set(callId, call)
                }
            })
        },

        cancel(callId) {
            const call = inFlight.get(callId)
            if (!call) return false
            inFlight.delete(callId)
            call.cancel()
            return true
        },

        openStream(service, method, payload, handlers) {
            let spec: RpcMethodSpec
            let reqObj: unknown
            try {
                spec = resolveMethodSpec(service, method)
                if (!spec.responseStream) {
                    throw new Error(`Method ${service}.${method} is unary; use invoke()`)
                }
                reqObj = spec.normalize(payload)
            } catch (err) {
                const message = err instanceof Error ? err.message : String(err)
                handlers.onError({code: 3, message, details: message})
                return () => {}
            }

            const stream: ClientReadableStream<unknown> = client.makeServerStreamRequest(
                spec.path,
                spec.serialize,
                spec.deserialize,
                reqObj,
                buildMetadata(),
            )
            let ended = false
            stream.on("data", (msg: unknown) => handlers.onData(msg))
            stream.on("error", (err: ServiceError) => {
                if (ended) return
                ended = true
                handlers.onError(serializeServiceError(err))
            })
            stream.on("end", () => {
                if (ended) return
                ended = true
                handlers.onEnd()
            })

            return () => {
                if (ended) return
                ended = true
                stream.cancel()
            }
        },

        getState() {
            return currentState
        },

        onStateChange(listener) {
            stateListeners.add(listener)
            return () => {
                stateListeners.delete(listener)
            }
        },

        close() {
            if (closed) return
            closed = true
            for (const call of inFlight.values()) {
                call.cancel()
            }
            inFlight.clear()
            stateListeners.clear()
            emitState("disconnected")
            client.close()
        },
    }
}

export function registerRpcIPC(
    ipcMain: IpcMain,
    rpc: GrpcRpcClient,
    getWebContents: () => WebContents | undefined,
): () => void {
    const streamsByKey = new Map<string, {webContentsId: number; cancel: () => void}>()
    const trackedContents = new Set<number>()

    const cleanupForWebContents = (webContentsId: number) => {
        for (const [streamId, entry] of streamsByKey.entries()) {
            if (entry.webContentsId === webContentsId) {
                streamsByKey.delete(streamId)
                entry.cancel()
            }
        }
    }

    const ensureContentsCleanup = (sender: WebContents) => {
        const id = sender.id
        if (trackedContents.has(id)) return
        trackedContents.add(id)
        const cleanup = () => cleanupForWebContents(id)
        sender.on("did-start-navigation", cleanup)
        sender.once("destroyed", () => {
            trackedContents.delete(id)
            cleanup()
        })
    }

    const unsubState = rpc.onStateChange((state) => {
        const wc = getWebContents()
        if (wc && !wc.isDestroyed()) {
            wc.send("rpc-state", state)
        }
    })

    ipcMain.handle("rpc-get-state", () => rpc.getState())
    ipcMain.handle("rpc-invoke", (_event, req: {service: string; method: string; payload?: unknown; callId?: string}) =>
        rpc.invoke(req.service, req.method, req.payload, req.callId),
    )
    ipcMain.on("rpc-cancel", (_event, callId: string) => {
        if (typeof callId === "string" && callId) {
            rpc.cancel(callId)
        }
    })
    ipcMain.on(
        "rpc-stream-open",
        (event, req: {streamId: string; service: string; method: string; payload?: unknown}) => {
            const sender = event.sender
            ensureContentsCleanup(sender)
            const existing = streamsByKey.get(req.streamId)
            if (existing) {
                streamsByKey.delete(req.streamId)
                existing.cancel()
            }
            const sendEvent = (msg: Record<string, unknown>) => {
                if (!sender.isDestroyed()) {
                    sender.send("rpc-stream-event", {streamId: req.streamId, ...msg})
                }
            }
            const cancel = rpc.openStream(req.service, req.method, req.payload, {
                onData: (data) => sendEvent({kind: "data", data}),
                onError: (error) => {
                    streamsByKey.delete(req.streamId)
                    sendEvent({kind: "error", error})
                },
                onEnd: () => {
                    streamsByKey.delete(req.streamId)
                    sendEvent({kind: "end"})
                },
            })
            streamsByKey.set(req.streamId, {webContentsId: sender.id, cancel})
        },
    )
    ipcMain.on("rpc-stream-close", (_event, streamId: string) => {
        const entry = streamsByKey.get(streamId)
        if (!entry) return
        streamsByKey.delete(streamId)
        entry.cancel()
    })

    return () => {
        unsubState()
        for (const entry of streamsByKey.values()) {
            entry.cancel()
        }
        streamsByKey.clear()
        ipcMain.removeHandler("rpc-get-state")
        ipcMain.removeHandler("rpc-invoke")
    }
}

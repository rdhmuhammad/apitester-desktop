import type {CollectionAuth, CollectionVar} from "@/pages/editor/types/api.ts";
import {rpcInvoke, rpcStream} from "@/rpc/client.ts";
import {
    requireProtoField,
    toProtoProperty,
    toProtoUpdateTreeItem,
    toUiActiveCollection,
    toUiCollection,
    toUiCollectionAuth,
    toUiCollectionVar,
    toUiProject,
    toUiRequestTree,
} from "@/rpc/mappers.ts";

export interface Collection {
    id: string
    project_id: string
    name: string
    is_selected: boolean
    description: string
    version: string
    path: string
    testsuite_id: string
    updated_at: string
    created_at: string
}

export interface Project {
    id: string
    name: string
    is_selected: boolean
    path: string
    updated_at: string
    created_at: string
}

export interface RequestTree {
    id: string
    name: string
    item?: RequestTree[]
    isActive: boolean
    method?: string
    type?: "websocket" | "socketio"
    category: "REQ" | "FOLD"
    /** HTTP body mode (raw, formdata, graphql, ...); GraphQL requests are labelled GQL. */
    bodyMode?: string
}

export interface CreateCollectionVariableRequest {
    baseVersion: string
    key: string
    value?: string
    category?: string
}

export interface CreateCollectionVariableResponse {
    variable: CollectionVar
    version: string
}

export interface UpdateCollectionVariableRequest extends CreateCollectionVariableRequest {
    id: string
}

export interface DeleteCollectionVariableRequest {
    id: string
    baseVersion: string
}

export interface UpdateCollectionPreScriptRequest {
    baseVersion: string
    script: string
    type?: string
}

export interface UpdateCollectionPreScriptResponse {
    script: string
    version: string
}

export interface UpdateCollectionAuthRequest {
    type: string
    bearer?: Array<{
        id?: string
        key: string
        value: string
        type?: string
    }>
}

export interface SelectBaseURLRequest {
    id?: string
    key?: string
    value?: string
}

export interface SelectBaseURLResponse {
    variable: CollectionVar
    version: string
}

export type WatchStatus = {
    watching: boolean
    project_id: string
}


export const CollectionServices = {
    listProjects: async (): Promise<Project[]> => {
        const res = await rpcInvoke("ProjectService", "listProjects")
        return res.projects.map(toUiProject)
    },

    openProject: async (path: string): Promise<Project> => {
        const res = await rpcInvoke("ProjectService", "openProject", {name: "", path})
        return toUiProject(requireProtoField(res.project, "project"))
    },

    selectProject: async (id: string): Promise<Project> => {
        const res = await rpcInvoke("ProjectService", "selectProject", {id})
        return toUiProject(requireProtoField(res.project, "project"))
    },

    updateProject: async (id: string, data: { name?: string; path?: string }): Promise<Project> => {
        const res = await rpcInvoke("ProjectService", "updateProject", {
            id,
            name: data.name ?? "",
            path: data.path ?? "",
        })
        return toUiProject(requireProtoField(res.project, "project"))
    },

    deleteProject: async (id: string): Promise<string> => {
        const res = await rpcInvoke("ProjectService", "deleteProject", {id})
        return res.message
    },

    listCollections: async (rescan = false): Promise<Collection[]> => {
        const res = await rpcInvoke("CollectionService", "listCollections", {rescan: rescan === true})
        return res.collections.map(toUiCollection)
    },

    startWatch: async (): Promise<WatchStatus> => {
        const res = await rpcInvoke("CollectionService", "startWatching")
        return {
            watching: Boolean(res.status?.watching),
            project_id: res.status?.projectId ?? "",
        }
    },

    stopWatch: async (): Promise<string> => {
        const res = await rpcInvoke("CollectionService", "stopWatching")
        return res.message
    },

    stopWatchKeepalive: (): void => {
        void CollectionServices.stopWatch().catch(() => {})
    },

    createCollection: async (name: string, path: string, projectId?: string): Promise<Collection> => {
        const res = await rpcInvoke("CollectionService", "createCollection", {
            projectId: projectId ?? "",
            name,
            path,
        })
        return toUiCollection(requireProtoField(res.collection, "collection"))
    },

    updateCollection: async (id: string, data: { name?: string; path?: string }): Promise<Collection> => {
        const res = await rpcInvoke("CollectionService", "updateCollection", {
            id,
            name: data.name ?? "",
            path: data.path ?? "",
        })
        return toUiCollection(requireProtoField(res.collection, "collection"))
    },

    deleteCollection: async (id: string): Promise<string> => {
        const res = await rpcInvoke("CollectionService", "deleteCollection", {id})
        return res.message
    },

    selectCollection: async (id: string): Promise<Collection> => {
        const res = await rpcInvoke("CollectionService", "selectCollection", {id})
        return toUiCollection(requireProtoField(res.collection, "collection"))
    },

    getActiveCollection: async (): Promise<Collection> => {
        const res = await rpcInvoke("CollectionService", "getActiveCollection")
        return toUiActiveCollection(requireProtoField(res.collection, "collection"))
    },

    getVariables: async (): Promise<CollectionVar[]> => {
        const res = await rpcInvoke("CollectionService", "getVariables")
        return res.variables.map(toUiCollectionVar)
    },

    searchVariables: async (key?: string): Promise<{key: string, type: string}[]> => {
        const res = await rpcInvoke("CollectionService", "searchVariables", {key: key ?? ""})
        return res.variables
    },

    resolveVariable: async (key: string): Promise<string> => {
        const res = await rpcInvoke("CollectionService", "resolveVariable", {key})
        return res.value
    },

    getPreScript: async (): Promise<string> => {
        const res = await rpcInvoke("CollectionService", "getPreScript")
        return res.script
    },

    getAuth: async (): Promise<CollectionAuth | null> => {
        const res = await rpcInvoke("CollectionService", "getCollectionAuth")
        return toUiCollectionAuth(res.auth)
    },

    updateAuth: async (data: UpdateCollectionAuthRequest): Promise<CollectionAuth | null> => {
        const res = await rpcInvoke("CollectionService", "updateCollectionAuth", {
            type: data.type,
            bearer: (data.bearer ?? []).map((b) => toProtoProperty(b)),
        })
        return toUiCollectionAuth(res.auth)
    },

    updatePreScript: async (
        data: UpdateCollectionPreScriptRequest,
    ): Promise<UpdateCollectionPreScriptResponse> => {
        const res = await rpcInvoke("CollectionService", "updatePreScript", {
            exec: data.script.split("\n"),
            type: data.type ?? "text/javascript",
        })
        return {script: res.script, version: res.version}
    },

    createVariable: async (
        data: CreateCollectionVariableRequest,
    ): Promise<CreateCollectionVariableResponse> => {
        const res = await rpcInvoke("CollectionService", "createVariable", {
            key: data.key,
            value: data.value ?? "",
            category: data.category ?? "",
        })
        return {
            variable: toUiCollectionVar(requireProtoField(res.variable, "variable")),
            version: res.version,
        }
    },

    updateVariable: async (
        data: UpdateCollectionVariableRequest,
    ): Promise<CreateCollectionVariableResponse> => {
        const res = await rpcInvoke("CollectionService", "updateVariable", {
            id: data.id,
            key: data.key,
            value: data.value ?? "",
            type: data.category ?? "",
        })
        return {
            variable: toUiCollectionVar(requireProtoField(res.variable, "variable")),
            version: res.version,
        }
    },

    deleteVariable: async (
        data: DeleteCollectionVariableRequest,
    ): Promise<CreateCollectionVariableResponse> => {
        const res = await rpcInvoke("CollectionService", "deleteVariable", {id: data.id})
        return {
            variable: toUiCollectionVar(requireProtoField(res.variable, "variable")),
            version: res.version,
        }
    },

    selectBaseUrl: async (
        data: SelectBaseURLRequest,
    ): Promise<SelectBaseURLResponse> => {
        const res = await rpcInvoke("CollectionService", "selectBaseUrl", {
            id: data.id ?? "",
            key: data.key ?? "",
            value: data.value ?? "",
        })
        return {
            variable: toUiCollectionVar(requireProtoField(res.variable, "variable")),
            version: res.version,
        }
    },

    getRequestTree: async (): Promise<RequestTree[]> => {
        const res = await rpcInvoke("TreeService", "getRequestTree")
        return res.items.map(toUiRequestTree)
    },

    updateTree: async (collectionId: string, tree: UpdateTreeItem[]): Promise<UpdateTreeResponse> => {
        const res = await rpcInvoke("RestRequestService", "updateRequestTree", {
            collectionId,
            item: tree.map(toProtoUpdateTreeItem),
        })
        return {item: res.item, version: res.version}
    },

    createRequest: async (
        collectionId: string,
        data?: {name?: string; parentId?: string; type?: "websocket" | "socketio" | "graphql"},
    ): Promise<{id: string; name: string; type?: "websocket" | "socketio"; method: string; version: string}> => {
        const res = await rpcInvoke("RestRequestService", "createRestRequest", {
            collectionId,
            name: data?.name ?? "",
            parentId: data?.parentId ?? "",
            type: data?.type ?? "",
        })
        const created = requireProtoField(res.request, "request")
        return {
            id: created.id,
            name: created.name,
            ...(created.type ? {type: created.type as "websocket" | "socketio"} : {}),
            method: created.method,
            version: created.version,
        }
    },

    createFolder: async (
        collectionId: string,
        data: {name: string; parentId?: string},
    ): Promise<{id: string; name: string; version: string}> => {
        const res = await rpcInvoke("RestRequestService", "createRestFolder", {
            collectionId,
            name: data.name,
            parentId: data.parentId ?? "",
        })
        return requireProtoField(res.folder, "folder")
    },

    renameTreeItem: async (
        collectionId: string,
        itemId: string,
        name: string,
    ): Promise<{id: string; name: string; version: string}> => {
        const res = await rpcInvoke("RestRequestService", "renameTreeItem", {
            collectionId,
            itemId,
            name,
        })
        return requireProtoField(res.folder, "folder")
    },

    onNotifyChanges: (callback: (payload: NotifyChangesPayload) => void): (() => void) => {
        let disposed = false
        let closeStream: (() => void) | null = null
        let retryTimer: ReturnType<typeof setTimeout> | null = null

        const connect = () => {
            if (disposed) return
            closeStream = rpcStream("CollectionService", "watchCollectionRefresh", {}, {
                onData: (ev) => {
                    callback({
                        refresh: ev.refresh,
                        ...(ev.scope === "list" ? {scope: "list" as const} : {}),
                        ...(ev.selectedChanged ? {selected_changed: ev.selectedChanged} : {}),
                    })
                },
                onError: () => scheduleReconnect(),
                onEnd: () => scheduleReconnect(),
            })
        }

        const scheduleReconnect = () => {
            if (disposed || retryTimer) return
            retryTimer = setTimeout(() => {
                retryTimer = null
                connect()
            }, 1000)
        }

        connect()
        return () => {
            disposed = true
            if (retryTimer) clearTimeout(retryTimer)
            closeStream?.()
        }
    },
}

export interface NotifyChangesPayload {
    refresh: boolean
    scope?: "list"
    selected_changed?: boolean
}

export const onNotifyChanges = CollectionServices.onNotifyChanges
export const onCollectionRefresh = CollectionServices.onNotifyChanges


export interface UpdateTreeItem {
    id: string
    item?: UpdateTreeItem[]
}

export interface UpdateTreeResponse {
    item: unknown[]
    version: string
}

export const toUpdateTreePayload = (nodes: RequestTree[]): UpdateTreeItem[] => {
    return nodes.map((node) => {
        const item: UpdateTreeItem = {
            id: node.id,
        }
        if (node.category === "FOLD") {
            item.item = node.item ? toUpdateTreePayload(node.item) : []
        }
        return item
    })
}

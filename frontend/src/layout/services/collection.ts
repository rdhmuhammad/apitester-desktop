import type {CollectionAuth, CollectionVar} from "@/pages/editor/types/api.ts";
import axios from "@/config/axios.ts";
import {getApiUrl} from "@/config/backend.ts";
import {SOCKET_EVENTS} from "@/config/socket.ts";
import type {Response} from "@/types/response.ts";
import {socketCollection} from "@/pages/editor/services/mainSocket.ts";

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
        const response = await axios.get<Response<Project[]>>('/project/list')
        return response.data.data ?? []
    },

    openProject: async (path: string): Promise<Project> => {
        const response = await axios.post<Response<Project>>('/project/open', {path})
        return response.data.data
    },

    selectProject: async (id: string): Promise<Project> => {
        const response = await axios.put<Response<Project>>(`/project/select/${id}`)
        return response.data.data
    },

    updateProject: async (id: string, data: { name?: string; path?: string }): Promise<Project> => {
        const response = await axios.put<Response<Project>>(`/project/${id}`, data)
        return response.data.data
    },

    deleteProject: async (id: string): Promise<string> => {
        const response = await axios.delete<Response<null>>(`/project/${id}`)
        return response.data.message
    },

    listCollections: async (rescan = false): Promise<Collection[]> => {
        const response = await axios.get<Response<Collection[]>>(
            '/collection/list',
            rescan === true ? {params: {rescan: true}} : undefined,
        )
        return response.data.data ?? []
    },

    startWatch: async (): Promise<WatchStatus> => {
        const response = await axios.post<Response<WatchStatus>>('/collection/watch/start')
        return response.data.data
    },

    stopWatch: async (): Promise<string> => {
        const response = await axios.post<Response<null>>('/collection/watch/stop')
        return response.data.message
    },

    stopWatchKeepalive: (): void => {
        void fetch(`${getApiUrl()}/collection/watch/stop`, {method: "POST", keepalive: true}).catch(() => {})
    },

    createCollection: async (name: string, path: string, projectId?: string): Promise<Collection> => {
        const response = await axios.post<Response<Collection>>('/collection/create', {
            project_id: projectId,
            name,
            path,
        })
        return response.data.data
    },

    updateCollection: async (id: string, data: { name?: string; path?: string }): Promise<Collection> => {
        const response = await axios.put<Response<Collection>>(`/collection/${id}`, data)
        return response.data.data
    },

    deleteCollection: async (id: string): Promise<string> => {
        const response = await axios.delete<Response<null>>(`/collection/${id}`)
        return response.data.message
    },

    selectCollection: async (id: string): Promise<Collection> => {
        const response = await axios.put<Response<Collection>>(`/collection/select/${id}`)
        return response.data.data
    },

    getActiveCollection: async (): Promise<Collection> => {
        const response = await axios.get<Response<Collection>>('/collection/get-active')
        return response.data.data
    },

    getVariables: async (): Promise<CollectionVar[]> => {
        const response = await axios.get<Response<CollectionVar[]>>('/collection/variables')
        return response.data.data ?? []
    },

    searchVariables: async (key?: string): Promise<{key: string, type: string}[]> => {
        const response = await axios.get<Response<{key: string, type: string}[]>>('/collection/variables/search', {
            params: key ? { key } : undefined,
        })
        return response.data.data ?? []
    },
    
    resolveVariable: async (key: string): Promise<string> => {
        const response = await axios.get<Response<string>>('/collection/variables/resolve', {
            params: { key }
        })
        return response.data.data ?? ""
    },

    getPreScript: async (): Promise<string> => {
        const response = await axios.get<Response<string>>('/collection/pre-script')
        return response.data.data ?? ""
    },

    getAuth: async (): Promise<CollectionAuth | null> => {
        const response = await axios.get<Response<CollectionAuth | null>>(`/collection/auth`)
        return response.data.data ?? null
    },

    updateAuth: async (data: UpdateCollectionAuthRequest): Promise<CollectionAuth | null> => {
        const response = await axios.put<Response<CollectionAuth | null>>('/collection/auth', data)
        return response.data.data ?? null
    },

    updatePreScript: async (
        data: UpdateCollectionPreScriptRequest,
    ): Promise<UpdateCollectionPreScriptResponse> => {
        const response = await axios.put<Response<UpdateCollectionPreScriptResponse>>(
            '/collection/pre-script',
            {
                baseVersion: data.baseVersion,
                exec: data.script.split("\n"),
                type: data.type ?? "text/javascript",
            },
        )
        return response.data.data
    },

    createVariable: async (
        data: CreateCollectionVariableRequest,
    ): Promise<CreateCollectionVariableResponse> => {
        const response = await axios.post<Response<CreateCollectionVariableResponse>>(
            '/collection/variable',
            data,
        )
        return response.data.data
    },

    updateVariable: async (
        data: UpdateCollectionVariableRequest,
    ): Promise<CreateCollectionVariableResponse> => {
        const {id, ...payload} = data
        const response = await axios.put<Response<CreateCollectionVariableResponse>>(
            `/collection/variable/${id}`,
            payload,
        )
        return response.data.data
    },

    deleteVariable: async (
        data: DeleteCollectionVariableRequest,
    ): Promise<CreateCollectionVariableResponse> => {
        const response = await axios.delete<Response<CreateCollectionVariableResponse>>(
            `/collection/variable/${data.id}`,
            {data: {baseVersion: data.baseVersion}},
        )
        return response.data.data
    },

    selectBaseUrl: async (
        data: SelectBaseURLRequest,
    ): Promise<SelectBaseURLResponse> => {
        const response = await axios.put<Response<SelectBaseURLResponse>>(
            '/collection/select-base-url',
            data,
        )
        return response.data.data
    },

    getRequestTree: async (): Promise<RequestTree[]> => {
        const response = await axios.get<Response<RequestTree[]>>(`/restrequest/tree`)
        return response.data.data
    },

    updateTree: async (collectionId: string, tree: UpdateTreeItem[]): Promise<UpdateTreeResponse> => {
        const response = await axios.put<Response<UpdateTreeResponse>>(`/restrequest/tree/${collectionId}`, tree)
        return response.data.data
    },

    createRequest: async (
        collectionId: string,
        data?: {name?: string; parentId?: string; type?: "websocket" | "socketio"},
    ): Promise<{id: string; name: string; type?: "websocket" | "socketio"; method: string; version: string}> => {
        const response = await axios.post<Response<{id: string; name: string; type?: "websocket" | "socketio"; method: string; version: string}>>(
            `/restrequest/create-request/${collectionId}`,
            data ?? {},
        )
        return response.data.data
    },

    createFolder: async (
        collectionId: string,
        data: {name: string; parentId?: string},
    ): Promise<{id: string; name: string; version: string}> => {
        const response = await axios.post<Response<{id: string; name: string; version: string}>>(
            `/restrequest/create-folder/${collectionId}`,
            data,
        )
        return response.data.data
    },

    renameTreeItem: async (
        collectionId: string,
        itemId: string,
        name: string,
    ): Promise<{id: string; name: string; version: string}> => {
        const response = await axios.put<Response<{id: string; name: string; version: string}>>(
            `/restrequest/rename/${collectionId}/${itemId}`,
            {name},
        )
        return response.data.data
    },

    onNotifyChanges: (callback: (payload: NotifyChangesPayload) => void): (() => void) => {
        const handler = (payload: NotifyChangesPayload) => {
            callback(payload)
        }
        socketCollection.on(SOCKET_EVENTS.collectionRefresh, handler)
        return () => {
            socketCollection.off(SOCKET_EVENTS.collectionRefresh, handler)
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

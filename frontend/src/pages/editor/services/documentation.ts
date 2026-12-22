import {rpcInvoke, rpcStream} from "@/rpc/client.ts"
import {requireProtoField, toUiDocumentResponse, toUiDocumentTree} from "@/rpc/mappers.ts"

export interface DocumentTree {
    id: string
    name: string
    path: string
    category: "FOLD" | "DOC_MD" | "DOC_HTML" | "FILE" | string
    isActive: boolean
    show: boolean
    item?: DocumentTree[]
}

export interface DocumentResponse {
    id: string
    name: string
    path: string
    content: string
    version: string
}

export interface EditDocumentContentPayload {
    id: string
    content: string
    startPos: number
    lenght: number
}

export type DocumentToolbarAction =
    | {type: "undo"}
    | {type: "redo"}
    | {type: "toggle-source"}
    | {type: "format"; action: string}
    | {type: "heading"; level: 0 | 1 | 2 | 3 | 4 | 5 | 6}
    | {type: "bold"}
    | {type: "italic"}
    | {type: "strikethrough"}
    | {type: "code"}
    | {type: "list"; kind?: "ul" | "ol" | "task"}
    | {type: "link"}
    | {type: "image"}
    | {type: "table"; rows?: number; cols?: number}

export interface DocumentToolbarState {
    sourceMode: boolean
    canUndo: boolean
    canRedo: boolean
    headingLevel: 0 | 1 | 2 | 3 | 4 | 5 | 6
}

const TOOLBAR_ACTION_EVENT = "apitester:document-toolbar-action"
const TOOLBAR_STATE_EVENT = "apitester:document-toolbar-state"

export const dispatchDocumentToolbarAction = (action: DocumentToolbarAction) => {
    window.dispatchEvent(new CustomEvent<DocumentToolbarAction>(TOOLBAR_ACTION_EVENT, {detail: action}))
}

export const onDocumentToolbarAction = (handler: (action: DocumentToolbarAction) => void): (() => void) => {
    const listener = (event: Event) => {
        const custom = event as CustomEvent<DocumentToolbarAction>
        if (custom.detail) {
            handler(custom.detail)
        }
    }
    window.addEventListener(TOOLBAR_ACTION_EVENT, listener)
    return () => window.removeEventListener(TOOLBAR_ACTION_EVENT, listener)
}

export const dispatchDocumentToolbarState = (state: DocumentToolbarState) => {
    window.dispatchEvent(new CustomEvent<DocumentToolbarState>(TOOLBAR_STATE_EVENT, {detail: state}))
}

export const onDocumentToolbarState = (handler: (state: DocumentToolbarState) => void): (() => void) => {
    const listener = (event: Event) => {
        const custom = event as CustomEvent<DocumentToolbarState>
        if (custom.detail) {
            handler(custom.detail)
        }
    }
    window.addEventListener(TOOLBAR_STATE_EVENT, listener)
    return () => window.removeEventListener(TOOLBAR_STATE_EVENT, listener)
}

export const computeDocumentDiff = (
    prev: string,
    next: string,
): {content: string; startPos: number; lenght: number} => {
    let startPos = 0
    const minLen = Math.min(prev.length, next.length)
    while (startPos < minLen && prev.charCodeAt(startPos) === next.charCodeAt(startPos)) {
        startPos++
    }

    let suffixLen = 0
    const maxSuffix = minLen - startPos
    while (
        suffixLen < maxSuffix &&
        prev.charCodeAt(prev.length - 1 - suffixLen) === next.charCodeAt(next.length - 1 - suffixLen)
    ) {
        suffixLen++
    }

    return {
        content: next.slice(startPos, next.length - suffixLen),
        startPos,
        lenght: prev.length - startPos - suffixLen,
    }
}

export const documentTreeQueryKey = ["documentation", "tree"] as const
export const documentContentQueryKey = (id: string) => ["documentation", "content", id] as const

export const DocumentationServices = {
    getTree: async (): Promise<DocumentTree[]> => {
        const res = await rpcInvoke("DocumentationService", "getDocumentTree")
        return res.items.map(toUiDocumentTree)
    },

    getContent: async (id: string): Promise<DocumentResponse> => {
        const res = await rpcInvoke("DocumentationService", "getDocumentContent", {id})
        return toUiDocumentResponse(requireProtoField(res.document, "document"))
    },

    createDocument: async (name?: string, parentId?: string): Promise<DocumentResponse> => {
        const res = await rpcInvoke("DocumentationService", "createDocument", {
            name: name ?? "",
            parentId: parentId ?? "",
        })
        return toUiDocumentResponse(requireProtoField(res.document, "document"))
    },

    createFolder: async (name: string, parentId?: string): Promise<DocumentTree> => {
        const res = await rpcInvoke("DocumentationService", "createDocumentFolder", {
            name,
            parentId: parentId ?? "",
        })
        return toUiDocumentTree(requireProtoField(res.folder, "folder"))
    },

    renameDocument: async (id: string, name: string): Promise<DocumentResponse> => {
        const res = await rpcInvoke("DocumentationService", "renameDocument", {id, name})
        return toUiDocumentResponse(requireProtoField(res.document, "document"))
    },

    moveDocument: async (id: string, targetFolderId: string): Promise<DocumentResponse> => {
        const res = await rpcInvoke("DocumentationService", "moveDocument", {id, targetFolderId})
        return toUiDocumentResponse(requireProtoField(res.document, "document"))
    },

    deleteItem: async (id: string): Promise<string> => {
        const res = await rpcInvoke("DocumentationService", "deleteDocumentItem", {id})
        return res.message
    },

    emitContentEdit: (payload: EditDocumentContentPayload): void => {
        void rpcInvoke("DocumentationService", "editDocumentContent", {
            id: payload.id,
            content: payload.content,
            startPos: payload.startPos,
            length: payload.lenght,
        }).catch((err) => {
            console.error("Failed to save document edit", err)
        })
    },

    onDocumentRefresh: (callback: (refresh: boolean) => void): (() => void) => {
        let disposed = false
        let closeStream: (() => void) | null = null
        let retryTimer: ReturnType<typeof setTimeout> | null = null

        const connect = () => {
            if (disposed) return
            closeStream = rpcStream("DocumentationService", "watchDocumentationRefresh", {}, {
                onData: (ev) => {
                    if (ev.refresh) callback(true)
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

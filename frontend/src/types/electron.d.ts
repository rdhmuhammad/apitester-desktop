interface UpdateState {
    status: "idle" | "available" | "downloading" | "installing" | "error"
    version?: string
    progress?: number
    message?: string
}

type RpcConnectionState = "connecting" | "connected" | "disconnected" | "error"

interface RpcSerializedError {
    code: number
    message: string
    details: string
}

type RpcInvokeResult<T = unknown> =
    | {ok: true; data: T}
    | {ok: false; error: RpcSerializedError}

interface AppInfo {
    channel: "production" | "staging"
    productName: string
    version: string
}

interface ElectronAPI {
    getAppInfo?(): Promise<AppInfo>
    /** Defaults to a JSON filter; extensions are letters and digits, or "*". */
    openFileDialog(options?: {
        title?: string
        filters?: Array<{name: string; extensions: string[]}>
    }): Promise<{canceled: boolean; filePaths: string[]}>
    openFolderDialog(): Promise<{canceled: boolean; filePaths: string[]}>
    getPathForFile?(file: File): string
    readLocalFile?(filePath: string): Promise<{data: Uint8Array; name: string} | null>
    minimizeWindow(): void
    maximizeWindow(): void
    closeWindow(): void
    isMaximized(): Promise<boolean>
    openExternal(targetPathOrUrl: string): Promise<string>
    showItemInFolder(targetPath: string): Promise<boolean>
    getUpdateState(): Promise<UpdateState>
    checkForUpdate(): Promise<UpdateState>
    startUpdate(): Promise<UpdateState>
    onUpdateState(callback: (state: UpdateState) => void): () => void
    connectSocketSession(config: {
        key: string
        protocol: "websocket" | "socketio" | "graphql-ws"
        url: string
        headers: Record<string, string>
        listeners: string[]
        graphql?: {payload: Record<string, unknown>; connectionParams?: Record<string, unknown>; insecure?: boolean}
    }): Promise<void>
    disconnectSocketSession(key: string): Promise<void>
    updateSocketListeners(key: string, enabled: string[]): Promise<void>
    sendSocketMessage(key: string, message: {payload?: string; event?: string; args?: unknown[]; ack?: boolean}): Promise<unknown>
    onSocketSessionEvent(callback: (event: {key: string; kind: "status" | "incoming" | "error" | "sent" | "info"; status?: "connected" | "disconnected"; event?: string; payload?: string; message?: string}) => void): () => void
    rpc: {
        invoke<T = unknown>(service: string, method: string, payload?: unknown, callId?: string): Promise<RpcInvokeResult<T>>
        cancel(callId: string): void
        getState(): Promise<RpcConnectionState>
        onStateChange(callback: (state: RpcConnectionState) => void): () => void
        stream<T = unknown>(
            service: string,
            method: string,
            payload: unknown,
            handlers: {
                onData: (data: T) => void
                onError?: (err: RpcSerializedError) => void
                onEnd?: () => void
            },
        ): () => void
    }
}

interface Window {
    electronAPI: ElectronAPI
}

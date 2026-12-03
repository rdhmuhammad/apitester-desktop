interface UpdateState {
    status: "idle" | "available" | "downloading" | "installing" | "error"
    version?: string
    progress?: number
    message?: string
}

interface ElectronAPI {
    backendBaseUrl: string
    openFileDialog(): Promise<{canceled: boolean; filePaths: string[]}>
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
    connectSocketSession(config: {key: string; protocol: "websocket" | "socketio"; url: string; headers: Record<string, string>; listeners: string[]}): Promise<void>
    disconnectSocketSession(key: string): Promise<void>
    updateSocketListeners(key: string, enabled: string[]): Promise<void>
    sendSocketMessage(key: string, message: {payload?: string; event?: string; args?: unknown[]; ack?: boolean}): Promise<unknown>
    onSocketSessionEvent(callback: (event: {key: string; kind: "status" | "incoming" | "error"; status?: "connected" | "disconnected"; event?: string; payload?: string; message?: string}) => void): () => void
}

interface Window {
    electronAPI: ElectronAPI
}

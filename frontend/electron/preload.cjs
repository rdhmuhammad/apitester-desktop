const {contextBridge, ipcRenderer, webUtils} = require("electron")

contextBridge.exposeInMainWorld("electronAPI", {
    openFileDialog: (options) => ipcRenderer.invoke("open-file-dialog", options),
    openFolderDialog: () => ipcRenderer.invoke("open-folder-dialog"),
    getPathForFile: (file) => {
        try {
            return webUtils.getPathForFile(file) || ""
        } catch {
            return ""
        }
    },
    readLocalFile: (filePath) => ipcRenderer.invoke("read-local-file", filePath),
    minimizeWindow: () => ipcRenderer.send("window-minimize"),
    maximizeWindow: () => ipcRenderer.send("window-maximize"),
    closeWindow: () => ipcRenderer.send("window-close"),
    isMaximized: () => ipcRenderer.invoke("window-is-maximized"),
    openExternal: (targetPathOrUrl) => ipcRenderer.invoke("open-external", targetPathOrUrl),
    showItemInFolder: (targetPath) => ipcRenderer.invoke("show-item-in-folder", targetPath),
    getAppInfo: () => ipcRenderer.invoke("app-info"),
    getUpdateState: () => ipcRenderer.invoke("update-get-state"),
    checkForUpdate: () => ipcRenderer.invoke("update-check"),
    startUpdate: () => ipcRenderer.invoke("update-start"),
    onUpdateState: (callback) => {
        const listener = (_event, state) => callback(state)
        ipcRenderer.on("update-state", listener)
        return () => ipcRenderer.removeListener("update-state", listener)
    },
    connectSocketSession: (config) => ipcRenderer.invoke("socket-session-connect", config),
    disconnectSocketSession: (key) => ipcRenderer.invoke("socket-session-disconnect", key),
    updateSocketListeners: (key, enabled) => ipcRenderer.invoke("socket-session-listeners", key, enabled),
    sendSocketMessage: (key, message) => ipcRenderer.invoke("socket-session-send", key, message),
    onSocketSessionEvent: (callback) => {
        const listener = (_event, value) => callback(value)
        ipcRenderer.on("socket-session-event", listener)
        return () => ipcRenderer.removeListener("socket-session-event", listener)
    },
    rpc: {
        invoke: (service, method, payload, callId) =>
            ipcRenderer.invoke("rpc-invoke", {service, method, payload, callId}),
        cancel: (callId) => ipcRenderer.send("rpc-cancel", callId),
        getState: () => ipcRenderer.invoke("rpc-get-state"),
        onStateChange: (callback) => {
            const listener = (_event, state) => callback(state)
            ipcRenderer.on("rpc-state", listener)
            return () => ipcRenderer.removeListener("rpc-state", listener)
        },
        stream: (service, method, payload, handlers) => {
            const streamId = `s-${Date.now()}-${Math.random().toString(36).slice(2)}`
            const listener = (_event, msg) => {
                if (!msg || msg.streamId !== streamId) return
                if (msg.kind === "data") handlers.onData(msg.data)
                else if (msg.kind === "error") handlers.onError?.(msg.error)
                else if (msg.kind === "end") handlers.onEnd?.()
            }
            ipcRenderer.on("rpc-stream-event", listener)
            ipcRenderer.send("rpc-stream-open", {streamId, service, method, payload})
            return () => {
                ipcRenderer.removeListener("rpc-stream-event", listener)
                ipcRenderer.send("rpc-stream-close", streamId)
            }
        },
    },
})

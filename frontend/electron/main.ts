import {app, BrowserWindow, dialog, ipcMain, Menu, shell} from "electron"
import {readFile as fsReadFile} from "fs/promises"
import path from "path"
import {fileURLToPath} from "url"
import {resolveBackendPaths, startBackend, type BackendHandle} from "./backend.js"
import {channelConfig, resolveChannel} from "./channel.js"
import {createGrpcRpcClient, registerRpcIPC, type GrpcRpcClient} from "./rpcClient.js"
import {checkForUpdate, getUpdateState, initializeUpdater, startUpdate} from "./updater.js"
import {closeAllSocketSessions, registerSocketSessionIPC} from "./socketSessions.js"

const __dirname = path.dirname(fileURLToPath(import.meta.url))

const isDev = process.env.APITESTER_UI_MODE !== "dist" && (process.env.NODE_ENV === "development" || !app.isPackaged)

const releaseChannel = resolveChannel({env: process.env, appPath: app.getAppPath()})
const channelInfo = channelConfig(releaseChannel)

// Staging must not share production's user-data folder: it holds the single-instance lock, so a
// shared folder would make one app refuse to start while the other runs. Set before the lock below.
if (releaseChannel === "staging") {
    app.setName(channelInfo.productName)
    app.setPath("userData", path.join(app.getPath("appData"), channelInfo.productName))
}

if (process.env.APITESTER_USER_DATA_DIR) {
    app.setPath("userData", process.env.APITESTER_USER_DATA_DIR)
}

const gotInstanceLock = app.requestSingleInstanceLock()
if (!gotInstanceLock) {
    app.quit()
}

let mainWindow: BrowserWindow | null = null
let backend: BackendHandle | null = null
let rpcClient: GrpcRpcClient | null = null
let unregisterRpcIPC: (() => void) | null = null
let isQuitting = false

app.on("second-instance", () => {
    if (!mainWindow) return
    if (mainWindow.isMinimized()) mainWindow.restore()
    mainWindow.focus()
})

function createWindow() {
    if (!isDev) {
        Menu.setApplicationMenu(null)
    }

    mainWindow = new BrowserWindow({
        width: 1200,
        height: 800,
        minWidth: 1000,
        minHeight: 700,
        frame: false,
        title: channelInfo.productName,
        icon: isDev
            ? path.join(__dirname, "../public/app.ico")
            : path.join(__dirname, "../dist/app.ico"),
        webPreferences: {
            preload: path.join(__dirname, "preload.cjs"),
            contextIsolation: true,
            nodeIntegration: false,
            webSecurity: true,
        },
    })

    mainWindow.webContents.setWindowOpenHandler(({url}) => {
        if (/^(?:https?:\/\/|mailto:)/i.test(url)) {
            setImmediate(() => {
                void shell.openExternal(url).catch(error => console.error("Failed to open external link", error))
            })
        }
        return {action: "deny"}
    })

    if (isDev) {
        mainWindow.loadURL("http://localhost:5173")
        mainWindow.webContents.once("dom-ready", () => {
            mainWindow?.webContents.openDevTools();
        });
    } else {
        mainWindow.loadFile(path.join(__dirname, "../dist/index.html"))
    }

    mainWindow.on("closed", () => {
        closeAllSocketSessions()
        mainWindow = null
    })
    initializeUpdater(mainWindow, releaseChannel)
}

ipcMain.handle("update-get-state", () => getUpdateState())
ipcMain.handle("app-info", () => ({
    channel: releaseChannel,
    productName: channelInfo.productName,
    version: app.getVersion(),
}))
registerSocketSessionIPC(ipcMain)
ipcMain.handle("update-check", () => checkForUpdate())
ipcMain.handle("update-start", () => startUpdate())

// The renderer may name its own filters and title (for example a GraphQL schema
// import); anything malformed falls back to the JSON filter.
function fileDialogOptions(raw: unknown): {filters: Electron.FileFilter[]; title?: string} {
    const fallback = {filters: [{name: "JSON", extensions: ["json"]}]}
    if (!raw || typeof raw !== "object") return fallback
    const {filters, title} = raw as {filters?: unknown; title?: unknown}
    const validTitle = typeof title === "string" && title.length <= 100 ? title : undefined
    const validFilters = Array.isArray(filters) && filters.length > 0 && filters.length <= 6 && filters.every((filter) =>
        filter && typeof filter === "object"
        && typeof (filter as {name?: unknown}).name === "string"
        && (filter as {name: string}).name.length <= 60
        && Array.isArray((filter as {extensions?: unknown}).extensions)
        && (filter as {extensions: unknown[]}).extensions.length > 0
        && (filter as {extensions: unknown[]}).extensions.length <= 12
        && (filter as {extensions: unknown[]}).extensions.every((ext) => typeof ext === "string" && /^(\*|[A-Za-z0-9]{1,12})$/.test(ext)))
    return {
        filters: validFilters
            ? (filters as Electron.FileFilter[]).map(({name, extensions}) => ({name, extensions: [...extensions]}))
            : fallback.filters,
        ...(validTitle ? {title: validTitle} : {}),
    }
}

ipcMain.handle("open-file-dialog", async (_event, options?: unknown) => {
    const result = await dialog.showOpenDialog(mainWindow!, {
        properties: ["openFile"],
        ...fileDialogOptions(options),
    })
    return result
})

ipcMain.handle("open-folder-dialog", async () => {
    const result = await dialog.showOpenDialog(mainWindow!, {
        properties: ["openDirectory"],
    })
    return result
})

ipcMain.handle("read-local-file", async (_event, filePath: string) => {
    if (!filePath || typeof filePath !== "string") return null
    try {
        const buf = await fsReadFile(filePath)
        return {data: new Uint8Array(buf), name: path.basename(filePath)}
    } catch {
        return null
    }
})

ipcMain.on("window-minimize", () => {
    mainWindow?.minimize()
})

ipcMain.on("window-maximize", () => {
    if (mainWindow?.isMaximized()) {
        mainWindow.unmaximize()
    } else {
        mainWindow?.maximize()
    }
})

ipcMain.on("window-close", () => {
    mainWindow?.close()
})

ipcMain.handle("window-is-maximized", () => {
    return mainWindow?.isMaximized() ?? false
})

ipcMain.handle("open-external", async (_event, targetPathOrUrl: string) => {
    if (!targetPathOrUrl) return ""
    if (/^https?:\/\//i.test(targetPathOrUrl) || /^file:\/\//i.test(targetPathOrUrl)) {
        await shell.openExternal(targetPathOrUrl)
        return ""
    }
    return await shell.openPath(targetPathOrUrl)
})

ipcMain.handle("show-item-in-folder", (_event, targetPath: string) => {
    if (!targetPath) return false
    shell.showItemInFolder(path.normalize(targetPath))
    return true
})

app.whenReady().then(async () => {
    if (!gotInstanceLock) return

    const paths = resolveBackendPaths({
        isPackaged: app.isPackaged,
        moduleDir: __dirname,
        execPath: process.execPath,
        portableDir: process.env.PORTABLE_EXECUTABLE_DIR,
        channel: releaseChannel,
    })

    try {
        backend = await startBackend({
            ...paths,
            externalGrpcAddr: process.env.APITESTER_EXTERNAL_GRPC_ADDR,
            externalToken: process.env.APITESTER_LAUNCH_TOKEN,
            onFatalError: (err) => {
                if (isQuitting) return
                dialog.showErrorBox("Apitester Backend Error", err.message)
                app.quit()
            },
        })
    } catch (error) {
        const message = error instanceof Error ? error.message : String(error)
        dialog.showErrorBox("Failed to Start Apitester Backend", message)
        app.quit()
        return
    }

    if (backend.grpcTarget) {
        rpcClient = createGrpcRpcClient({target: backend.grpcTarget, token: backend.token})
        unregisterRpcIPC = registerRpcIPC(ipcMain, rpcClient, () => mainWindow?.webContents)
    }

    createWindow()
})

app.on("before-quit", (event) => {
    if (isQuitting || !backend) return
    event.preventDefault()
    isQuitting = true
    unregisterRpcIPC?.()
    unregisterRpcIPC = null
    rpcClient?.close()
    rpcClient = null
    void backend.stop().finally(() => {
        backend = null
        app.quit()
    })
})

app.on("window-all-closed", () => {
    if (process.platform !== "darwin") {
        app.quit()
    }
})

app.on("activate", () => {
    if (mainWindow === null && backend) {
        createWindow()
    }
})

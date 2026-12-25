import test from "node:test"
import assert from "node:assert/strict"
import {tmpdir} from "node:os"
import path from "node:path"
import {fileURLToPath} from "node:url"
import {createServer} from "vite"
import {_electron as electron} from "@playwright/test"
import electronBinary from "electron"
import {WebSocketServer} from "ws"
import http from "node:http"
import {Server as SocketIOServer} from "socket.io"
import * as grpc from "@grpc/grpc-js"
import {ProjectServiceService} from "../dist-electron/rpc/gen/apitester/v1/project.js"
import {TreeServiceService} from "../dist-electron/rpc/gen/apitester/v1/tree.js"
import {CollectionServiceService} from "../dist-electron/rpc/gen/apitester/v1/collection.js"
import {RestRequestServiceService} from "../dist-electron/rpc/gen/apitester/v1/restrequest.js"
import {DocumentationServiceService} from "../dist-electron/rpc/gen/apitester/v1/documentation.js"

const frontendDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..")

function startMockGrpcServer(state) {
    const server = new grpc.Server()
    server.addService(ProjectServiceService, {
        listProjects: (_call, cb) => cb(null, {projects: []}),
        openProject: (_call, cb) => cb(null, {}),
        selectProject: (_call, cb) => cb(null, {}),
        updateProject: (_call, cb) => cb(null, {}),
        deleteProject: (_call, cb) => cb(null, {message: "ok"}),
    })
    server.addService(TreeServiceService, {
        getRequestTree: (_call, cb) => cb(null, {
            items: [...state.requests.values()].map(r => ({
                id: r.id,
                name: r.name,
                type: r.type ?? "",
                method: r.method ?? "",
                category: "REQ",
                isActive: false,
                item: [],
            })),
        }),
        getTestSuiteTree: (_call, cb) => cb(null, {items: []}),
    })
    server.addService(CollectionServiceService, {
        listCollections: (_call, cb) => cb(null, {collections: []}),
        startWatching: (_call, cb) => cb(null, {status: {watching: false, projectId: ""}}),
        stopWatching: (_call, cb) => cb(null, {message: "ok"}),
        getVariables: (_call, cb) => cb(null, {variables: state.getVariables().map(v => ({...v, isSelected: Boolean(v.isSelected)}))}),
        searchVariables: (_call, cb) => cb(null, {variables: []}),
        resolveVariable: (_call, cb) => cb(null, {value: ""}),
        getPreScript: (_call, cb) => cb(null, {script: ""}),
        updatePreScript: (_call, cb) => cb(null, {script: "", version: String(state.bumpVersion())}),
        getCollectionAuth: (_call, cb) => cb(null, {auth: undefined}),
        updateCollectionAuth: (_call, cb) => cb(null, {auth: undefined}),
        createCollection: (_call, cb) => cb(null, {}),
        updateCollection: (_call, cb) => cb(null, {}),
        deleteCollection: (_call, cb) => cb(null, {message: "ok"}),
        selectCollection: (_call, cb) => cb(null, {}),
        getActiveCollection: (_call, cb) => cb(null, {
            collection: {id: "collection-1", projectId: "", name: "Socket tests", description: "", version: "1", path: "", testsuiteId: "", isSelected: true},
        }),
        createVariable: (_call, cb) => cb(null, {version: "1"}),
        updateVariable: (_call, cb) => cb(null, {version: "1"}),
        deleteVariable: (_call, cb) => cb(null, {version: "1"}),
        selectBaseUrl: (call, cb) => {
            const selectedId = call.request.id
            const nextVars = state.getVariables().map(v => v.category === "BASE_URL" ? {...v, isSelected: v.id === selectedId} : v)
            state.setVariables(nextVars)
            const chosen = nextVars.find(v => v.id === selectedId)
            cb(null, {variable: chosen ? {...chosen, isSelected: Boolean(chosen.isSelected)} : undefined, version: String(state.bumpVersion())})
        },
        watchCollectionRefresh: (call) => {
            call.on("cancelled", () => call.end())
        },
    })
    server.addService(RestRequestServiceService, {
        getMockData: (_call, cb) => cb(null, {value: ""}),
        createRestRequest: (call, cb) => {
            const req = call.request
            const doc = {
                id: req.type === "socketio" ? "io-1" : "ws-1",
                name: req.type === "socketio" ? "Chat" : "Echo",
                type: req.type,
                method: "",
                url: {raw: "", protocol: "", host: [], port: "", path: [], query: [], hash: "", variable: []},
                headers: [],
                query: [],
                preScript: "",
                script: "",
                responses: [],
                messages: [],
                listeners: [],
                version: String(state.bumpVersion()),
            }
            state.requests.set(doc.id, doc)
            cb(null, {request: doc})
        },
        createRestFolder: (_call, cb) => cb(null, {folder: {id: "f-1", name: "Folder", version: "1"}}),
        renameTreeItem: (_call, cb) => cb(null, {folder: {id: "f-1", name: "Renamed", version: "1"}}),
        getRestRequest: (call, cb) => cb(null, {request: state.requests.get(call.request.requestId)}),
        updateSocketRequest: (call, cb) => {
            const r = call.request
            const prev = state.requests.get(r.requestId) ?? {id: r.requestId, name: "", type: "", method: "", query: [], preScript: "", script: "", responses: []}
            const next = {...prev, url: r.url ?? prev.url, headers: r.headers ?? [], messages: r.messages ?? [], listeners: r.listeners ?? [], version: String(state.bumpVersion())}
            state.requests.set(r.requestId, next)
            cb(null, {request: next})
        },
        deleteRestRequest: (call, cb) => {
            const existing = state.requests.get(call.request.requestId)
            state.requests.delete(call.request.requestId)
            cb(null, {request: existing})
        },
        updateRequestTree: (_call, cb) => cb(null, {item: [], version: "1"}),
        updateMethod: (_call, cb) => cb(null, {}),
        updateName: (_call, cb) => cb(null, {}),
        updateUrl: (_call, cb) => cb(null, {}),
        editPathVariable: (_call, cb) => cb(null, {}),
        updateHeaders: (_call, cb) => cb(null, {}),
        updateRequestAuth: (_call, cb) => cb(null, {}),
        updateQuery: (_call, cb) => cb(null, {}),
        updateJsonBody: (_call, cb) => cb(null, {}),
        updateFormDataBody: (_call, cb) => cb(null, {}),
        updatePostRequestScript: (_call, cb) => cb(null, {}),
        saveResponse: (_call, cb) => cb(null, {}),
        savePostRequestScript: (_call, cb) => cb(null, {}),
    })
    server.addService(DocumentationServiceService, {
        getDocumentTree: (_call, cb) => cb(null, {items: []}),
        getDocumentContent: (_call, cb) => cb(null, {}),
        createDocument: (_call, cb) => cb(null, {}),
        createDocumentFolder: (_call, cb) => cb(null, {}),
        renameDocument: (_call, cb) => cb(null, {}),
        moveDocument: (_call, cb) => cb(null, {}),
        deleteDocumentItem: (_call, cb) => cb(null, {message: "ok"}),
        editDocumentContent: (_call, cb) => cb(null, {}),
        watchDocumentationRefresh: (call) => {
            call.on("cancelled", () => call.end())
        },
    })
    return new Promise((resolve, reject) => {
        server.bindAsync("127.0.0.1:0", grpc.ServerCredentials.createInsecure(), (err, port) => {
            if (err) reject(err)
            else resolve({server, addr: `127.0.0.1:${port}`})
        })
    })
}

test("socket editor creates, saves, connects, sends and receives", {timeout: 90000}, async () => {
    let vite
    if (!(await fetch("http://localhost:5173/").catch(() => null))?.ok) {
        vite = await createServer({root: frontendDir, server: {port: 5173, host: "localhost", strictPort: true}})
        await vite.listen()
    }
    const echo = new WebSocketServer({port: 0, host: "127.0.0.1"})
    await new Promise(resolve => echo.once("listening", resolve))
    let handshakeHeader
    let echoPeer
    echo.on("connection", (socket, request) => {
        echoPeer = socket
        handshakeHeader = request.headers["x-token"]
        socket.on("message", data => socket.send(data.toString()))
    })
    const port = echo.address().port
    const ioHTTP = http.createServer()
    const ioServer = new SocketIOServer(ioHTTP)
    let ioHeader
    let ioPeer
    ioServer.on("connection", socket => {
        ioPeer = socket
        ioHeader = socket.handshake.headers["x-token"]
        socket.on("chat", (payload, count, ack) => {
            ack({text: payload.text, count})
            socket.emit("reply", "first reply")
        })
    })
    await new Promise(resolve => ioHTTP.listen(0, "127.0.0.1", resolve))
    const ioPort = ioHTTP.address().port
    let variables = [
        {id: "base-ws", key: "base_url", value: `ws://127.0.0.1:${port}`, category: "BASE_URL", type: "string", isSelected: true},
        {id: "base-io", key: "base_url_1", value: `http://127.0.0.1:${ioPort}`, category: "BASE_URL", type: "string", isSelected: false},
        {id: "ws-token", key: "wsToken", value: "desktop-secret", category: "", type: "string"},
        {id: "io-token", key: "ioToken", value: "socketio-secret", category: "", type: "string"},
        {id: "message", key: "message", value: "hello", category: "", type: "string"},
    ]
    const requests = new Map()
    let version = 0
    const mockGrpc = await startMockGrpcServer({
        requests,
        getVariables: () => variables,
        setVariables: (next) => { variables = next },
        bumpVersion: () => ++version,
    })
    let app
    try {
        app = await electron.launch({
            executablePath: electronBinary,
            args: ["."],
            cwd: frontendDir,
            env: {
                ...process.env,
                NODE_ENV: "development",
                APITESTER_EXTERNAL_GRPC_ADDR: mockGrpc.addr,
            },
        })
        const page = await app.firstWindow()
        page.on("console", msg => { if (msg.type() === "error") console.error("renderer console.error:", msg.text()) })
        page.on("pageerror", err => console.error("renderer pageerror:", err))
        page.setDefaultTimeout(15000)
        await page.waitForLoadState("domcontentloaded")
        // In dev mode main.ts docks DevTools on dom-ready, leaving the page ~645px wide: below the md
        // breakpoint, so <main> loses md:pl-64 and the fixed w-64 sidebar covers the editor tabs.
        // Production never opens DevTools; close them, now or when they open. (maximize() is a no-op
        // under xvfb-run: there is no window manager.)
        await app.evaluate(({BrowserWindow}) => {
            const {webContents} = BrowserWindow.getAllWindows()[0]
            webContents.on("devtools-opened", () => webContents.closeDevTools())
            if (webContents.isDevToolsOpened()) webContents.closeDevTools()
        })
        await page.getByRole("button", {name: "New Tab"}).click()
        await page.getByRole("menuitem", {name: "New WebSocket"}).click()
        await page.getByRole("textbox", {name: "Endpoint path"}).fill("/echo")
        await page.getByRole("button", {name: "Add message"}).click()
        await page.getByRole("textbox", {name: "Message payload"}).fill("hello")
        await page.getByRole("tab", {name: "Headers", exact: true}).click()
        await page.getByRole("textbox", {name: "New header name"}).fill("X-Token")
        await page.getByRole("textbox", {name: "New header value"}).fill("{{wsToken}}")
        await page.getByRole("textbox", {name: "New header description"}).fill("Handshake token")
        await page.getByRole("button", {name: "Add header"}).click()
        await page.getByRole("tab", {name: "Messages", exact: true}).click()
        await page.getByRole("button", {name: "Connect", exact: true}).click()
        await page.getByRole("button", {name: "Disconnect"}).waitFor()
        assert.equal(handshakeHeader, "desktop-secret")
        await page.getByRole("button", {name: "Send", exact: true}).click()
        await page.getByText("received", {exact: true}).waitFor()
        assert.equal(requests.get("ws-1").messages[0].payload, "hello")
        assert.equal(requests.get("ws-1").headers[0].description, "Handshake token")
        assert.equal(requests.get("ws-1").url.raw, "/echo")
        console.log("WebSocket editor passed")

        await page.getByRole("button", {name: "New Tab"}).click()
        await page.getByRole("menuitem", {name: "New Socket.IO"}).click()
        await page.getByRole("combobox", {name: "Base URL"}).click()
        await page.getByRole("option", {name: `http://127.0.0.1:${ioPort}`}).click()
        await page.getByRole("combobox", {name: "Base URL"}).getByText(`http://127.0.0.1:${ioPort}`).waitFor()
        await page.getByRole("button", {name: "Add message"}).click()
        await page.getByRole("textbox", {name: "Event name"}).fill("chat")
        await page.getByRole("textbox", {name: "Event arguments"}).fill('[{"text":"{{message}}"}, 7]')
        await page.getByRole("checkbox", {name: "Wait for acknowledgement"}).check()
        await page.getByRole("tab", {name: "Headers", exact: true}).click()
        await page.getByRole("textbox", {name: "New header name"}).fill("X-Token")
        await page.getByRole("textbox", {name: "New header value"}).fill("{{ioToken}}")
        await page.getByRole("button", {name: "Add header"}).click()
        await page.getByRole("tab", {name: "Listeners", exact: true}).click()
        await page.getByRole("textbox", {name: "New listener event"}).fill("reply")
        await page.getByRole("button", {name: "Add listener"}).click()
        await page.getByRole("tab", {name: "Messages", exact: true}).click()
        await page.getByRole("button", {name: "Connect", exact: true}).click()
        await page.getByRole("button", {name: "Disconnect"}).waitFor()
        console.log("Socket.IO connected")
        assert.equal(ioHeader, "socketio-secret")
        await page.getByRole("button", {name: "Send", exact: true}).click()
        await page.getByText("Ack", {exact: true}).waitFor()
        await page.getByText("first reply", {exact: true}).waitFor()
        assert.deepEqual(requests.get("io-1").messages[0].args, [{text: "{{message}}"}, 7])
        assert.equal(requests.get("io-1").messages[0].ack, true)
        console.log("Socket.IO send and Ack passed")

        await page.getByRole("tab", {name: /Echo/}).click()
        echoPeer.send("background websocket")
        ioPeer.emit("reply", "background socketio")
        await page.getByText("background websocket", {exact: true}).waitFor()
        await page.getByRole("tab", {name: /Chat/}).click()
        await page.getByText("background socketio", {exact: true}).waitFor()
        console.log("Background events passed")
        const screenshot = path.join(tmpdir(), "apitester-socket-ui.png")
        await page.screenshot({path: screenshot, fullPage: true})
        console.log(`Screenshot: ${screenshot}`)
        const disconnected = new Promise(resolve => ioPeer.once("disconnect", resolve))
        await page.locator("header").getByRole("button", {name: "Delete request"}).click()
        await page.getByRole("alertdialog").getByRole("button", {name: "Delete request"}).click()
        await disconnected
        await page.getByRole("tab", {name: /Chat/}).waitFor({state: "detached"})
        assert.equal(requests.has("io-1"), false)
    } finally {
        await app?.close()
        mockGrpc.server.forceShutdown()
        await new Promise(resolve => echo.close(resolve))
        await new Promise(resolve => ioServer.close(resolve))
        if (ioHTTP.listening) await new Promise(resolve => ioHTTP.close(resolve))
        await vite?.close()
    }
})

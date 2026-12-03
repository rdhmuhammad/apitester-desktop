import test from "node:test"
import assert from "node:assert/strict"
import {tmpdir} from "node:os"
import path from "node:path"
import {fileURLToPath} from "node:url"
import {readFileSync} from "node:fs"
import {createServer} from "vite"
import {_electron as electron} from "@playwright/test"
import electronBinary from "electron"
import {WebSocketServer} from "ws"
import http from "node:http"
import {Server as SocketIOServer} from "socket.io"

const frontendDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..")
const developmentPort = readFileSync(path.join(frontendDir, "../.env.stag"), "utf8").match(/^APP_PORT\s*=\s*(\d+)\s*$/m)?.[1]
assert.ok(developmentPort, "Development APP_PORT must be configured")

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
    let app
    try {
        app = await electron.launch({executablePath: electronBinary, args: ["."], cwd: frontendDir, env: {...process.env, NODE_ENV: "development"}})
        const page = await app.firstWindow()
        page.setDefaultTimeout(15000)
        await page.route(`http://localhost:${developmentPort}/api/v1/**`, async route => {
            const url = new URL(route.request().url())
            const pathname = url.pathname
            let data = null
            if (pathname === "/api/v1/collection/get-active") data = {id: "collection-1", name: "Socket tests", description: "", version: "1"}
            else if (pathname === "/api/v1/collection/list") data = []
            else if (pathname === "/api/v1/collection/variables") data = variables
            else if (pathname === "/api/v1/collection/select-base-url" && route.request().method() === "PUT") {
                const selectedId = route.request().postDataJSON().id
                variables = variables.map(variable => variable.category === "BASE_URL" ? {...variable, isSelected: variable.id === selectedId} : variable)
                data = {variable: variables.find(variable => variable.id === selectedId), version: String(++version)}
            }
            else if (pathname === "/api/v1/collection/auth") data = null
            else if (pathname === "/api/v1/collection/pre-script") data = ""
            else if (pathname.endsWith("/tree")) data = [...requests.values()].map(request => ({id: request.id, name: request.name, type: request.type, category: "REQ", isActive: false}))
            else if (pathname.startsWith("/api/v1/restrequest/create-request/") && route.request().method() === "POST") {
                const body = route.request().postDataJSON()
                data = {id: body.type === "socketio" ? "io-1" : "ws-1", name: body.type === "socketio" ? "Chat" : "Echo", type: body.type, method: "", url: {raw: "", host: [], path: [], query: []}, headers: [], messages: [], listeners: [], query: [], script: "", version: String(++version)}
                requests.set(data.id, data)
            } else if (pathname.startsWith("/api/v1/restrequest/socket/collection-1/") && route.request().method() === "PUT") {
                const id = pathname.split("/").at(-1)
                data = {...requests.get(id), ...route.request().postDataJSON(), version: String(++version)}
                requests.set(id, data)
            } else if (pathname.startsWith("/api/v1/restrequest/collection-1/") && route.request().method() === "DELETE") {
                const id = pathname.split("/").at(-1)
                data = requests.get(id)
                requests.delete(id)
            } else if (pathname.startsWith("/api/v1/restrequest/collection-1/")) data = requests.get(pathname.split("/").at(-1))
            else data = []
            await route.fulfill({status: 200, contentType: "application/json", body: JSON.stringify({data, message: "ok"})})
        })
        await page.reload()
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
        await new Promise(resolve => echo.close(resolve))
        await new Promise(resolve => ioServer.close(resolve))
        if (ioHTTP.listening) await new Promise(resolve => ioHTTP.close(resolve))
        await vite?.close()
    }
})

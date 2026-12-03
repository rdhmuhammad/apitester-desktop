import test from "node:test"
import assert from "node:assert/strict"
import http from "node:http"
import {setTimeout as delay} from "node:timers/promises"
import {WebSocketServer} from "ws"
import {Server as SocketIOServer} from "socket.io"
import {closeAllSocketSessions, registerSocketSessionIPC} from "../dist-electron/socketSessions.js"

const handlers = new Map()
registerSocketSessionIPC({handle: (name, handler) => handlers.set(name, handler)})
const events = []
const sender = {isDestroyed: () => false, send: (_channel, event) => events.push(event)}
const invoke = (name, ...args) => handlers.get(name)({sender}, ...args)
const waitFor = async (predicate) => {
    for (let attempt = 0; attempt < 200; attempt++) {
        const result = predicate()
        if (result) return result
        await delay(10)
    }
    throw new Error("Timed out waiting for socket event")
}
const listen = async (server) => {
    await new Promise(resolve => server.listen(0, "127.0.0.1", resolve))
    return server.address().port
}
const close = (server) => new Promise(resolve => server.close(resolve))

test("WebSocket headers, messages, Socket.IO listeners and acknowledgements", async () => {
    const wsHTTP = http.createServer()
    const wsServer = new WebSocketServer({server: wsHTTP})
    let wsHeader
    wsServer.on("connection", (socket, request) => {
        wsHeader = request.headers["x-token"]
        socket.on("message", data => socket.send(data.toString()))
    })
    const wsPort = await listen(wsHTTP)

    const ioHTTP = http.createServer()
    const ioServer = new SocketIOServer(ioHTTP)
    let ioHeader
    let ioPeer
    ioServer.on("connection", socket => {
        ioPeer = socket
        ioHeader = socket.handshake.headers["x-token"]
        socket.on("chat", (payload, count, ack) => {
            ack({received: payload, count})
            socket.emit("allowed", {text: "seen"})
            socket.emit("ignored", {text: "hidden"})
        })
    })
    const ioPort = await listen(ioHTTP)

    try {
        await invoke("socket-session-connect", {key: "ws", protocol: "websocket", url: `ws://127.0.0.1:${wsPort}`, headers: {"X-Token": "websocket-secret"}, listeners: []})
        await waitFor(() => events.some(event => event.key === "ws" && event.status === "connected"))
        assert.equal(wsHeader, "websocket-secret")
        await invoke("socket-session-send", "ws", {payload: "hello"})
        await waitFor(() => events.some(event => event.key === "ws" && event.kind === "incoming" && event.payload === "hello"))

        await invoke("socket-session-connect", {key: "io", protocol: "socketio", url: `http://127.0.0.1:${ioPort}`, headers: {"X-Token": "socketio-secret"}, listeners: ["allowed"]})
        await waitFor(() => events.some(event => event.key === "io" && event.status === "connected"))
        assert.equal(ioHeader, "socketio-secret")
        const ack = await invoke("socket-session-send", "io", {event: "chat", args: [{text: "hello"}, 42], ack: true})
        assert.deepEqual(ack, {received: {text: "hello"}, count: 42})
        await waitFor(() => events.some(event => event.key === "io" && event.event === "allowed"))
        assert.equal(events.some(event => event.key === "io" && event.event === "ignored"), false)

        await invoke("socket-session-listeners", "io", ["ignored"])
        ioPeer.emit("allowed", "skip")
        ioPeer.emit("ignored", "show")
        await waitFor(() => events.some(event => event.key === "io" && event.event === "ignored"))
        assert.equal(events.filter(event => event.key === "io" && event.event === "allowed").length, 1)
    } finally {
        closeAllSocketSessions()
        wsServer.close()
        await close(wsHTTP)
        await new Promise(resolve => ioServer.close(resolve))
        if (ioHTTP.listening) await close(ioHTTP)
    }
})

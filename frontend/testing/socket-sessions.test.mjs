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

const startGraphQLWSServer = async (options = {}) => {
    const {useServer} = await import("graphql-ws/use/ws")
    const {buildSchema} = await import("graphql")
    const schema = buildSchema(`
        type Query { hello: String }
        type Subscription { countdown(from: Int!): Int!  ticker: Int! }
    `)
    const roots = {
        subscription: {
            countdown: async function* ({from}) {
                for (let i = from; i >= 0; i--) {
                    await delay(5)
                    yield {countdown: i}
                }
            },
            ticker: async function* () {
                for (let i = 0; ; i++) {
                    await delay(20)
                    yield {ticker: i}
                }
            },
        },
    }
    const httpServer = http.createServer()
    const wss = new WebSocketServer({server: httpServer, path: "/graphql"})
    const seen = {protocols: [], handshakeAuth: [], params: [], completed: [], clientMessages: []}
    wss.on("connection", (socket, request) => {
        seen.protocols.push(socket.protocol)
        seen.handshakeAuth.push(request.headers.authorization)
        seen.contentType = request.headers["content-type"]
        socket.on("message", data => {
            const {type, id} = JSON.parse(data.toString())
            seen.clientMessages.push({type, id})
        })
    })
    const disposable = useServer({
        schema,
        roots,
        onConnect: (ctx) => {
            seen.params.push(ctx.connectionParams)
            return options.onConnect ? options.onConnect(ctx) : true
        },
        onComplete: (_ctx, id) => { seen.completed.push(id) },
    }, wss)
    const port = await listen(httpServer)
    return {
        url: `ws://127.0.0.1:${port}/graphql`,
        seen,
        close: async () => {
            await disposable.dispose()
            await close(httpServer)
        },
    }
}

const keyEvents = (key) => events.filter(event => event.key === key)

test("GraphQL subscription over graphql-transport-ws: handshake, connection_init, next, server complete", async () => {
    const server = await startGraphQLWSServer()
    try {
        await invoke("socket-session-connect", {
            key: "gql-countdown",
            protocol: "graphql-ws",
            url: server.url,
            headers: {Authorization: "Bearer t1", "Content-Type": "application/json", Host: "ignored.example"},
            listeners: [],
            graphql: {
                payload: {query: "subscription Count($from: Int!) { countdown(from: $from) }", variables: {from: 2}, operationName: "Count"},
                connectionParams: {Authorization: "Bearer t1", headers: {Authorization: "Bearer t1"}},
            },
        })
        await waitFor(() => keyEvents("gql-countdown").some(event => event.status === "disconnected"))
        const received = keyEvents("gql-countdown").filter(event => event.kind === "incoming").map(event => JSON.parse(event.payload))
        assert.deepEqual(received, [{data: {countdown: 2}}, {data: {countdown: 1}}, {data: {countdown: 0}}])
        assert.ok(keyEvents("gql-countdown").some(event => event.kind === "status" && event.status === "connected"))
        assert.ok(keyEvents("gql-countdown").some(event => event.kind === "sent" && JSON.parse(event.payload).operationName === "Count"))
        assert.ok(keyEvents("gql-countdown").some(event => event.kind === "info" && /completed/.test(event.payload)))
        assert.equal(keyEvents("gql-countdown").some(event => event.kind === "error"), false)
        assert.deepEqual(server.seen.protocols, ["graphql-transport-ws"])
        assert.deepEqual(server.seen.handshakeAuth, ["Bearer t1"])
        assert.equal(server.seen.contentType, undefined)
        assert.deepEqual(server.seen.params, [{Authorization: "Bearer t1", headers: {Authorization: "Bearer t1"}}])
    } finally {
        closeAllSocketSessions()
        await server.close()
    }
})

test("GraphQL subscription stop sends complete; rejected init and GraphQL errors are reported", async () => {
    const server = await startGraphQLWSServer({onConnect: (ctx) => ctx.connectionParams?.token !== "bad"})
    try {
        // Stop: the client completes the operation before closing.
        await invoke("socket-session-connect", {
            key: "gql-ticker", protocol: "graphql-ws", url: server.url, headers: {}, listeners: [],
            graphql: {payload: {query: "subscription { ticker }", variables: {}}},
        })
        await waitFor(() => keyEvents("gql-ticker").filter(event => event.kind === "incoming").length >= 2)
        await invoke("socket-session-disconnect", "gql-ticker")
        await waitFor(() => server.seen.completed.includes("1"))
        assert.deepEqual(server.seen.clientMessages.map(message => message.type), ["connection_init", "subscribe", "complete"])
        assert.equal(server.seen.clientMessages[2].id, "1")

        // Rejected connection_init: the server closes with 4403.
        await invoke("socket-session-connect", {
            key: "gql-denied", protocol: "graphql-ws", url: server.url, headers: {}, listeners: [],
            graphql: {payload: {query: "subscription { ticker }"}, connectionParams: {token: "bad"}},
        })
        await waitFor(() => keyEvents("gql-denied").some(event => event.status === "disconnected"))
        assert.ok(keyEvents("gql-denied").some(event => event.kind === "error" && /4403 Forbidden/.test(event.message)))
        assert.equal(keyEvents("gql-denied").some(event => event.status === "connected"), false)

        // A validation error ends the operation.
        await invoke("socket-session-connect", {
            key: "gql-invalid", protocol: "graphql-ws", url: server.url, headers: {}, listeners: [],
            graphql: {payload: {query: "subscription { nope }"}},
        })
        await waitFor(() => keyEvents("gql-invalid").some(event => event.status === "disconnected"))
        assert.ok(keyEvents("gql-invalid").some(event => event.kind === "error" && /nope/.test(event.message)))
    } finally {
        closeAllSocketSessions()
        await server.close()
    }
})

test("GraphQL subscription to a plain WebSocket server explains the missing subprotocol", async () => {
    const httpServer = http.createServer()
    const wss = new WebSocketServer({server: httpServer, handleProtocols: () => false})
    const port = await listen(httpServer)
    try {
        await invoke("socket-session-connect", {
            key: "gql-plain", protocol: "graphql-ws", url: `ws://127.0.0.1:${port}`, headers: {}, listeners: [],
            graphql: {payload: {query: "subscription { tick }"}},
        })
        await waitFor(() => keyEvents("gql-plain").some(event => event.status === "disconnected"))
        assert.ok(keyEvents("gql-plain").some(event => event.kind === "error" && /Is this a GraphQL WebSocket endpoint/.test(event.message)))
    } finally {
        closeAllSocketSessions()
        wss.close()
        await close(httpServer)
    }
})

test("GraphQL subscription over the legacy subscriptions-transport-ws protocol", async () => {
    const httpServer = http.createServer()
    const received = []
    const wss = new WebSocketServer({
        server: httpServer,
        handleProtocols: (protocols) => (protocols.has("graphql-ws") ? "graphql-ws" : false),
    })
    wss.on("connection", (socket) => {
        socket.on("message", (data) => {
            const message = JSON.parse(data.toString())
            received.push(message)
            if (message.type === "connection_init") {
                socket.send(JSON.stringify({type: "connection_ack"}))
                socket.send(JSON.stringify({type: "ka"}))
            }
            if (message.type === "start") {
                socket.send(JSON.stringify({id: message.id, type: "data", payload: {data: {tick: 1}}}))
                socket.send(JSON.stringify({id: message.id, type: "complete"}))
            }
        })
    })
    const port = await listen(httpServer)
    try {
        await invoke("socket-session-connect", {
            key: "gql-legacy", protocol: "graphql-ws", url: `ws://127.0.0.1:${port}`, headers: {}, listeners: [],
            graphql: {payload: {query: "subscription { tick }", variables: {}}, connectionParams: {a: 1}},
        })
        await waitFor(() => keyEvents("gql-legacy").some(event => event.status === "disconnected"))
        assert.deepEqual(keyEvents("gql-legacy").filter(event => event.kind === "incoming").map(event => JSON.parse(event.payload)), [{data: {tick: 1}}])
        assert.ok(keyEvents("gql-legacy").some(event => event.kind === "info" && /subscriptions-transport-ws/.test(event.payload)))
        await waitFor(() => received.some(message => message.type === "connection_terminate"))
        assert.deepEqual(received.map(message => message.type).slice(0, 2), ["connection_init", "start"])
        assert.deepEqual(received[0].payload, {a: 1})
        assert.deepEqual(received[1].payload, {query: "subscription { tick }", variables: {}})
    } finally {
        closeAllSocketSessions()
        wss.close()
        await close(httpServer)
    }
})

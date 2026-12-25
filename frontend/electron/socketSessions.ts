import type {IpcMain, WebContents} from "electron"
import WebSocket from "ws"
import {io, type Socket} from "socket.io-client"

type Protocol = "websocket" | "socketio" | "graphql-ws"
type GraphQLOptions = {
    /** The subscribe payload: {query, variables, operationName?}. */
    payload: Record<string, unknown>
    /** The connection_init payload. */
    connectionParams?: Record<string, unknown>
    /** Skip TLS certificate checks, matching the HTTP request's setting. */
    insecure?: boolean
}
type Connection = {
    key: string
    protocol: Protocol
    url: string
    headers: Record<string, string>
    listeners: string[]
    graphql?: GraphQLOptions
}
type Session = {owner: WebContents; close: () => void; send: (message: Outgoing) => Promise<unknown>; listeners: Set<string>}
type Outgoing = {payload?: string; event?: string; args?: unknown[]; ack?: boolean}

const sessions = new Map<string, Session>()

const publish = (key: string, session: Session, data: Record<string, unknown>) => {
    if (sessions.get(key) === session && !session.owner.isDestroyed()) {
        session.owner.send("socket-session-event", {key, ...data})
    }
}

const closeSession = (key: string) => {
    const session = sessions.get(key)
    if (!session) return
    sessions.delete(key)
    session.close()
}

export const closeAllSocketSessions = () => {
    for (const key of sessions.keys()) closeSession(key)
}

// GraphQL subscriptions offer both WebSocket subprotocols and let the server
// pick: "graphql-transport-ws" (the graphql-ws library) and the legacy
// subscriptions-transport-ws protocol, whose subprotocol is "graphql-ws".
const GRAPHQL_SUBPROTOCOLS = ["graphql-transport-ws", "graphql-ws"]
const GRAPHQL_ACK_TIMEOUT_MS = 10_000
const GRAPHQL_SUBSCRIPTION_ID = "1"
const GRAPHQL_CLOSE_REASONS: Record<number, string> = {
    4400: "Bad request",
    4401: "Unauthorized",
    4403: "Forbidden",
    4406: "Subprotocol not acceptable",
    4408: "Connection initialisation timeout",
    4409: "Subscriber already exists",
    4429: "Too many initialisation requests",
    4500: "Internal server error",
}
// Headers the WebSocket handshake sets itself (or that make no sense on it).
const RESERVED_HANDSHAKE_HEADERS = new Set([
    "host", "connection", "upgrade", "content-length", "content-type", "transfer-encoding",
    "sec-websocket-key", "sec-websocket-version", "sec-websocket-extensions",
    "sec-websocket-protocol", "sec-websocket-accept",
])

type GraphQLServerMessage = {type?: unknown; id?: unknown; payload?: unknown}

const describe = (value: unknown) => typeof value === "string" ? value : JSON.stringify(value, null, 2) ?? ""

const connectGraphQL = (config: Connection, owner: WebContents): Session => {
    const options: GraphQLOptions = config.graphql ?? {payload: {}}
    const headers = Object.fromEntries(
        Object.entries(config.headers ?? {}).filter(([key]) => !RESERVED_HANDSHAKE_HEADERS.has(key.toLowerCase())),
    )
    const ws = new WebSocket(config.url, GRAPHQL_SUBPROTOCOLS, {
        headers,
        rejectUnauthorized: !options.insecure,
        handshakeTimeout: 15_000,
    })
    let legacy = false
    let acknowledged = false
    let completed = false
    let ackTimer: ReturnType<typeof setTimeout> | undefined
    const sendJSON = (message: Record<string, unknown>) => {
        if (ws.readyState === WebSocket.OPEN) ws.send(JSON.stringify(message))
    }
    const session: Session = {
        owner,
        listeners: new Set(),
        close: () => {
            clearTimeout(ackTimer)
            if (ws.readyState === WebSocket.CONNECTING) {
                ws.terminate()
                return
            }
            if (acknowledged && !completed) {
                completed = true
                sendJSON({id: GRAPHQL_SUBSCRIPTION_ID, type: legacy ? "stop" : "complete"})
            }
            if (legacy) sendJSON({type: "connection_terminate"})
            ws.close(1000, "Normal Closure")
        },
        send: async () => {
            throw new Error("A GraphQL subscription does not accept messages")
        },
    }
    sessions.set(config.key, session)
    const emit = (data: Record<string, unknown>) => publish(config.key, session, data)
    // Ends the subscription from the client side once the operation is over.
    const finish = () => {
        completed = true
        clearTimeout(ackTimer)
        if (legacy) sendJSON({type: "connection_terminate"})
        if (ws.readyState === WebSocket.OPEN) ws.close(1000, "Normal Closure")
    }

    ws.on("open", () => {
        legacy = ws.protocol === "graphql-ws"
        emit({kind: "info", payload: `Connected (${legacy ? "subscriptions-transport-ws" : "graphql-transport-ws"}), waiting for connection_ack`})
        sendJSON({type: "connection_init", payload: options.connectionParams ?? {}})
        ackTimer = setTimeout(() => {
            emit({kind: "error", message: "The server did not acknowledge the connection (connection_ack) within 10 seconds"})
            if (ws.readyState === WebSocket.OPEN) ws.close(4408, "Connection initialisation timeout")
        }, GRAPHQL_ACK_TIMEOUT_MS)
    })
    ws.on("message", (data) => {
        const text = data.toString()
        let message: GraphQLServerMessage
        try {
            message = JSON.parse(text) as GraphQLServerMessage
        } catch {
            emit({kind: "error", message: `Invalid message from the server: ${text.slice(0, 500)}`})
            return
        }
        const forThisSubscription = message.id === undefined || message.id === GRAPHQL_SUBSCRIPTION_ID
        switch (message.type) {
            case "connection_ack": {
                clearTimeout(ackTimer)
                if (acknowledged) return
                acknowledged = true
                sendJSON({id: GRAPHQL_SUBSCRIPTION_ID, type: legacy ? "start" : "subscribe", payload: options.payload})
                emit({kind: "sent", payload: JSON.stringify(options.payload, null, 2)})
                emit({kind: "status", status: "connected"})
                return
            }
            case "ping":
                if (!legacy) sendJSON(message.payload === undefined ? {type: "pong"} : {type: "pong", payload: message.payload})
                return
            case "pong":
            case "ka":
                return
            case "next":
            case "data":
                if (forThisSubscription) emit({kind: "incoming", payload: describe(message.payload)})
                return
            case "error":
                // An error message ends the operation in both protocols.
                emit({kind: "error", message: describe(message.payload) || "Subscription error"})
                if (forThisSubscription) finish()
                return
            case "connection_error":
                emit({kind: "error", message: `Connection rejected: ${describe(message.payload)}`})
                finish()
                return
            case "complete":
                if (!forThisSubscription) return
                emit({kind: "info", payload: "The server completed the subscription"})
                finish()
                return
            default:
                emit({kind: "incoming", payload: text})
        }
    })
    ws.on("error", error => emit({
        kind: "error",
        message: /subprotocol/i.test(error.message)
            ? `${error.message}: the server did not accept graphql-transport-ws or graphql-ws. Is this a GraphQL WebSocket endpoint?`
            : error.message,
    }))
    ws.on("close", (code, reason) => {
        clearTimeout(ackTimer)
        if (code !== 1000 && code !== 1005) {
            const why = reason.toString() || GRAPHQL_CLOSE_REASONS[code] || ""
            emit({kind: "error", message: `Connection closed (${code}${why ? ` ${why}` : ""})`})
        }
        emit({kind: "status", status: "disconnected"})
    })
    return session
}

export const registerSocketSessionIPC = (ipcMain: IpcMain) => {
    ipcMain.handle("socket-session-connect", (ipcEvent, config: Connection) => {
        if (!config?.key || !config.url || !["websocket", "socketio", "graphql-ws"].includes(config.protocol)) {
            throw new Error("A protocol and connection URL are required")
        }
        closeSession(config.key)
        const listeners = new Set(config.listeners ?? [])
        const owner = ipcEvent.sender
        if (config.protocol === "graphql-ws") {
            if (!config.graphql?.payload || typeof config.graphql.payload !== "object") {
                throw new Error("A GraphQL subscription needs a query")
            }
            connectGraphQL(config, owner)
        } else if (config.protocol === "websocket") {
            const ws = new WebSocket(config.url, {headers: config.headers ?? {}})
            const session: Session = {
                owner, listeners,
                close: () => ws.readyState === WebSocket.CONNECTING ? ws.terminate() : ws.close(),
                send: async (message) => {
                    if (ws.readyState !== WebSocket.OPEN) throw new Error("WebSocket is not connected")
                    ws.send(message.payload ?? "")
                    return null
                },
            }
            sessions.set(config.key, session)
            ws.on("open", () => publish(config.key, session, {kind: "status", status: "connected"}))
            ws.on("message", (data, binary) => publish(config.key, session, {
                kind: "incoming", payload: binary ? `[binary: ${Buffer.isBuffer(data) ? data.length : Array.isArray(data) ? data.reduce((sum, part) => sum + part.length, 0) : data.byteLength} bytes]` : data.toString(),
            }))
            ws.on("error", error => publish(config.key, session, {kind: "error", message: error.message}))
            ws.on("close", () => publish(config.key, session, {kind: "status", status: "disconnected"}))
        } else {
            const socket: Socket = io(config.url, {autoConnect: false, reconnection: false, extraHeaders: config.headers ?? {}})
            const session: Session = {
                owner, listeners,
                close: () => socket.disconnect(),
                send: async (message) => {
                    if (!socket.connected) throw new Error("Socket.IO is not connected")
                    if (!message.event?.trim()) throw new Error("An event name is required")
                    if (message.ack) return socket.timeout(10000).emitWithAck(message.event, ...(message.args ?? []))
                    socket.emit(message.event, ...(message.args ?? []))
                    return null
                },
            }
            sessions.set(config.key, session)
            socket.on("connect", () => publish(config.key, session, {kind: "status", status: "connected"}))
            socket.on("connect_error", error => {
                publish(config.key, session, {kind: "error", message: error.message})
                publish(config.key, session, {kind: "status", status: "disconnected"})
            })
            socket.on("disconnect", () => publish(config.key, session, {kind: "status", status: "disconnected"}))
            socket.onAny((event, ...args) => {
                if (session.listeners.has(event)) {
                    const value = args.length === 1 ? args[0] : args
                    publish(config.key, session, {
                        kind: "incoming", event, payload: typeof value === "string" ? value : JSON.stringify(value) ?? "",
                    })
                }
            })
            socket.connect()
        }
    })

    ipcMain.handle("socket-session-disconnect", (_event, key: string) => closeSession(key))
    ipcMain.handle("socket-session-listeners", (_event, key: string, enabled: string[]) => {
        const session = sessions.get(key)
        if (session) session.listeners = new Set(enabled)
    })
    ipcMain.handle("socket-session-send", (_event, key: string, message: Outgoing) => {
        const session = sessions.get(key)
        if (!session) throw new Error("Connection is closed")
        return session.send(message)
    })
}

import type {IpcMain, WebContents} from "electron"
import WebSocket from "ws"
import {io, type Socket} from "socket.io-client"

type Protocol = "websocket" | "socketio"
type Connection = {
    key: string
    protocol: Protocol
    url: string
    headers: Record<string, string>
    listeners: string[]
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

export const registerSocketSessionIPC = (ipcMain: IpcMain) => {
    ipcMain.handle("socket-session-connect", (ipcEvent, config: Connection) => {
        if (!config?.key || !config.url || !["websocket", "socketio"].includes(config.protocol)) {
            throw new Error("A protocol and connection URL are required")
        }
        closeSession(config.key)
        const listeners = new Set(config.listeners ?? [])
        const owner = ipcEvent.sender
        if (config.protocol === "websocket") {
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

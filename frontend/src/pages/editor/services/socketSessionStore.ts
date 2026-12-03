import {useSyncExternalStore} from "react"

export type SessionEntry = {
    id: string
    at: number
    direction: "sent" | "received" | "error"
    event?: string
    payload: string
    ack?: string
    sendError?: string
}
export type SessionSnapshot = {status: "disconnected" | "connecting" | "connected"; entries: SessionEntry[]}

const empty: SessionSnapshot = {status: "disconnected", entries: []}
const snapshots = new Map<string, SessionSnapshot>()
const subscribers = new Set<() => void>()
let listening = false

export const socketSessionKey = (collectionId: string, requestId: string) => `${collectionId}:${requestId}`
const notify = () => subscribers.forEach(callback => callback())
const get = (key: string) => snapshots.get(key) ?? empty
const set = (key: string, next: SessionSnapshot) => { snapshots.set(key, next); notify() }
const append = (key: string, entry: SessionEntry) => {
    const current = get(key)
    set(key, {...current, entries: [...current.entries, entry].slice(-500)})
}
const display = (value: unknown): string => typeof value === "string" ? value : JSON.stringify(value) ?? ""

const ensureListening = () => {
    if (listening || !window.electronAPI?.onSocketSessionEvent) return
    listening = true
    window.electronAPI.onSocketSessionEvent(({key, kind, status, event, payload, message}) => {
        if (!snapshots.has(key)) return
        if (kind === "status" && status) set(key, {...get(key), status})
        if (kind === "incoming") append(key, {id: crypto.randomUUID(), at: Date.now(), direction: "received", event, payload: payload ?? ""})
        if (kind === "error") append(key, {id: crypto.randomUUID(), at: Date.now(), direction: "error", payload: message ?? "Connection error"})
    })
}

export const useSocketSession = (key: string) => useSyncExternalStore(
    callback => { subscribers.add(callback); return () => { subscribers.delete(callback) } },
    () => get(key),
    () => empty,
)

export const socketSessions = {
    async connect(key: string, config: {protocol: "websocket" | "socketio"; url: string; headers: Record<string, string>; listeners: string[]}) {
        if (!window.electronAPI?.connectSocketSession) throw new Error("Socket connections require the desktop app")
        ensureListening()
        set(key, {status: "connecting", entries: get(key).entries})
        try {
            await window.electronAPI.connectSocketSession({key, ...config})
        } catch (error) {
            set(key, {...get(key), status: "disconnected"})
            append(key, {id: crypto.randomUUID(), at: Date.now(), direction: "error", payload: error instanceof Error ? error.message : String(error)})
            throw error
        }
    },
    async disconnect(key: string) {
        set(key, {...get(key), status: "disconnected"})
        await window.electronAPI?.disconnectSocketSession(key)
    },
    async setListeners(key: string, enabled: string[]) {
        if (get(key).status !== "disconnected") await window.electronAPI?.updateSocketListeners(key, enabled)
    },
    async send(key: string, message: {payload?: string; event?: string; args?: unknown[]; ack?: boolean}, shown: string) {
        const id = crypto.randomUUID()
        append(key, {id, at: Date.now(), direction: "sent", event: message.event, payload: shown})
        try {
            const reply = await window.electronAPI.sendSocketMessage(key, message)
            if (message.ack) {
                const current = get(key)
                set(key, {...current, entries: current.entries.map(entry => entry.id === id ? {...entry, ack: display(reply)} : entry)})
            }
        } catch (error) {
            const current = get(key)
            set(key, {...current, entries: current.entries.map(entry => entry.id === id ? {...entry, sendError: error instanceof Error ? error.message : String(error)} : entry)})
            throw error
        }
    },
    clear(key: string) { set(key, {...get(key), entries: []}) },
    closeMissing(allowed: Set<string>) {
        for (const key of snapshots.keys()) {
            if (!allowed.has(key)) {
                void window.electronAPI?.disconnectSocketSession(key)
                snapshots.delete(key)
            }
        }
        notify()
    },
}

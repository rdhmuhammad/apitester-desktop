import {useCallback, useEffect, useRef, useState} from "react"
import {createPortal} from "react-dom"
import {useQuery, useQueryClient} from "@tanstack/react-query"
import {Plus, Send, ToggleLeft, ToggleRight, Trash2} from "lucide-react"
import {Button} from "@/components/ui/button.tsx"
import {Input} from "@/components/ui/input.tsx"
import {Textarea} from "@/components/ui/textarea.tsx"
import {Tabs, TabsContent, TabsList, TabsTrigger} from "@/components/ui/tabs.tsx"
import {VariableInput} from "@/pages/editor/components/RequestConfig/VariableInput.tsx"
import CustomToast from "@/components/common/toast"
import {useEnvResolve} from "@/layout/hooks/useEnvResolve.ts"
import type {ItemUrl, RequestURL, SocketListener, SocketMessage} from "@/pages/editor/types/api.ts"
import {requestConfigQueryKey, RequestConfigServices} from "@/pages/editor/services/requestConfig.ts"
import {socketSessionKey, socketSessions, useSocketSession} from "@/pages/editor/services/socketSessionStore.ts"
import SocketRequestHeader from "@/layout/components/header/SocketRequestHeader.tsx"

type Protocol = "websocket" | "socketio"
type Draft = {url: RequestURL; headers: ItemUrl[]; messages: SocketMessage[]; listeners: SocketListener[]}
type Props = {collectionId: string; requestId: string; protocol: Protocol; active: boolean}

const inputClass = "h-9 bg-background"
const panelClass = "rounded-lg border border-border bg-card"
const emptyURL: RequestURL = {raw: "", host: [], path: [], query: []}

const resolveArgument = (value: unknown, resolve: (value: unknown) => string): unknown => {
    if (typeof value === "string") return resolve(value)
    if (Array.isArray(value)) return value.map(item => resolveArgument(item, resolve))
    if (value && typeof value === "object") return Object.fromEntries(
        Object.entries(value).map(([key, item]) => [key, resolveArgument(item, resolve)]),
    )
    return value
}

const SocketRequestEditor = ({collectionId, requestId, protocol: tabProtocol, active}: Props) => {
    const queryClient = useQueryClient()
    const {resolve, resolveItems, selectedBaseUrl} = useEnvResolve()
    const queryKey = requestConfigQueryKey(collectionId, requestId)
    const {data: request, isLoading} = useQuery({
        queryKey, queryFn: () => RequestConfigServices.get(collectionId, requestId),
        refetchOnWindowFocus: false,
    })
    const protocol = request?.type ?? tabProtocol
    const sessionKey = socketSessionKey(collectionId, requestId)
    const session = useSocketSession(sessionKey)
    const [draft, setDraft] = useState<Draft | null>(null)
    const draftRef = useRef<Draft | null>(null)
    const [selectedMessage, setSelectedMessage] = useState(0)
    const [argsText, setArgsText] = useState("[]")
    const [newHeaderKey, setNewHeaderKey] = useState("")
    const [newHeaderValue, setNewHeaderValue] = useState("")
    const [newHeaderDescription, setNewHeaderDescription] = useState("")
    const [newListenerEvent, setNewListenerEvent] = useState("")
    const [saveState, setSaveState] = useState<"saved" | "unsaved" | "saving" | "error">("saved")
    const revision = useRef(0)
    const savedRevision = useRef(0)
    const queuedRevision = useRef(0)
    const loadedVersion = useRef("")
    const saveChain = useRef<Promise<unknown>>(Promise.resolve())
    const deleted = useRef(false)

    useEffect(() => {
        if (!request || !request.type) return
        if (draftRef.current && (revision.current > savedRevision.current || loadedVersion.current === request.version)) return
        const next = {url: request.url ?? emptyURL, headers: request.headers ?? [], messages: request.messages ?? [], listeners: request.listeners ?? []}
        draftRef.current = next
        setDraft(next)
        loadedVersion.current = request.version
    }, [request])

    const change = (next: Draft) => {
        draftRef.current = next
        revision.current += 1
        setDraft(next)
        setSaveState("unsaved")
    }

    const persist = useCallback((next: Draft, targetRevision: number): Promise<unknown> => {
        if (targetRevision <= queuedRevision.current) return saveChain.current
        queuedRevision.current = targetRevision
        setSaveState("saving")
        saveChain.current = saveChain.current.catch(() => undefined).then(async () => {
            try {
                const saved = await RequestConfigServices.updateSocket(collectionId, requestId, next)
                queryClient.setQueryData(requestConfigQueryKey(collectionId, requestId), saved)
                loadedVersion.current = saved.version
                savedRevision.current = targetRevision
                if (revision.current === targetRevision) setSaveState("saved")
            } catch (error) {
                if (revision.current === targetRevision) {
                    queuedRevision.current = savedRevision.current
                    setSaveState("error")
                }
                throw error
            }
        })
        return saveChain.current
    }, [collectionId, requestId, queryClient])

    useEffect(() => {
        if (!draft || revision.current <= savedRevision.current) return
        const timer = window.setTimeout(() => {
            void persist(draft, revision.current).catch(() => CustomToast.error("Failed to save socket request"))
        }, 500)
        return () => window.clearTimeout(timer)
    }, [draft, persist])

    useEffect(() => () => {
        if (!deleted.current && draftRef.current && revision.current > savedRevision.current) {
            void persist(draftRef.current, revision.current)
        }
    }, [persist])

    const message = draft?.messages[selectedMessage]
    useEffect(() => { setArgsText(JSON.stringify(draftRef.current?.messages[selectedMessage]?.args ?? [], null, 2)) }, [message?.id, selectedMessage])

    const updateMessage = (patch: Partial<SocketMessage>) => {
        if (!draft || !message) return
        change({...draft, messages: draft.messages.map((item, index) => index === selectedMessage ? {...item, ...patch} : item)})
    }

    const addHeader = () => {
        if (!draft || !newHeaderKey.trim()) return
        change({...draft, headers: [...draft.headers, {
            id: crypto.randomUUID(), key: newHeaderKey.trim(), value: newHeaderValue,
            description: newHeaderDescription, disabled: false,
        }]})
        setNewHeaderKey("")
        setNewHeaderValue("")
        setNewHeaderDescription("")
    }

    const updateListeners = (listeners: SocketListener[]) => {
        if (!draft) return
        change({...draft, listeners})
        void socketSessions.setListeners(sessionKey, listeners.filter(item => item.enabled).map(item => item.event))
    }

    const addListener = () => {
        if (!draft || !newListenerEvent.trim()) return
        updateListeners([...draft.listeners, {id: crypto.randomUUID(), event: newListenerEvent.trim(), enabled: true}])
        setNewListenerEvent("")
    }

    const handleConnect = async () => {
        if (!draft) return
        try {
            if (revision.current > savedRevision.current) await persist(draft, revision.current)
            const headers = Object.fromEntries(resolveItems(draft.headers).filter(item => item.key.trim()).map(item => [item.key.trim(), item.value]))
            const endpoint = resolve(draft.url.raw).trim()
            const baseUrl = resolve(selectedBaseUrl).trim()
            const combinedUrl = /^[a-z][a-z\d+.-]*:\/\//i.test(endpoint) || !baseUrl
                ? endpoint
                : `${baseUrl.replace(/\/+$/, "")}/${endpoint.replace(/^\/+/, "")}`
            const url = protocol === "websocket"
                ? combinedUrl.replace(/^http(s?):\/\//i, (_, secure: string) => secure ? "wss://" : "ws://")
                : combinedUrl
            await socketSessions.connect(sessionKey, {
                protocol, url, headers,
                listeners: draft.listeners.filter(item => item.enabled).map(item => item.event.trim()).filter(Boolean),
            })
        } catch (error) {
            CustomToast.error(error instanceof Error ? error.message : "Connection failed")
        }
    }

    const beforeDelete = async () => {
        if (draftRef.current && revision.current > savedRevision.current) {
            await persist(draftRef.current, revision.current)
        } else {
            await saveChain.current
        }
    }

    const handleSend = async () => {
        if (!message) return
        try {
            if (protocol === "websocket") {
                const payload = resolve(message.payload ?? "")
                if (message.format === "json") JSON.parse(payload)
                await socketSessions.send(sessionKey, {payload}, payload)
            } else {
                const args = JSON.parse(argsText)
                if (!Array.isArray(args)) throw new Error("Arguments must be a JSON array")
                const resolvedArgs = args.map(arg => resolveArgument(arg, resolve))
                await socketSessions.send(sessionKey, {event: message.event, args: resolvedArgs, ack: message.ack}, JSON.stringify(resolvedArgs))
            }
        } catch (error) {
            CustomToast.error(error instanceof Error ? error.message : "Message failed")
        }
    }

    if (isLoading || !draft) return <div className="p-6 text-sm text-muted-foreground">Loading socket request…</div>

    const headerTarget = document.getElementById("socket-request-header")

    return (
        <div className="text-foreground">
            {active && headerTarget && createPortal(<SocketRequestHeader
                protocol={protocol}
                endpoint={draft.url.raw}
                onEndpointChange={value => change({...draft, url: {...draft.url, raw: value}})}
                status={session.status}
                onConnect={() => void handleConnect()}
                onDisconnect={() => void socketSessions.disconnect(sessionKey)}
                beforeDelete={beforeDelete}
                onDeleted={() => { deleted.current = true }}
            />, headerTarget)}
            <section className="rounded-b-xl border border-border bg-card shadow-sm">
                <div className="flex items-center justify-between gap-4 border-b border-border px-4 py-3">
                    <div>
                        <h2 className="text-sm font-semibold text-foreground">Socket Configuration</h2>
                        <p className="text-xs text-muted-foreground">Manage message payloads, headers and events to listen</p>
                    </div>
                    {(session.status === "connected" || saveState !== "saved") &&
                        <div className="text-right text-xs text-muted-foreground">
                            {session.status === "connected" && <p>URL and header changes apply after reconnecting.</p>}
                            {saveState !== "saved" && <p>{saveState === "saving" ? "Saving…" : saveState === "error" ? "Save failed" : "Unsaved changes"}</p>}
                        </div>}
                </div>

                <Tabs defaultValue="messages" className="gap-0">
                    <div className="border-b border-border px-4 pt-3">
                        <TabsList className="h-10 rounded-lg bg-muted">
                            <TabsTrigger value="messages">Messages</TabsTrigger>
                            <TabsTrigger value="headers">Headers</TabsTrigger>
                            {protocol === "socketio" && <TabsTrigger value="listeners">Listeners</TabsTrigger>}
                        </TabsList>
                    </div>
                    <TabsContent value="messages" className="p-4">
                        <div className={`${panelClass} min-h-[290px] p-4`}>
                            <div className="grid gap-4 md:grid-cols-[220px_1fr]">
                                <div className="space-y-2 border-b border-border pb-3 md:border-b-0 md:border-r md:pr-4">
                                    <div className="flex items-center justify-between text-sm font-semibold"><span>Saved messages</span>
                                        <Button size="sm" variant="ghost" aria-label="Add message" onClick={() => {
                                            const next: SocketMessage = {id: crypto.randomUUID(), name: "New message", ...(protocol === "websocket" ? {format: "text" as const, payload: ""} : {event: "", args: []})}
                                            change({...draft, messages: [...draft.messages, next]})
                                            setSelectedMessage(draft.messages.length)
                                        }}><Plus className="h-4 w-4" /></Button>
                                    </div>
                                    {draft.messages.map((item, index) => <button key={item.id ?? index} type="button" onClick={() => setSelectedMessage(index)}
                                        className={`block w-full truncate rounded-md px-3 py-2 text-left text-sm ${index === selectedMessage ? "bg-indigo-100 text-indigo-800 dark:bg-indigo-950 dark:text-indigo-200" : "hover:bg-muted"}`}>
                                        {item.name || item.event || `Message ${index + 1}`}
                                    </button>)}
                                    {draft.messages.length === 0 && <p className="text-xs text-muted-foreground">Add a reusable message to start.</p>}
                                </div>
                                {message ? <div className="space-y-3">
                                    <div className="flex gap-2"><Input aria-label="Message name" className={inputClass} value={message.name} onChange={event => updateMessage({name: event.target.value})} />
                                        <Button variant="ghost" size="icon" aria-label="Delete message" onClick={() => {
                                            change({...draft, messages: draft.messages.filter((_, index) => index !== selectedMessage)})
                                            setSelectedMessage(Math.max(0, selectedMessage - 1))
                                        }}><Trash2 className="h-4 w-4 text-destructive" /></Button>
                                    </div>
                                    {protocol === "websocket" ? <>
                                        <label className="block text-xs font-medium text-muted-foreground">Format</label>
                                        <select aria-label="Message format" className="h-9 rounded-md border border-input bg-background px-3 text-sm" value={message.format || "text"}
                                            onChange={event => updateMessage({format: event.target.value as "text" | "json"})}>
                                            <option value="text">Text</option><option value="json">JSON</option>
                                        </select>
                                        <Textarea aria-label="Message payload" className="min-h-[140px] font-mono text-sm" value={message.payload ?? ""} onChange={event => updateMessage({payload: event.target.value})} />
                                    </> : <>
                                        <Input aria-label="Event name" className={inputClass} placeholder="Event name" value={message.event ?? ""} onChange={event => updateMessage({event: event.target.value})} />
                                        <label className="block text-xs font-medium text-muted-foreground">Arguments · JSON array in send order</label>
                                        <Textarea aria-label="Event arguments" className="min-h-[120px] font-mono text-sm" value={argsText} onChange={event => {
                                            setArgsText(event.target.value)
                                            try { const args = JSON.parse(event.target.value); if (Array.isArray(args)) updateMessage({args}) } catch { /* keep the draft while editing */ }
                                        }} />
                                        <label className="flex items-center gap-2 text-sm"><input type="checkbox" checked={Boolean(message.ack)} onChange={event => updateMessage({ack: event.target.checked})} /> Wait for acknowledgement</label>
                                    </>}
                                    <Button disabled={session.status !== "connected"} onClick={() => void handleSend()} className="bg-indigo-600 text-white hover:bg-indigo-700"><Send className="mr-2 h-4 w-4" />Send</Button>
                                </div> : <div className="flex items-center justify-center text-sm text-muted-foreground">Select a message.</div>}
                            </div>
                        </div>
                    </TabsContent>
                    <TabsContent value="headers" className="p-4">
                        <div className="overflow-hidden rounded-lg border border-border">
                            <div className="grid grid-cols-12 gap-x-2 bg-muted px-3 py-2 text-xs font-medium uppercase tracking-wide text-muted-foreground">
                                <span className="col-span-3">Key</span>
                                <span className="col-span-3">Value</span>
                                <span className="col-span-4">Description</span>
                                <span className="col-span-2"/>
                            </div>
                            {draft.headers.map((header, index) => <div key={header.id ?? index}
                                className={`grid grid-cols-12 items-center gap-x-2 border-t border-border px-3 py-2 ${header.disabled ? "opacity-50" : ""}`}>
                                <VariableInput aria-label={`Header name ${index + 1}`} className="col-span-3 h-8" value={header.key}
                                    disabled={header.disabled}
                                    onChange={event => change({...draft, headers: draft.headers.map((item, i) => i === index ? {...item, key: event.target.value} : item)})}/>
                                <VariableInput aria-label={`Header value ${index + 1}`} className="col-span-3 h-8" value={header.value}
                                    disabled={header.disabled}
                                    onChange={event => change({...draft, headers: draft.headers.map((item, i) => i === index ? {...item, value: event.target.value} : item)})}/>
                                <Input aria-label={`Header description ${index + 1}`} className="col-span-4 h-8 text-xs" value={header.description ?? ""}
                                    disabled={header.disabled} placeholder="description"
                                    onChange={event => change({...draft, headers: draft.headers.map((item, i) => i === index ? {...item, description: event.target.value} : item)})}/>
                                <div className="col-span-2 flex justify-end gap-1">
                                    <Button type="button" variant="outline" size="sm" className="h-8 w-8 p-0"
                                        aria-label={`${header.disabled ? "Enable" : "Disable"} header ${index + 1}`}
                                        onClick={() => change({...draft, headers: draft.headers.map((item, i) => i === index ? {...item, disabled: !item.disabled} : item)})}>
                                        {header.disabled ? <ToggleLeft className="h-4 w-4 text-slate-400"/> : <ToggleRight className="h-4 w-4 text-emerald-600"/>}
                                    </Button>
                                    <Button type="button" variant="ghost" size="sm" className="h-8 w-8 p-0 text-red-500"
                                        aria-label={`Delete header ${index + 1}`}
                                        onClick={() => change({...draft, headers: draft.headers.filter((_, i) => i !== index)})}>
                                        <Trash2 className="h-4 w-4"/>
                                    </Button>
                                </div>
                            </div>)}
                            <div className="grid grid-cols-12 items-center gap-x-2 border-t border-border px-3 py-2">
                                <VariableInput aria-label="New header name" className="col-span-3 h-8" placeholder="header key"
                                    value={newHeaderKey} onChange={event => setNewHeaderKey(event.target.value)}/>
                                <VariableInput aria-label="New header value" className="col-span-3 h-8" placeholder="header value"
                                    value={newHeaderValue} onChange={event => setNewHeaderValue(event.target.value)}/>
                                <Input aria-label="New header description" className="col-span-4 h-8 text-xs" placeholder="description"
                                    value={newHeaderDescription} onChange={event => setNewHeaderDescription(event.target.value)}/>
                                <div className="col-span-2 flex justify-end">
                                    <Button type="button" variant="outline" size="sm" className="h-8 w-8 p-0" aria-label="Add header"
                                        onClick={addHeader}><Plus className="h-4 w-4"/></Button>
                                </div>
                            </div>
                        </div>
                    </TabsContent>
                    {protocol === "socketio" && <TabsContent value="listeners" className="p-4">
                        <div className="overflow-hidden rounded-lg border border-border">
                            <div className="grid grid-cols-12 bg-muted px-3 py-2 text-xs font-medium uppercase tracking-wide text-muted-foreground">
                                <span className="col-span-10">Event</span>
                                <span className="col-span-2"/>
                            </div>
                            {draft.listeners.map((listener, index) => <div key={listener.id ?? index}
                                className={`grid grid-cols-12 items-center border-t border-border px-3 py-2 ${listener.enabled ? "" : "opacity-50"}`}>
                                <Input aria-label={`Listener event ${index + 1}`} className="col-span-10 h-8" value={listener.event}
                                    disabled={!listener.enabled}
                                    onChange={event => updateListeners(draft.listeners.map((item, i) => i === index ? {...item, event: event.target.value} : item))}/>
                                <div className="col-span-2 flex justify-end gap-1">
                                    <Button type="button" variant="outline" size="sm" className="h-8 w-8 p-0"
                                        aria-label={`${listener.enabled ? "Disable" : "Enable"} listener ${index + 1}`}
                                        onClick={() => updateListeners(draft.listeners.map((item, i) => i === index ? {...item, enabled: !item.enabled} : item))}>
                                        {listener.enabled ? <ToggleRight className="h-4 w-4 text-emerald-600"/> : <ToggleLeft className="h-4 w-4 text-slate-400"/>}
                                    </Button>
                                    <Button type="button" variant="ghost" size="sm" className="h-8 w-8 p-0 text-red-500"
                                        aria-label={`Delete listener ${index + 1}`}
                                        onClick={() => updateListeners(draft.listeners.filter((_, i) => i !== index))}>
                                        <Trash2 className="h-4 w-4"/>
                                    </Button>
                                </div>
                            </div>)}
                            <div className="grid grid-cols-12 items-center border-t border-border px-3 py-2">
                                <Input aria-label="New listener event" className="col-span-10 h-8" placeholder="event name"
                                    value={newListenerEvent} onChange={event => setNewListenerEvent(event.target.value)}/>
                                <div className="col-span-2 flex justify-end">
                                    <Button type="button" variant="outline" size="sm" className="h-8 w-8 p-0" aria-label="Add listener"
                                        onClick={addListener}><Plus className="h-4 w-4"/></Button>
                                </div>
                            </div>
                        </div>
                    </TabsContent>}
                </Tabs>
            </section>

            <div className="pt-3">
                <section className="flex min-h-[280px] flex-col overflow-hidden rounded-xl border border-border bg-card shadow-sm">
                    <div className="flex items-center justify-between border-b border-border px-4 py-3">
                        <h2 className="text-sm font-semibold text-foreground">Transcript</h2>
                        <span className="text-xs text-muted-foreground">{session.entries.length} {session.entries.length === 1 ? "entry" : "entries"}</span>
                    </div>
                    <div className="flex items-center justify-end border-b border-border px-4 py-2">
                        <Button size="sm" variant="outline" onClick={() => socketSessions.clear(sessionKey)}>Clear</Button>
                    </div>
                    <div className="max-h-[340px] min-h-[180px] space-y-2 overflow-auto p-4 font-mono text-xs">
                        {session.entries.length === 0 && <p className="text-sm font-sans text-muted-foreground">Connection activity appears here.</p>}
                        {session.entries.map(entry => <div key={entry.id} className={`rounded-md border p-2 ${entry.direction === "sent" ? "border-indigo-200 bg-indigo-50 dark:border-indigo-900 dark:bg-indigo-950/40" : entry.direction === "error" ? "border-red-200 bg-red-50 dark:border-red-900 dark:bg-red-950/40" : "border-border bg-muted/40"}`}>
                            <div className="mb-1 flex gap-2 text-muted-foreground"><span>{new Date(entry.at).toLocaleTimeString()}</span><span className="uppercase">{entry.direction}</span>{entry.event && <span>{entry.event}</span>}</div>
                            <pre className="whitespace-pre-wrap break-all">{entry.payload}</pre>
                            {entry.ack !== undefined && <div className="mt-2 border-t border-border pt-2"><span className="font-semibold">Ack</span><pre className="whitespace-pre-wrap break-all">{entry.ack}</pre></div>}
                            {entry.sendError && <p className="mt-2 text-red-600">{entry.sendError}</p>}
                        </div>)}
                    </div>
                </section>
            </div>
        </div>
    )
}

export default SocketRequestEditor

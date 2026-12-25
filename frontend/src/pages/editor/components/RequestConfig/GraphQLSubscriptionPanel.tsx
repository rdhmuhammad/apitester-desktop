import React, {useEffect, useRef} from "react"
import {Button} from "@/components/ui/button.tsx"
import {cn} from "@/lib/utils.ts"
import type {SessionEntry, SessionSnapshot} from "@/pages/editor/services/socketSessionStore.ts"

const directionLabel: Record<SessionEntry["direction"], string> = {
    sent: "subscribe",
    received: "next",
    error: "error",
    info: "info",
}

const directionClass: Record<SessionEntry["direction"], string> = {
    sent: "border-indigo-200 bg-indigo-50 dark:border-indigo-900 dark:bg-indigo-950/40",
    received: "border-border bg-muted/40",
    error: "border-red-200 bg-red-50 text-red-800 dark:border-red-900 dark:bg-red-950/40 dark:text-red-200",
    info: "border-dashed border-border bg-transparent text-muted-foreground",
}

const statusText: Record<SessionSnapshot["status"], string> = {
    disconnected: "Not subscribed",
    connecting: "Connecting…",
    connected: "Subscribed",
}

const statusClass: Record<SessionSnapshot["status"], string> = {
    disconnected: "bg-muted text-muted-foreground",
    connecting: "bg-amber-100 text-amber-800 dark:bg-amber-950/60 dark:text-amber-200",
    connected: "bg-emerald-100 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-200",
}

interface GraphQLSubscriptionPanelProps {
    session: SessionSnapshot
    onClear: () => void
}

/** The live transcript of a GraphQL subscription, shown in place of the HTTP response. */
const GraphQLSubscriptionPanel: React.FC<GraphQLSubscriptionPanelProps> = ({session, onClear}) => {
    const listRef = useRef<HTMLDivElement | null>(null)
    const stickToBottom = useRef(true)
    const messageCount = session.entries.filter(entry => entry.direction === "received").length

    useEffect(() => {
        const list = listRef.current
        if (list && stickToBottom.current) list.scrollTop = list.scrollHeight
    }, [session.entries])

    return (
        <section
            className="flex min-h-[280px] flex-col overflow-hidden rounded-xl border border-border bg-card shadow-sm"
            data-testid="graphql-subscription-panel"
        >
            <div className="flex items-center justify-between gap-3 border-b border-border px-4 py-3">
                <div className="flex items-center gap-2">
                    <h2 className="text-sm font-semibold text-foreground">Subscription</h2>
                    <span
                        className={cn("rounded-full px-2 py-0.5 text-xs font-medium", statusClass[session.status])}
                        data-testid="graphql-subscription-status"
                    >
                        {statusText[session.status]}
                    </span>
                </div>
                <div className="flex items-center gap-3">
                    <span className="text-xs text-muted-foreground" data-testid="graphql-subscription-count">
                        {messageCount} {messageCount === 1 ? "message" : "messages"}
                    </span>
                    <Button size="sm" variant="outline" onClick={onClear} disabled={session.entries.length === 0}>Clear</Button>
                </div>
            </div>
            <div
                ref={listRef}
                onScroll={(event) => {
                    const list = event.currentTarget
                    stickToBottom.current = list.scrollHeight - list.scrollTop - list.clientHeight < 24
                }}
                className="max-h-[420px] min-h-[180px] space-y-2 overflow-auto p-4 font-mono text-xs"
            >
                {session.entries.length === 0 && (
                    <p className="font-sans text-sm text-muted-foreground">
                        This request runs a subscription. Press Subscribe (Ctrl+Enter) to open it over WebSocket; each message from the server appears here.
                    </p>
                )}
                {session.entries.map(entry => (
                    <div
                        key={entry.id}
                        className={cn("rounded-md border p-2", directionClass[entry.direction])}
                        data-testid="graphql-subscription-entry"
                        data-direction={entry.direction}
                    >
                        <div className="mb-1 flex gap-2 text-muted-foreground">
                            <span>{new Date(entry.at).toLocaleTimeString()}</span>
                            <span className="uppercase">{directionLabel[entry.direction]}</span>
                        </div>
                        <pre className="whitespace-pre-wrap break-all">{entry.payload}</pre>
                    </div>
                ))}
            </div>
        </section>
    )
}

export default GraphQLSubscriptionPanel

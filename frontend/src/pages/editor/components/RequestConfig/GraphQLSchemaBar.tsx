import React, {useEffect, useState} from "react"
import {BookOpen, FileUp, Loader2, RefreshCw, X} from "lucide-react"
import {Button} from "@/components/ui/button.tsx"
import type {GraphQLSchemaInfo} from "@/pages/editor/services/graphqlSchema.ts"
import type {GraphQLSchemaActivity} from "@/pages/editor/hooks/useGraphQLSchema.ts"
import {describeSchemaAge} from "@/pages/editor/utils/graphqlSchemaTools.ts"

interface GraphQLSchemaBarProps {
    info: GraphQLSchemaInfo | null
    hasSchema: boolean
    buildError?: string
    isLoading: boolean
    activity: GraphQLSchemaActivity
    docsOpen: boolean
    onRefresh: () => void
    onImport: () => void
    onClear: () => void
    onToggleDocs: () => void
}

const fileName = (filePath: string) => filePath.split(/[/\\]/).pop() || filePath

/** Re-renders every 30 seconds so "fetched 3 min ago" stays true. */
function useNow(intervalMs: number): number {
    const [now, setNow] = useState(() => Date.now())
    useEffect(() => {
        const timer = window.setInterval(() => setNow(Date.now()), intervalMs)
        return () => window.clearInterval(timer)
    }, [intervalMs])
    return now
}

/**
 * The schema status of a GraphQL request: where the schema came from and
 * when, Refresh / Import / Clear, the Docs toggle, and a quiet inline notice
 * when a fetch or import fails.
 */
export const GraphQLSchemaBar: React.FC<GraphQLSchemaBarProps> = ({
    info, hasSchema, buildError, isLoading, activity, docsOpen, onRefresh, onImport, onClear, onToggleDocs,
}) => {
    const now = useNow(30_000)
    const busy = activity.phase === "fetching" || activity.phase === "importing"
    const fromFile = info?.source === "file"

    let status: React.ReactNode
    if (activity.phase === "fetching") {
        status = <><Loader2 className="h-3.5 w-3.5 animate-spin" aria-hidden/> Fetching schema…</>
    } else if (activity.phase === "importing") {
        status = <><Loader2 className="h-3.5 w-3.5 animate-spin" aria-hidden/> Importing schema…</>
    } else if (isLoading) {
        status = "Loading schema…"
    } else if (info && fromFile) {
        status = <>Schema imported from <span className="font-medium text-foreground">{fileName(info.origin)}</span></>
    } else if (info) {
        status = <>Schema fetched {describeSchemaAge(info.fetchedAt, now)}</>
    } else {
        status = "No schema: autocomplete and validation are off"
    }

    const title = info
        ? `${fromFile ? "Imported from" : "Fetched from"} ${info.origin}\n${new Date(info.fetchedAt).toLocaleString()}`
        : undefined

    let notice: React.ReactNode = null
    if (activity.phase === "error") {
        const what = activity.action === "import" ? "import the schema" : activity.action === "clear" ? "clear the schema" : "fetch the schema"
        const after = activity.action === "fetch" && hasSchema ? " The previous schema is still used." : ""
        notice = <>Couldn't {what}: {activity.message.replace(/[.\s]+$/, "")}.{after}</>
    } else if (activity.phase === "warning") {
        notice = <>Imported with problems: {activity.message}</>
    } else if (buildError) {
        notice = <>The cached schema can't be used: {buildError}</>
    }

    return (
        <div className="space-y-1" data-testid="graphql-schema-bar">
            <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
                <span
                    className="mr-auto inline-flex min-w-0 items-center gap-1.5 truncate text-xs text-muted-foreground"
                    title={title}
                    data-testid="graphql-schema-status"
                    data-source={info?.source ?? "none"}
                >
                    {status}
                </span>
                {!fromFile && (
                    <Button type="button" variant="ghost" size="xs" onClick={onRefresh} disabled={busy}
                            data-testid="graphql-schema-refresh">
                        <RefreshCw className="h-3.5 w-3.5" aria-hidden/>
                        {info ? "Refresh" : "Fetch schema"}
                    </Button>
                )}
                <Button type="button" variant="ghost" size="xs" onClick={onImport} disabled={busy}
                        data-testid="graphql-schema-import">
                    <FileUp className="h-3.5 w-3.5" aria-hidden/>
                    Import schema…
                </Button>
                {fromFile && (
                    <Button type="button" variant="ghost" size="xs" onClick={onClear} disabled={busy}
                            data-testid="graphql-schema-clear">
                        <X className="h-3.5 w-3.5" aria-hidden/>
                        Clear imported schema
                    </Button>
                )}
                <Button type="button" variant={docsOpen ? "outline" : "ghost"} size="xs" onClick={onToggleDocs}
                        disabled={!hasSchema} aria-pressed={docsOpen} data-testid="graphql-docs-toggle">
                    <BookOpen className="h-3.5 w-3.5" aria-hidden/>
                    Docs
                </Button>
            </div>
            {notice && (
                <p role="status" className="text-xs text-amber-700 dark:text-amber-300" data-testid="graphql-schema-notice">
                    {notice}
                </p>
            )}
        </div>
    )
}

export default GraphQLSchemaBar

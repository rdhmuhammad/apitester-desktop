import React, {useEffect, useId, useImperativeHandle, useMemo, useRef, useState} from "react"
import {useDebouncedCallback} from "use-debounce"
import {graphqlLanguageSupport} from "cm6-graphql"
import {SandpackScriptEditor} from "@/components/ui/sandpack-script-editor.tsx"
import {Input} from "@/components/ui/input.tsx"
import {useCodeDiagnostic} from "@/hooks/useCodeDiagnostic.ts"
import type {RequestBody} from "@/pages/editor/types/api.ts"
import type {SandpackAdditionalLanguage} from "@/types/codeEditor.ts"
import {readGraphQLBody, type NormalizedGraphQLBody} from "@/pages/editor/utils/graphqlBody.ts"
import {isGraphQLSubscription} from "@/pages/editor/utils/graphqlOperations.ts"
import {useCmVariableDialog} from "./useCmVariableDialog.tsx"

export interface GraphQLBodyChange {
    query: string
    variables: string
    operationName?: string
    subscriptionUrl?: string
}

interface GraphQLBodyEditorProps {
    body?: RequestBody
    onChange: (value: GraphQLBodyChange) => unknown
}

/** Lets the parent save pending (debounced) edits before it switches body type. */
export interface BodyEditorHandle {
    flush: () => Promise<void>
}

// One LanguageSupport instance for every GraphQL editor: Sandpack picks the
// language by file extension and would otherwise treat .graphql as JavaScript.
const graphqlLanguages: SandpackAdditionalLanguage[] = [
    {name: "graphql", extensions: ["graphql", "gql"], language: graphqlLanguageSupport()},
]

/**
 * The GraphQL body editor: a Query pane and a Variables (JSON) pane, saved
 * together through UpdateGraphQLBody with the same debounce as the JSON body.
 */
export const GraphQLBodyEditor = React.forwardRef<BodyEditorHandle, GraphQLBodyEditorProps>(({body, onChange}, ref) => {
    const value = useMemo(() => readGraphQLBody(body), [body])
    const {extensions: varExtensions, dialog} = useCmVariableDialog()
    const {diagnostic: variablesDiagnostic, linterExtension: variablesLinter} = useCodeDiagnostic(
        value.variables,
        {language: "json-template"},
    )

    const debouncedSave = useDebouncedCallback((next: GraphQLBodyChange) => onChange(next), 400)

    // Both panes save one {query, variables} value: keep the latest of each so
    // an edit in one pane never sends a stale copy of the other. While a save is
    // pending, the local copy is newer than an echo arriving from the backend.
    const latest = useRef<NormalizedGraphQLBody>(value)
    useEffect(() => {
        if (!debouncedSave.isPending()) latest.current = value
    }, [value, debouncedSave])

    const save = (patch: Partial<GraphQLBodyChange>) => {
        latest.current = {...latest.current, ...patch}
        debouncedSave({
            query: latest.current.query,
            variables: latest.current.variables,
            subscriptionUrl: latest.current.subscriptionUrl ?? "",
        })
    }

    // The subscription URL input keeps its own text while typing and follows
    // the stored value when it changes and no save is pending.
    const storedSubscriptionUrl = value.subscriptionUrl ?? ""
    const [subscriptionUrl, setSubscriptionUrl] = useState(storedSubscriptionUrl)
    const [seenSubscriptionUrl, setSeenSubscriptionUrl] = useState(storedSubscriptionUrl)
    if (storedSubscriptionUrl !== seenSubscriptionUrl) {
        setSeenSubscriptionUrl(storedSubscriptionUrl)
        if (!debouncedSave.isPending()) setSubscriptionUrl(storedSubscriptionUrl)
    }
    const subscriptionUrlId = useId()
    const isSubscription = useMemo(() => isGraphQLSubscription(value.query, value.operationName), [value.query, value.operationName])
    const showSubscriptionUrl = isSubscription || Boolean(storedSubscriptionUrl) || Boolean(subscriptionUrl)

    useImperativeHandle(ref, () => ({
        flush: async () => {
            await debouncedSave.flush()
        },
    }), [debouncedSave])

    // The editor is remounted per request tab, so a pending save still targets
    // the request it was typed into: save it rather than drop it.
    useEffect(() => () => {
        void debouncedSave.flush()
    }, [debouncedSave])

    const queryExtensions = useMemo(() => [...varExtensions], [varExtensions])
    const variablesExtensions = useMemo(() => [variablesLinter, ...varExtensions], [variablesLinter, varExtensions])

    return (
        <div className="relative space-y-2" data-testid="graphql-body-editor">
            {showSubscriptionUrl && (
                <div className="flex flex-col gap-1.5">
                    <label htmlFor={subscriptionUrlId} className="text-xs font-medium uppercase tracking-wide text-muted-foreground">
                        Subscription URL
                    </label>
                    <Input
                        id={subscriptionUrlId}
                        value={subscriptionUrl}
                        onChange={(event) => {
                            setSubscriptionUrl(event.target.value)
                            save({subscriptionUrl: event.target.value})
                        }}
                        placeholder="Same as the request URL (http → ws, https → wss)"
                        className="h-8 font-mono text-xs"
                        data-testid="graphql-subscription-url"
                    />
                </div>
            )}
            <div className="grid grid-cols-1 gap-3 lg:grid-cols-5">
                <div className="flex min-w-0 flex-col gap-1.5 lg:col-span-3">
                    <span className="text-xs font-medium uppercase tracking-wide text-muted-foreground">Query</span>
                    <div
                        className="h-[280px] min-h-[200px] resize-y overflow-hidden rounded-lg border border-border"
                        data-testid="graphql-query-editor"
                    >
                        <SandpackScriptEditor
                            value={value.query}
                            onChange={(query) => save({query})}
                            fileName="query.graphql"
                            className="h-full"
                            additionalLanguages={graphqlLanguages}
                            extensions={queryExtensions}
                        />
                    </div>
                </div>
                <div className="flex min-w-0 flex-col gap-1.5 lg:col-span-2">
                    <span className="text-xs font-medium uppercase tracking-wide text-muted-foreground">Variables (JSON)</span>
                    <div
                        className="h-[280px] min-h-[200px] resize-y overflow-hidden rounded-lg border border-border"
                        data-testid="graphql-variables-editor"
                    >
                        <SandpackScriptEditor
                            value={value.variables}
                            onChange={(variables) => save({variables})}
                            fileName="variables.json"
                            className="h-full"
                            extensions={variablesExtensions}
                        />
                    </div>
                </div>
            </div>
            {variablesDiagnostic && (
                <p role="status" className="rounded-md border border-amber-300/60 bg-amber-50 px-3 py-2 text-xs text-amber-800 dark:border-amber-900/50 dark:bg-amber-950/40 dark:text-amber-200">
                    Variables are not valid JSON ({variablesDiagnostic.message}). The request can still be sent; the server will report the problem.
                </p>
            )}
            {dialog}
        </div>
    )
})

GraphQLBodyEditor.displayName = "GraphQLBodyEditor"

export default GraphQLBodyEditor

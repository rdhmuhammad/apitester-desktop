import React, {useEffect, useId, useImperativeHandle, useMemo, useRef, useState} from "react"
import {useDebouncedCallback} from "use-debounce"
import {graphqlLanguageSupport} from "cm6-graphql"
import {SandpackScriptEditor} from "@/components/ui/sandpack-script-editor.tsx"
import {Input} from "@/components/ui/input.tsx"
import {Select, SelectContent, SelectItem, SelectTrigger, SelectValue} from "@/components/ui/select.tsx"
import {useCodeDiagnostic} from "@/hooks/useCodeDiagnostic.ts"
import type {RequestBody} from "@/pages/editor/types/api.ts"
import type {SandpackAdditionalLanguage} from "@/types/codeEditor.ts"
import {readGraphQLBody, type NormalizedGraphQLBody} from "@/pages/editor/utils/graphqlBody.ts"
import {analyzeGraphQLOperations, isGraphQLSubscription} from "@/pages/editor/utils/graphqlOperations.ts"
import {namedTypeName, operationNameAfterEdit} from "@/pages/editor/utils/graphqlSchemaTools.ts"
import {createGraphQLEditorBridge} from "@/pages/editor/utils/graphqlEditorExtensions.ts"
import {useGraphQLSchema} from "@/pages/editor/hooks/useGraphQLSchema.ts"
import {useCmVariableDialog} from "./useCmVariableDialog.tsx"
import {GraphQLSchemaBar} from "./GraphQLSchemaBar.tsx"
import {GraphQLDocsPanel, type GraphQLDocsTarget} from "./GraphQLDocsPanel.tsx"

export interface GraphQLBodyChange {
    query: string
    variables: string
    operationName?: string
    subscriptionUrl?: string
}

/** Which request the editor belongs to, for its schema. */
export interface GraphQLSchemaContext {
    collectionId: string
    requestId: string
    /** The request's raw URL: when it changes, the schema is checked again. */
    endpoint: string
    /** Fetch the schema automatically (off for saved examples). */
    autoFetch: boolean
}

interface GraphQLBodyEditorProps {
    body?: RequestBody
    onChange: (value: GraphQLBodyChange) => unknown
    schemaContext?: GraphQLSchemaContext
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
export const GraphQLBodyEditor = React.forwardRef<BodyEditorHandle, GraphQLBodyEditorProps>(({body, onChange, schemaContext}, ref) => {
    const value = useMemo(() => readGraphQLBody(body), [body])
    const schemaState = useGraphQLSchema({
        collectionId: schemaContext?.collectionId ?? "",
        requestId: schemaContext?.requestId ?? "",
        endpoint: schemaContext?.endpoint ?? "",
        autoFetch: Boolean(schemaContext?.autoFetch),
    })
    const [docsOpen, setDocsOpen] = useState(false)
    const [docsTarget, setDocsTarget] = useState<GraphQLDocsTarget>()
    // Stable for the editor's lifetime: only the schema inside it changes.
    const [bridge] = useState(() => createGraphQLEditorBridge(({field, type, parentType}) => {
        const typeName = field && parentType ? parentType : type
        if (!typeName) return
        setDocsTarget((previous) => ({
            typeName: namedTypeName(typeName),
            ...(field && parentType ? {field} : {}),
            seq: (previous?.seq ?? 0) + 1,
        }))
        setDocsOpen(true)
    }))
    useEffect(() => {
        bridge.setSchema(schemaState.schema)
    }, [bridge, schemaState.schema])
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

    // The operation selector keeps its own value while a save is pending, like
    // the subscription URL input below.
    const storedOperationName = value.operationName ?? ""
    const [operationName, setOperationName] = useState(storedOperationName)
    const [seenOperationName, setSeenOperationName] = useState(storedOperationName)
    if (storedOperationName !== seenOperationName) {
        setSeenOperationName(storedOperationName)
        if (!debouncedSave.isPending()) setOperationName(storedOperationName)
    }

    const save = (patch: Partial<GraphQLBodyChange>) => {
        const previousQuery = latest.current.query
        latest.current = {...latest.current, ...patch}
        if (patch.query !== undefined && patch.operationName === undefined) {
            // A second operation needs a name to be sent; a renamed one is followed.
            const nextName = operationNameAfterEdit(previousQuery, patch.query, latest.current.operationName)
            if (nextName !== undefined) {
                latest.current.operationName = nextName
                setOperationName(nextName)
            }
        }
        debouncedSave({
            query: latest.current.query,
            variables: latest.current.variables,
            operationName: latest.current.operationName ?? "",
            subscriptionUrl: latest.current.subscriptionUrl ?? "",
        })
    }

    const operations = useMemo(() => analyzeGraphQLOperations(value.query).operations, [value.query])
    const namedOperations = operations.filter((op): op is typeof op & {name: string} => Boolean(op.name))
    const showOperationSelect = operations.length > 1
    const selectedOperation = namedOperations.some((op) => op.name === operationName) ? operationName : ""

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
    const isSubscription = useMemo(() => isGraphQLSubscription(value.query, operationName), [value.query, operationName])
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

    const queryExtensions = useMemo(() => [...bridge.extensions, ...varExtensions], [bridge, varExtensions])
    const showDocs = docsOpen && Boolean(schemaState.schema)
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
            {schemaContext && (
                <GraphQLSchemaBar
                    info={schemaState.info}
                    hasSchema={Boolean(schemaState.schema)}
                    buildError={schemaState.buildError}
                    isLoading={schemaState.isLoading}
                    activity={schemaState.activity}
                    docsOpen={showDocs}
                    onRefresh={schemaState.refresh}
                    onImport={() => void schemaState.importSchema()}
                    onClear={() => void schemaState.clearSchema()}
                    onToggleDocs={() => setDocsOpen((open) => !open)}
                />
            )}
            <div className={`grid grid-cols-1 gap-3 ${showDocs ? "lg:grid-cols-7" : "lg:grid-cols-5"}`}>
                <div className="flex min-w-0 flex-col gap-1.5 lg:col-span-3">
                    <div className="flex min-h-7 items-center gap-2">
                        <span className="text-xs font-medium uppercase tracking-wide text-muted-foreground">Query</span>
                        {showOperationSelect && (
                            <div className="ml-auto flex min-w-0 items-center gap-1.5">
                                {!selectedOperation && (
                                    <span className="truncate text-xs text-amber-700 dark:text-amber-300">Choose the operation to send</span>
                                )}
                                <Select value={selectedOperation} onValueChange={(name) => {
                                    setOperationName(name)
                                    save({operationName: name})
                                }}>
                                    <SelectTrigger size="sm" className="h-7 min-w-40 text-xs" aria-label="Operation"
                                                   data-testid="graphql-operation-select">
                                        <SelectValue placeholder="Operation"/>
                                    </SelectTrigger>
                                    <SelectContent>
                                        {namedOperations.map((op) => (
                                            <SelectItem key={op.name} value={op.name} className="text-xs">
                                                <span className="text-muted-foreground">{op.type}</span> {op.name}
                                            </SelectItem>
                                        ))}
                                    </SelectContent>
                                </Select>
                            </div>
                        )}
                    </div>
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
                            autoComplete
                        />
                    </div>
                </div>
                <div className="flex min-w-0 flex-col gap-1.5 lg:col-span-2">
                    <span className="flex min-h-7 items-center text-xs font-medium uppercase tracking-wide text-muted-foreground">Variables (JSON)</span>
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
                {showDocs && schemaState.schema && (
                    <div className="flex min-w-0 flex-col gap-1.5 lg:col-span-2">
                        <span className="flex min-h-7 items-center text-xs font-medium uppercase tracking-wide text-muted-foreground">Docs</span>
                        <div className="h-[280px] min-h-[200px] resize-y overflow-hidden rounded-lg border border-border bg-background">
                            <GraphQLDocsPanel schema={schemaState.schema} target={docsTarget} onClose={() => setDocsOpen(false)}/>
                        </div>
                    </div>
                )}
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

import {useCallback, useEffect, useMemo, useRef, useState} from "react"
import {useQuery, useQueryClient} from "@tanstack/react-query"
import {
    GraphQLSchemaServices,
    graphqlSchemaQueryKey,
    type GraphQLSchemaInfo,
} from "@/pages/editor/services/graphqlSchema.ts"
import {RequestConfigServices, requestConfigQueryKey, type RestRequestResponse} from "@/pages/editor/services/requestConfig.ts"
import {useCollectionVariables} from "@/layout/hooks/useCollectionVariables.ts"
import {buildGraphQLSchema} from "@/pages/editor/utils/graphqlSchemaTools.ts"
import {isRpcAbortError, rpcErrorMessage} from "@/rpc/client.ts"

export type GraphQLSchemaActivity =
    | {phase: "idle"}
    | {phase: "fetching"; automatic: boolean}
    | {phase: "importing"}
    | {phase: "error"; action: "fetch" | "import" | "clear"; message: string; automatic?: boolean}
    | {phase: "warning"; message: string}

interface UseGraphQLSchemaOptions {
    collectionId: string
    requestId: string
    /** The request's raw URL: an edit may point it at another server. */
    endpoint: string
    /** Fetch by introspection when nothing is cached or the endpoint changed. */
    autoFetch: boolean
}

// The last automatic fetch that failed, per request: no automatic retry for
// the same URL (the notice comes back when the tab is reopened). Refresh,
// import and clear reset it.
const automaticFailures = new Map<string, {url: string; message: string}>()

const SCHEMA_FILE_FILTERS = [
    {name: "GraphQL schema", extensions: ["graphql", "graphqls", "gql", "json"]},
    {name: "All files", extensions: ["*"]},
]

/**
 * The cached schema of a GraphQL request and the actions around it. The
 * schema is fetched automatically when nothing is cached or the resolved URL
 * no longer matches the one it came from; an imported file is never replaced
 * automatically.
 */
export const useGraphQLSchema = ({collectionId, requestId, endpoint, autoFetch}: UseGraphQLSchemaOptions) => {
    const queryClient = useQueryClient()
    const enabled = Boolean(collectionId && requestId)
    const key = useMemo(() => graphqlSchemaQueryKey(collectionId, requestId), [collectionId, requestId])
    const storeKey = `${collectionId}/${requestId}`

    const schemaQuery = useQuery({
        queryKey: key,
        queryFn: () => GraphQLSchemaServices.get(collectionId, requestId),
        enabled,
        staleTime: Infinity,
        refetchOnWindowFocus: false,
    })
    const info: GraphQLSchemaInfo | null = schemaQuery.data ?? null
    const built = useMemo(() => buildGraphQLSchema(info), [info])

    const [activity, setActivity] = useState<GraphQLSchemaActivity>(() => {
        const failure = automaticFailures.get(storeKey)
        return failure ? {phase: "error", action: "fetch", message: failure.message, automatic: true} : {phase: "idle"}
    })

    const abortRef = useRef<AbortController | null>(null)
    useEffect(() => () => abortRef.current?.abort(), [])

    const snapshot = useCallback(
        () => queryClient.getQueryData<RestRequestResponse>(requestConfigQueryKey(collectionId, requestId)),
        [collectionId, queryClient, requestId],
    )

    const introspect = useCallback(async (automatic: boolean, resolvedUrl = "") => {
        const request = snapshot()
        if (!enabled || !request) return
        abortRef.current?.abort()
        const controller = new AbortController()
        abortRef.current = controller
        setActivity({phase: "fetching", automatic})
        try {
            const outcome = await GraphQLSchemaServices.introspect(collectionId, request, controller.signal)
            if (controller.signal.aborted) return
            if (outcome.schema) queryClient.setQueryData(key, outcome.schema)
            if (outcome.error) {
                if (automatic) automaticFailures.set(storeKey, {url: resolvedUrl, message: outcome.error})
                setActivity({phase: "error", action: "fetch", message: outcome.error, automatic})
            } else {
                automaticFailures.delete(storeKey)
                setActivity({phase: "idle"})
            }
        } catch (error) {
            if (controller.signal.aborted || isRpcAbortError(error)) return
            const message = rpcErrorMessage(error, "Could not fetch the schema")
            if (automatic) automaticFailures.set(storeKey, {url: resolvedUrl, message})
            setActivity({phase: "error", action: "fetch", message, automatic})
        } finally {
            if (abortRef.current === controller) abortRef.current = null
        }
    }, [collectionId, enabled, key, queryClient, snapshot, storeKey])

    // Switching the selected base URL changes where the request goes, too.
    const {variables} = useCollectionVariables()
    const baseUrl = useMemo(
        () => variables.find((item) => item.category === "BASE_URL" && item.isSelected)?.value ?? "",
        [variables],
    )
    const endpointKey = `${endpoint}\n${baseUrl}`
    const checkedOnce = useRef(false)

    useEffect(() => {
        if (!autoFetch || !enabled || !schemaQuery.isSuccess) return
        const cached = schemaQuery.data ?? null
        if (cached?.source === "file") return
        let cancelled = false
        const delay = checkedOnce.current ? 900 : 250
        checkedOnce.current = true
        const timer = window.setTimeout(async () => {
            const request = snapshot()
            if (!request) return
            let url = ""
            try {
                const resolved = await RequestConfigServices.resolveRequest({collectionId, request})
                if (resolved.error || !resolved.url) return
                url = resolved.url
            } catch {
                return
            }
            if (cancelled) return
            if (cached && cached.origin === url) return
            if (automaticFailures.get(storeKey)?.url === url) return
            void introspect(true, url)
        }, delay)
        return () => {
            cancelled = true
            window.clearTimeout(timer)
        }
    }, [autoFetch, collectionId, enabled, endpointKey, introspect, schemaQuery.data, schemaQuery.isSuccess, snapshot, storeKey])

    const refresh = useCallback(() => {
        automaticFailures.delete(storeKey)
        void introspect(false)
    }, [introspect, storeKey])

    const importSchema = useCallback(async () => {
        const api = typeof window !== "undefined" ? window.electronAPI : undefined
        if (!api?.openFileDialog) {
            setActivity({phase: "error", action: "import", message: "Importing a schema file needs the desktop app"})
            return
        }
        const picked = await api.openFileDialog({title: "Import GraphQL schema", filters: SCHEMA_FILE_FILTERS})
        const filePath = picked.canceled ? "" : picked.filePaths[0] ?? ""
        if (!filePath) return
        // An imported file wins over a fetch still in flight.
        abortRef.current?.abort()
        setActivity({phase: "importing"})
        try {
            const result = await GraphQLSchemaServices.importFile(collectionId, requestId, filePath)
            automaticFailures.delete(storeKey)
            queryClient.setQueryData(key, result.schema)
            setActivity(result.warning ? {phase: "warning", message: result.warning} : {phase: "idle"})
        } catch (error) {
            setActivity({phase: "error", action: "import", message: rpcErrorMessage(error, "Could not import the schema")})
        }
    }, [collectionId, key, queryClient, requestId, storeKey])

    const clearSchema = useCallback(async () => {
        abortRef.current?.abort()
        try {
            await GraphQLSchemaServices.clear(collectionId, requestId)
        } catch (error) {
            setActivity({phase: "error", action: "clear", message: rpcErrorMessage(error, "Could not clear the schema")})
            return
        }
        automaticFailures.delete(storeKey)
        setActivity({phase: "idle"})
        // With nothing cached, the automatic fetch runs again.
        queryClient.setQueryData(key, null)
    }, [collectionId, key, queryClient, requestId, storeKey])

    return {
        info,
        schema: built.schema,
        buildError: built.error,
        isLoading: schemaQuery.isLoading,
        activity,
        refresh,
        importSchema,
        clearSchema,
    }
}

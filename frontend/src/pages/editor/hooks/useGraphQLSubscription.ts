import {useCallback, useMemo} from "react"
import {useQueryClient} from "@tanstack/react-query"
import {
    RequestConfigServices,
    requestConfigQueryKey,
    type RestRequestResponse,
} from "@/pages/editor/services/requestConfig.ts"
import {graphqlSubscriptionKey, socketSessions, useSocketSession} from "@/pages/editor/services/socketSessionStore.ts"
import {readGraphQLBody} from "@/pages/editor/utils/graphqlBody.ts"
import {isGraphQLSubscription} from "@/pages/editor/utils/graphqlOperations.ts"
import {rpcErrorMessage} from "@/rpc/client.ts"

/** Whether a request is a GraphQL request whose operation is a subscription. */
export const isSubscriptionRequest = (request?: RestRequestResponse | null): boolean => {
    const body = request?.body
    if (!body || body.disabled || body.mode !== "graphql") return false
    const {query, operationName} = readGraphQLBody(body)
    return isGraphQLSubscription(query, operationName)
}

/**
 * A GraphQL request's subscription. Subscribe resolves the request the way
 * Send does (variables, base URL, inherited auth, headers) and opens it over
 * WebSocket from Electron Main; the transcript lives in the socket session
 * store and ends when the tab closes.
 */
export const useGraphQLSubscription = (collectionId: string, requestId: string) => {
    const queryClient = useQueryClient()
    const key = graphqlSubscriptionKey(collectionId, requestId)
    const session = useSocketSession(key)

    const subscribe = useCallback(async () => {
        const request = queryClient.getQueryData<RestRequestResponse>(requestConfigQueryKey(collectionId, requestId))
        if (!collectionId || !request) return
        if (socketSessions.snapshot(key).status !== "disconnected") return
        socketSessions.markConnecting(key)
        let resolved
        try {
            resolved = await RequestConfigServices.resolveRequest({collectionId, request})
        } catch (error) {
            socketSessions.reportError(key, rpcErrorMessage(error, "Could not prepare the subscription"))
            return
        }
        // Unsubscribed while the request was being resolved.
        if (socketSessions.snapshot(key).status !== "connecting") return
        if (resolved.error) {
            socketSessions.reportError(key, resolved.error)
            return
        }
        if (!resolved.websocketUrl) {
            socketSessions.reportError(key, "Only a GraphQL body can be subscribed to")
            return
        }
        let payload: Record<string, unknown>
        try {
            payload = JSON.parse(resolved.body) as Record<string, unknown>
        } catch {
            socketSessions.reportError(key, "The GraphQL payload could not be built")
            return
        }
        const headers = Object.fromEntries(resolved.headers.map(header => [header.key, header.value]))
        try {
            await socketSessions.connect(key, {
                protocol: "graphql-ws",
                url: resolved.websocketUrl,
                headers,
                listeners: [],
                graphql: {
                    payload,
                    // Servers read auth from connection_init: some from top-level
                    // keys (Apollo), some from a headers object (Hasura).
                    connectionParams: {...headers, headers},
                    insecure: resolved.insecureSkipVerify,
                },
            })
        } catch {
            // connect() already recorded the error in the transcript.
        }
    }, [collectionId, key, queryClient, requestId])

    const unsubscribe = useCallback(() => socketSessions.disconnect(key, "Unsubscribed"), [key])
    const clear = useCallback(() => socketSessions.clear(key), [key])

    return useMemo(() => ({key, session, subscribe, unsubscribe, clear}), [key, session, subscribe, unsubscribe, clear])
}

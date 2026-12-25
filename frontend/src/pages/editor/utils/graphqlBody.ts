import type {GraphQLBody, RequestBody} from "../types/api.ts"

export interface NormalizedGraphQLBody {
    query: string
    variables: string
    operationName?: string
    subscriptionUrl?: string
}

/** A GraphQL body edit. Optional fields: undefined keeps the stored value, "" clears it. */
export interface GraphQLBodyUpdate {
    query: string
    variables: string
    operationName?: string
    subscriptionUrl?: string
}

const optionalText = (value: unknown): string | undefined =>
    typeof value === "string" && value.trim() ? value.trim() : undefined

/**
 * Reads body.graphql into the editor's shape. Postman stores variables as a
 * JSON string; some tools export an object, which is shown as indented JSON.
 */
export function readGraphQLBody(body?: RequestBody | null): NormalizedGraphQLBody {
    const gql = (body?.graphql ?? {}) as GraphQLBody & {variables?: unknown}
    const query = typeof gql.query === "string" ? gql.query : ""
    let variables = ""
    if (typeof gql.variables === "string") {
        variables = gql.variables
    } else if (gql.variables !== undefined && gql.variables !== null) {
        try {
            variables = JSON.stringify(gql.variables, null, 2)
        } catch {
            variables = ""
        }
    }
    const out: NormalizedGraphQLBody = {query, variables}
    const operationName = optionalText(gql.operationName)
    if (operationName) out.operationName = operationName
    const subscriptionUrl = optionalText(gql.subscriptionUrl)
    if (subscriptionUrl) out.subscriptionUrl = subscriptionUrl
    return out
}

/**
 * Returns base switched to mode with patch applied. The other modes' content
 * is kept, as the backend does (and Postman), and editing re-enables the body.
 */
export function withBodyMode(base: RequestBody | undefined | null, mode: RequestBody["mode"], patch: Partial<RequestBody>): RequestBody {
    const next: RequestBody = {...(base ?? {mode}), ...patch, mode}
    delete next.disabled
    return next
}

/**
 * Builds the body.graphql value to store. An undefined operationName or
 * subscriptionUrl keeps the previous one; an empty string clears it.
 */
export function nextGraphQLBody(previous: RequestBody | undefined | null, update: GraphQLBodyUpdate): GraphQLBody {
    const prev = readGraphQLBody(previous)
    const operationName = update.operationName !== undefined ? update.operationName.trim() : prev.operationName
    const subscriptionUrl = update.subscriptionUrl !== undefined ? update.subscriptionUrl.trim() : prev.subscriptionUrl
    const next: GraphQLBody = {query: update.query, variables: update.variables}
    if (operationName) next.operationName = operationName
    if (subscriptionUrl) next.subscriptionUrl = subscriptionUrl
    return next
}

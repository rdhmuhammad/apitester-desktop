import type {GraphQLBody, RequestBody} from "../types/api.ts"

export interface NormalizedGraphQLBody {
    query: string
    variables: string
    operationName?: string
}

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
    const operationName = typeof gql.operationName === "string" && gql.operationName.trim()
        ? gql.operationName.trim()
        : undefined
    return operationName ? {query, variables, operationName} : {query, variables}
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
 * Builds the body.graphql value to store. An undefined operationName keeps
 * the previous one; an empty string clears it.
 */
export function nextGraphQLBody(previous: RequestBody | undefined | null, update: {query: string; variables: string; operationName?: string}): GraphQLBody {
    const prev = readGraphQLBody(previous)
    const operationName = update.operationName !== undefined ? update.operationName.trim() : prev.operationName
    const next: GraphQLBody = {query: update.query, variables: update.variables}
    if (operationName) next.operationName = operationName
    return next
}

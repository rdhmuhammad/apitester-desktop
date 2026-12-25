/** One entry of a GraphQL response's top-level `errors`. */
export interface GraphQLResponseError {
    message: string
    path?: Array<string | number>
    locations?: Array<{line: number; column: number}>
    extensions?: Record<string, unknown>
}

const MAX_ERRORS = 200

const isRecord = (value: unknown): value is Record<string, unknown> =>
    typeof value === "object" && value !== null && !Array.isArray(value)

/**
 * The top-level `errors` of a GraphQL response body (parsed JSON or JSON
 * text), or [] when there are none. GraphQL servers report errors this way
 * even with HTTP 200, often next to partial `data`.
 */
export function readGraphQLErrors(body: unknown): GraphQLResponseError[] {
    let value = body
    if (typeof value === "string") {
        const text = value.trim()
        if (!text.startsWith("{")) return []
        try {
            value = JSON.parse(text)
        } catch {
            return []
        }
    }
    if (!isRecord(value) || !Array.isArray(value.errors)) return []
    return value.errors.slice(0, MAX_ERRORS).map((raw): GraphQLResponseError => {
        if (!isRecord(raw)) return {message: typeof raw === "string" ? raw : JSON.stringify(raw)}
        const message = typeof raw.message === "string" && raw.message.trim() ? raw.message : "(no message)"
        const path = Array.isArray(raw.path)
            ? raw.path.filter((part): part is string | number => typeof part === "string" || typeof part === "number")
            : []
        const locations = Array.isArray(raw.locations)
            ? raw.locations.filter((loc): loc is {line: number; column: number} =>
                isRecord(loc) && typeof loc.line === "number" && typeof loc.column === "number")
                .map(({line, column}) => ({line, column}))
            : []
        return {
            message,
            ...(path.length ? {path} : {}),
            ...(locations.length ? {locations} : {}),
            ...(isRecord(raw.extensions) && Object.keys(raw.extensions).length ? {extensions: raw.extensions} : {}),
        }
    })
}

/** ["user", "friends", 0, "name"] → "user.friends[0].name". */
export function formatGraphQLErrorPath(path: Array<string | number>): string {
    return path.reduce<string>((out, part) => {
        if (typeof part === "number") return `${out}[${part}]`
        return out ? `${out}.${part}` : part
    }, "")
}

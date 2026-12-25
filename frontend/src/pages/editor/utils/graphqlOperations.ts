import {Kind, parse, type OperationDefinitionNode} from "graphql"

export type GraphQLOperationType = "query" | "mutation" | "subscription"

export interface GraphQLOperationInfo {
    /** Undefined for an anonymous operation (including the `{ ... }` shorthand). */
    name?: string
    type: GraphQLOperationType
}

export interface GraphQLOperationAnalysis {
    operations: GraphQLOperationInfo[]
    /** The parser's message when the document is not valid GraphQL syntax. */
    syntaxError?: string
}

export interface PlaceholderRange {
    from: number
    to: number
}

/**
 * Masks {{variable}} placeholders outside strings with underscores of the same
 * length, so the document parses (an underscore run is a valid name and enum
 * value) and positions stay unchanged. Placeholders inside strings and block
 * strings are valid GraphQL already and are left alone.
 */
export function maskGraphQLPlaceholders(query: string): string {
    return scanGraphQLPlaceholders(query).masked
}

/** The masked text and the [from, to) offsets of every masked placeholder. */
export function scanGraphQLPlaceholders(query: string): {masked: string; ranges: PlaceholderRange[]} {
    let out = ""
    const ranges: PlaceholderRange[] = []
    let i = 0
    while (i < query.length) {
        if (query.startsWith('"""', i)) {
            const end = query.indexOf('"""', i + 3)
            const stop = end < 0 ? query.length : end + 3
            out += query.slice(i, stop)
            i = stop
            continue
        }
        const ch = query[i]
        if (ch === '"') {
            let j = i + 1
            while (j < query.length && query[j] !== '"' && query[j] !== "\n") {
                j += query[j] === "\\" ? 2 : 1
            }
            const stop = Math.min(j + 1, query.length)
            out += query.slice(i, stop)
            i = stop
            continue
        }
        if (ch === "#") {
            const end = query.indexOf("\n", i)
            const stop = end < 0 ? query.length : end
            out += query.slice(i, stop)
            i = stop
            continue
        }
        if (query.startsWith("{{", i)) {
            const end = query.indexOf("}}", i + 2)
            if (end >= 0 && !query.slice(i + 2, end).includes("\n")) {
                out += "_".repeat(end + 2 - i)
                ranges.push({from: i, to: end + 2})
                i = end + 2
                continue
            }
        }
        out += ch
        i += 1
    }
    return {masked: out, ranges}
}

/**
 * Finds the operations of a half-typed document: top-level `query`,
 * `mutation` and `subscription` keywords (with their names) and `{` shorthand
 * queries, skipping strings, comments and fragment definitions.
 */
function scanOperations(masked: string): GraphQLOperationInfo[] {
    const operations: GraphQLOperationInfo[] = []
    const tokens = masked
        .replace(/"""[\s\S]*?("""|$)/g, " ")
        .replace(/"(?:[^"\\\n]|\\.)*("|$)/gm, " ")
        .replace(/#[^\n]*/g, " ")
    let depth = 0
    let parens = 0
    let skippingFragment = false
    const re = /([{}()])|\b(query|mutation|subscription|fragment)\b(\s+([_A-Za-z][_0-9A-Za-z]*))?/g
    for (let match = re.exec(tokens); match; match = re.exec(tokens)) {
        // Braces inside (...) are object values in arguments or variable defaults.
        if (match[1] === "(") {
            parens += 1
            continue
        }
        if (match[1] === ")") {
            parens = Math.max(0, parens - 1)
            continue
        }
        if (parens > 0) continue
        if (match[1] === "{") {
            if (depth === 0 && !skippingFragment && !isPrecededByOperation(tokens, match.index)) {
                operations.push({type: "query"})
            }
            depth += 1
            continue
        }
        if (match[1] === "}") {
            depth = Math.max(0, depth - 1)
            if (depth === 0) skippingFragment = false
            continue
        }
        if (depth !== 0) continue
        if (match[2] === "fragment") {
            skippingFragment = true
            continue
        }
        operations.push({type: match[2] as GraphQLOperationType, name: match[4]})
    }
    return operations
}

// A `{` at depth 0 opens a shorthand query unless it belongs to an operation
// keyword seen before it (`query Name($a: Int) @dir {`).
function isPrecededByOperation(tokens: string, index: number): boolean {
    // Drop (...) groups first: a closing brace inside them does not end a definition.
    let before = tokens.slice(0, index)
    for (let previous = ""; previous !== before;) {
        previous = before
        before = before.replace(/\([^()]*\)/g, " ")
    }
    const segment = before.slice(before.lastIndexOf("}") + 1)
    return /\b(query|mutation|subscription|fragment)\b/.test(segment)
}

/** Lists the operations in a GraphQL document, tolerating {{variables}} and half-typed text. */
export function analyzeGraphQLOperations(query: string): GraphQLOperationAnalysis {
    if (!query.trim()) return {operations: []}
    const masked = maskGraphQLPlaceholders(query)
    try {
        const document = parse(masked, {noLocation: true})
        const operations = document.definitions
            .filter((definition): definition is OperationDefinitionNode => definition.kind === Kind.OPERATION_DEFINITION)
            .map((definition) => ({
                type: definition.operation as GraphQLOperationType,
                ...(definition.name ? {name: definition.name.value} : {}),
            }))
        return {operations}
    } catch (error) {
        const operations = scanOperations(masked).map((op) => (op.name ? op : {type: op.type}))
        return {operations, syntaxError: error instanceof Error ? error.message : String(error)}
    }
}

/**
 * The operation a request runs: the one named by operationName, or the only
 * operation when there is exactly one. Undefined when it is ambiguous.
 */
export function selectGraphQLOperation(
    analysis: GraphQLOperationAnalysis,
    operationName?: string,
): GraphQLOperationInfo | undefined {
    const wanted = operationName?.trim()
    if (wanted) return analysis.operations.find((op) => op.name === wanted)
    return analysis.operations.length === 1 ? analysis.operations[0] : undefined
}

/** Whether a GraphQL body runs a subscription (sent over WebSocket rather than HTTP). */
export function isGraphQLSubscription(query: string, operationName?: string): boolean {
    return selectGraphQLOperation(analyzeGraphQLOperations(query), operationName)?.type === "subscription"
}

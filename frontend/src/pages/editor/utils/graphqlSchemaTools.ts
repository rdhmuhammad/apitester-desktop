import {
    astFromValue,
    buildClientSchema,
    buildSchema,
    isEnumType,
    isInputObjectType,
    isInterfaceType,
    isObjectType,
    isScalarType,
    isUnionType,
    print,
    validateSchema,
    type GraphQLArgument,
    type GraphQLField,
    type GraphQLInputField,
    type GraphQLNamedType,
    type GraphQLSchema,
    type IntrospectionQuery,
} from "graphql"
import {
    CompletionItemKind,
    getAutocompleteSuggestions,
    getDiagnostics,
    getHoverInformation,
    Position,
} from "graphql-language-service"
import type {GraphQLSchemaInfo} from "../services/graphqlSchema.ts"
import {analyzeGraphQLOperations, scanGraphQLPlaceholders, type PlaceholderRange} from "./graphqlOperations.ts"

export interface BuiltGraphQLSchema {
    schema?: GraphQLSchema
    /** Why a cached schema could not be turned into a GraphQLSchema. */
    error?: string
}

// Building a large schema takes a while: keep one per cached copy, which
// react-query keeps the same object for until it is refetched.
const builtSchemas = new WeakMap<GraphQLSchemaInfo, BuiltGraphQLSchema>()

/** Builds a GraphQLSchema from a cached introspection result or SDL. */
export function buildGraphQLSchema(info: GraphQLSchemaInfo | null | undefined): BuiltGraphQLSchema {
    if (!info) return {}
    const cached = builtSchemas.get(info)
    if (cached) return cached
    let result: BuiltGraphQLSchema
    try {
        if (info.introspectionJson) {
            result = {schema: buildClientSchema(JSON.parse(info.introspectionJson) as IntrospectionQuery)}
        } else if (info.sdl) {
            // assumeValidSDL keeps autocomplete for schemas with minor problems
            // (import reports them as a warning).
            result = {schema: buildSchema(info.sdl, {assumeValidSDL: true})}
        } else {
            result = {error: "The cached schema is empty"}
        }
    } catch (error) {
        result = {error: error instanceof Error ? error.message : String(error)}
    }
    builtSchemas.set(info, result)
    return result
}

function lineStarts(text: string): number[] {
    const starts = [0]
    for (let i = 0; i < text.length; i++) {
        if (text[i] === "\n") starts.push(i + 1)
    }
    return starts
}

function toOffset(starts: number[], textLength: number, line: number, character: number): number {
    const start = starts[Math.max(0, Math.min(line, starts.length - 1))] ?? 0
    return Math.max(0, Math.min(start + character, textLength))
}

function toPosition(starts: number[], offset: number): Position {
    let line = 0
    while (line + 1 < starts.length && starts[line + 1] <= offset) line++
    return new Position(line, offset - starts[line])
}

const overlaps = (ranges: PlaceholderRange[], from: number, to: number) =>
    ranges.some((range) => from < range.to && to > range.from)

const inPlaceholder = (ranges: PlaceholderRange[], offset: number) =>
    ranges.some((range) => offset > range.from && offset < range.to)

/** Whether a document has anything but whitespace, commas and comments. */
function hasGraphQLContent(text: string): boolean {
    return text.replace(/#[^\n]*/g, "").replace(/[\s,]/g, "") !== ""
}

export interface GraphQLLintDiagnostic {
    from: number
    to: number
    severity: "error" | "warning" | "info"
    message: string
}

const SEVERITIES: GraphQLLintDiagnostic["severity"][] = ["error", "warning", "info", "info"]

/**
 * Syntax errors, and with a valid schema also validation errors and
 * deprecation warnings. {{variable}} placeholders are masked first, and
 * problems that touch one are dropped: they are filled in before sending.
 */
export function lintGraphQL(query: string, schema?: GraphQLSchema | null): GraphQLLintDiagnostic[] {
    const {masked, ranges} = scanGraphQLPlaceholders(query)
    if (!hasGraphQLContent(masked)) return []
    // getDiagnostics asserts the schema is valid: fall back to syntax errors.
    const usable = schema && validateSchema(schema).length === 0 ? schema : null
    let results
    try {
        results = getDiagnostics(masked, usable)
    } catch {
        return []
    }
    const starts = lineStarts(query)
    const length = query.length
    const out: GraphQLLintDiagnostic[] = []
    for (const item of results) {
        if (!item.message) continue
        let from = toOffset(starts, length, item.range.start.line, item.range.start.character)
        // Ranges end one past the token.
        let to = toOffset(starts, length, item.range.end.line, item.range.end.character - 1)
        if (from >= length) from = Math.max(0, length - 1)
        to = Math.min(Math.max(to, from + 1), length)
        if (from >= to) continue
        if (overlaps(ranges, from, to)) continue
        out.push({from, to, severity: SEVERITIES[(item.severity ?? 1) - 1] ?? "error", message: item.message})
    }
    return out
}

/** The hover text for the character at offset, or "" (no schema, placeholder, nothing there). */
export function graphqlHoverText(query: string, offset: number, schema?: GraphQLSchema | null): string {
    if (!schema) return ""
    const {masked, ranges} = scanGraphQLPlaceholders(query)
    if (offset < 0 || offset >= query.length) return ""
    if (ranges.some((range) => offset >= range.from && offset < range.to)) return ""
    try {
        const contents = getHoverInformation(schema, masked, toPosition(lineStarts(masked), offset))
        if (typeof contents === "string") return contents.trim()
        if (Array.isArray(contents)) {
            return contents.map((part) => (typeof part === "string" ? part : part.value)).join("\n\n").trim()
        }
        return (contents as {value?: string})?.value?.trim() ?? ""
    } catch {
        return ""
    }
}

export interface GraphQLCompletion {
    label: string
    detail: string
    documentation?: string
    deprecated: boolean
    /** A CodeMirror completion type, for the icon. */
    type: string
}

const COMPLETION_TYPES: Record<number, string> = {
    [CompletionItemKind.Field]: "property",
    [CompletionItemKind.Variable]: "variable",
    [CompletionItemKind.Class]: "class",
    [CompletionItemKind.Interface]: "interface",
    [CompletionItemKind.Enum]: "enum",
    [CompletionItemKind.EnumMember]: "enum",
    [CompletionItemKind.Keyword]: "keyword",
    [CompletionItemKind.Function]: "function",
    [CompletionItemKind.Method]: "method",
    [CompletionItemKind.TypeParameter]: "type",
    [CompletionItemKind.Constant]: "constant",
    [CompletionItemKind.Value]: "constant",
}

/** Schema-aware suggestions at offset; none inside a {{variable}}. */
export function graphqlCompletions(query: string, offset: number, schema: GraphQLSchema): GraphQLCompletion[] {
    const {masked, ranges} = scanGraphQLPlaceholders(query)
    if (inPlaceholder(ranges, offset)) return []
    let items
    try {
        items = getAutocompleteSuggestions(schema, masked, toPosition(lineStarts(masked), offset))
    } catch {
        return []
    }
    return items.map((item) => ({
        label: item.label,
        detail: item.detail ?? "",
        ...(item.documentation ? {documentation: String(item.documentation)} : {}),
        deprecated: Boolean(item.isDeprecated),
        type: COMPLETION_TYPES[item.kind ?? 0] ?? "text",
    }))
}

function namedOperations(query: string): string[] | undefined {
    const analysis = analyzeGraphQLOperations(query)
    if (analysis.syntaxError) return undefined
    return analysis.operations.map((op) => op.name ?? "")
}

/**
 * The operationName to store after the query changed from previousQuery to
 * query, or undefined to keep the stored one. A name that no longer matches
 * moves to the operation at the same position (a rename) or the first named
 * one; a single operation needs no name. Half-typed documents keep it.
 */
export function operationNameAfterEdit(previousQuery: string, query: string, storedName?: string): string | undefined {
    const names = namedOperations(query)
    if (!names) return undefined
    const stored = storedName?.trim() ?? ""
    if (stored && names.includes(stored)) return undefined
    if (names.length <= 1) return stored ? "" : undefined
    const previous = namedOperations(previousQuery)
    const index = stored && previous ? previous.indexOf(stored) : -1
    const renamed = index >= 0 && previous?.length === names.length ? names[index] : ""
    const next = renamed || names.find(Boolean) || ""
    return next === stored ? undefined : next
}

/** "just now", "5 min ago", "3 h ago", "2 days ago". */
export function describeSchemaAge(fetchedAt: number, now: number): string {
    const minutes = Math.floor(Math.max(0, now - fetchedAt) / 60_000)
    if (minutes < 1) return "just now"
    if (minutes < 60) return `${minutes} min ago`
    const hours = Math.floor(minutes / 60)
    if (hours < 24) return `${hours} h ago`
    const days = Math.floor(hours / 24)
    return days === 1 ? "1 day ago" : `${days} days ago`
}

/** "[User!]!" → "User". */
export const namedTypeName = (typeString: string): string => typeString.replace(/[[\]!\s]/g, "")

export interface DocsArgument {
    name: string
    type: string
    description?: string
    defaultValue?: string
}

export interface DocsField {
    name: string
    type: string
    description?: string
    args: DocsArgument[]
    /** Input object fields only. */
    defaultValue?: string
    deprecationReason?: string
}

export interface DocsEnumValue {
    name: string
    description?: string
    deprecationReason?: string
}

export type DocsTypeKind = "object" | "interface" | "union" | "enum" | "input" | "scalar"

export interface DocsType {
    name: string
    kind: DocsTypeKind
    description?: string
    fields: DocsField[]
    interfaces: string[]
    possibleTypes: string[]
    enumValues: DocsEnumValue[]
}

function formatDefault(item: GraphQLArgument | GraphQLInputField): string | undefined {
    if (item.defaultValue === undefined) return undefined
    try {
        const ast = astFromValue(item.defaultValue, item.type)
        return ast ? print(ast) : undefined
    } catch {
        return undefined
    }
}

function describeArgument(arg: GraphQLArgument | GraphQLInputField): DocsArgument {
    const defaultValue = formatDefault(arg)
    return {
        name: arg.name,
        type: String(arg.type),
        ...(arg.description ? {description: arg.description} : {}),
        ...(defaultValue !== undefined ? {defaultValue} : {}),
    }
}

const describeField = (field: GraphQLField<unknown, unknown>): DocsField => ({
    name: field.name,
    type: String(field.type),
    ...(field.description ? {description: field.description} : {}),
    args: field.args.map(describeArgument),
    ...(field.deprecationReason ? {deprecationReason: field.deprecationReason} : {}),
})

function kindOf(type: GraphQLNamedType): DocsTypeKind {
    if (isObjectType(type)) return "object"
    if (isInterfaceType(type)) return "interface"
    if (isUnionType(type)) return "union"
    if (isEnumType(type)) return "enum"
    if (isInputObjectType(type)) return "input"
    return "scalar"
}

/** A named type as the Docs panel shows it, or undefined when the schema lacks it. */
export function describeGraphQLType(schema: GraphQLSchema, name: string): DocsType | undefined {
    const type = schema.getType(namedTypeName(name))
    if (!type) return undefined
    const base: DocsType = {
        name: type.name,
        kind: kindOf(type),
        ...(type.description ? {description: type.description} : {}),
        fields: [],
        interfaces: [],
        possibleTypes: [],
        enumValues: [],
    }
    if (isObjectType(type) || isInterfaceType(type)) {
        base.fields = Object.values(type.getFields()).map(describeField)
        base.interfaces = type.getInterfaces().map((item) => item.name)
    }
    if (isInterfaceType(type) || isUnionType(type)) {
        base.possibleTypes = schema.getPossibleTypes(type).map((item) => item.name)
    }
    if (isInputObjectType(type)) {
        base.fields = Object.values(type.getFields()).map((field) => ({
            ...describeArgument(field),
            args: [],
            ...(field.deprecationReason ? {deprecationReason: field.deprecationReason} : {}),
        }))
    }
    if (isEnumType(type)) {
        base.enumValues = type.getValues().map((value) => ({
            name: value.name,
            ...(value.description ? {description: value.description} : {}),
            ...(value.deprecationReason ? {deprecationReason: value.deprecationReason} : {}),
        }))
    }
    if (isScalarType(type) && type.specifiedByURL) {
        base.description = [base.description, `Specified by ${type.specifiedByURL}`].filter(Boolean).join("\n")
    }
    return base
}

export interface DocsRootType {
    operation: "query" | "mutation" | "subscription"
    name: string
    description?: string
}

/** The schema's query, mutation and subscription root types, in that order. */
export function graphqlRootTypes(schema: GraphQLSchema): DocsRootType[] {
    const roots: DocsRootType[] = []
    const add = (operation: DocsRootType["operation"], type: GraphQLNamedType | null | undefined) => {
        if (type) roots.push({operation, name: type.name, ...(type.description ? {description: type.description} : {})})
    }
    add("query", schema.getQueryType())
    add("mutation", schema.getMutationType())
    add("subscription", schema.getSubscriptionType())
    return roots
}

/** Named types (not the introspection ones) whose name contains term, sorted. */
export function searchGraphQLTypes(schema: GraphQLSchema, term: string): string[] {
    const needle = term.trim().toLowerCase()
    return Object.keys(schema.getTypeMap())
        .filter((name) => !name.startsWith("__") && (!needle || name.toLowerCase().includes(needle)))
        .sort((a, b) => a.localeCompare(b))
}

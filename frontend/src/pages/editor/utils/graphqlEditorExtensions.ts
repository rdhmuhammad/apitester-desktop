import type {Extension} from "@codemirror/state"
import {EditorView, ViewPlugin, hoverTooltip} from "@codemirror/view"
import {linter} from "@codemirror/lint"
import type {Completion, CompletionContext, CompletionResult} from "@codemirror/autocomplete"
import type {GraphQLSchema} from "graphql"
import {getSchema, graphqlLanguage, jump, optionsStateField, schemaStateField, updateSchema} from "cm6-graphql"
import {graphqlCompletions, graphqlHoverText, lintGraphQL} from "./graphqlSchemaTools.ts"

export interface GraphQLDocsRequest {
    field?: string
    type?: string
    parentType?: string
}

export interface GraphQLEditorBridge {
    /** Never changes: Sandpack appends a changed extensions array instead of replacing it. */
    extensions: Extension[]
    /** Swaps the schema in every editor using these extensions. */
    setSchema: (schema?: GraphQLSchema) => void
}

// Completion only opens by itself after a name character, as in cm6-graphql.
const AUTOCOMPLETE_CHARS = /^[a-zA-Z0-9_@(]$/

function completionSource(ctx: CompletionContext): CompletionResult | null {
    const schema = getSchema(ctx.state)
    if (!schema) return null
    const word = ctx.matchBefore(/\w*/)
    if (!word) return null
    if (!ctx.explicit && !AUTOCOMPLETE_CHARS.test(word.text.slice(-1))) return null
    const items = graphqlCompletions(ctx.state.doc.toString(), ctx.pos, schema)
    if (items.length === 0) return null
    return {
        from: word.from,
        validFor: /^\w*$/,
        options: items.map((item): Completion => ({
            label: item.label,
            detail: item.deprecated ? `${item.detail} (deprecated)`.trim() : item.detail,
            type: item.type,
            boost: item.deprecated ? -1 : 0,
            ...(item.documentation
                ? {
                    info: () => {
                        const el = document.createElement("div")
                        el.className = "cm-graphql-info"
                        el.textContent = item.documentation ?? ""
                        return el
                    },
                }
                : {}),
        })),
    }
}

function renderHover(text: string): HTMLElement {
    const dom = document.createElement("div")
    dom.className = "cm-graphql-hover"
    const split = text.indexOf("\n\n")
    const signature = document.createElement("code")
    signature.textContent = split < 0 ? text : text.slice(0, split)
    dom.appendChild(signature)
    if (split >= 0) {
        const description = document.createElement("p")
        description.textContent = text.slice(split + 2)
        dom.appendChild(description)
    }
    return dom
}

const graphqlTheme = EditorView.baseTheme({
    ".cm-graphql-hover": {padding: "6px 10px", maxWidth: "460px", fontSize: "12px", lineHeight: "1.5"},
    ".cm-graphql-hover code": {fontFamily: "var(--font-mono, monospace)", whiteSpace: "pre-wrap", fontWeight: "600"},
    ".cm-graphql-hover p": {margin: "4px 0 0", whiteSpace: "pre-wrap"},
    ".cm-graphql-info": {whiteSpace: "pre-wrap", maxWidth: "360px"},
})

/**
 * Schema-aware GraphQL editing for the query editor: completion, validation
 * and hover docs that mask {{variable}} placeholders first, plus Ctrl/Cmd+click
 * to open a type in the Docs panel. The schema lives in cm6-graphql's state
 * field, so changing it relints without rebuilding the editor.
 */
export function createGraphQLEditorBridge(onShowInDocs: (request: GraphQLDocsRequest) => void): GraphQLEditorBridge {
    let current: GraphQLSchema | undefined
    const views = new Set<EditorView>()

    const trackViews = ViewPlugin.define((view) => {
        views.add(view)
        return {
            destroy() {
                views.delete(view)
            },
        }
    })

    const extensions: Extension[] = [
        // Read when an editor is created, so a remount starts with the latest schema.
        schemaStateField.init(() => current),
        optionsStateField.init(() => ({
            onShowInDocs: (field?: string, type?: string, parentType?: string) => onShowInDocs({field, type, parentType}),
        })),
        graphqlLanguage.data.of({autocomplete: completionSource}),
        linter(
            (view) => lintGraphQL(view.state.doc.toString(), getSchema(view.state) || null),
            {
                delay: 300,
                needsRefresh: (update) => update.startState.field(schemaStateField) !== update.state.field(schemaStateField),
            },
        ),
        hoverTooltip((view, pos, side) => {
            const schema = getSchema(view.state)
            if (!schema) return null
            const offset = side < 0 ? pos - 1 : pos
            const text = graphqlHoverText(view.state.doc.toString(), offset, schema)
            if (!text) return null
            const word = view.state.wordAt(Math.max(0, offset))
            return {
                pos: word?.from ?? offset,
                end: word?.to ?? offset + 1,
                above: true,
                create: () => ({dom: renderHover(text)}),
            }
        }),
        jump,
        trackViews,
        graphqlTheme,
    ]

    return {
        extensions,
        setSchema(schema) {
            current = schema
            for (const view of views) {
                if (getSchema(view.state) !== schema) updateSchema(view, schema)
            }
        },
    }
}

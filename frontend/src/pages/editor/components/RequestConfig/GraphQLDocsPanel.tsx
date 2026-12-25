import React, {useEffect, useMemo, useRef, useState} from "react"
import type {GraphQLSchema} from "graphql"
import {ChevronLeft, X} from "lucide-react"
import {Input} from "@/components/ui/input.tsx"
import {
    describeGraphQLType,
    graphqlRootTypes,
    namedTypeName,
    searchGraphQLTypes,
    type DocsArgument,
    type DocsField,
    type DocsTypeKind,
} from "@/pages/editor/utils/graphqlSchemaTools.ts"

export interface GraphQLDocsTarget {
    typeName: string
    field?: string
    /** Changes on every request, so asking twice for the same type still navigates. */
    seq: number
}

interface GraphQLDocsPanelProps {
    schema: GraphQLSchema
    target?: GraphQLDocsTarget
    onClose: () => void
}

const KIND_LABELS: Record<DocsTypeKind, string> = {
    object: "Object type",
    interface: "Interface",
    union: "Union",
    enum: "Enum",
    input: "Input type",
    scalar: "Scalar",
}

const MAX_LISTED_TYPES = 300

/** "[User!]!" with "User" as a link to that type. */
const TypeRef: React.FC<{type: string; onOpen: (name: string) => void}> = ({type, onOpen}) => {
    const name = namedTypeName(type)
    const at = type.indexOf(name)
    return (
        <span className="font-mono">
            {type.slice(0, at)}
            <button type="button" className="text-sky-700 hover:underline dark:text-sky-300" onClick={() => onOpen(name)}>
                {name}
            </button>
            {type.slice(at + name.length)}
        </span>
    )
}

const Arguments: React.FC<{args: DocsArgument[]; onOpen: (name: string) => void}> = ({args, onOpen}) => {
    if (args.length === 0) return null
    return (
        <>
            (
            {args.map((arg, index) => (
                <span key={arg.name} title={arg.description}>
                    {index > 0 && ", "}
                    <span className="text-foreground">{arg.name}</span>: <TypeRef type={arg.type} onOpen={onOpen}/>
                    {arg.defaultValue !== undefined && <span className="text-muted-foreground"> = {arg.defaultValue}</span>}
                </span>
            ))}
            )
        </>
    )
}

const FieldRow: React.FC<{field: DocsField; highlighted: boolean; onOpen: (name: string) => void}> = ({field, highlighted, onOpen}) => {
    const ref = useRef<HTMLLIElement>(null)
    useEffect(() => {
        if (highlighted) ref.current?.scrollIntoView({block: "nearest"})
    }, [highlighted])
    return (
        <li
            ref={ref}
            className={`rounded px-1.5 py-1 ${highlighted ? "bg-amber-100 dark:bg-amber-900/30" : ""}`}
            data-testid="graphql-docs-field"
            data-field={field.name}
        >
            <div className="font-mono text-xs leading-5">
                <span className={`font-semibold ${field.deprecationReason ? "line-through" : ""}`}>{field.name}</span>
                <Arguments args={field.args} onOpen={onOpen}/>: <TypeRef type={field.type} onOpen={onOpen}/>
                {field.defaultValue !== undefined && <span className="text-muted-foreground"> = {field.defaultValue}</span>}
            </div>
            {field.description && <p className="whitespace-pre-wrap text-xs text-muted-foreground">{field.description}</p>}
            {field.deprecationReason && (
                <p className="text-xs text-amber-700 dark:text-amber-300">Deprecated: {field.deprecationReason}</p>
            )}
        </li>
    )
}

/**
 * Browses the schema: the query, mutation and subscription root types, every
 * named type with its fields, arguments, values and descriptions, and a type
 * search. Ctrl/Cmd+click in the query opens the clicked field's type here.
 */
export const GraphQLDocsPanel: React.FC<GraphQLDocsPanelProps> = ({schema, target, onClose}) => {
    const [stack, setStack] = useState<string[]>(() => (target ? [target.typeName] : []))
    const [highlight, setHighlight] = useState<string | undefined>(target?.field)
    const [search, setSearch] = useState("")
    const [seenSeq, setSeenSeq] = useState(target?.seq)
    if (target && target.seq !== seenSeq) {
        setSeenSeq(target.seq)
        setStack((previous) => (previous[previous.length - 1] === target.typeName ? previous : [...previous, target.typeName]))
        setHighlight(target.field)
    }

    const current = stack[stack.length - 1]
    const type = useMemo(() => (current ? describeGraphQLType(schema, current) : undefined), [current, schema])
    const roots = useMemo(() => graphqlRootTypes(schema), [schema])
    const types = useMemo(() => searchGraphQLTypes(schema, search), [schema, search])

    const open = (name: string) => {
        setHighlight(undefined)
        setStack((previous) => [...previous, namedTypeName(name)])
    }
    const back = () => {
        setHighlight(undefined)
        setStack((previous) => previous.slice(0, -1))
    }

    return (
        <div className="flex h-full min-h-0 flex-col" data-testid="graphql-docs-panel">
            <div className="flex items-center gap-1 border-b border-border px-2 py-1.5">
                {current && (
                    <button type="button" onClick={back} aria-label="Back" data-testid="graphql-docs-back"
                            className="rounded p-0.5 text-muted-foreground hover:bg-muted hover:text-foreground">
                        <ChevronLeft className="h-4 w-4"/>
                    </button>
                )}
                <span className="mr-auto truncate text-xs font-semibold" data-testid="graphql-docs-title">
                    {current ?? "Docs"}
                </span>
                <button type="button" onClick={onClose} aria-label="Close docs" data-testid="graphql-docs-close"
                        className="rounded p-0.5 text-muted-foreground hover:bg-muted hover:text-foreground">
                    <X className="h-4 w-4"/>
                </button>
            </div>
            <div className="min-h-0 flex-1 space-y-3 overflow-auto p-2 text-xs">
                {current && !type && <p className="text-muted-foreground">The schema has no type named {current}.</p>}
                {type && (
                    <>
                        <div className="space-y-1">
                            <p className="text-[11px] font-medium uppercase tracking-wide text-muted-foreground">{KIND_LABELS[type.kind]}</p>
                            {type.description && <p className="whitespace-pre-wrap">{type.description}</p>}
                            {type.interfaces.length > 0 && (
                                <p className="text-muted-foreground">
                                    Implements{" "}
                                    {type.interfaces.map((name, index) => (
                                        <span key={name}>{index > 0 && ", "}<TypeRef type={name} onOpen={open}/></span>
                                    ))}
                                </p>
                            )}
                        </div>
                        {type.fields.length > 0 && (
                            <section>
                                <h4 className="mb-1 text-[11px] font-medium uppercase tracking-wide text-muted-foreground">
                                    {type.kind === "input" ? "Input fields" : "Fields"}
                                </h4>
                                <ul className="space-y-0.5">
                                    {type.fields.map((field) => (
                                        <FieldRow key={field.name} field={field} highlighted={field.name === highlight} onOpen={open}/>
                                    ))}
                                </ul>
                            </section>
                        )}
                        {type.possibleTypes.length > 0 && (
                            <section>
                                <h4 className="mb-1 text-[11px] font-medium uppercase tracking-wide text-muted-foreground">Possible types</h4>
                                <ul className="space-y-0.5">
                                    {type.possibleTypes.map((name) => <li key={name}><TypeRef type={name} onOpen={open}/></li>)}
                                </ul>
                            </section>
                        )}
                        {type.enumValues.length > 0 && (
                            <section>
                                <h4 className="mb-1 text-[11px] font-medium uppercase tracking-wide text-muted-foreground">Values</h4>
                                <ul className="space-y-1">
                                    {type.enumValues.map((value) => (
                                        <li key={value.name}>
                                            <span className={`font-mono font-semibold ${value.deprecationReason ? "line-through" : ""}`}>{value.name}</span>
                                            {value.description && <p className="whitespace-pre-wrap text-muted-foreground">{value.description}</p>}
                                            {value.deprecationReason && (
                                                <p className="text-amber-700 dark:text-amber-300">Deprecated: {value.deprecationReason}</p>
                                            )}
                                        </li>
                                    ))}
                                </ul>
                            </section>
                        )}
                    </>
                )}
                {!current && (
                    <>
                        <Input value={search} onChange={(event) => setSearch(event.target.value)} placeholder="Search types"
                               className="h-7 text-xs" aria-label="Search types" data-testid="graphql-docs-search"/>
                        {!search.trim() && (
                            <section>
                                <h4 className="mb-1 text-[11px] font-medium uppercase tracking-wide text-muted-foreground">Root types</h4>
                                <ul className="space-y-1">
                                    {roots.map((root) => (
                                        <li key={root.operation}>
                                            <span className="font-mono">{root.operation}: </span>
                                            <TypeRef type={root.name} onOpen={open}/>
                                            {root.description && <p className="whitespace-pre-wrap text-muted-foreground">{root.description}</p>}
                                        </li>
                                    ))}
                                </ul>
                            </section>
                        )}
                        <section>
                            <h4 className="mb-1 text-[11px] font-medium uppercase tracking-wide text-muted-foreground">
                                {search.trim() ? `Types matching "${search.trim()}"` : "All types"}
                            </h4>
                            {types.length === 0 && <p className="text-muted-foreground">No types match.</p>}
                            <ul className="space-y-0.5">
                                {types.slice(0, MAX_LISTED_TYPES).map((name) => <li key={name}><TypeRef type={name} onOpen={open}/></li>)}
                            </ul>
                            {types.length > MAX_LISTED_TYPES && (
                                <p className="mt-1 text-muted-foreground">{types.length - MAX_LISTED_TYPES} more: search to narrow the list.</p>
                            )}
                        </section>
                    </>
                )}
            </div>
        </div>
    )
}

export default GraphQLDocsPanel

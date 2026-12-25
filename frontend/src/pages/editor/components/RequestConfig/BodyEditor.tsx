import {ToggleLeft, ToggleRight, Trash2, Plus} from "lucide-react";
import {Input} from "@/components/ui/input.tsx";
import {Button} from "@/components/ui/button.tsx";
import {SandpackScriptEditor} from "@/components/ui/sandpack-script-editor.tsx";
import {cn} from "@/lib/utils.ts";
import React, {useCallback, useEffect, useImperativeHandle, useMemo, useRef, useState} from "react";
import {useDebouncedCallback} from "use-debounce";
import type {ItemUrl} from "@/pages/editor/types/api.ts";
import {setFile, removeFile} from "@/lib/fileStore.ts";
import type {RequestBody} from "@/pages/editor/types/api.ts";
import {useCollectionVariables} from "@/layout/hooks/useCollectionVariables.ts";
import {useCodeDiagnostic} from "@/hooks/useCodeDiagnostic.ts";
import {VariableDialog} from "./VariableDialog.tsx";
import {VariableInput} from "./VariableInput.tsx";
import {createVariableExtensions, type VariableTriggerInfo} from "./codeMirrorVariableExtensions.ts";
import {GraphQLBodyEditor, type BodyEditorHandle, type GraphQLBodyChange, type GraphQLSchemaContext} from "./GraphQLBodyEditor.tsx";

import {EditorView} from "@codemirror/view";

import type {ContentType} from "@/pages/editor/utils/bodyContentType.ts";

export type {BodyEditorHandle, ContentType};

const getFileDisplayName = (src?: string): string =>
    src ? src.split(/[/\\]/).pop() || src : ""

const getSelectedFilePath = (file: File): string =>
    (typeof window !== "undefined" ? window.electronAPI?.getPathForFile?.(file) || "" : "") || file.name

interface IBodyEditor {
    contentType: ContentType
    body?: RequestBody
    onJsonChange: (value: string) => unknown
    onFormDataChange: (value: ItemUrl[]) => unknown
    onGraphQLChange: (value: GraphQLBodyChange) => unknown
    onContentTypeChange?: (contentType: ContentType) => void
    graphqlSchemaContext?: GraphQLSchemaContext
}

export const BodyEditor = React.forwardRef<BodyEditorHandle, IBodyEditor>((
    {
        contentType,
        body,
        onJsonChange,
        onFormDataChange,
        onGraphQLChange,
        onContentTypeChange: _onContentTypeChange,
        graphqlSchemaContext,
    }, ref) => {

    const selectBody = body
    const { variables } = useCollectionVariables()
    const { diagnostic: jsonDiagnostic, linterExtension: jsonLinter } = useCodeDiagnostic(
        selectBody?.raw ?? "",
        { language: "json" }
    )

    const [cmDialogState, setCmDialogState] = useState<{
        open: boolean
        x: number
        y: number
        filter: string
        from: number
        to: number
        view: EditorView | null
    }>({
        open: false,
        x: 0,
        y: 0,
        filter: "",
        from: 0,
        to: 0,
        view: null,
    })

    const onCmTrigger = useCallback((info: VariableTriggerInfo) => {
        setCmDialogState({
            open: true,
            x: info.x,
            y: info.y,
            filter: info.filter,
            from: info.from,
            to: info.to,
            view: info.view,
        })
    }, [])

    const onCmDismiss = useCallback(() => {
        setCmDialogState((prev) => (prev.open ? { ...prev, open: false } : prev))
    }, [])

    const handleCmSelectVariable = (key: string) => {
        if (cmDialogState.view) {
            cmDialogState.view.dispatch({
                changes: {
                    from: cmDialogState.from,
                    to: cmDialogState.to,
                    insert: `{{${key}}}`,
                },
                selection: { anchor: cmDialogState.from + key.length + 4 },
            })
            cmDialogState.view.focus()
        }
        setCmDialogState((prev) => ({ ...prev, open: false }))
    }

    const cmVarExtensions = useMemo(() => {
        return createVariableExtensions(variables, onCmTrigger, onCmDismiss)
    }, [variables, onCmTrigger, onCmDismiss])

    const jsonExtensions = useMemo(() => [jsonLinter, ...cmVarExtensions], [jsonLinter, cmVarExtensions])
    const debouncedJsonChange = useDebouncedCallback(onJsonChange, 400)
    const debouncedFormDataChange = useDebouncedCallback(onFormDataChange, 350)
    const graphqlRef = useRef<BodyEditorHandle>(null)

    // Pending (debounced) edits are saved before the parent switches body type,
    // so a late save cannot switch the mode back.
    useImperativeHandle(ref, () => ({
        flush: async () => {
            await Promise.all([
                debouncedJsonChange.flush(),
                debouncedFormDataChange.flush(),
                graphqlRef.current?.flush(),
            ])
        },
    }), [debouncedJsonChange, debouncedFormDataChange])

    // The parent remounts this editor per request tab, so pending edits still
    // target the request they were typed into: save them rather than drop them.
    useEffect(() => () => {
        void debouncedJsonChange.flush()
        void debouncedFormDataChange.flush()
    }, [debouncedJsonChange, debouncedFormDataChange])

    const toggleMultipartField = (field: keyof ItemUrl, pId: string, idx?: number) => {
        const body = (selectBody?.formdata ?? []).map((item, i) => {
            const matched = item.id ? item.id === pId : i === idx
            if (!matched) return item;
            const nextValue =
                field === "disabled"
                    ? !item[field]
                    : item[field] === "text" ? "file" : "text"
            const updated = {
                ...item,
                [field]: nextValue
            };
            if (field === "type") {
                updated.value = ""
                updated.src = ""
                if (nextValue === "text" && item.id) removeFile(item.id)
            }
            return updated as ItemUrl;
        })
        onFormDataChange(body)
    }

    const updateFormdataField = (pId: string, field: keyof ItemUrl, value: string | boolean, idx?: number) => {
        const body = (selectBody?.formdata ?? []).map((item, i) =>
            (item.id ? item.id === pId : i === idx) ? {...item, [field]: value} : item
        )
        debouncedFormDataChange(body)
    }

    const removeFormdataField = (pId: string, idx?: number) => {
        if (pId) removeFile(pId)
        const body = (selectBody?.formdata ?? []).filter((item, i) =>
            item.id ? item.id !== pId : i !== idx
        )
        onFormDataChange(body)
    }

    const addFormdataField = (key: string, value: string, description: string, type: string) => {
        const id = crypto.randomUUID()
        const pickedFile = newFileRef.current
        const newVar: ItemUrl = {
            id,
            key,
            value: type === "file" ? (pickedFile?.name || getFileDisplayName(value)) : value,
            description,
            type,
            src: type === "file" ? value : "",
        }
        if (type === "file" && pickedFile) {
            setFile(id, pickedFile)
            newFileRef.current = null
        }
        const body = [...(selectBody?.formdata ?? []), newVar]
        onFormDataChange(body)
    }

    const [newFdKey, setNewFdKey] = useState("")
    const [newFdValue, setNewFdValue] = useState("")
    const [newFdValueType, setNewFdValueType] = useState<"file" | "text">("text")
    const [newFdDesc, setNewFdDesc] = useState("")
    const newFileRef = useRef<File | null>(null)

    switch (contentType) {
        case "graphql":
            return <GraphQLBodyEditor ref={graphqlRef} body={selectBody} onChange={onGraphQLChange}
                                      schemaContext={graphqlSchemaContext}/>
        case "application/json":
            return (
                <div className="relative rounded-lg overflow-hidden">
                    <div
                        className="h-[280px] min-h-[280px] resize-y overflow-hidden rounded-lg border border-border"
                    >
                        <SandpackScriptEditor
                            value={selectBody?.raw ?? ""}
                            onChange={debouncedJsonChange}
                            fileName="request-body.json"
                            className="h-full"
                            extensions={jsonExtensions}
                        />
                    </div>
                    {jsonDiagnostic && (
                        <p role="alert" className="mt-2 rounded-md border border-red-200 dark:border-red-900/50 bg-red-50 dark:bg-red-950/40 px-3 py-2 text-xs text-red-700 dark:text-red-300">
                            Invalid JSON: {jsonDiagnostic.message}
                        </p>
                    )}
                    <VariableDialog
                        open={cmDialogState.open}
                        position={{ x: cmDialogState.x, y: cmDialogState.y }}
                        initialSearch={cmDialogState.filter}
                        onSelect={handleCmSelectVariable}
                        onClose={() => setCmDialogState((prev) => ({ ...prev, open: false }))}
                    />
                </div>
            )
        case "multipart/form-data":
            return (
                <div className="relative rounded-lg overflow-hidden border border-border">
                    <div
                        className="grid grid-cols-12 bg-muted px-3 py-2 text-xs font-medium uppercase tracking-wide text-muted-foreground">
                        <span className="col-span-3">Key</span>
                        <span className="col-span-3">Value</span>
                        <span className="col-span-4">Description</span>
                        <span className="col-span-2"/>
                    </div>
                    {selectBody?.formdata?.map((item, idx) => {
                        const rowKey = item.id || String(idx)
                        return (
                        <div key={rowKey}
                             className={cn(
                                 "grid grid-cols-12 border-t border-border px-3 py-2 items-center",
                                 item.disabled && "opacity-50"
                             )}>
                            <div className="col-span-3">
                                <VariableInput
                                    value={item.key}
                                    onChange={(e) => updateFormdataField(item.id ?? "", "key", e.target.value, idx)}
                                    className="h-8"
                                    disabled={item.disabled}
                                />
                            </div>
                            <div className="col-span-3 pl-2">
                                <div className={cn(
                                    "flex h-8 items-center justify-between rounded-md border border-input bg-background",
                                    "transition-[color,box-shadow]",
                                    " focus-within:ring-[3px] focus-within:ring-gray-300",
                                )}>
                                    {item.type === "file" ? (
                                        <div className="flex-1 min-w-0 ml-2">
                                            <input
                                                id={`file-${rowKey}`}
                                                type="file"
                                                className="hidden"
                                                onChange={(e) => {
                                                    const file = e.target.files?.[0]
                                                    e.target.value = ""
                                                    if (!file) return
                                                    const rowId = item.id || crypto.randomUUID()
                                                    const filePath = getSelectedFilePath(file)
                                                    setFile(rowId, file)
                                                    // Flush immediately so a fast key edit or Send click cannot drop src/id.
                                                    debouncedFormDataChange.cancel()
                                                    const body = (selectBody?.formdata ?? []).map((it, i) =>
                                                        (item.id ? it.id === item.id : i === idx)
                                                            ? {...it, id: rowId, src: filePath, value: file.name}
                                                            : it
                                                    )
                                                    onFormDataChange(body)
                                                }}
                                                disabled={item.disabled}
                                            />
                                            <label
                                                htmlFor={`file-${rowKey}`}
                                                className="block cursor-pointer truncate rounded bg-muted px-2 py-0.5 text-xs font-medium text-muted-foreground hover:bg-accent"
                                                title={item.src || "Choose File"}
                                            >
                                                {getFileDisplayName(item.src) || "Choose File"}
                                            </label>
                                        </div>
                                    ) : (
                                        <VariableInput
                                            value={item.value}
                                            onChange={(event) => updateFormdataField(item.id ?? "", "value", event.target.value, idx)}
                                            className="h-8 flex-1"
                                            inputClassName="border-0 bg-transparent rounded-none shadow-none focus-visible:ring-0 focus-visible:border-0"
                                            disabled={item.disabled}
                                            placeholder="value"
                                        />
                                    )}
                                    <Button
                                        variant="ghost"
                                        size="xs"
                                        onClick={e => {
                                            e.preventDefault()
                                            toggleMultipartField("type", item.id ?? "", idx)
                                        }}
                                        className={cn(
                                            "mr-2 select-none rounded-sm border border-slate-200",
                                            "px-2 py-0.5 text-[11px] font-medium text-muted-foreground ",
                                            "hover:bg-accent",
                                            "disabled:pointer-events-none disabled:cursor-not-allowed disabled:opacity-50"
                                        )}
                                    >
                                        {item.type}
                                    </Button>
                                </div>
                            </div>
                            <div className="col-span-4 pl-3">
                                <Input
                                    value={item.description ?? ""}
                                    onChange={(e) => updateFormdataField(item.id ?? "", "description", e.target.value, idx)}
                                    className="h-8 text-xs text-muted-foreground"
                                    disabled={item.disabled}
                                    placeholder="description"
                                />
                            </div>
                            <div className="col-span-2 pl-3 flex items-center justify-end gap-1">
                                <Button
                                    type="button"
                                    variant="outline"
                                    size="sm"
                                        onClick={() => toggleMultipartField("disabled", item.id ?? "", idx)}
                                    className="h-8 w-8 p-0"
                                >
                                    {!item.disabled ? (
                                        <ToggleRight className="h-4 w-4 text-emerald-600"/>
                                    ) : (
                                        <ToggleLeft className="h-4 w-4 text-slate-400"/>
                                    )}
                                </Button>
                                <Button
                                    type="button"
                                    variant="ghost"
                                    size="sm"
                                        onClick={() => removeFormdataField(item.id ?? "", idx)}
                                    className="h-8 w-8 p-0 text-red-500 hover:text-red-700 hover:bg-red-50"
                                >
                                    <Trash2 className="h-4 w-4"/>
                                </Button>
                            </div>
                        </div>
                        )
                    })}
                    <div className="grid grid-cols-12 border-t border-border px-3 py-2 items-center">
                        <div className="col-span-3">
                            <VariableInput
                                value={newFdKey}
                                onChange={(e) => setNewFdKey(e.target.value)}
                                className="h-8"
                                placeholder="key"
                            />
                        </div>
                            <div className="col-span-3 pl-2">
                                <div className={cn(
                                    "flex h-8 items-center justify-between rounded-md border border-input bg-background",
                                    "transition-[color,box-shadow]",
                                    " focus-within:ring-[3px] focus-within:ring-gray-300",
                                )}>
                                    {newFdValueType === "file" ? (
                                        <div className="flex-1 min-w-0 ml-2">
                                            <input
                                                id="file-new-fd"
                                                type="file"
                                                className="hidden"
                                                onChange={(e) => {
                                                    const file = e.target.files?.[0]
                                                    e.target.value = ""
                                                    if (file) {
                                                        newFileRef.current = file
                                                        setNewFdValue(getSelectedFilePath(file))
                                                        setNewFdValueType("file")
                                                    }
                                                }}
                                            />
                                            <label
                                                htmlFor={`file-new-fd`}
                                                className="block cursor-pointer truncate rounded bg-muted px-2 py-0.5 text-xs font-medium text-muted-foreground hover:bg-accent"
                                                title={newFdValue || "Choose File"}
                                            >
                                                {getFileDisplayName(newFdValue) || "Choose File"}
                                            </label>
                                        </div>
                                    ) : (
                                        <VariableInput
                                            onChange={(event) => {
                                                setNewFdValue(event.target.value)
                                                setNewFdValueType("text")
                                            }}
                                            value={newFdValue}
                                            className="h-8 flex-1"
                                            inputClassName="border-0 bg-transparent rounded-none shadow-none focus-visible:ring-0 focus-visible:border-0"
                                            placeholder="value"
                                        />
                                    )}
                                    <Button
                                        variant="ghost"
                                        size="xs"
                                        onClick={e => {
                                            e.preventDefault()
                                            newFileRef.current = null
                                            setNewFdValue("")
                                            setNewFdValueType(newFdValueType === "file" ? "text" : "file")
                                        }}
                                        className={cn(
                                            "mr-2 select-none rounded-sm border border-slate-200",
                                            "px-2 py-0.5 text-[11px] font-medium text-muted-foreground ",
                                            "hover:bg-accent",
                                            "disabled:pointer-events-none disabled:cursor-not-allowed disabled:opacity-50"
                                        )}
                                    >
                                        {newFdValueType}
                                    </Button>
                                </div>
                            </div>
                        <div className="col-span-4 pl-3">
                            <Input
                                value={newFdDesc}
                                onChange={(e) => setNewFdDesc(e.target.value)}
                                className="h-8 text-xs"
                                placeholder="description"
                            />
                        </div>
                        <div className="col-span-2 flex justify-end">
                            <Button
                                type="button"
                                variant="outline"
                                size="sm"
                                onClick={() => {
                                    if (!newFdKey.trim()) return
                                    addFormdataField(newFdKey.trim(), newFdValue, newFdDesc, newFdValueType)
                                    setNewFdKey("")
                                    setNewFdValue("")
                                    setNewFdDesc("")
                                }}
                                className="h-8 w-8 p-0"
                            >
                                <Plus className="h-4 w-4"/>
                            </Button>
                        </div>
                    </div>
                </div>
            )
        default:
            return null
    }
})

BodyEditor.displayName = "BodyEditor"

import React, {useEffect, useRef, useState} from "react"
import {Badge} from "@/components/ui/badge.tsx"
import {Tabs, TabsContent, TabsList, TabsTrigger} from "@/components/ui/tabs.tsx"
import {Button} from "@/components/ui/button.tsx"
import {Select, SelectContent, SelectItem, SelectTrigger, SelectValue} from "@/components/ui/select.tsx"
import {FileJson2, FileText, ToggleLeft, ToggleRight, Waypoints} from "lucide-react"
import AuthContent from "@/pages/editor/components/RequestConfig/AuthContent.tsx"
import ParamsContent from "@/pages/editor/components/RequestConfig/ParamsContent.tsx"
import HeadersContent from "@/pages/editor/components/RequestConfig/HeadersContent.tsx"
import {BodyEditor, type BodyEditorHandle} from "@/pages/editor/components/RequestConfig/BodyEditor.tsx"
import {contentTypeHeaderValue, type ContentType} from "@/pages/editor/utils/bodyContentType.ts"
import ScriptEditor from "@/pages/editor/components/RequestConfig/ScriptEditor.tsx"
import {useAppDispatch, useAppSelector} from "@/app/store/hooks.ts"
import {selectEditorActiveTabId, setActiveExampleId, updateEditorTab} from "@/app/slices/editorTabsSlice.ts"
import {requestLabel} from "@/layout/components/sidebar/constants.ts"
import {useQueryClient} from "@tanstack/react-query"
import {useCollection} from "@/layout/hooks/useCollection.ts"
import {useRequestConfig} from "@/pages/editor/hooks/useRequestConfig.ts"
import type {ItemUrl} from "@/pages/editor/types/api.ts"
import {readGraphQLBody} from "@/pages/editor/utils/graphqlBody.ts"

const RequestConfigTabs: React.FC = () => {
    const dispatch = useAppDispatch()
    const queryClient = useQueryClient()
    const activeTabId = useAppSelector(selectEditorActiveTabId)
    const {activeCollection} = useCollection()
    const {
        request, activeExample, activeExampleId, isExampleMode, requestQuery, updateHeaders,
        updateJsonBody, updateFormDataBody, updateGraphQLBody,
        saveScript,
    } = useRequestConfig(activeCollection?.id ?? "", activeTabId)
    const bodyEditorRef = useRef<BodyEditorHandle>(null)

    const headers = request?.headers ?? []
    const contentTypeHeader = headers.find((item) => item.key.toLowerCase() === "content-type")
    const hasBody = !!contentTypeHeader && !contentTypeHeader.disabled

    const getContentTypeFromHeaderOrBody = (
        headerValue?: string,
        bodyMode?: string
    ): ContentType => {
        const val = headerValue?.toLowerCase().trim() ?? ""
        if (val.includes("form-data") || val.includes("multipart")) {
            return "multipart/form-data"
        }
        // GraphQL is a body mode sent as application/json, so the mode decides.
        if (bodyMode === "graphql") {
            return "graphql"
        }
        if (val.includes("json")) {
            return "application/json"
        }
        return bodyMode === "formdata" ? "multipart/form-data" : "application/json"
    }

    const [contentType, setContentType] = useState<ContentType>(() =>
        getContentTypeFromHeaderOrBody(contentTypeHeader?.value, request?.body?.mode)
    )

    useEffect(() => {
        setContentType(getContentTypeFromHeaderOrBody(contentTypeHeader?.value, request?.body?.mode))
    }, [contentTypeHeader?.value, request?.body?.mode])

    const handleContentTypeChange = async (newType: ContentType) => {
        if (newType === contentType) return
        // Save pending edits of the current body type first, so a late
        // debounced save cannot switch the mode back after this change.
        await bodyEditorRef.current?.flush()
        setContentType(newType)
        const headerValue = contentTypeHeaderValue(newType)
        const currentHeaders = request?.headers ?? []
        const existing = currentHeaders.find(
            (item) => item.key.toLowerCase() === "content-type"
        )
        if (!existing || existing.value !== headerValue) {
            const updatedHeaders: ItemUrl[] = existing
                ? currentHeaders.map((item) =>
                    item.key.toLowerCase() === "content-type"
                        ? {...item, value: headerValue}
                        : item
                )
                : [
                    ...currentHeaders,
                    {
                        id: crypto.randomUUID(),
                        key: "Content-Type",
                        value: headerValue,
                        disabled: false,
                    },
                ]
            await updateHeaders(updatedHeaders)
        }

        const body = request?.body
        const wasGraphQL = body?.mode === "graphql"
        if (newType === "multipart/form-data" && body?.mode !== "formdata") {
            await updateFormDataBody(body?.formdata ?? [])
        } else if (newType === "application/json" && body?.mode !== "raw") {
            await updateJsonBody(body?.raw ?? "")
        } else if (newType === "graphql" && body?.mode !== "graphql") {
            const {query, variables} = readGraphQLBody(body)
            await updateGraphQLBody({query, variables})
        }
        // The sidebar and tab label GraphQL requests GQL: refresh them when the
        // request (not an example) switches to or from GraphQL.
        if (!isExampleMode && activeTabId && wasGraphQL !== (newType === "graphql")) {
            dispatch(updateEditorTab({
                id: activeTabId,
                method: requestLabel({method: request?.method, bodyMode: newType === "graphql" ? "graphql" : undefined}),
            }))
            await queryClient.invalidateQueries({queryKey: ["collection", "tree"]})
        }
    }

    const handleToggleBody = () => {
        const existingHeader = headers.find((item) => item.key.toLowerCase() === "content-type")
        if (existingHeader) {
            updateHeaders(
                headers.map((item) =>
                    item.key.toLowerCase() === "content-type"
                        ? {...item, disabled: hasBody, value: !hasBody ? contentTypeHeaderValue(contentType) : item.value}
                        : item
                )
            )
        } else {
            updateHeaders([
                ...headers,
                {
                    id: crypto.randomUUID(),
                    key: "Content-Type",
                    value: contentTypeHeaderValue(contentType),
                    disabled: false,
                },
            ])
        }
    }

    return (
        <section className="rounded-b-xl border border-border bg-card shadow-sm">
            <div className="flex items-center justify-between border-b border-border px-4 py-3">
                <div>
                    <div className="flex items-center gap-2">
                        <h2 className="text-sm font-semibold text-foreground">Request Configuration</h2>
                        {isExampleMode && (
                            <Badge variant="outline" className="border-amber-500/40 bg-amber-500/10 text-amber-700 dark:text-amber-300 text-xs">
                                Example: {activeExample?.name}
                            </Badge>
                        )}
                    </div>
                    <p className="text-xs text-muted-foreground">Manage query params, auth, headers, and payload.</p>
                </div>
            </div>

            {requestQuery.isError && (
                <div
                    role="alert"
                    className="flex items-center justify-between border-b border-destructive/20 bg-destructive/10 px-4 py-2 text-xs text-destructive"
                >
                    <span>
                        Failed to load request configuration
                        {requestQuery.error instanceof Error && requestQuery.error.message
                            ? `: ${requestQuery.error.message}`
                            : "."}
                    </span>
                    <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        className="h-6 text-xs"
                        onClick={() => void requestQuery.refetch()}
                    >
                        Retry
                    </Button>
                </div>
            )}

            {isExampleMode && (
                <div className="flex items-center justify-between border-b border-amber-500/20 bg-amber-500/10 px-4 py-2 text-xs text-amber-800 dark:text-amber-200">
                    <div className="flex items-center gap-2">
                        <Badge variant="outline" className="border-amber-500/40 bg-amber-500/20 text-amber-700 dark:text-amber-300 font-semibold">
                            Example Mode
                        </Badge>
                        <span>You are editing an example request and response. Switch to actual request to send requests.</span>
                    </div>
                    <Button
                        type="button"
                        variant="ghost"
                        size="sm"
                        className="h-6 text-xs text-amber-800 dark:text-amber-200 hover:bg-amber-500/20 hover:text-amber-900 dark:hover:text-amber-100"
                        onClick={() => dispatch(setActiveExampleId({ tabId: activeTabId, exampleId: null }))}
                    >
                        Switch to Actual Request
                    </Button>
                </div>
            )}

            <Tabs defaultValue="params" className="gap-0">
                <div className="border-b border-border px-4 pt-3">
                    <TabsList className="h-10 rounded-lg bg-muted">
                        <TabsTrigger value="params">Params</TabsTrigger>
                        <TabsTrigger value="auth">Authorization</TabsTrigger>
                        <TabsTrigger value="headers">Headers</TabsTrigger>
                        <TabsTrigger value="body">Body</TabsTrigger>
                        <TabsTrigger value="scripts">Scripts</TabsTrigger>
                    </TabsList>
                </div>

                <TabsContent value="params" className="p-4">
                    <ParamsContent/>
                </TabsContent>

                <TabsContent value="auth" className="p-4">
                    <AuthContent/>
                </TabsContent>

                <TabsContent value="headers" className="p-4">
                    <HeadersContent/>
                </TabsContent>

                <TabsContent value="body" className="p-4">
                    <div className="space-y-3">
                        <div className="flex items-center justify-between">
                            <Select value={contentType} onValueChange={(value) => handleContentTypeChange(value as ContentType)}>
                                <SelectTrigger>
                                    <SelectValue/>
                                </SelectTrigger>
                                <SelectContent>
                                    <SelectItem value="application/json"><FileJson2
                                        className="h-4 w-4 text-indigo-500"/>
                                        JSON Payload
                                    </SelectItem>
                                    <SelectItem
                                        value="multipart/form-data"><FileText className="h-4 w-4 text-indigo-500"/>
                                        Multipart Form
                                    </SelectItem>
                                    <SelectItem value="graphql"><Waypoints className="h-4 w-4 text-pink-500"/>
                                        GraphQL
                                    </SelectItem>
                                </SelectContent>
                            </Select>
                            <div className="flex items-center gap-2">
                                <Badge variant="outline"
                                       className="text-slate-600">{contentTypeHeaderValue(contentType)}</Badge>
                                <Button
                                    type="button" variant="ghost" size="sm"
                                    onClick={handleToggleBody}
                                    className="h-8 w-8 p-0">{hasBody ?
                                    <ToggleRight className="h-4 w-4 text-emerald-600"/> :
                                    <ToggleLeft className="h-4 w-4 text-slate-400"/>}
                                </Button>
                            </div>
                        </div>
                        {hasBody ?
                            <BodyEditor key={`${activeTabId}:${activeExampleId ?? ""}`} ref={bodyEditorRef}
                                        contentType={contentType} body={request?.body} onJsonChange={updateJsonBody}
                                        onFormDataChange={updateFormDataBody} onGraphQLChange={updateGraphQLBody}
                                        onContentTypeChange={handleContentTypeChange}
                                        graphqlSchemaContext={activeCollection?.id && activeTabId ? {
                                            collectionId: activeCollection.id,
                                            requestId: activeTabId,
                                            endpoint: request?.url?.raw ?? "",
                                            autoFetch: !isExampleMode,
                                        } : undefined}/> :
                            <div className="flex items-center justify-center py-12 text-sm text-slate-400">
                                Body disabled
                            </div>
                        }
                    </div>
                </TabsContent>
                <TabsContent value="scripts" className="p-4">
                    <ScriptEditor value={request?.script ?? ""}
                                  onChange={saveScript}/>
                </TabsContent>
            </Tabs>
        </section>
    )
}

export default RequestConfigTabs

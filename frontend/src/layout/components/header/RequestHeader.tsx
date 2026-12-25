import React, {useEffect, useMemo, useRef, useState} from "react";
import {cn} from "@/lib/utils.ts";
import {isTestTab} from "@/lib/tabUtils.ts";

import {Input} from "@/components/ui/input.tsx";
import {Button} from "@/components/ui/button.tsx";
import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue,
} from "@/components/ui/select.tsx";
import {LoaderCircle, Radio, Send, Square, X} from "lucide-react";
import DeleteRequestDialog from "./DeleteRequestDialog.tsx";
import BaseUrlSelector from "./BaseUrlSelector.tsx";
import {useAppDispatch, useAppSelector} from "@/app/store/hooks.ts";
import {
    selectEditorActiveTab,
    selectEditorActiveTabId,
    selectEditorTabs,
    syncEditorTabs,
    updateEditorTab,
} from "@/app/slices/editorTabsSlice.ts";
import type {ColtReqMethod} from "@/pages/editor/types/editor.ts";
import {useCollection} from "@/layout/hooks/useCollection.ts";
import {useRequestConfig} from "@/pages/editor/hooks/useRequestConfig.ts";
import {useRequestSender} from "@/layout/hooks/useSendRequest.ts";
import {isSubscriptionRequest, useGraphQLSubscription} from "@/pages/editor/hooks/useGraphQLSubscription.ts";
import {useDebouncedCallback} from "use-debounce";
import {useQueryClient} from "@tanstack/react-query";
import {CollectionServices, type RequestTree} from "@/layout/services/collection.ts";
import type {EditorTab} from "@/pages/editor/types/editor.ts";
import CustomToast from "@/components/common/toast";
import {requestLabel} from "@/layout/components/sidebar/constants.ts";

const flattenTreeRequests = (nodes: RequestTree[]): Map<string, RequestTree> => {
    const map = new Map<string, RequestTree>();
    const walk = (items: RequestTree[]) => {
        for (const item of items) {
            if (item.category === "REQ") {
                map.set(item.id, item);
            }
            if (item.item && item.item.length > 0) {
                walk(item.item);
            }
        }
    };
    walk(nodes);
    return map;
};

const requestMethods = ["GET", "POST", "PUT", "PATCH", "DELETE"] as const;
const methodColorClass: Record<ColtReqMethod, string> = {
    GET: "bg-emerald-600 dark:bg-emerald-600 hover:bg-emerald-700 dark:hover:bg-emerald-700 text-white dark:text-white border-emerald-600 dark:border-emerald-600",
    POST: "bg-amber-600 dark:bg-amber-600 hover:bg-amber-700 dark:hover:bg-amber-700 text-white dark:text-white border-amber-600 dark:border-amber-600",
    PUT: "bg-blue-600 dark:bg-blue-600 hover:bg-blue-700 dark:hover:bg-blue-700 text-white dark:text-white border-blue-600 dark:border-blue-600",
    PATCH: "bg-violet-600 dark:bg-violet-600 hover:bg-violet-700 dark:hover:bg-violet-700 text-white dark:text-white border-violet-600 dark:border-violet-600",
    DELETE: "bg-red-600 dark:bg-red-600 hover:bg-red-700 dark:hover:bg-red-700 text-white dark:text-white border-red-600 dark:border-red-600"
};

const RequestHeader: React.FC = () => {
    const dispatch = useAppDispatch()
    const activeTabId = useAppSelector(selectEditorActiveTabId)
    const activeTab = useAppSelector(selectEditorActiveTab)
    const editorTabs = useAppSelector(selectEditorTabs)
    const {
        activeCollection,
        refetchTree,
    } = useCollection()

    const queryClient = useQueryClient()

    const {
        request,
        requestQuery,
        updateMethod,
        updateUrl,
        activeExampleId,
    } = useRequestConfig(
        activeCollection?.id ?? "",
        activeTabId
    )
    const isExampleActive = Boolean(activeExampleId)

    // A GraphQL subscription is opened over WebSocket instead of being sent.
    const subscription = useGraphQLSubscription(activeCollection?.id ?? "", activeTabId)
    const subscriptionStatus = subscription.session.status
    const isSubscription = useMemo(() => isSubscriptionRequest(request), [request])
    const subscriptionMode = !isExampleActive && (isSubscription || subscriptionStatus !== "disconnected")

    const editorTabsRef = useRef(editorTabs)
    editorTabsRef.current = editorTabs

    const activeTabIdRef = useRef(activeTabId)
    activeTabIdRef.current = activeTabId

    const activeCollectionRef = useRef(activeCollection)
    activeCollectionRef.current = activeCollection

    const requestQueryRef = useRef(requestQuery)
    requestQueryRef.current = requestQuery

    useEffect(() => {
        const unsubscribe = CollectionServices.onNotifyChanges(async (payload) => {
            console.log(payload)
            if (payload?.refresh) {
                await queryClient.invalidateQueries({queryKey: ["collection"]})
                await queryClient.invalidateQueries({queryKey: ["request-config"]})

                const tree = await refetchTree()
                if (tree.isError){
                    CustomToast.error("Failed fetching tree data");
                }

                const treeNodes = tree.data ?? []
                console.log(treeNodes)
                if (treeNodes) {
                    const reqMap = flattenTreeRequests(treeNodes)
                    const currentTabs = editorTabsRef.current

                    const nextTabs = currentTabs
                        .filter((tab) => {
                            if (tab.type !== "request") return true
                            return reqMap.has(tab.id)
                        }).map(tab => {
                            if (tab.type !== "request") {
                                return tab
                            }
                            const nextTab = reqMap.get(tab.id)
                            if (!nextTab) {
                                return tab
                            }
                            return {
                                ...tab,
                                id: nextTab.id,
                                label: nextTab.name,
                                method: requestLabel(nextTab),
                                type: "request",
                                protocol: nextTab.type,
                            } as EditorTab
                        })

                    dispatch(syncEditorTabs(nextTabs))
                }
            }
        })
        return () => {
            unsubscribe()
        }
    }, [queryClient, dispatch])

    const requestSender = useRequestSender()
    const collectionData = activeCollection

    const handleMethodChange = async (value: string) => {
        await updateMethod(value as ColtReqMethod)
        if (activeTabId) {
            // A GraphQL request keeps its GQL label whatever its HTTP method.
            dispatch(updateEditorTab({id: activeTabId, method: requestLabel({method: value, bodyMode: request?.body?.mode})}))
        }
        await queryClient.invalidateQueries({queryKey: ["collection", "tree"]})
    }

    // Request method — fall back to tab metadata until request finishes loading
    const tabMethod = activeTab?.type === "request" && (requestMethods as readonly string[]).includes(activeTab.method) ? activeTab.method : undefined
    const currentMethod = (request?.method ?? tabMethod ?? "GET") as ColtReqMethod

    // Endpoint input — driven by request.url.raw from service (backend manages it)
    const [editedEndpoint, setEditedEndpoint] = useState<string>(request?.url?.raw ?? "")
    useEffect(() => {
        setEditedEndpoint(request?.url?.raw ?? "")
    }, [request?.url?.raw])

    // Send / cancel state
    const [isSending, setIsSending] = useState(false)
    const [isHoveringButton, setIsHoveringButton] = useState(false)
    const abortControllerRef = useRef<AbortController | null>(null)

    // Debounced endpoint update — syncs user input to backend
    const debounceChangeEndpoint = useDebouncedCallback((value: string) => {
        const nextUrl = {...(request?.url ?? {raw: "", host: [], path: [], query: []}), raw: value}
        console.log(value)
        updateUrl(nextUrl)
    }, 300)

    const handleChangeEndpoint = (value: string) => {
        console.log(value)
        setEditedEndpoint(value)
        debounceChangeEndpoint(value)
    }

    // Send request
    const handleSendRequest = () => {
        if (!request?.id || isSending || isExampleActive) return
        setIsSending(true)
        abortControllerRef.current = new AbortController()
        requestSender(abortControllerRef.current.signal).finally(() => {
            setIsSending(false)
            abortControllerRef.current = null
        })
    }

    const handleCancelRequest = () => {
        abortControllerRef.current?.abort()
        abortControllerRef.current = null
        setIsSending(false)
    }

    const handleToggleSubscription = () => {
        if (!request?.id || isExampleActive) return
        if (subscriptionStatus === "disconnected") void subscription.subscribe()
        else void subscription.unsubscribe()
    }

    // Ctrl+Enter shortcut
    useEffect(() => {
        const handleKeyDown = (event: KeyboardEvent) => {
            if (!collectionData) return
            if (!event.ctrlKey && !event.metaKey) return
            if (event.key === "Enter") {
                if (subscriptionMode) {
                    event.preventDefault()
                    handleToggleSubscription()
                    return
                }
                if (isSending) return
                event.preventDefault()
                handleSendRequest()
            }
        }
        window.addEventListener("keydown", handleKeyDown)
        return () => window.removeEventListener("keydown", handleKeyDown)
    })

    return (
        <div className="basis-3/4 flex items-center h-full gap-3">
            <Select
                value={currentMethod}
                disabled={!collectionData || !request}
                onValueChange={handleMethodChange}
            >
                <SelectTrigger
                    className={cn("min-w-[110px] font-semibold text-white [&_svg]:text-white [&_svg]:opacity-100", methodColorClass[currentMethod])}>
                    <SelectValue placeholder="Method"/>
                </SelectTrigger>
                <SelectContent>
                    {requestMethods.map((method) => (
                        <SelectItem key={method} value={method} className={cn("font-semibold", "text-foreground")}>
                            {method}
                        </SelectItem>
                    ))}
                </SelectContent>
            </Select>
            <div className="flex w-full items-center rounded-md border border-input bg-transparent shadow-xs">
                <BaseUrlSelector/>
                <Input
                    value={editedEndpoint}
                    disabled={!collectionData || !request}
                    onBlur={() => {
                        // If user typed a URL with query string, parse it on blur
                        if (editedEndpoint.includes("?")) {
                            setEditedEndpoint(editedEndpoint)
                        }
                    }}
                    onChange={(event) => handleChangeEndpoint(event.target.value)}
                    className="border-0 rounded-none shadow-none focus-visible:ring-0"
                    placeholder="/v1/users"
                    aria-label="Endpoint path"
                />
            </div>
            {subscriptionMode ? (
                <Button
                    disabled={!collectionData || !request}
                    onClick={handleToggleSubscription}
                    title="GraphQL subscriptions are opened over WebSocket (Ctrl+Enter)"
                    data-testid="graphql-subscribe-button"
                    className={cn(
                        "text-white whitespace-nowrap transition-colors",
                        subscriptionStatus === "disconnected"
                            ? "bg-indigo-600 hover:bg-indigo-700 hover:disabled:bg-indigo-600"
                            : "bg-red-600 hover:bg-red-700 hover:text-white"
                    )}
                >
                    {subscriptionStatus === "disconnected" ? (
                        <>
                            <Radio className="h-4 w-4 mr-2"/>
                            Subscribe
                        </>
                    ) : subscriptionStatus === "connecting" ? (
                        <>
                            <LoaderCircle className="h-4 w-4 mr-2 animate-spin"/>
                            Cancel
                        </>
                    ) : (
                        <>
                            <Square className="h-4 w-4 mr-2"/>
                            Unsubscribe
                        </>
                    )}
                </Button>
            ) : (
            <Button
                disabled={!collectionData || (!isSending && isTestTab(activeTabId)) || isExampleActive}
                onClick={isSending ? handleCancelRequest : handleSendRequest}
                title={isExampleActive ? "Cannot send request while viewing an example response. Switch to Actual Response first." : undefined}
                onMouseEnter={() => setIsHoveringButton(true)}
                onMouseLeave={() => setIsHoveringButton(false)}
                className={cn(
                    "text-white whitespace-nowrap transition-colors",
                    (isSending && isHoveringButton)
                        ? "bg-red-600 hover:bg-red-700 hover:text-white"
                        : "bg-indigo-600 hover:bg-indigo-700 hover:disabled:bg-indigo-600"
                )}
            >
                {isSending ? (
                    isHoveringButton ? (
                        <>
                            <X className="h-4 w-4 mr-2"/>
                            Cancel Request
                        </>
                    ) : (
                        <>
                            <LoaderCircle className="h-4 w-4 mr-2 animate-spin"/>
                            Sending...
                        </>
                    )
                ) : (
                    <>
                        <Send className="h-4 w-4 mr-2"/>
                        Send Request
                    </>
                )}
            </Button>
            )}
            <DeleteRequestDialog disabled={!collectionData || isSending}/>
        </div>
    )
}

export default RequestHeader

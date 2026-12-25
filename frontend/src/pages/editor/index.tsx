// Component imports
import RequestConfigTabs from "@/pages/editor/components/RequestConfig";
import ResponseArea from "@/pages/editor/components/RequestConfig/ResponseArea.tsx";
import SocketRequestEditor from "@/pages/editor/components/SocketRequestEditor.tsx";
import WelcomeEditor from "@/pages/editor/components/WelcomeEditor.tsx";
import TestScenarioEditor from "@/pages/editor/components/TestScenarioEditor.tsx";
import DocumentEditor from "@/pages/editor/components/DocumentEditor.tsx";
import {Tabs, TabsList, TabsTrigger} from "@/components/ui/tabs.tsx";
import {Button} from "@/components/ui/button.tsx";
import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu.tsx";

// React & Utils Imports
import {useCallback, useEffect, useRef, useState} from "react";
import {cn} from "@/lib/utils.ts";
import {BookOpen, FileCode2, FileText, Pin, Plus, Waypoints, Wifi, XIcon} from "lucide-react";


// Store Imports
import {useAppDispatch, useAppSelector} from "@/app/store/hooks.ts";
import type {EditorTab} from "@/pages/editor/types/editor.ts";
import {
    closeAllEditorTabs,
    closeOtherEditorTabs,
    openEditorTab,
    removeEditorTab,
    renameEditorTab,
    selectEditorActiveTabId,
    selectEditorTabs,
    setEditorActiveTab,
    togglePinEditorTab,
} from "@/app/slices/editorTabsSlice.ts";
import {useCollection} from "@/layout/hooks/useCollection.ts";
import {
    requestConfigQueryKey,
    RequestConfigServices,
} from "@/pages/editor/services/requestConfig.ts";
import {
    DocumentationServices,
    documentContentQueryKey,
    documentTreeQueryKey,
} from "@/pages/editor/services/documentation.ts";
import {useQueryClient} from "@tanstack/react-query";
import CustomToast from "@/components/common/toast";
import {requestLabel} from "@/layout/components/sidebar/constants.ts";
import {graphqlSubscriptionKey, socketSessionKey, socketSessions} from "@/pages/editor/services/socketSessionStore.ts";

const methodStyle: Record<EditorTab['method'], string> = {
    GET: "bg-emerald-100 text-emerald-700",
    POST: "bg-amber-100 text-amber-700",
    PUT: "bg-blue-100 text-blue-700",
    PATCH: "bg-violet-100 text-violet-700",
    DELETE: "bg-rose-100 text-rose-700",
    TEST: "bg-indigo-100 text-indigo-700",
    DOC: "bg-sky-100 text-sky-700",
    WS: "bg-indigo-100 text-indigo-700",
    IO: "bg-violet-100 text-violet-700",
    GQL: "bg-pink-100 text-pink-700",
};

const contextMenuItemClass = "flex w-full items-center rounded-sm px-2 py-1.5 text-left text-sm hover:bg-accent hover:text-accent-foreground disabled:pointer-events-none disabled:opacity-50";

const Editor: React.FC = () => {
    const dispatch = useAppDispatch()
    const queryClient = useQueryClient()
    const allTabs = useAppSelector(selectEditorTabs)
    const effectiveActiveTabId = useAppSelector(selectEditorActiveTabId)
    const {activeCollection} = useCollection()
    const collectionId = activeCollection?.id


    const activeTab = allTabs.find(t => t.id === effectiveActiveTabId)
    const socketTabs = allTabs.filter(tab => tab.type === "request" && tab.protocol)

    // Closing a tab (or switching collection) ends its socket session or GraphQL subscription.
    useEffect(() => {
        const open = allTabs
            .filter(tab => tab.type === "request")
            .map(tab => tab.protocol
                ? socketSessionKey(collectionId ?? "", tab.id)
                : graphqlSubscriptionKey(collectionId ?? "", tab.id))
        socketSessions.closeMissing(new Set(open))
    }, [allTabs, collectionId])
   
    const [editingTabId, setEditingTabId] = useState<string | null>(null)
    const [editValue, setEditValue] = useState('')
    const [isCreatingRequest, setIsCreatingRequest] = useState(false)
    const [isCreatingDocument, setIsCreatingDocument] = useState(false)
    const [contextMenu, setContextMenu] = useState<{x: number; y: number; tabId: string} | null>(null)
    const editInputRef = useRef<HTMLInputElement | null>(null)
    const contextTab = allTabs.find(tab => tab.id === contextMenu?.tabId)

    useEffect(() => {
        const onKeyDown = (event: KeyboardEvent) => {
            if (!event.ctrlKey || event.altKey || event.metaKey || event.shiftKey) return

            if (event.key.toLowerCase() === 'w') {
                event.preventDefault()
                event.stopPropagation()
                if (effectiveActiveTabId) dispatch(removeEditorTab(effectiveActiveTabId))
                return
            }

            if (event.key !== 'PageDown' && event.key !== 'PageUp') return
            event.preventDefault()
            event.stopPropagation()
            const index = allTabs.findIndex(tab => tab.id === effectiveActiveTabId)
            if (index < 0 || allTabs.length < 2) return
            const nextIndex = (index + (event.key === 'PageDown' ? 1 : -1) + allTabs.length) % allTabs.length
            dispatch(setEditorActiveTab(allTabs[nextIndex].id))
        }
        window.addEventListener('keydown', onKeyDown, true)
        return () => window.removeEventListener('keydown', onKeyDown, true)
    }, [allTabs, dispatch, effectiveActiveTabId])

    useEffect(() => {
        if (!contextMenu) return
        const close = () => setContextMenu(null)
        const onKeyDown = (event: KeyboardEvent) => {
            if (event.key === 'Escape') close()
        }
        window.addEventListener('pointerdown', close)
        window.addEventListener('keydown', onKeyDown)
        window.addEventListener('scroll', close, true)
        return () => {
            window.removeEventListener('pointerdown', close)
            window.removeEventListener('keydown', onKeyDown)
            window.removeEventListener('scroll', close, true)
        }
    }, [contextMenu])

    const handleCreateRequest = useCallback(async (kind?: "websocket" | "socketio" | "graphql") => {
        if (!collectionId || isCreatingRequest) return

        setIsCreatingRequest(true)
        try {
            // Save the default name too: an unnamed request showed a blank
            // label in the sidebar, and in the tab after the next tree sync.
            const defaultName = kind === "websocket" ? "New WebSocket" : kind === "socketio" ? "New Socket.IO" : kind === "graphql" ? "New GraphQL Request" : "New Request"
            const request = await RequestConfigServices.create(collectionId, {name: defaultName, ...(kind ? {type: kind} : {})})
            // GraphQL is a body mode of an HTTP request, not a socket protocol.
            const protocol = kind === "websocket" || kind === "socketio" ? kind : undefined
            queryClient.setQueryData(requestConfigQueryKey(collectionId, request.id), request)
            dispatch(openEditorTab({
                id: request.id,
                label: request.name || defaultName,
                method: requestLabel({type: protocol, method: request.method, bodyMode: request.body?.mode}),
                type: 'request',
                protocol,
            }))
            await queryClient.invalidateQueries({queryKey: ["collection", "tree", collectionId]})
            CustomToast.success("Request created")
        } catch (error) {
            CustomToast.error(error instanceof Error ? error.message : "Failed to create request")
        } finally {
            setIsCreatingRequest(false)
        }
    }, [collectionId, dispatch, isCreatingRequest, queryClient])

    const handleCreateDocument = useCallback(async () => {
        if (isCreatingDocument) return

        setIsCreatingDocument(true)
        try {
            const doc = await DocumentationServices.createDocument()
            queryClient.setQueryData(documentContentQueryKey(doc.id), doc)
            dispatch(openEditorTab({
                id: doc.id,
                label: doc.name || 'Untitled.md',
                method: 'DOC',
                type: 'document',
            }))
            await queryClient.invalidateQueries({queryKey: documentTreeQueryKey})
            CustomToast.success("Document created")
        } catch (error) {
            CustomToast.error(error instanceof Error ? error.message : "Failed to create document")
        } finally {
            setIsCreatingDocument(false)
        }
    }, [dispatch, isCreatingDocument, queryClient])

    const startEditing = useCallback((tab: EditorTab) => {
        if (tab.type !== 'request' && tab.type !== 'document') return
        setEditingTabId(tab.id)
        setEditValue(tab.label)
        setTimeout(() => editInputRef.current?.select(), 0)
    }, [])

    const commitEdit = useCallback(async () => {
        const name = editValue.trim()
        const tab = allTabs.find(tab => tab.id === editingTabId)
        const targetTabId = editingTabId
        setEditingTabId(null)
        setEditValue('')

        if (tab?.type === 'request' && name && name !== tab.label && targetTabId) {
            try {
                const request = await RequestConfigServices.updateName(collectionId ?? '', targetTabId, {
                    baseVersion: '',
                    name,
                })
                if (request) {
                    dispatch(renameEditorTab({id: targetTabId, label: request.name}))
                    if (collectionId) {
                        void queryClient.invalidateQueries({queryKey: ["collection", "tree"]})
                        void queryClient.invalidateQueries({queryKey: requestConfigQueryKey(collectionId, targetTabId)})
                    }
                }
            } catch (err) {
                console.error("Failed to rename request:", err)
            }
        } else if (tab?.type === 'document' && name && name !== tab.label && targetTabId) {
            try {
                const doc = await DocumentationServices.renameDocument(targetTabId, name)
                if (doc) {
                    queryClient.setQueryData(documentContentQueryKey(doc.id), doc)
                    dispatch(renameEditorTab({id: targetTabId, newId: doc.id, label: doc.name}))
                    void queryClient.invalidateQueries({queryKey: documentTreeQueryKey})
                }
            } catch (err) {
                CustomToast.error(err instanceof Error ? err.message : "Failed to rename document")
            }
        }
    }, [allTabs, collectionId, dispatch, editingTabId, editValue, queryClient])

    const handleEditKeyDown = useCallback((e: React.KeyboardEvent) => {
        if (e.key === 'Enter') {
            void commitEdit()
        } else if (e.key === 'Escape') {
            setEditingTabId(null)
            setEditValue('')
        }
    }, [commitEdit])

    const handleTabChange = (id: string) => {
        if (!id) return
        dispatch(setEditorActiveTab(id))
    }

    const handleRemoveTab = (tab: EditorTab) => {
        dispatch(removeEditorTab(tab.id))
    }

    const handleOpenContextMenu = (event: React.MouseEvent, tab: EditorTab) => {
        event.preventDefault()
        event.stopPropagation()
        setContextMenu({
            x: Math.max(4, Math.min(event.clientX, window.innerWidth - 180)),
            y: Math.max(4, Math.min(event.clientY, window.innerHeight - 190)),
            tabId: tab.id,
        })
    }

    return (
        <div className="h-full overflow-auto bg-[linear-gradient(180deg,#eef4ff_0%,#f8fafc_22%,#f8fafc_100%)] dark:bg-[linear-gradient(180deg,#0b1120_0%,#090d16_22%,#020617_100%)]">
            <div className={cn(
                'fixed top-[60px] right-0 left-0 z-40 border-b border-slate-200/80 dark:border-border',
                ' bg-white/80 dark:bg-background/80 backdrop-blur md:left-64')
            }>
                <div className="mx-auto flex w-full max-w-[1500px] flex-col px-4 pt-4 gap-4">
                    <div className="group h-24 max-h-24 overflow-hidden pb-4 hover:h-auto hover:max-h-none hover:overflow-visible">
                        <p className="text-xs font-semibold uppercase tracking-[0.24em] text-slate-500">
                            Workspace
                        </p>
                        <h3 className="mt-1 text-3xl font-semibold text-slate-900 dark:text-foreground">{activeCollection ? activeCollection.name : 'Collection'}</h3>
                        <p className="mt-1 line-clamp-2 text-sm font-normal text-slate-500 group-hover:line-clamp-none">
                            {activeCollection?.description ?? ''}
                        </p>
                    </div>

                    <Tabs value={effectiveActiveTabId} onValueChange={handleTabChange} className="gap-0">
                        <div className="flex items-end justify-between gap-3">
                            <TabsList
                                className="h-auto w-full justify-start gap-1 overflow-x-auto rounded-none border-slate-200 dark:border-border bg-transparent p-0">
                                {allTabs.filter(tab => Boolean(tab?.id)).map((tab) => (
                                    <TabsTrigger
                                        key={tab.id}
                                        value={tab.id}
                                        onContextMenu={(event) => handleOpenContextMenu(event, tab)}
                                        className="group relative h-11 flex-none rounded-none border border-transparent border-b-0 bg-transparent px-3 text-slate-500 shadow-none transition-all hover:bg-white dark:hover:bg-slate-800 hover:text-slate-700 dark:hover:text-slate-200 data-[state=active]:border-slate-200 dark:data-[state=active]:border-border data-[state=active]:bg-white dark:data-[state=active]:bg-card data-[state=active]:text-slate-900 dark:data-[state=active]:text-foreground data-[state=active]:shadow-[0_-1px_0_0_rgba(255,255,255,1),0_6px_18px_-14px_rgba(15,23,42,0.45)] dark:data-[state=active]:shadow-none"
                                    >
                                        <span
                                            className={`rounded-md px-1.5 py-0.5 text-[10px] font-bold tracking-[0.16em] ${methodStyle[tab.method] ?? "bg-slate-100 text-slate-700"}`}>
                                            {tab.method || "DOC"}
                                        </span>
                                        {tab.pinned && (
                                            <Pin aria-label="Pinned tab" className="h-3.5 w-3.5 shrink-0 text-indigo-500"/>
                                        )}
                                        {editingTabId === tab.id ? (
                                            <input
                                                ref={editInputRef}
                                                value={editValue}
                                                onChange={(e) => setEditValue(e.target.value)}
                                                onBlur={() => void commitEdit()}
                                                onKeyDown={handleEditKeyDown}
                                                className="h-6 w-[120px] rounded border border-indigo-300 dark:border-indigo-700 bg-background px-1.5 text-sm text-foreground outline-none focus:ring-1 focus:ring-indigo-400"
                                                onClick={(e) => e.stopPropagation()}
                                            />
                                        ) : (
                                            <span
                                                className="max-w-[140px] truncate text-sm font-medium"
                                                onDoubleClick={() => startEditing(tab)}
                                                title="Double-click to rename"
                                            >
                                                {tab.label}
                                            </span>
                                        )}
                                        <span
                                            className="ml-1 inline-flex h-5 w-5 items-center justify-center rounded-md text-slate-400 transition-colors hover:bg-slate-100 dark:hover:bg-slate-800 hover:text-slate-700 dark:hover:text-slate-200 group-data-[state=active]:text-slate-500 dark:group-data-[state=active]:text-slate-400">
                                            <Button variant='ghost'
                                                    onClick={(event) => {
                                                        event.preventDefault()
                                                        event.stopPropagation()
                                                        handleRemoveTab(tab)
                                                    }}
                                            >
                                                <XIcon
                                                    size={12}
                                                />
                                            </Button>
                                        </span>
                                    </TabsTrigger>
                                ))}
                            </TabsList>

                            <DropdownMenu>
                                <DropdownMenuTrigger asChild>
                                    <Button
                                        type="button"
                                        variant="ghost"
                                        size="sm"
                                        className="mb-1 h-9 shrink-0 rounded-lg border border-dashed border-slate-300 dark:border-slate-700 bg-white/70 dark:bg-slate-900/70 px-3 text-slate-600 dark:text-slate-300 hover:border-slate-400 dark:hover:border-slate-500 hover:bg-white dark:hover:bg-slate-800"
                                    >
                                        <Plus className="mr-1 h-4 w-4"/>
                                        New Tab
                                    </Button>
                                </DropdownMenuTrigger>
                                <DropdownMenuContent align="end" className="w-48">
                                    <DropdownMenuItem
                                        disabled={!collectionId || isCreatingRequest}
                                        onClick={() => void handleCreateRequest()}
                                    >
                                        <FileCode2 className="mr-2 h-4 w-4 text-emerald-600"/>
                                        {isCreatingRequest ? 'Creating Request...' : 'New Request'}
                                    </DropdownMenuItem>
                                    <DropdownMenuItem disabled={!collectionId || isCreatingRequest} onClick={() => void handleCreateRequest("websocket")}>
                                        <Wifi className="mr-2 h-4 w-4 text-indigo-600"/>New WebSocket
                                    </DropdownMenuItem>
                                    <DropdownMenuItem disabled={!collectionId || isCreatingRequest} onClick={() => void handleCreateRequest("socketio")}>
                                        <Wifi className="mr-2 h-4 w-4 text-violet-600"/>New Socket.IO
                                    </DropdownMenuItem>
                                    <DropdownMenuItem disabled={!collectionId || isCreatingRequest} onClick={() => void handleCreateRequest("graphql")}>
                                        <Waypoints className="mr-2 h-4 w-4 text-pink-600"/>New GraphQL Request
                                    </DropdownMenuItem>
                                    <DropdownMenuItem >
                                        <FileText className="mr-2 h-4 w-4 text-indigo-600"/>
                                        Create Test Suite
                                    </DropdownMenuItem>
                                    <DropdownMenuItem
                                        disabled={isCreatingDocument}
                                        onClick={() => void handleCreateDocument()}
                                    >
                                        <BookOpen className="mr-2 h-4 w-4 text-sky-600"/>
                                        {isCreatingDocument ? 'Creating Document...' : 'New Document'}
                                    </DropdownMenuItem>
                                </DropdownMenuContent>
                            </DropdownMenu>
                        </div>
                    </Tabs>
                </div>
            </div>

            {contextMenu && contextTab && (
                <div
                    role="menu"
                    aria-label={`Actions for ${contextTab.label}`}
                    style={{top: contextMenu.y, left: contextMenu.x}}
                    onPointerDown={(event) => event.stopPropagation()}
                    className="fixed z-50 min-w-[176px] rounded-md border border-border bg-popover p-1 text-popover-foreground shadow-md"
                >
                    <button
                        type="button"
                        role="menuitem"
                        onClick={() => {
                            dispatch(closeAllEditorTabs())
                            setContextMenu(null)
                        }}
                        className={contextMenuItemClass}
                    >
                        Close All
                    </button>
                    <button
                        type="button"
                        role="menuitem"
                        disabled={!allTabs.some(tab => tab.id !== contextTab.id && !tab.pinned)}
                        onClick={() => {
                            dispatch(closeOtherEditorTabs(contextTab.id))
                            setContextMenu(null)
                        }}
                        className={contextMenuItemClass}
                    >
                        Close Others
                    </button>
                    <button
                        type="button"
                        role="menuitem"
                        onClick={() => {
                            dispatch(removeEditorTab(contextTab.id))
                            setContextMenu(null)
                        }}
                        className={contextMenuItemClass}
                    >
                        Close
                    </button>
                    <button
                        type="button"
                        role="menuitem"
                        onClick={() => {
                            dispatch(togglePinEditorTab(contextTab.id))
                            setContextMenu(null)
                        }}
                        className={contextMenuItemClass}
                    >
                        {contextTab.pinned ? 'Unpin' : 'Pin'}
                    </button>
                    <button
                        type="button"
                        role="menuitem"
                        disabled={contextTab.type !== 'request' && contextTab.type !== 'document'}
                        onClick={() => {
                            startEditing(contextTab)
                            setContextMenu(null)
                        }}
                        className={contextMenuItemClass}
                    >
                        Rename
                    </button>
                </div>
            )}

            <div className="mx-auto flex h-full w-full max-w-[1500px] flex-col px-4 pb-4 pt-[160px]">
                {socketTabs.map(tab => <div key={tab.id} className={cn('rounded-b-2xl rounded-tr-2xl border border-t-0 border-border bg-card', activeTab?.id !== tab.id && 'hidden')}>
                    <SocketRequestEditor collectionId={collectionId ?? ""} requestId={tab.id} protocol={tab.protocol!} active={activeTab?.id === tab.id}/>
                </div>)}
                {!activeTab ? (
                    <div
                        className={cn('rounded-2xl border border-t-0 border-border',
                            ' bg-card shadow-[0_24px_60px_-42px_rgba(15,23,42,0.45)] dark:shadow-none')
                        }>
                        <WelcomeEditor/>
                    </div>
                ) : activeTab.protocol ? null : activeTab.type === 'test' ? (
                    <div
                        className={cn('rounded-2xl border border-t-0 border-border',
                            ' bg-card shadow-[0_24px_60px_-42px_rgba(15,23,42,0.45)] dark:shadow-none')
                        }>
                        <TestScenarioEditor/>
                    </div>
                ) : activeTab.type === 'document' ? (
                    <div
                        className={cn('rounded-2xl border border-t-0 border-border',
                            ' bg-card shadow-[0_24px_60px_-42px_rgba(15,23,42,0.45)] dark:shadow-none')
                        }>
                        <DocumentEditor/>
                    </div>
                ) : (
                    <div
                        className={cn('rounded-b-2xl rounded-tr-2xl border border-t-0 border-border',
                            ' bg-card shadow-[0_24px_60px_-42px_rgba(15,23,42,0.45)] dark:shadow-none')
                        }>
                        <RequestConfigTabs/>
                        <div className="pt-3">
                            <ResponseArea/>
                        </div>
                    </div>
                )}
            </div>
        </div>
    );
};

export default Editor;

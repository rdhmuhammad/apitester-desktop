import {type ReactNode, useCallback, useEffect, useRef, useState} from "react";
import {FileCode2, FilePlus2, Folder, FolderGit2, FolderPlus, LoaderCircle, Pencil, Search, Waypoints, Wifi} from "lucide-react";
import TestScenarioSidebar from "@/layout/components/sidebar/TestScenarioSidebar.tsx";
import DocumentationSidebar from "@/layout/components/sidebar/DocumentationSidebar.tsx";
import DragNode, {type DropPosition} from "@/layout/components/sidebar/DragNode.tsx";
import {methodColorClass, requestLabel} from "@/layout/components/sidebar/constants.ts";
import {toUpdateTreePayload, type RequestTree} from "@/layout/services/collection.ts";
import {useCollection} from "@/layout/hooks/useCollection.ts";
import {useAppDispatch, useAppSelector} from "@/app/store/hooks.ts";
import {
    openEditorTab,
    removeEditorTab,
    renameEditorTab,
    selectEditorActiveTabId,
    selectEditorTabs,
} from "@/app/slices/editorTabsSlice.ts";
import {requestConfigQueryKey} from "@/pages/editor/services/requestConfig.ts";
import {
    DndContext,
    type DragEndEvent,
    type DragOverEvent,
    DragOverlay,
    type DragStartEvent,
    PointerSensor,
    useSensor,
    useSensors,
} from "@dnd-kit/core";
import { useQueryClient } from "@tanstack/react-query";
import {
    AlertDialog,
    AlertDialogAction,
    AlertDialogCancel,
    AlertDialogContent,
    AlertDialogDescription,
    AlertDialogFooter,
    AlertDialogHeader,
    AlertDialogTitle,
} from "@/components/ui/alert-dialog.tsx";

const EMPTY_TREE: RequestTree[] = []

const collectRequestIds = (node: RequestTree): string[] => {
    const ids: string[] = []
    if (node.category === "REQ") {
        ids.push(node.id)
    }
    if (node.item) {
        for (const child of node.item) {
            ids.push(...collectRequestIds(child))
        }
    }
    return ids
}

const countDescendantItems = (node: RequestTree): number => {
    if (!node.item) return 0
    let count = 0
    for (const child of node.item) {
        count += 1 + countDescendantItems(child)
    }
    return count
}

const containsNode = (nodes: RequestTree[], id: string): boolean => {
    for (const node of nodes) {
        if (node.id === id) return true
        if (node.item && containsNode(node.item, id)) return true
    }
    return false
}

const isDescendantNode = (nodes: RequestTree[], parentId: string, targetId: string): boolean => {
    for (const node of nodes) {
        if (node.id === parentId) {
            return containsNode(node.item || [], targetId)
        }
        if (node.item && isDescendantNode(node.item, parentId, targetId)) {
            return true
        }
    }
    return false
}

const findNodeById = (nodes: RequestTree[], id: string): RequestTree | null => {
    for (const node of nodes) {
        if (node.id === id) return node
        if (node.item) {
            const found = findNodeById(node.item, id)
            if (found) return found
        }
    }
    return null
}

const removeNode = (
    nodes: RequestTree[],
    id: string
): { newNodes: RequestTree[]; removed: RequestTree | null } => {
    let removed: RequestTree | null = null
    const newNodes: RequestTree[] = []

    for (const node of nodes) {
        if (node.id === id) {
            removed = node
            continue
        }
        if (node.item && node.item.length > 0) {
            const childResult = removeNode(node.item, id)
            if (childResult.removed) {
                removed = childResult.removed
                newNodes.push({
                    ...node,
                    item: childResult.newNodes,
                })
                continue
            }
        }
        newNodes.push(node)
    }

    return { newNodes, removed }
}

const insertNode = (
    nodes: RequestTree[],
    targetId: string,
    nodeToInsert: RequestTree,
    position: 'before' | 'after' | 'inside'
): RequestTree[] => {
    if (position === 'inside') {
        return nodes.map((node) => {
            if (node.id === targetId) {
                return {
                    ...node,
                    item: [...(node.item || []), nodeToInsert],
                }
            }
            if (node.item && node.item.length > 0) {
                return {
                    ...node,
                    item: insertNode(node.item, targetId, nodeToInsert, position),
                }
            }
            return node
        })
    }

    const targetIndex = nodes.findIndex((node) => node.id === targetId)
    if (targetIndex !== -1) {
        const nextNodes = [...nodes]
        const insertIndex = position === 'before' ? targetIndex : targetIndex + 1
        nextNodes.splice(insertIndex, 0, nodeToInsert)
        return nextNodes
    }

    return nodes.map((node) => {
        if (node.item && node.item.length > 0) {
            return {
                ...node,
                item: insertNode(node.item, targetId, nodeToInsert, position),
            }
        }
        return node
    })
}

const reorderTree = (
    nodes: RequestTree[],
    activeId: string,
    overId: string,
    position: 'before' | 'after' | 'inside'
): RequestTree[] | null => {
    if (activeId === overId) return null
    if (isDescendantNode(nodes, activeId, overId)) return null

    const { newNodes, removed } = removeNode(nodes, activeId)
    if (!removed) return null

    return insertNode(newNodes, overId, removed, position)
}

const SidebarLayout: React.FC = () => {
    const dispatch = useAppDispatch()
    const queryClient = useQueryClient();
    const [expandedFolders, setExpandedFolders] = useState<Record<string, boolean>>({});
    const [searchQuery, setSearchQuery] = useState('')
    const expandedBeforeSearch = useRef<Record<string, boolean>>({})
    const [activeDragId, setActiveDragId] = useState<string | null>(null)
    const [dropTargetId, setDropTargetId] = useState<string | null>(null)
    const [dropPosition, setDropPosition] = useState<DropPosition>(null)
    const dropPositionRef = useRef<DropPosition>(null)
    const expandTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null)
    const activeTabId = useAppSelector(selectEditorActiveTabId)
    const openTabs = useAppSelector(selectEditorTabs)
    const [nodeToDelete, setNodeToDelete] = useState<RequestTree | null>(null)
    const [contextMenu, setContextMenu] = useState<{x: number; y: number; node: RequestTree} | null>(null)
    const [renamingId, setRenamingId] = useState<string | null>(null)
    const [renameValue, setRenameValue] = useState("")
    const [creatingItem, setCreatingItem] = useState<{parentId: string; kind: "REQ" | "WS" | "IO" | "GQL" | "FOLD"} | null>(null)
    const [createValue, setCreateValue] = useState("")
    const createInputRef = useRef<HTMLInputElement | null>(null)
    const isSubmittingCreateRef = useRef(false)
    const isSubmittingRenameRef = useRef(false)
    const {
        requestTree: rawTree,
        activeCollection,
        updateTreeMutation,
        createRequestMutation,
        createFolderMutation,
        renameTreeItemMutation,
        isUpdatingTree,
    } = useCollection()
    const tree = activeCollection ? rawTree : EMPTY_TREE

    const sensors = useSensors(
        useSensor(PointerSensor, {activationConstraint: {distance: 5}})
    )

    const countFolders = (nodes: RequestTree[]): number => {
        let count = 0
        for (const node of nodes) {
            if (node.category === "FOLD") count++
            if (node.item) count += countFolders(node.item)
        }
        return count
    }

    const matchesSearch = (node: RequestTree, query: string): boolean => {
        const q = query.trim().toLowerCase()
        if (!q) return true
        if (node.name.toLowerCase().includes(q)) return true
        if (node.category === "FOLD" && node.item) {
            return node.item.some(child => matchesSearch(child, q))
        }
        return false
    }

    useEffect(() => {
        const q = searchQuery.trim().toLowerCase()
        if (q) {
            expandedBeforeSearch.current = {...expandedFolders}
            const autoExpand: Record<string, boolean> = {}
            const walkAndExpand = (nodes: RequestTree[], isParentMatch = false) => {
                for (const node of nodes) {
                    const matchesCurrent = node.name.toLowerCase().includes(q)
                    const isSelfOrParentMatch = isParentMatch || matchesCurrent
                    if (node.category === "FOLD" && (isSelfOrParentMatch || matchesSearch(node, q))) {
                        autoExpand[node.id] = true
                        if (node.item) walkAndExpand(node.item, isSelfOrParentMatch)
                    }
                }
            }
            walkAndExpand(tree)
            setExpandedFolders(autoExpand)
        } else if (Object.keys(expandedBeforeSearch.current).length > 0) {
            setExpandedFolders(expandedBeforeSearch.current)
            expandedBeforeSearch.current = {}
        }
    }, [searchQuery, tree])

    const toggleFolder = (folderId: string) => {
        setExpandedFolders((prevState => ({
            ...prevState,
            [folderId]: !prevState[folderId]
        })));
    };

    useEffect(() => {
        queryClient.removeQueries({queryKey: ["collection", "tree"]})
        setExpandedFolders({})
    }, [activeCollection?.id, queryClient]);

    const computeDropPosition = useCallback((event: DragOverEvent): DropPosition => {
        const targetRect = event.over?.rect
        if (!targetRect) return null

        const pointerY = event.delta.y + (event.active.rect.current.initial?.top ?? 0)
        const relativeY = pointerY - targetRect.top
        const ratio = relativeY / targetRect.height

        const overNode = event.over?.data.current?.node as RequestTree | undefined

        if (overNode?.category === 'FOLD' && ratio > 0.25 && ratio < 0.75) {
            return 'inside'
        }

        return ratio < 0.5 ? 'before' : 'after'
    }, [])

    const handleDragStart = useCallback((event: DragStartEvent) => {
        setActiveDragId(String(event.active.id))
        dropPositionRef.current = null
        if (expandTimerRef.current) {
            clearTimeout(expandTimerRef.current)
            expandTimerRef.current = null
        }
    }, [])

    const handleDragOver = useCallback((event: DragOverEvent) => {
        const overId = event.over?.id
        if (!overId || !event.active.id) {
            setDropTargetId(null)
            setDropPosition(null)
            dropPositionRef.current = null
            return
        }

        const activeId = String(event.active.id)
        const targetId = String(overId)

        if (activeId === targetId) {
            setDropTargetId(null)
            setDropPosition(null)
            dropPositionRef.current = null
            return
        }

        setDropTargetId(targetId)

        const position = computeDropPosition(event)
        setDropPosition(position)
        dropPositionRef.current = position

        if (expandTimerRef.current) {
            clearTimeout(expandTimerRef.current)
            expandTimerRef.current = null
        }

        const overNode = event.over?.data.current?.node as RequestTree | undefined
        if (overNode?.category === 'FOLD' && position === 'inside' && !expandedFolders[targetId]) {
            expandTimerRef.current = setTimeout(() => {
                toggleFolder(targetId)
            }, 800)
        }
    }, [computeDropPosition, expandedFolders])

    const handleDragEnd = useCallback((event: DragEndEvent) => {
        const targetPosition = dropPositionRef.current ?? dropPosition

        setActiveDragId(null)
        setDropTargetId(null)
        setDropPosition(null)
        dropPositionRef.current = null

        if (expandTimerRef.current) {
            clearTimeout(expandTimerRef.current)
            expandTimerRef.current = null
        }

        const {active, over} = event
        if (!over || !active || active.id === over.id || !targetPosition) return

        const activeId = String(active.id)
        const overId = String(over.id)

        const targetNode = findNodeById(tree, overId)
        if (!targetNode) return

        let effectivePosition = targetPosition
        if (effectivePosition === 'inside' && targetNode.category !== 'FOLD') {
            effectivePosition = 'after'
        }

        const reorderedTree = reorderTree(tree, activeId, overId, effectivePosition)
        if (!reorderedTree) return

        if (effectivePosition === 'inside') {
            setExpandedFolders((prev) => ({...prev, [overId]: true}))
        }

        // 1. Optimistically update TanStack Query tree state
        queryClient.setQueryData(["collection", "tree"], reorderedTree)

        // 2. Persist new tree order to backend
        if (activeCollection?.id) {
            const payload = toUpdateTreePayload(reorderedTree)
            updateTreeMutation.mutate({
                collectionId: activeCollection.id,
                tree: payload,
            })
        }
    }, [tree, dropPosition, activeCollection, queryClient, updateTreeMutation])

    const handleConfirmDelete = () => {
        if (!nodeToDelete) return

        const targetId = nodeToDelete.id
        const affectedRequestIds = collectRequestIds(nodeToDelete)

        // Close any open editor tabs for deleted request(s)
        const affectedSet = new Set(affectedRequestIds)
        for (const tab of openTabs) {
            if (affectedSet.has(tab.id)) {
                dispatch(removeEditorTab(tab.id))
            }
        }

        const {newNodes, removed} = removeNode(tree, targetId)
        if (!removed) {
            setNodeToDelete(null)
            return
        }

        // 1. Optimistically update TanStack Query tree state
        queryClient.setQueryData(["collection", "tree"], newNodes)

        // 2. Persist new tree order to backend (pruned node will be omitted)
        if (activeCollection?.id) {
            const payload = toUpdateTreePayload(newNodes)
            updateTreeMutation.mutate({
                collectionId: activeCollection.id,
                tree: payload,
            })
        }

        setNodeToDelete(null)
    }

    useEffect(() => {
        if (!contextMenu) return
        const close = () => setContextMenu(null)
        const onKeyDown = (e: KeyboardEvent) => {
            if (e.key === "Escape") close()
        }
        window.addEventListener("pointerdown", close)
        window.addEventListener("keydown", onKeyDown)
        window.addEventListener("scroll", close, true)
        return () => {
            window.removeEventListener("pointerdown", close)
            window.removeEventListener("keydown", onKeyDown)
            window.removeEventListener("scroll", close, true)
        }
    }, [contextMenu])

    useEffect(() => {
        if (creatingItem) {
            const timer = setTimeout(() => {
                createInputRef.current?.focus()
                createInputRef.current?.select()
            }, 0)
            return () => clearTimeout(timer)
        }
    }, [creatingItem])

    const handleOpenContextMenu = (e: React.MouseEvent, node: RequestTree) => {
        e.preventDefault()
        e.stopPropagation()
        if (node.category === "FOLD" && !expandedFolders[node.id]) {
            setExpandedFolders((prev) => ({...prev, [node.id]: true}))
        }
        setContextMenu({
            x: Math.min(e.clientX, window.innerWidth - 180),
            y: Math.min(e.clientY, window.innerHeight - 140),
            node,
        })
    }

    const handleStartRename = (node: RequestTree) => {
        setContextMenu(null)
        setCreatingItem(null)
        setRenamingId(node.id)
        setRenameValue(node.name)
    }

    const handleRenameKeyDown = (e: React.KeyboardEvent, node: RequestTree) => {
        if (e.key !== "F2" || e.ctrlKey || e.altKey || e.metaKey || e.shiftKey) return
        e.preventDefault()
        handleStartRename(node)
    }

    const handleRenameSubmit = async (node: RequestTree) => {
        if (isSubmittingRenameRef.current) return
        const trimmed = renameValue.trim()
        setRenamingId(null)
        setRenameValue("")
        if (!trimmed || trimmed === node.name || !activeCollection?.id) return

        isSubmittingRenameRef.current = true
        try {
            await renameTreeItemMutation.mutateAsync({
                collectionId: activeCollection.id,
                itemId: node.id,
                name: trimmed,
            })
            if (node.category === "REQ") {
                dispatch(renameEditorTab({id: node.id, label: trimmed}))
                void queryClient.invalidateQueries({
                    queryKey: requestConfigQueryKey(activeCollection.id, node.id),
                })
            }
        } catch {
            // Error toast handled by mutation
        } finally {
            isSubmittingRenameRef.current = false
        }
    }

    const handleStartCreate = (parentId: string, kind: "REQ" | "WS" | "IO" | "GQL" | "FOLD") => {
        setContextMenu(null)
        setRenamingId(null)
        if (parentId) {
            setExpandedFolders((prev) => ({...prev, [parentId]: true}))
        }
        setCreatingItem({parentId, kind})
        setCreateValue(kind === "REQ" ? "New Request" : kind === "WS" ? "New WebSocket" : kind === "IO" ? "New Socket.IO" : kind === "GQL" ? "New GraphQL Request" : "New Folder")
    }

    const handleCreateSubmit = async () => {
        if (isSubmittingCreateRef.current || !creatingItem) return
        const current = creatingItem
        const trimmed = createValue.trim()
        setCreatingItem(null)
        setCreateValue("")
        if (!trimmed || !activeCollection?.id) return

        isSubmittingCreateRef.current = true
        try {
            if (current.kind !== "FOLD") {
                const protocol = current.kind === "WS" ? "websocket" : current.kind === "IO" ? "socketio" : undefined
                const created = await createRequestMutation.mutateAsync({
                    collectionId: activeCollection.id,
                    name: trimmed,
                    parentId: current.parentId,
                    type: current.kind === "GQL" ? "graphql" : protocol,
                })
                dispatch(
                    openEditorTab({
                        id: created.id,
                        label: created.name || trimmed,
                        method: requestLabel({type: protocol, method: created.method, bodyMode: current.kind === "GQL" ? "graphql" : undefined}),
                        type: "request",
                        protocol,
                    }),
                )
            } else {
                const created = await createFolderMutation.mutateAsync({
                    collectionId: activeCollection.id,
                    name: trimmed,
                    parentId: current.parentId,
                })
                setExpandedFolders((prev) => ({...prev, [created.id]: true}))
            }
        } catch {
            // Error toast handled by mutation
        } finally {
            isSubmittingCreateRef.current = false
        }
    }

    const renderCreateRow = (depth: number) => {
        if (!creatingItem) return null
        return (
            <div
                className="flex items-center gap-2 rounded-md px-2 py-1"
                style={{paddingLeft: `${depth * 14 + 28}px`}}
            >
                {creatingItem.kind === "FOLD" ? (
                    <Folder className="h-4 w-4 text-indigo-500 shrink-0"/>
                ) : creatingItem.kind === "WS" || creatingItem.kind === "IO" ? (
                    <Wifi className="h-4 w-4 text-indigo-500 shrink-0"/>
                ) : creatingItem.kind === "GQL" ? (
                    <Waypoints className="h-4 w-4 text-pink-500 shrink-0"/>
                ) : (
                    <FileCode2 className="h-4 w-4 text-emerald-500 shrink-0"/>
                )}
                <input
                    ref={createInputRef}
                    type="text"
                    value={createValue}
                    onChange={(e) => setCreateValue(e.target.value)}
                    onBlur={() => void handleCreateSubmit()}
                    onKeyDown={(e) => {
                        e.stopPropagation()
                        if (e.key === "Enter") {
                            e.preventDefault()
                            void handleCreateSubmit()
                        } else if (e.key === "Escape") {
                            e.preventDefault()
                            setCreatingItem(null)
                            setCreateValue("")
                        }
                    }}
                    placeholder={creatingItem.kind === "FOLD" ? "Folder name..." : "Request name..."}
                    className="h-6 min-w-0 flex-1 rounded border border-indigo-400 bg-background px-1.5 text-xs text-foreground outline-none focus:ring-1 focus:ring-indigo-500"
                />
            </div>
        )
    }

    const renderNode = (node: RequestTree, depth = 0, isParentMatch = false): ReactNode => {
        const q = searchQuery.trim().toLowerCase()
        const matchesCurrent = q ? node.name.toLowerCase().includes(q) : false
        const isMatched = isParentMatch || (q ? matchesSearch(node, q) : true)

        if (!isMatched) return null

        const isChildParentMatch = isParentMatch || matchesCurrent

        const isOpen = Boolean(expandedFolders[node.id]);
        const isActive = node.isActive || activeTabId === node.id || node.id === activeDragId
        const isCreatingInside = creatingItem?.parentId === node.id

        return (
            <DragNode
                key={node.id}
                node={node}
                depth={depth}
                onClick={() => handleRequestClick(node)}
                onToggle={() => toggleFolder(node.id)}
                onDelete={() => setNodeToDelete(node)}
                onContextMenu={(e) => handleOpenContextMenu(e, node)}
                onDoubleClick={(e) => handleOpenContextMenu(e, node)}
                onKeyDown={(e) => handleRenameKeyDown(e, node)}
                isRenaming={renamingId === node.id}
                renameValue={renamingId === node.id ? renameValue : node.name}
                onRenameChange={setRenameValue}
                onRenameSubmit={() => void handleRenameSubmit(node)}
                onRenameCancel={() => {
                    setRenamingId(null)
                    setRenameValue("")
                }}
                isOpen={isOpen}
                isActive={isActive}
                dropPosition={dropTargetId === node.id ? dropPosition : null}
                isDragOver={dropTargetId === node.id}
            >
                {isOpen && (
                    <div className="space-y-1">
                        {isCreatingInside && renderCreateRow(depth + 1)}
                        {node.item?.map((child) => {
                            return renderNode(child, depth + 1, isChildParentMatch)
                        })}
                    </div>
                )}
            </DragNode>
        );
    };

    const draggedNode = activeDragId ? findNodeById(tree, activeDragId) : null

    const handleRequestClick = (node: RequestTree) => {
        if (node.category !== "REQ") return

        dispatch(openEditorTab({
            id: node.id,
            label: node.name,
            method: requestLabel(node),
            type: 'request',
            protocol: node.type,
        }))
    }

    const treeContent = activeCollection ? (
        <div className="min-w-full w-max">
            {creatingItem?.parentId === "" && renderCreateRow(0)}
            {tree.map((collection) => {
                return renderNode(collection)
            })}
        </div>
    ) : (
        <div className="px-4 py-6 text-center text-xs text-slate-400">
            No collection selected.
        </div>
    )

    const deleteDescendantCount = nodeToDelete?.category === "FOLD" ? countDescendantItems(nodeToDelete) : 0

    return (
        <aside
            className="fixed left-0 top-[90px] z-30 h-[calc(100dvh-90px)] w-64 flex flex-col border-r border-sidebar-border bg-sidebar"
        >
            <div className="bg-sidebar px-3 pt-2 pb-2 shrink-0 z-10">
                <div className="relative">
                    <Search className="w-3.5 h-3.5 absolute left-3 top-2.5 text-muted-foreground"/>
                    <input
                        type="text"
                        placeholder="Search collections & test suites..."
                        value={searchQuery}
                        onChange={(e) => setSearchQuery(e.target.value)}
                        className="w-full bg-sidebar-accent border border-sidebar-border text-sidebar-foreground placeholder-muted-foreground text-xs pl-8 pr-3 py-1.5 rounded focus:outline-none focus:ring-1 focus:ring-indigo-500 transition"
                    />
                </div>
            </div>
            <div className="overflow-y-auto overflow-x-hidden px-3 pb-2 bg-sidebar flex-1">
                <div className="mb-2 px-2 mt-2 flex items-center justify-between">
                    <div className="flex items-center space-x-1.5">
                        <FolderGit2 className="w-4 h-4 text-indigo-600"/>
                        <p className="text-xs font-semibold uppercase tracking-wide text-slate-500">Collections
                            ({countFolders(tree)})</p>
                    </div>
                    {activeCollection && (
                        <button
                            type="button"
                            title="Create new folder"
                            onClick={() => handleStartCreate("", "FOLD")}
                            className="flex h-5 w-5 items-center justify-center rounded text-slate-400 hover:bg-sidebar-accent hover:text-indigo-600 transition"
                        >
                            <FolderPlus className="h-3.5 w-3.5"/>
                        </button>
                    )}
                </div>
                <div className="relative overflow-x-auto overflow-y-hidden">
                    {searchQuery ? (
                        treeContent
                    ) : (
                        <DndContext
                            sensors={sensors}
                            onDragStart={handleDragStart}
                            onDragOver={handleDragOver}
                            onDragEnd={handleDragEnd}
                        >
                            {treeContent}
                            <DragOverlay dropAnimation={null}>
                                {draggedNode ? (
                                    <div
                                        className="flex items-center gap-2 px-2 py-1.5 rounded-md bg-card shadow-lg border border-border opacity-90">
                                        {draggedNode.category === 'FOLD'
                                            ? <Folder className="h-4 w-4 text-indigo-500 shrink-0"/>
                                            : <FileCode2 className="h-4 w-4 text-slate-400 shrink-0"/>
                                        }
                                        {draggedNode.category === 'REQ' && (
                                            <span
                                                className={`text-xs font-semibold shrink-0 ${methodColorClass[requestLabel(draggedNode)]}`}>
                                                {requestLabel(draggedNode)}
                                            </span>
                                        )}
                                        <span className="truncate text-sm text-foreground">{draggedNode.name}</span>
                                    </div>
                                ) : null}
                            </DragOverlay>
                        </DndContext>
                    )}
                    {isUpdatingTree && (
                        <div className="absolute inset-0 z-20 flex flex-col items-center justify-center bg-black/60 backdrop-blur-[1px] rounded-md transition-opacity">
                            <LoaderCircle className="h-6 w-6 animate-spin text-white"/>
                            <span className="mt-1 text-xs font-medium text-white/90">Updating tree...</span>
                        </div>
                    )}
                </div>
                <TestScenarioSidebar searchQuery={searchQuery}/>
                <DocumentationSidebar searchQuery={searchQuery}/>
            </div>
            {contextMenu && (
                <div
                    style={{top: contextMenu.y, left: contextMenu.x}}
                    onPointerDown={(e) => e.stopPropagation()}
                    className="fixed z-50 min-w-[160px] rounded-md border border-border bg-popover p-1 text-popover-foreground shadow-md"
                >
                    <button
                        type="button"
                        onClick={() => handleStartRename(contextMenu.node)}
                        className="flex w-full items-center gap-2 rounded-sm px-2 py-1.5 text-left text-xs hover:bg-accent hover:text-accent-foreground"
                    >
                        <Pencil className="h-3.5 w-3.5 text-muted-foreground"/>
                        <span>Rename</span>
                    </button>
                    {contextMenu.node.category === "FOLD" && (
                        <>
                            <button
                                type="button"
                                onClick={() => handleStartCreate(contextMenu.node.id, "REQ")}
                                className="flex w-full items-center gap-2 rounded-sm px-2 py-1.5 text-left text-xs hover:bg-accent hover:text-accent-foreground"
                            >
                                <FilePlus2 className="h-3.5 w-3.5 text-muted-foreground"/>
                                <span>New request</span>
                            </button>
                            <button type="button" onClick={() => handleStartCreate(contextMenu.node.id, "WS")}
                                className="flex w-full items-center gap-2 rounded-sm px-2 py-1.5 text-left text-xs hover:bg-accent hover:text-accent-foreground">
                                <Wifi className="h-3.5 w-3.5 text-indigo-600"/><span>New WebSocket</span>
                            </button>
                            <button type="button" onClick={() => handleStartCreate(contextMenu.node.id, "IO")}
                                className="flex w-full items-center gap-2 rounded-sm px-2 py-1.5 text-left text-xs hover:bg-accent hover:text-accent-foreground">
                                <Wifi className="h-3.5 w-3.5 text-violet-600"/><span>New Socket.IO</span>
                            </button>
                            <button type="button" onClick={() => handleStartCreate(contextMenu.node.id, "GQL")}
                                className="flex w-full items-center gap-2 rounded-sm px-2 py-1.5 text-left text-xs hover:bg-accent hover:text-accent-foreground">
                                <Waypoints className="h-3.5 w-3.5 text-pink-600"/><span>New GraphQL request</span>
                            </button>
                            <button
                                type="button"
                                onClick={() => handleStartCreate(contextMenu.node.id, "FOLD")}
                                className="flex w-full items-center gap-2 rounded-sm px-2 py-1.5 text-left text-xs hover:bg-accent hover:text-accent-foreground"
                            >
                                <FolderPlus className="h-3.5 w-3.5 text-muted-foreground"/>
                                <span>New folder</span>
                            </button>
                        </>
                    )}
                </div>
            )}
            <AlertDialog open={Boolean(nodeToDelete)} onOpenChange={(open) => !open && setNodeToDelete(null)}>
                <AlertDialogContent>
                    <AlertDialogHeader>
                        <AlertDialogTitle>
                            Delete {nodeToDelete?.category === "FOLD" ? "Folder" : "Request"}?
                        </AlertDialogTitle>
                        <AlertDialogDescription>
                            {nodeToDelete?.category === "FOLD"
                                ? deleteDescendantCount > 0
                                    ? `Are you sure you want to delete folder "${nodeToDelete?.name}"? You will delete ${deleteDescendantCount} item(s) inside it. This action cannot be undone.`
                                    : `Are you sure you want to delete empty folder "${nodeToDelete?.name}"? This action cannot be undone.`
                                : `Are you sure you want to delete request "${nodeToDelete?.name}"? This action cannot be undone.`}
                        </AlertDialogDescription>
                    </AlertDialogHeader>
                    <AlertDialogFooter>
                        <AlertDialogCancel onClick={() => setNodeToDelete(null)}>Cancel</AlertDialogCancel>
                        <AlertDialogAction
                            onClick={handleConfirmDelete}
                            className="bg-destructive text-white hover:bg-destructive/90"
                        >
                            Delete
                        </AlertDialogAction>
                    </AlertDialogFooter>
                </AlertDialogContent>
            </AlertDialog>
        </aside>
    );
};

export default SidebarLayout;

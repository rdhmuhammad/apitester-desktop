import {ChevronDown, ChevronRight, FileCode2, Folder, FolderOpen, GripVertical, Trash2} from "lucide-react";
import {cn} from "@/lib/utils.ts";
import {type ReactNode, useEffect, useRef} from "react";
import {type RequestTree} from "@/layout/services/collection.ts";
import {useDraggable, useDroppable} from "@dnd-kit/core";
import {methodColorClass} from "@/layout/components/sidebar/constants.ts";

export type DropPosition = 'before' | 'after' | 'inside' | null

const dropIndicatorAbove = "absolute left-0 right-0 top-0 h-0.5 bg-indigo-500 rounded-full z-10"
const dropIndicatorBelow = "absolute left-0 right-0 bottom-0 h-0.5 bg-indigo-500 rounded-full z-10"
const dropIndicatorInside = "ring-2 ring-indigo-400 rounded-md bg-indigo-50/50"

const DragNode: React.FC<{
    node: RequestTree
    depth: number
    onClick: () => void
    onToggle: () => void
    onDelete?: () => void
    onContextMenu?: (e: React.MouseEvent) => void
    onDoubleClick?: (e: React.MouseEvent) => void
    onKeyDown?: (e: React.KeyboardEvent) => void
    isRenaming?: boolean
    renameValue?: string
    onRenameChange?: (value: string) => void
    onRenameSubmit?: () => void
    onRenameCancel?: () => void
    isOpen: boolean
    isActive: boolean
    dropPosition: DropPosition
    isDragOver: boolean
    children?: ReactNode
}> = ({
    node,
    depth,
    onClick,
    onToggle,
    onDelete,
    onContextMenu,
    onDoubleClick,
    onKeyDown,
    isRenaming,
    renameValue = "",
    onRenameChange,
    onRenameSubmit,
    onRenameCancel,
    isOpen,
    isActive,
    dropPosition,
    isDragOver,
    children,
}) => {
    const indentStyle = {paddingLeft: `${depth * 14}px`}
    const {setNodeRef: setDroppableRef, isOver} = useDroppable({id: node.id, data: {node}})
    const {attributes, listeners, setNodeRef: setDraggableRef, transform, isDragging} = useDraggable({
        id: node.id,
        data: {node},
        disabled: Boolean(isRenaming),
    })
    const inputRef = useRef<HTMLInputElement | null>(null)
    const draggableStyle = transform ? {opacity: isDragging ? 0.4 : undefined} : undefined
    const effectiveOver = isOver || isDragOver

    useEffect(() => {
        if (isRenaming) {
            const timer = setTimeout(() => {
                inputRef.current?.focus()
                inputRef.current?.select()
            }, 0)
            return () => clearTimeout(timer)
        }
    }, [isRenaming])

    const renderNameOrInput = (textClassName: string) => {
        if (isRenaming) {
            return (
                <input
                    ref={inputRef}
                    type="text"
                    value={renameValue}
                    onChange={(e) => onRenameChange?.(e.target.value)}
                    onClick={(e) => e.stopPropagation()}
                    onDoubleClick={(e) => e.stopPropagation()}
                    onBlur={() => onRenameSubmit?.()}
                    onKeyDown={(e) => {
                        e.stopPropagation()
                        if (e.key === "Enter") {
                            e.preventDefault()
                            onRenameSubmit?.()
                        } else if (e.key === "Escape") {
                            e.preventDefault()
                            onRenameCancel?.()
                        }
                    }}
                    className="h-6 min-w-0 flex-1 rounded border border-indigo-400 bg-background px-1.5 text-xs text-foreground outline-none focus:ring-1 focus:ring-indigo-500"
                />
            )
        }
        return <span className={textClassName}>{node.name}</span>
    }

    if (node.category === "FOLD") {
        return (
            <div key={node.id} className="space-y-1" ref={setDroppableRef}>
                <div
                    className={cn(
                        "group flex items-center relative rounded-md",
                        dropPosition === 'inside' && effectiveOver && dropIndicatorInside,
                    )}
                    style={{...indentStyle, ...draggableStyle}}
                    onContextMenu={onContextMenu}
                    onDoubleClick={onDoubleClick}
                >
                    {dropPosition === 'before' && effectiveOver && <div className={dropIndicatorAbove}/>} 
                    {dropPosition === 'after' && effectiveOver && <div className={dropIndicatorBelow}/>} 
                    <button
                        type="button"
                        className="cursor-grab flex items-center justify-center shrink-0 w-5 h-5 rounded hover:bg-slate-200 dark:hover:bg-slate-800 text-slate-300 dark:text-slate-600 hover:text-slate-500 dark:hover:text-slate-300 mr-1 opacity-0 group-hover:opacity-100 transition-opacity"
                        {...listeners}
                        {...attributes}
                        ref={setDraggableRef}
                    >
                        <GripVertical className="h-3.5 w-3.5"/>
                    </button>
                    <button
                        type="button"
                        onClick={onToggle}
                        onKeyDown={onKeyDown}
                        className="flex flex-1 items-center gap-2 rounded-md px-2 py-1.5 text-left text-sm font-medium text-sidebar-foreground hover:bg-sidebar-accent"
                    >
                        {isOpen ? <ChevronDown className="h-4 w-4 text-slate-500 shrink-0"/> :
                            <ChevronRight className="h-4 w-4 text-slate-500 shrink-0"/>}
                        {isOpen ? <FolderOpen className="h-4 w-4 text-indigo-500 shrink-0"/> :
                            <Folder className="h-4 w-4 text-indigo-500 shrink-0"/>}
                        {renderNameOrInput("whitespace-nowrap")}
                    </button>
                    {onDelete && (
                        <button
                            type="button"
                            title="Delete folder"
                            onClick={(e) => {
                                e.stopPropagation();
                                onDelete();
                            }}
                            className="cursor-pointer flex items-center justify-center shrink-0 w-6 h-6 rounded hover:bg-slate-200 dark:hover:bg-slate-800 text-slate-400 hover:text-red-600 dark:hover:text-red-400 mr-1 opacity-0 group-hover:opacity-100 transition-opacity"
                        >
                            <Trash2 className="h-3.5 w-3.5"/>
                        </button>
                    )}
                </div>
                {isOpen && children}
            </div>
        )
    }

    return (
        <div
            key={node.id}
            className={cn("flex items-center group relative rounded-md", isActive && "bg-indigo-100 dark:bg-indigo-950/60")}
            style={{...indentStyle, ...draggableStyle}}
            ref={setDroppableRef}
            onContextMenu={onContextMenu}
            onDoubleClick={onDoubleClick}
        >
            {dropPosition === 'before' && effectiveOver && <div className={dropIndicatorAbove}/>} 
            {dropPosition === 'after' && effectiveOver && <div className={dropIndicatorBelow}/>} 
            <button
                type="button"
                className="cursor-grab flex items-center justify-center shrink-0 w-5 h-5 rounded hover:bg-slate-200 dark:hover:bg-slate-800 text-slate-300 dark:text-slate-600 hover:text-slate-500 dark:hover:text-slate-300 mr-1 opacity-0 group-hover:opacity-100 transition-opacity"
                {...listeners}
                {...attributes}
                ref={setDraggableRef}
            >
                <GripVertical className="h-3.5 w-3.5"/>
            </button>
            <button
                type="button"
                onClick={onClick}
                onKeyDown={onKeyDown}
                className={cn('flex flex-1 items-center gap-2 rounded-md px-2 py-1.5 text-left text-sm hover:bg-sidebar-accent', isActive && 'bg-indigo-100 dark:bg-indigo-950/60')}
            >
                <FileCode2 className="h-4 w-4 text-slate-400 shrink-0"/>
                <span className={`w-12 text-xs font-semibold shrink-0 ${methodColorClass[node.type === "websocket" ? "WS" : node.type === "socketio" ? "IO" : node.method ?? "GET"]}`}>
                    {node.type === "websocket" ? "WS" : node.type === "socketio" ? "IO" : node.method ?? "GET"}
                </span>
                {renderNameOrInput("whitespace-nowrap text-sidebar-foreground")}
            </button>
            {onDelete && (
                <button
                    type="button"
                    title="Delete request"
                    onClick={(e) => {
                        e.stopPropagation();
                        onDelete();
                    }}
                    className="cursor-pointer flex items-center justify-center shrink-0 w-6 h-6 rounded hover:bg-slate-200 dark:hover:bg-slate-800 text-slate-400 hover:text-red-600 dark:hover:text-red-400 mr-1 opacity-0 group-hover:opacity-100 transition-opacity"
                >
                    <Trash2 className="h-3.5 w-3.5"/>
                </button>
            )}
        </div>
    )
}

export default DragNode

import React, {useCallback, useMemo, useState} from "react"
import type {Extension} from "@codemirror/state"
import type {EditorView} from "@codemirror/view"
import {useCollectionVariables} from "@/layout/hooks/useCollectionVariables.ts"
import {VariableDialog} from "./VariableDialog.tsx"
import {createVariableExtensions, type VariableTriggerInfo} from "./codeMirrorVariableExtensions.ts"

interface DialogState {
    open: boolean
    x: number
    y: number
    filter: string
    from: number
    to: number
    view: EditorView | null
}

const closedState: DialogState = {open: false, x: 0, y: 0, filter: "", from: 0, to: 0, view: null}

/**
 * The {{var}} overlay for CodeMirror editors: highlighting, hover values, and
 * the picker that opens on "{{". One picker serves every editor that uses the
 * returned extensions; it inserts into whichever editor triggered it.
 */
export function useCmVariableDialog(): {extensions: Extension[]; dialog: React.ReactNode} {
    const {variables} = useCollectionVariables()
    const [state, setState] = useState<DialogState>(closedState)

    const onTrigger = useCallback((info: VariableTriggerInfo) => {
        setState({open: true, x: info.x, y: info.y, filter: info.filter, from: info.from, to: info.to, view: info.view})
    }, [])

    const onDismiss = useCallback(() => {
        setState((prev) => (prev.open ? {...prev, open: false} : prev))
    }, [])

    const extensions = useMemo(
        () => createVariableExtensions(variables, onTrigger, onDismiss),
        [variables, onTrigger, onDismiss],
    )

    const handleSelect = (key: string) => {
        if (state.view) {
            state.view.dispatch({
                changes: {from: state.from, to: state.to, insert: `{{${key}}}`},
                selection: {anchor: state.from + key.length + 4},
            })
            state.view.focus()
        }
        setState((prev) => ({...prev, open: false}))
    }

    const dialog = (
        <VariableDialog
            open={state.open}
            position={{x: state.x, y: state.y}}
            initialSearch={state.filter}
            onSelect={handleSelect}
            onClose={() => setState((prev) => ({...prev, open: false}))}
        />
    )

    return {extensions, dialog}
}

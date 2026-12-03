import {useEffect, useMemo, useRef, useState} from "react"
import {LoaderCircle, Plus} from "lucide-react"
import {Button} from "@/components/ui/button.tsx"
import {Input} from "@/components/ui/input.tsx"
import {Select, SelectContent, SelectItem, SelectSeparator, SelectTrigger, SelectValue} from "@/components/ui/select.tsx"
import {useCollection} from "@/layout/hooks/useCollection.ts"
import {useEnvResolve} from "@/layout/hooks/useEnvResolve.ts"

const BaseUrlSelector = () => {
    const {activeCollection, variables, createVariableMutation, selectBaseUrlMutation} = useCollection()
    const {selectedBaseUrl} = useEnvResolve()
    const baseUrlOptions = useMemo(() => Array.from(new Set(
        variables.filter(variable => variable.category === "BASE_URL").map(variable => variable.value).filter(Boolean),
    )), [variables])
    const [newBaseUrl, setNewBaseUrl] = useState("")
    const [selectOpen, setSelectOpen] = useState(false)
    const [isAddingBaseUrl, setIsAddingBaseUrl] = useState(false)
    const [isAddingLoading, setIsAddingLoading] = useState(false)
    const newBaseUrlInputRef = useRef<HTMLInputElement>(null)
    const isUpdatingSelectedBaseUrl = selectBaseUrlMutation.isPending

    useEffect(() => {
        if (isAddingBaseUrl) {
            const timer = setTimeout(() => newBaseUrlInputRef.current?.focus(), 50)
            return () => clearTimeout(timer)
        }
    }, [isAddingBaseUrl])

    const handleSelectBaseUrl = async (value: string) => {
        const variable = variables.find(item => item.category === "BASE_URL" && item.value === value)
        if (variable) await selectBaseUrlMutation.mutateAsync({id: variable.id, key: variable.key, value: variable.value})
    }

    const handleAddBaseUrl = async () => {
        const value = newBaseUrl.trim()
        if (!value || !activeCollection?.version) return
        const existingKeys = new Set(variables.map(variable => variable.key.toLowerCase()))
        let key = "base_url"
        for (let index = 1; existingKeys.has(key); index++) key = `base_url_${index}`
        setIsAddingLoading(true)
        try {
            const created = await createVariableMutation.mutateAsync({baseVersion: activeCollection.version, key, value})
            await selectBaseUrlMutation.mutateAsync({id: created.variable.id, key: created.variable.key, value: created.variable.value})
            setNewBaseUrl("")
            setIsAddingBaseUrl(false)
            setSelectOpen(false)
        } catch {
            // Mutations show their own errors.
        } finally {
            setIsAddingLoading(false)
        }
    }

    return <Select
        open={selectOpen}
        onOpenChange={open => {
            setSelectOpen(open)
            if (!open) {
                setIsAddingBaseUrl(false)
                setNewBaseUrl("")
            }
        }}
        value={selectedBaseUrl}
        disabled={!activeCollection || isUpdatingSelectedBaseUrl}
        onValueChange={value => void handleSelectBaseUrl(value)}
    >
        <SelectTrigger aria-label="Base URL" className="w-[240px] rounded-none border-0 border-r border-input shadow-none focus-visible:ring-0">
            {isUpdatingSelectedBaseUrl ? <div className="flex items-center gap-2">
                <LoaderCircle className="h-3.5 w-3.5 animate-spin text-muted-foreground"/>
                <span className="truncate">{selectedBaseUrl || "Updating..."}</span>
            </div> : <SelectValue placeholder="Select Base URL"/>}
        </SelectTrigger>
        <SelectContent>
            {baseUrlOptions.length === 0 ? <div className="px-2 py-2 text-center text-xs text-muted-foreground">No base URL configured</div> :
                baseUrlOptions.map(baseUrl => <SelectItem key={baseUrl} value={baseUrl}>{baseUrl}</SelectItem>)}
            <SelectSeparator/>
            <div className="p-1" onPointerDown={event => event.stopPropagation()} onClick={event => event.stopPropagation()}>
                {!isAddingBaseUrl ? <button type="button" onClick={() => setIsAddingBaseUrl(true)}
                    className="flex w-full cursor-pointer items-center justify-center gap-1.5 rounded-md px-2 py-1.5 text-sm font-medium text-muted-foreground transition-all duration-200 hover:bg-accent hover:text-accent-foreground">
                    <Plus className="h-4 w-4"/><span>Add New</span>
                </button> : <div className="flex w-full min-w-0 animate-in items-center gap-1.5 fade-in-0 duration-200">
                    <Input ref={newBaseUrlInputRef} value={newBaseUrl} disabled={isAddingLoading}
                        onChange={event => setNewBaseUrl(event.target.value)}
                        onKeyDown={event => {
                            event.stopPropagation()
                            if (event.key === "Enter") { event.preventDefault(); void handleAddBaseUrl() }
                            if (event.key === "Escape") { event.preventDefault(); setIsAddingBaseUrl(false); setNewBaseUrl("") }
                        }}
                        className="h-8 min-w-0 flex-[4] basis-4/5 text-xs shadow-none focus-visible:ring-1"
                        placeholder="https://api.example.com" aria-label="New Base URL"/>
                    <Button type="button" variant="default" size="sm" disabled={isAddingLoading || !newBaseUrl.trim()}
                        onClick={() => void handleAddBaseUrl()}
                        className="flex h-8 min-w-0 flex-[1] basis-1/5 items-center justify-center bg-indigo-600 p-0 text-white hover:bg-indigo-700"
                        title="Add Base URL">
                        {isAddingLoading ? <LoaderCircle className="h-3.5 w-3.5 animate-spin"/> : <Plus className="h-4 w-4"/>}
                    </Button>
                </div>}
            </div>
        </SelectContent>
    </Select>
}

export default BaseUrlSelector

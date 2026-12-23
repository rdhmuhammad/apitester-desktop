import {useEffect, useState} from "react"
import AppLogo from '@/assets/images/AppLogo.svg'
import {Button} from "@/components/ui/button.tsx"
import {ArrowRight, LoaderCircle, Maximize2, Minimize2, Minus, Moon, RotateCw, Settings, Sun, TriangleAlert, Wifi, WifiOff, X} from "lucide-react"
import CollectionManager from "@/layout/components/collectionManager"
import ProjectSwitcher from "@/layout/components/header/ProjectSwitcher.tsx"
import {getRpcState, onRpcStateChange} from "@/rpc/client.ts"
import {useTheme} from "next-themes"
import {cn} from "@/lib/utils"

const TitleBar: React.FC = () => {
    const [managerOpen, setManagerOpen] = useState(false)
    const [isMaximized, setIsMaximized] = useState(false)
    const [update, setUpdate] = useState<UpdateState>({status: "idle"})
    const [socketStatus, setSocketStatus] = useState<'connecting' | 'connected' | 'disconnected' | 'error'>('connecting')
    const [isStaging, setIsStaging] = useState(false)
    const {theme, setTheme} = useTheme()

    useEffect(() => {
        const api = window.electronAPI
        if (!api?.onUpdateState) return
        const unsubscribe = api.onUpdateState(setUpdate)
        void api.getUpdateState().then(setUpdate)
        return unsubscribe
    }, [])

    useEffect(() => {
        let active = true
        void getRpcState().then((state) => {
            if (active) setSocketStatus(state)
        })
        const unsubscribe = onRpcStateChange((state) => {
            setSocketStatus(state)
        })
        return () => {
            active = false
            unsubscribe()
        }
    }, [])

    // Sync maximized state on mount and when the window changes
    useEffect(() => {
        const api = window.electronAPI
        if (!api?.isMaximized) return

        api.isMaximized().then(setIsMaximized)

        // Re-check whenever focus returns (covers restore/maximize from taskbar)
        const onFocus = () => api.isMaximized().then(setIsMaximized)
        window.addEventListener("focus", onFocus)
        return () => window.removeEventListener("focus", onFocus)
    }, [])

    const socketIndicator = {
        connecting: {label: "Connecting", icon: LoaderCircle, className: "text-amber-500 animate-spin"},
        connected: {label: "Connected", icon: Wifi, className: "text-emerald-500"},
        disconnected: {label: "Disconnected", icon: WifiOff, className: "text-slate-400"},
        error: {label: "Connection error", icon: TriangleAlert, className: "text-rose-500"},
    }[socketStatus]
    const SocketIcon = socketIndicator.icon

    useEffect(() => {
        let active = true
        void window.electronAPI?.getAppInfo?.()
            .then(info => {
                if (!active) return
                setIsStaging(info.channel === "staging")
                document.title = info.productName
            })
            .catch(() => {})
        return () => {
            active = false
        }
    }, [])

    const handleMinimize = () => window.electronAPI?.minimizeWindow()
    const handleMaximize = () => {
        window.electronAPI?.maximizeWindow()
        setIsMaximized(prev => !prev)
    }
    const handleClose = () => window.electronAPI?.closeWindow()

    return (
        <div className="fixed top-0 left-0 right-0 z-[100] h-8 bg-background border-b border-border flex items-center select-none">
            {/* Left: App identity + controls — no-drag so buttons remain clickable */}
            <div className="no-drag flex items-center gap-1.5 px-3 h-full shrink-0">
                <img
                    src={AppLogo}
                    alt="Apitester"
                    className="w-[18px] h-[22px] object-cover"
                />
                <span className="text-sm italic font-semibold text-foreground mr-2">
                    Apitester
                </span>
                {isStaging && (
                    <span
                        data-testid="staging-badge"
                        title="Staging build: separate install and data from the production app"
                        className="mr-2 rounded px-1.5 py-0.5 text-[10px] font-semibold uppercase tracking-wide bg-amber-500/15 text-amber-600 dark:text-amber-400 border border-amber-500/40"
                    >
                        Staging
                    </span>
                )}

                <ProjectSwitcher/>

                <Button
                    variant="ghost"
                    size="sm"
                    className="h-6 w-6 p-0"
                    title="Collection manager"
                    onClick={() => setManagerOpen(true)}
                >
                    <Settings className="h-3.5 w-3.5"/>
                </Button>

                <Button
                    variant="ghost"
                    size="sm"
                    className="h-6 w-6 p-0"
                    title={`Socket: ${socketIndicator.label}`}
                    aria-label={`Socket ${socketIndicator.label.toLowerCase()}`}
                >
                    <SocketIcon className={`h-3.5 w-3.5 ${socketIndicator.className}`}/>
                </Button>

                <Button
                    variant="ghost"
                    size="sm"
                    className="h-6 w-6 p-0"
                    title={theme === "dark" ? "Switch to light mode" : "Switch to dark mode"}
                    aria-label={theme === "dark" ? "Switch to light mode" : "Switch to dark mode"}
                    onClick={() => setTheme(theme === "dark" ? "light" : "dark")}
                >
                    {theme === "dark" ? (
                        <Sun className="h-3.5 w-3.5"/>
                    ) : (
                        <Moon className="h-3.5 w-3.5"/>
                    )}
                </Button>

                <CollectionManager open={managerOpen} onOpenChange={setManagerOpen}/>
            </div>

            {/* Center: drag region fills remaining space */}
            <div className="drag-region flex-1 h-full"/>

            {/* Right: window control buttons — no-drag */}
            <div className="no-drag flex items-center h-full shrink-0">
                {(update.status === "available" || update.status === "downloading" || update.status === "installing" || update.status === "error") && (
                    <button
                        type="button"
                        disabled={update.status === "downloading" || update.status === "installing"}
                        onClick={() => void (update.status === "available" ? window.electronAPI.startUpdate() : window.electronAPI.checkForUpdate())}
                        title={update.message ?? (update.version ? `Update to v${update.version}` : undefined)}
                        className={cn(
                            "h-6 px-3 mx-1 rounded-full text-xs font-medium text-white inline-flex items-center gap-1.5 shadow-sm transition-all duration-150 select-none",
                            update.status === "error"
                                ? "bg-rose-600 hover:bg-rose-700 active:scale-[0.98]"
                                : "bg-[#2563eb] hover:bg-[#1d4ed8] active:scale-[0.98] disabled:opacity-80 disabled:cursor-not-allowed"
                        )}
                    >
                        {update.status === "available" && (
                            <>
                                <span>Update v{update.version}</span>
                                <ArrowRight className="h-3 w-3 shrink-0 stroke-[2.5]" />
                            </>
                        )}
                        {update.status === "downloading" && (
                            <>
                                <LoaderCircle className="h-3 w-3 shrink-0 animate-spin" />
                                <span>Downloading {update.progress ?? 0}%</span>
                            </>
                        )}
                        {update.status === "installing" && (
                            <>
                                <LoaderCircle className="h-3 w-3 shrink-0 animate-spin" />
                                <span>Installing…</span>
                            </>
                        )}
                        {update.status === "error" && (
                            <>
                                <RotateCw className="h-3 w-3 shrink-0" />
                                <span>
                                    {/verification|mismatch|metadata/i.test(update.message ?? "")
                                        ? "Verification failed"
                                        : "Update failed — Retry"}
                                </span>
                            </>
                        )}
                    </button>
                )}
                <button
                    onClick={handleMinimize}
                    className="h-8 w-11 flex items-center justify-center text-muted-foreground hover:bg-muted hover:text-foreground transition-colors"
                    aria-label="Minimize"
                >
                    <Minus className="h-3.5 w-3.5"/>
                </button>
                <button
                    onClick={handleMaximize}
                    className="h-8 w-11 flex items-center justify-center text-muted-foreground hover:bg-muted hover:text-foreground transition-colors"
                    aria-label={isMaximized ? "Restore" : "Maximize"}
                >
                    {isMaximized ? (
                        <Minimize2 className="h-3 w-3"/>
                    ) : (
                        <Maximize2 className="h-3 w-3"/>
                    )}
                </button>
                <button
                    onClick={handleClose}
                    className="h-8 w-11 flex items-center justify-center text-muted-foreground hover:bg-destructive hover:text-white transition-colors"
                    aria-label="Close"
                >
                    <X className="h-3.5 w-3.5"/>
                </button>
            </div>
        </div>
    )
}

export default TitleBar

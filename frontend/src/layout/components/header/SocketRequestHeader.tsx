import {LoaderCircle, Wifi, WifiOff} from "lucide-react"
import {Button} from "@/components/ui/button.tsx"
import {Input} from "@/components/ui/input.tsx"
import BaseUrlSelector from "./BaseUrlSelector.tsx"
import DeleteRequestDialog from "./DeleteRequestDialog.tsx"

type Props = {
    protocol: "websocket" | "socketio"
    endpoint: string
    onEndpointChange: (value: string) => void
    status: "disconnected" | "connecting" | "connected"
    onConnect: () => void
    onDisconnect: () => void
    beforeDelete: () => Promise<void>
    onDeleted: () => void
}

const SocketRequestHeader = ({protocol, endpoint, onEndpointChange, status, onConnect, onDisconnect, beforeDelete, onDeleted}: Props) => (
    <div className="flex h-full w-full items-center gap-3">
        <span className={`inline-flex h-9 min-w-[110px] items-center rounded-md px-4 font-semibold text-white ${protocol === "websocket" ? "bg-indigo-600" : "bg-violet-600"}`}>
            {protocol === "websocket" ? "WebSocket" : "Socket.IO"}
        </span>
        <div className="flex min-w-0 flex-1 items-center rounded-md border border-input bg-transparent shadow-xs">
            <BaseUrlSelector/>
            <Input value={endpoint} onChange={event => onEndpointChange(event.target.value)}
                className="min-w-0 rounded-none border-0 shadow-none focus-visible:ring-0"
                placeholder={protocol === "websocket" ? "/socket" : "/chat"} aria-label="Endpoint path"/>
        </div>
        <Button type="button" disabled={status === "connecting"}
            onClick={status === "connected" ? onDisconnect : onConnect}
            variant={status === "connected" ? "outline" : "default"}
            className={status === "connected" ? "whitespace-nowrap" : "whitespace-nowrap bg-indigo-600 text-white hover:bg-indigo-700"}>
            {status === "connecting" ? <LoaderCircle className="mr-2 h-4 w-4 animate-spin"/> :
                status === "connected" ? <WifiOff className="mr-2 h-4 w-4"/> : <Wifi className="mr-2 h-4 w-4"/>}
            {status === "connecting" ? "Connecting..." : status === "connected" ? "Disconnect" : "Connect"}
        </Button>
        <DeleteRequestDialog beforeDelete={beforeDelete} onDeleted={onDeleted}/>
    </div>
)

export default SocketRequestHeader

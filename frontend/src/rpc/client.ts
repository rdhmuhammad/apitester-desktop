import type {RpcContracts} from "./contracts.ts"

const GRPC_CODE_CANCELLED = 1

export class RpcClientError extends Error {
    readonly code: number
    readonly details: string

    constructor(err: RpcSerializedError) {
        super(err.message || err.details || "gRPC call failed")
        this.name = "RpcClientError"
        this.code = err.code
        this.details = err.details
    }
}

export function rpcErrorMessage(err: unknown, fallback: string): string {
    if (err instanceof RpcClientError) {
        return err.message || err.details || fallback
    }
    if (err instanceof Error && err.message) {
        return err.message
    }
    return fallback
}

export function isRpcAbortError(err: unknown): boolean {
    if (err instanceof RpcClientError) {
        return err.code === GRPC_CODE_CANCELLED
    }
    if (err instanceof Error) {
        return err.name === "AbortError" || err.name === "CanceledError"
    }
    return false
}

type UnaryMethod<S extends keyof RpcContracts> = {
    [M in keyof RpcContracts[S]]: RpcContracts[S][M] extends {stream: false} ? M : never
}[keyof RpcContracts[S]]

type StreamMethod<S extends keyof RpcContracts> = {
    [M in keyof RpcContracts[S]]: RpcContracts[S][M] extends {stream: true} ? M : never
}[keyof RpcContracts[S]]

type MethodReq<S extends keyof RpcContracts, M extends keyof RpcContracts[S]> =
    RpcContracts[S][M] extends {req: infer R} ? Partial<R> : never

type MethodRes<S extends keyof RpcContracts, M extends keyof RpcContracts[S]> =
    RpcContracts[S][M] extends {res: infer R} ? R : never

function requireRpcBridge(): NonNullable<ElectronAPI["rpc"]> {
    if (typeof window === "undefined" || !window.electronAPI?.rpc) {
        throw new Error("Electron gRPC bridge is unavailable outside Electron")
    }
    return window.electronAPI.rpc
}

export async function rpcInvoke<
    S extends keyof RpcContracts,
    M extends UnaryMethod<S>,
>(
    service: S,
    method: M,
    payload?: MethodReq<S, M>,
    options?: {signal?: AbortSignal},
): Promise<MethodRes<S, M>> {
    const bridge = requireRpcBridge()
    if (options?.signal?.aborted) {
        throw new DOMException("The operation was aborted.", "AbortError")
    }

    const callId = options?.signal
        ? `c-${Date.now()}-${Math.random().toString(36).slice(2)}`
        : undefined
    const onAbort = () => {
        if (callId) bridge.cancel(callId)
    }
    options?.signal?.addEventListener("abort", onAbort, {once: true})

    try {
        const result = await bridge.invoke<MethodRes<S, M>>(
            service,
            String(method),
            payload ?? {},
            callId,
        )
        if (!result.ok) {
            if (result.error.code === GRPC_CODE_CANCELLED || options?.signal?.aborted) {
                throw new DOMException("The operation was aborted.", "AbortError")
            }
            throw new RpcClientError(result.error)
        }
        return result.data
    } finally {
        options?.signal?.removeEventListener("abort", onAbort)
    }
}

export function rpcStream<
    S extends keyof RpcContracts,
    M extends StreamMethod<S>,
>(
    service: S,
    method: M,
    payload: MethodReq<S, M>,
    handlers: {
        onData: (data: MethodRes<S, M>) => void
        onError?: (err: RpcSerializedError) => void
        onEnd?: () => void
    },
): () => void {
    const bridge = typeof window !== "undefined" ? window.electronAPI?.rpc : undefined
    if (!bridge) {
        return () => {}
    }
    return bridge.stream<MethodRes<S, M>>(service, String(method), payload ?? {}, handlers)
}

export function getRpcState(): Promise<RpcConnectionState> {
    const bridge = typeof window !== "undefined" ? window.electronAPI?.rpc : undefined
    if (!bridge) return Promise.resolve("disconnected")
    return bridge.getState()
}

export function onRpcStateChange(callback: (state: RpcConnectionState) => void): () => void {
    const bridge = typeof window !== "undefined" ? window.electronAPI?.rpc : undefined
    if (!bridge) return () => {}
    return bridge.onStateChange(callback)
}

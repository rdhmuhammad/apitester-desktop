import {execFile, spawn, type ChildProcessWithoutNullStreams} from "node:child_process"
import {randomBytes} from "node:crypto"
import path from "node:path"
import {channelConfig, type ReleaseChannel} from "./channel.js"

export interface BackendPaths {
    binaryPath: string
    envFilePath: string
    cwd: string
}

export interface StartBackendOptions {
    binaryPath: string
    envFilePath: string
    cwd: string
    grpcListenAddr?: string
    token?: string
    externalGrpcAddr?: string
    externalToken?: string
    handshakeTimeoutMs?: number
    /** Uptime after which a restarted child counts as healthy again (default 10 s). */
    stableUptimeMs?: number
    onFatalError?: (error: Error) => void
    onLog?: (chunk: string) => void
}

export interface BackendHandle {
    grpcTarget: string
    token: string
    stop(): Promise<void>
}

export interface ReadyPorts {
    grpcPort: number
}

const BACKOFF_MS = [500, 1000, 2000]
const MAX_RESTART_ATTEMPTS = 3
const STABLE_UPTIME_MS = 10_000
const STDERR_TAIL_LIMIT = 4096

export function backendBinaryName(platform: NodeJS.Platform = process.platform, channel: ReleaseChannel = "production"): string {
    const base = channelConfig(channel).backendBinaryBase
    return platform === "win32" ? `${base}.exe` : base
}

export function resolveBackendPaths(opts: {
    isPackaged: boolean
    moduleDir: string
    execPath: string
    portableDir?: string
    platform?: NodeJS.Platform
    channel?: ReleaseChannel
}): BackendPaths {
    // Dev builds always use the plain `go build` output; only packaged builds carry a channel name.
    const bin = backendBinaryName(opts.platform, opts.isPackaged ? opts.channel : "production")
    const p = pathForPlatform(opts.platform)
    if (!opts.isPackaged) {
        const cwd = p.resolve(opts.moduleDir, "../..")
        return {
            binaryPath: p.resolve(opts.moduleDir, "../dist-backend", bin),
            envFilePath: p.join(cwd, ".env.stag"),
            cwd,
        }
    }
    const appDir = opts.portableDir || p.dirname(opts.execPath)
    return {
        binaryPath: p.join(appDir, bin),
        envFilePath: p.join(appDir, ".env.prod"),
        cwd: appDir,
    }
}

// Uses the host's path rules unless a different target platform is requested, so Windows
// layouts resolve correctly when computed (e.g. in tests) on Linux/macOS and vice versa.
function pathForPlatform(platform?: NodeJS.Platform): path.PlatformPath {
    if (!platform || platform === process.platform) return path
    return platform === "win32" ? path.win32 : path.posix
}

function isValidPort(value: unknown): value is number {
    return typeof value === "number" && Number.isInteger(value) && value >= 1 && value <= 65535
}

export function parseReadyLine(line: string): ReadyPorts | null {
    const trimmed = line.trim()
    if (!trimmed.startsWith("READY ")) return null
    try {
        const parsed = JSON.parse(trimmed.slice("READY ".length)) as {grpcPort?: unknown}
        if (isValidPort(parsed.grpcPort)) {
            return {grpcPort: parsed.grpcPort}
        }
        return null
    } catch {
        return null
    }
}

function forceKillTree(pid: number): Promise<void> {
    return new Promise((resolve) => {
        if (process.platform === "win32") {
            execFile("taskkill", ["/PID", String(pid), "/T", "/F"], () => resolve())
            return
        }
        try {
            process.kill(pid, "SIGKILL")
        } catch {
            // Process already exited.
        }
        resolve()
    })
}

function spawnAndWaitReady(
    opts: StartBackendOptions,
    grpcListenAddr: string,
    token: string,
): Promise<{child: ChildProcessWithoutNullStreams; grpcPort: number}> {
    const timeoutMs = opts.handshakeTimeoutMs ?? 10_000
    const args = [
        "--env", opts.envFilePath,
        "--grpc-listen", grpcListenAddr,
        "--handshake-stdout",
        "--exit-on-stdin-eof",
    ]
    const child = spawn(opts.binaryPath, args, {
        cwd: opts.cwd,
        stdio: ["pipe", "pipe", "pipe"],
        windowsHide: true,
        env: {
            ...process.env,
            APITESTER_LAUNCH_TOKEN: token,
        },
    })

    let stderrTail = ""
    child.stderr.on("data", (chunk: Buffer) => {
        const text = chunk.toString("utf8")
        stderrTail = (stderrTail + text).slice(-STDERR_TAIL_LIMIT)
        if (opts.onLog) opts.onLog(text)
        else process.stderr.write(text)
    })

    return new Promise((resolve, reject) => {
        let settled = false
        let stdoutBuf = ""

        const finishErr = (err: Error) => {
            if (settled) return
            settled = true
            clearTimeout(timer)
            reject(err)
        }

        const timer = setTimeout(() => {
            child.kill()
            finishErr(new Error(`Backend handshake timed out after ${timeoutMs}ms\n${stderrTail}`.trim()))
        }, timeoutMs)

        child.once("error", (err) => {
            finishErr(new Error(`Failed to spawn backend (${opts.binaryPath}): ${err.message}`))
        })

        child.once("exit", (code, signal) => {
            finishErr(new Error(`Backend exited before READY (code=${code}, signal=${signal})\n${stderrTail}`.trim()))
        })

        child.stdout.on("data", (chunk: Buffer) => {
            if (settled) return
            stdoutBuf += chunk.toString("utf8")
            let nl = stdoutBuf.indexOf("\n")
            while (nl !== -1) {
                const line = stdoutBuf.slice(0, nl)
                stdoutBuf = stdoutBuf.slice(nl + 1)
                const ready = parseReadyLine(line)
                if (ready) {
                    settled = true
                    clearTimeout(timer)
                    resolve({child, grpcPort: ready.grpcPort})
                    return
                }
                nl = stdoutBuf.indexOf("\n")
            }
        })
    })
}

export async function startBackend(opts: StartBackendOptions): Promise<BackendHandle> {
    const externalGrpc = opts.externalGrpcAddr?.trim()
    if (externalGrpc) {
        return {
            grpcTarget: externalGrpc,
            token: opts.externalToken?.trim() ?? "",
            async stop() {},
        }
    }

    const token = opts.token ?? randomBytes(32).toString("hex")
    const initialGrpcListen = opts.grpcListenAddr ?? "127.0.0.1:0"
    let current = await spawnAndWaitReady(opts, initialGrpcListen, token)
    const lockedGrpcPort = current.grpcPort
    const stableUptimeMs = opts.stableUptimeMs ?? STABLE_UPTIME_MS
    const grpcTarget = `127.0.0.1:${lockedGrpcPort}`

    let stopping = false
    let stopPromise: Promise<void> | null = null
    let failedRestarts = 0
    let stableTimer: NodeJS.Timeout | null = null
    let pendingSleepCancel: (() => void) | null = null

    const sleepCancelable = (ms: number): Promise<boolean> =>
        new Promise((resolve) => {
            const t = setTimeout(() => {
                pendingSleepCancel = null
                resolve(true)
            }, ms)
            pendingSleepCancel = () => {
                clearTimeout(t)
                pendingSleepCancel = null
                resolve(false)
            }
        })

    const attachExitMonitor = (child: ChildProcessWithoutNullStreams, isRestart: boolean) => {
        let reachedStableUptime = false
        if (stableTimer) clearTimeout(stableTimer)
        stableTimer = setTimeout(() => {
            reachedStableUptime = true
            failedRestarts = 0
        }, stableUptimeMs)
        stableTimer.unref()

        child.once("exit", async (code, signal) => {
            if (stableTimer) {
                clearTimeout(stableTimer)
                stableTimer = null
            }
            if (stopping) return
            // A restarted child that reached READY but died before stable uptime is a failed
            // restart too; otherwise a crash-after-READY loop would restart forever.
            if (isRestart && !reachedStableUptime) {
                failedRestarts++
            }

            while (!stopping && failedRestarts < MAX_RESTART_ATTEMPTS) {
                const delay = BACKOFF_MS[failedRestarts] ?? BACKOFF_MS[BACKOFF_MS.length - 1]
                const okToContinue = await sleepCancelable(delay)
                if (!okToContinue || stopping) return

                try {
                    const next = await spawnAndWaitReady(opts, `127.0.0.1:${lockedGrpcPort}`, token)
                    current = next
                    attachExitMonitor(next.child, true)
                    return
                } catch (err) {
                    failedRestarts++
                    if (failedRestarts >= MAX_RESTART_ATTEMPTS) {
                        const msg = err instanceof Error ? err.message : String(err)
                        opts.onFatalError?.(new Error(`Backend exited (code=${code}, signal=${signal}) and failed ${MAX_RESTART_ATTEMPTS} restart attempts: ${msg}`))
                        return
                    }
                }
            }

            if (!stopping) {
                opts.onFatalError?.(new Error(`Backend exited unexpectedly (code=${code}, signal=${signal}) after ${MAX_RESTART_ATTEMPTS} restart attempts`))
            }
        })
    }

    attachExitMonitor(current.child, false)

    const stop = (): Promise<void> => {
        if (stopPromise) return stopPromise
        stopping = true
        if (stableTimer) {
            clearTimeout(stableTimer)
            stableTimer = null
        }
        pendingSleepCancel?.()

        stopPromise = new Promise<void>((resolve) => {
            const child = current.child
            if (child.exitCode !== null || child.signalCode !== null) {
                resolve()
                return
            }

            const forceTimer = setTimeout(async () => {
                if (child.pid) await forceKillTree(child.pid)
                resolve()
            }, 3000)

            child.once("exit", () => {
                clearTimeout(forceTimer)
                resolve()
            })

            try {
                child.stdin.end()
            } catch {
                // Ignore broken pipe if child already closed stdin.
            }
        })
        return stopPromise
    }

    return {grpcTarget, token, stop}
}

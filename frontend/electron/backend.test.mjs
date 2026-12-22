import assert from "node:assert/strict"
import {execFileSync} from "node:child_process"
import {chmodSync, mkdtempSync, readFileSync, rmSync, writeFileSync} from "node:fs"
import {tmpdir} from "node:os"
import path from "node:path"
import {test} from "node:test"
import {fileURLToPath} from "node:url"
import {
    backendBinaryName,
    parseReadyLine,
    resolveBackendPaths,
    startBackend,
} from "../dist-electron/backend.js"
import {createGrpcRpcClient} from "../dist-electron/rpcClient.js"

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const repoRoot = path.resolve(__dirname, "../..")

test("parseReadyLine parses valid gRPC READY payloads and rejects invalid lines", () => {
    assert.deepEqual(parseReadyLine('READY {"grpcPort":51235}'), {grpcPort: 51235})
    assert.deepEqual(parseReadyLine('  READY {"grpcPort":1}\r\n'), {grpcPort: 1})
    assert.equal(parseReadyLine("Listening on :8999"), null)
    assert.equal(parseReadyLine("READY {bad-json}"), null)
    assert.equal(parseReadyLine("READY {}"), null)
    assert.equal(parseReadyLine('READY {"port":51234}'), null)
    assert.equal(parseReadyLine('READY {"grpcPort":0}'), null)
    assert.equal(parseReadyLine('READY {"grpcPort":65536}'), null)
    assert.equal(parseReadyLine('READY {"grpcPort":"8999"}'), null)
})

test("resolveBackendPaths handles dev and packaged layouts cross-platform", () => {
    const dev = resolveBackendPaths({
        isPackaged: false,
        moduleDir: path.join(repoRoot, "frontend", "dist-electron"),
        execPath: "/ignored",
        platform: "darwin",
    })
    assert.equal(path.basename(dev.binaryPath), "apitester-backend")
    assert.equal(path.basename(dev.envFilePath), ".env.stag")

    const winPkg = resolveBackendPaths({
        isPackaged: true,
        moduleDir: "C:\\app\\resources\\app\\dist-electron",
        execPath: "C:\\Program Files\\Apitester\\apitester.exe",
        platform: "win32",
    })
    assert.equal(winPkg.binaryPath, path.win32.join("C:\\Program Files\\Apitester", backendBinaryName("win32")))
    assert.equal(winPkg.envFilePath, path.win32.join("C:\\Program Files\\Apitester", ".env.prod"))
    assert.equal(winPkg.cwd, "C:\\Program Files\\Apitester")

    const macPkg = resolveBackendPaths({
        isPackaged: true,
        moduleDir: "/Applications/Apitester.app/Contents/Resources/app/dist-electron",
        execPath: "/Applications/Apitester.app/Contents/MacOS/Apitester",
        platform: "darwin",
    })
    assert.equal(macPkg.binaryPath, "/Applications/Apitester.app/Contents/MacOS/apitester-backend")
    assert.equal(macPkg.envFilePath, "/Applications/Apitester.app/Contents/MacOS/.env.prod")
})

test("startBackend stops restarting a backend that crashes right after READY and reports a fatal error", {
    timeout: 30000,
    skip: process.platform === "win32" ? "fake backend relies on a POSIX shebang script" : false,
}, async () => {
    const tempDir = mkdtempSync(path.join(tmpdir(), "apitester-crashloop-test-"))
    const countFile = path.join(tempDir, "spawns.log")
    const fakeBin = path.join(tempDir, "fake-backend.sh")
    // Emits a valid READY line, then exits non-zero: the crash-after-READY loop from the Sync() bug.
    writeFileSync(fakeBin, `#!/bin/sh\necho spawn >> "${countFile}"\necho 'READY {"grpcPort":45999}'\nexit 1\n`)
    chmodSync(fakeBin, 0o755)

    try {
        let fatal = null
        const fatalPromise = new Promise((resolve) => {
            const handlePromise = startBackend({
                binaryPath: fakeBin,
                envFilePath: path.join(tempDir, ".env.missing"),
                cwd: tempDir,
                onLog: () => {},
                onFatalError: (err) => {
                    fatal = err
                    resolve(err)
                },
            })
            handlePromise.catch((err) => resolve(err))
        })

        await fatalPromise
        assert.ok(fatal instanceof Error, "expected onFatalError to be called")
        assert.match(fatal.message, /after 3 restart attempts/)

        // Give any (incorrect) further restart a chance to show up before counting.
        await new Promise((resolve) => setTimeout(resolve, 2500))
        const spawns = readFileSync(countFile, "utf8").trim().split("\n").length
        assert.equal(spawns, 4, "initial spawn + 3 restarts, then stop")
    } finally {
        rmSync(tempDir, {recursive: true, force: true})
    }
})

test("startBackend spawns cmd/api over gRPC, enforces token auth, streams, and cleans up on stop", {timeout: 30000}, async () => {
    const tempDir = mkdtempSync(path.join(tmpdir(), "apitester-backend-test-"))
    const binPath = path.join(tempDir, backendBinaryName())
    const origDbPath = process.env.BOLT_DB_PATH
    const origLogPath = process.env.LOG_PATH

    try {
        execFileSync("go", ["build", "-o", binPath, "./cmd/api"], {cwd: repoRoot, stdio: "pipe"})
        process.env.BOLT_DB_PATH = path.join(tempDir, "collection.db")
        process.env.LOG_PATH = ""

        const handle = await startBackend({
            binaryPath: binPath,
            envFilePath: path.join(tempDir, ".env.missing"),
            cwd: tempDir,
            onLog: () => {},
        })

        const unauthRpc = createGrpcRpcClient({target: handle.grpcTarget, token: "wrong"})
        const authedRpc = createGrpcRpcClient({target: handle.grpcTarget, token: handle.token})
        try {
            assert.match(handle.grpcTarget, /^127\.0\.0\.1:\d+$/)
            assert.ok(handle.token.length >= 32)

            const unauthRes = await unauthRpc.invoke("ProjectService", "listProjects", {})
            assert.equal(unauthRes.ok, false)
            if (!unauthRes.ok) {
                assert.equal(unauthRes.error.code, 16) // UNAUTHENTICATED
            }

            const authedRes = await authedRpc.invoke("ProjectService", "listProjects", {})
            assert.equal(authedRes.ok, true)
            assert.ok(Array.isArray(authedRes.data.projects))

            // Verify in-flight call cancellation propagates cleanly
            const cancelPromise = authedRpc.invoke("ProjectService", "listProjects", {}, "cancel-call-1")
            authedRpc.cancel("cancel-call-1")
            const canceledRes = await cancelPromise
            assert.ok(canceledRes.ok || canceledRes.error.code === 1)

            // Open and cancel WatchCollectionRefresh stream cleanly
            await new Promise((resolve, reject) => {
                let cancelStream
                const timer = setTimeout(() => {
                    cancelStream?.()
                    resolve()
                }, 100)
                cancelStream = authedRpc.openStream("CollectionService", "watchCollectionRefresh", {}, {
                    onData: () => {},
                    onError: (err) => {
                        clearTimeout(timer)
                        if (err.code === 1) resolve()
                        else reject(new Error(`unexpected stream error: ${err.message}`))
                    },
                    onEnd: () => {
                        clearTimeout(timer)
                        resolve()
                    },
                })
            })
        } finally {
            unauthRpc.close()
            authedRpc.close()
            await handle.stop()
        }

        const postStopRpc = createGrpcRpcClient({target: handle.grpcTarget, token: handle.token})
        try {
            const afterStop = await postStopRpc.invoke("ProjectService", "listProjects", {})
            assert.equal(afterStop.ok, false)
        } finally {
            postStopRpc.close()
        }
    } finally {
        if (origDbPath === undefined) delete process.env.BOLT_DB_PATH
        else process.env.BOLT_DB_PATH = origDbPath
        if (origLogPath === undefined) delete process.env.LOG_PATH
        else process.env.LOG_PATH = origLogPath
        rmSync(tempDir, {recursive: true, force: true})
    }
})

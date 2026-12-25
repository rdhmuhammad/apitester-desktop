import http from "node:http"
import {mkdirSync, mkdtempSync, rmSync, writeFileSync} from "node:fs"
import {tmpdir} from "node:os"
import path from "node:path"
import {fileURLToPath} from "node:url"
import {expect, _electron as electron, type ElectronApplication, type Page} from "@playwright/test"

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const frontendDir = path.resolve(__dirname, "../..")

export interface LaunchAppOptions {
    baseUrl?: string
    bearerToken?: string
    seedCollection?: boolean
    /** Extra top-level items (Postman v2.1 shape) appended to the seed collection. */
    extraItems?: Record<string, unknown>[]
}

export interface LaunchedApp {
    electronApp: ElectronApplication
    window: Page
    tempDir: string
    projectDir: string
    securityWarnings: string[]
    close: () => Promise<void>
}

export interface RecordedHttpRequest {
    method: string
    url: string
    headers: http.IncomingHttpHeaders
    body: string
}

export interface LocalHttpServer {
    baseUrl: string
    requests: RecordedHttpRequest[]
    /** The underlying server, for tests that also handle WebSocket upgrades. */
    server: http.Server
    close: () => Promise<void>
}

function buildSeedCollectionJson(options: LaunchAppOptions): Record<string, unknown> {
    const baseUrl = options.baseUrl ?? "http://127.0.0.1:8999"
    return {
        info: {
            _postman_id: "e2e-collection-1",
            name: "E2E Collection",
            description: "Isolated Playwright E2E test collection",
            schema: "https://schema.getpostman.com/json/collection/v2.1.0/collection.json",
        },
        ...(options.bearerToken
            ? {
                  auth: {
                      type: "bearer",
                      bearer: [{id: "col-bearer-token", key: "token", value: options.bearerToken, type: "string"}],
                  },
              }
            : {}),
        variable: [
            {
                id: "var-base-url",
                key: "base_url",
                category: "BASE_URL",
                value: baseUrl,
                type: "string",
                isSelected: true,
            },
            {
                id: "var-user-id",
                key: "userId",
                category: "",
                value: "testing",
                type: "string",
                isSelected: false,
            },
        ],
        item: [
            {
                id: "fold-sample",
                funIden: "fold-sample",
                name: "Sample Folder",
                item: [
                    {
                        id: "req-get-users",
                        funIden: "req-get-users",
                        name: "Get Users",
                        request: {
                            funIden: "req-get-users",
                            method: "GET",
                            header: [],
                            url: {
                                raw: "/users",
                                host: [],
                                path: ["users"],
                            },
                        },
                        response: [],
                    },
                    {
                        id: "req-create-user",
                        funIden: "req-create-user",
                        name: "Create User",
                        request: {
                            funIden: "req-create-user",
                            method: "POST",
                            header: [],
                            url: {
                                raw: "/users",
                                host: [],
                                path: ["users"],
                            },
                        },
                        response: [],
                    },
                ],
            },
            ...(options.extraItems ?? []),
        ],
        event: [],
    }
}

export async function startLocalHttpServer(
    onRequest?: (req: RecordedHttpRequest, res: http.ServerResponse) => void,
): Promise<LocalHttpServer> {
    const requests: RecordedHttpRequest[] = []
    const server = http.createServer((req, res) => {
        const chunks: Buffer[] = []
        req.on("data", (chunk: Buffer) => chunks.push(chunk))
        req.on("end", () => {
            const entry: RecordedHttpRequest = {
                method: req.method ?? "GET",
                url: req.url ?? "/",
                headers: req.headers,
                body: Buffer.concat(chunks).toString("utf8"),
            }
            requests.push(entry)
            if (onRequest) {
                onRequest(entry, res)
                return
            }
            res.writeHead(200, {"Content-Type": "application/json"})
            res.end(JSON.stringify({success: true, url: entry.url, method: entry.method}))
        })
    })

    await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve))
    const addr = server.address()
    if (!addr || typeof addr === "string") {
        server.close()
        throw new Error("Failed to bind local test HTTP server")
    }

    return {
        baseUrl: `http://127.0.0.1:${addr.port}`,
        requests,
        server,
        close: () => new Promise<void>((resolve, reject) => server.close((err) => (err ? reject(err) : resolve()))),
    }
}

export async function launchApp(options: LaunchAppOptions = {}): Promise<LaunchedApp> {
    const tempDir = mkdtempSync(path.join(tmpdir(), "apitester-e2e-"))
    const userDataDir = path.join(tempDir, "user-data")
    const projectDir = path.join(tempDir, "project")
    const dbPath = path.join(tempDir, "collection.db")
    mkdirSync(userDataDir, {recursive: true})
    mkdirSync(projectDir, {recursive: true})
    writeFileSync(
        path.join(projectDir, "e2e.postman_collection.json"),
        JSON.stringify(buildSeedCollectionJson(options), null, 2),
        "utf8",
    )

    const electronApp = await electron.launch({
        args: ["dist-electron/main.js"],
        cwd: frontendDir,
        env: {
            ...process.env,
            APITESTER_UI_MODE: "dist",
            APITESTER_USER_DATA_DIR: userDataDir,
            BOLT_DB_PATH: dbPath,
        },
    })

    const window = await electronApp.firstWindow()
    const securityWarnings: string[] = []
    window.on("console", (msg) => {
        const text = msg.text()
        if (/Disabled webSecurity/i.test(text)) {
            securityWarnings.push(text)
        }
        console.log("PAGE LOG:", text)
    })

    await window.waitForLoadState("domcontentloaded")
    await electronApp.evaluate(async ({BrowserWindow}) => {
        const mainWindow = BrowserWindow.getAllWindows()[0]
        if (mainWindow) {
            mainWindow.maximize()
        }
    })

    await expect
        .poll(
            async () =>
                window.evaluate(async () => {
                    try {
                        return (await window.electronAPI?.rpc?.getState()) ?? "missing"
                    } catch {
                        return "error"
                    }
                }),
            {timeout: 15000},
        )
        .toBe("connected")

    if (options.seedCollection !== false) {
        await window.evaluate(async (dir) => {
            const rpc = window.electronAPI.rpc
            const openRes = await rpc.invoke("ProjectService", "openProject", {name: "E2E Project", path: dir})
            if (!openRes.ok) throw new Error(openRes.error.message)
            const listRes = await rpc.invoke<{collections?: Array<{id: string}>}>(
                "CollectionService",
                "listCollections",
                {rescan: true},
            )
            if (!listRes.ok) throw new Error(listRes.error.message)
            const firstCol = listRes.data.collections?.[0]
            if (!firstCol) throw new Error("Seeded collection was not discovered during openProject rescan")
            const selRes = await rpc.invoke("CollectionService", "selectCollection", {id: firstCol.id})
            if (!selRes.ok) throw new Error(selRes.error.message)
        }, projectDir)

        await window.reload()
        await window.waitForLoadState("domcontentloaded")
    }

    await expect(window.locator('button[title="Collection manager"]')).toBeVisible({timeout: 15000})

    const close = async () => {
        try {
            await electronApp.close()
        } finally {
            rmSync(tempDir, {recursive: true, force: true})
        }
    }

    return {electronApp, window, tempDir, projectDir, securityWarnings, close}
}

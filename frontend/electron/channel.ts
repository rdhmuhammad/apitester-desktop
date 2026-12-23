import {readFileSync} from "node:fs"
import path from "node:path"

/**
 * Release channel of this build. Production and staging are fully separate apps on one machine:
 * different product name, user-data folder (and so single-instance lock), backend executable,
 * installer asset, and update feed. The channel is baked into the packaged app's package.json
 * (`apitesterChannel`, set by electron-builder `extraMetadata`) and can be overridden with
 * `APITESTER_CHANNEL` for development and tests.
 */
export type ReleaseChannel = "production" | "staging"

export interface ChannelConfig {
    channel: ReleaseChannel
    /** Display name; also the Electron app name and the user-data folder name. */
    productName: string
    /** Backend executable name without extension. Distinct so installers never kill the other app's backend. */
    backendBinaryBase: string
    /** Installer asset name prefix on GitHub releases, followed by `<version>.exe`. */
    installerAssetPrefix: string
    /** Tag format of releases this channel updates from. */
    releaseTagPattern: RegExp
}

const CHANNELS: Record<ReleaseChannel, ChannelConfig> = {
    production: {
        channel: "production",
        productName: "Apitester",
        backendBinaryBase: "apitester-backend",
        installerAssetPrefix: "Apitester-Setup-v",
        releaseTagPattern: /^v\d+\.\d+\.\d+$/,
    },
    staging: {
        channel: "staging",
        productName: "Apitester Staging",
        backendBinaryBase: "apitester-staging-backend",
        installerAssetPrefix: "Apitester-Staging-Setup-v",
        releaseTagPattern: /^v\d+\.\d+\.\d+-staging\.\d+$/,
    },
}

export function channelConfig(channel: ReleaseChannel = "production"): ChannelConfig {
    return CHANNELS[channel]
}

export function parseChannel(value: unknown): ReleaseChannel | null {
    return value === "production" || value === "staging" ? value : null
}

/** Resolves the channel from `APITESTER_CHANNEL`, else the app's package.json, else production. */
export function resolveChannel(opts: {env?: NodeJS.ProcessEnv; appPath?: string} = {}): ReleaseChannel {
    const fromEnv = parseChannel(opts.env?.APITESTER_CHANNEL?.trim())
    if (fromEnv) return fromEnv
    if (opts.appPath) {
        try {
            const pkg = JSON.parse(readFileSync(path.join(opts.appPath, "package.json"), "utf8")) as {apitesterChannel?: unknown}
            const fromPkg = parseChannel(pkg.apitesterChannel)
            if (fromPkg) return fromPkg
        } catch {
            // A missing or unreadable package.json means a plain production build.
        }
    }
    return "production"
}

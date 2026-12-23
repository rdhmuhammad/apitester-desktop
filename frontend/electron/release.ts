import {channelConfig, type ReleaseChannel} from "./channel.js"

export type Asset = {name: string; size: number; digest: string; browser_download_url: string}
export type Release = {tag_name: string; assets: Asset[]; prerelease?: boolean; draft?: boolean}

// X.Y.Z, optionally followed by a staging build number (X.Y.Z-staging.N).
const versionPattern = /^v?(\d+)\.(\d+)\.(\d+)(?:-staging\.(\d+))?$/

function parseVersion(value: string): number[] {
    const match = value.match(versionPattern)
    if (!match) throw new Error("Invalid release version")
    const parts = [match[1], match[2], match[3]].map(Number)
    // A plain release ranks above every staging build of the same X.Y.Z (semver prerelease order).
    parts.push(match[4] === undefined ? Number.MAX_SAFE_INTEGER : Number(match[4]))
    if (!parts.every(Number.isSafeInteger)) throw new Error("Invalid release version")
    return parts
}

export function compareVersions(a: string, b: string): number {
    const left = parseVersion(a)
    const right = parseVersion(b)
    for (let i = 0; i < left.length; i++) {
        const difference = left[i] - right[i]
        if (difference) return difference
    }
    return 0
}

/**
 * Returns the verified installer of `release` when it belongs to `channel` and is newer than the
 * installed version. Throws when the release looks like the channel's but its metadata is invalid.
 */
export function findInstaller(
    release: Release,
    installedVersion: string,
    channel: ReleaseChannel = "production",
): {version: string; asset: Asset} | null {
    const config = channelConfig(channel)
    if (!config.releaseTagPattern.test(release.tag_name)) throw new Error("Invalid release version")
    const version = release.tag_name.replace(/^v/, "")
    if (compareVersions(version, installedVersion) <= 0) return null
    const asset = release.assets?.find(item => item.name === `${config.installerAssetPrefix}${version}.exe`)
    const expectedUrl = `https://github.com/rdhmuhammad/apitester-desktop/releases/download/${release.tag_name}/${asset?.name}`
    if (!asset || !Number.isSafeInteger(asset.size) || asset.size <= 0 ||
        !/^sha256:[a-f0-9]{64}$/i.test(asset.digest) || asset.browser_download_url !== expectedUrl) {
        throw new Error("Release installer metadata is invalid")
    }
    return {version, asset}
}

/**
 * Picks the newest published staging prerelease from a releases list. Production never calls this:
 * it reads `releases/latest`, which GitHub never resolves to a prerelease.
 */
export function pickLatestStagingRelease(releases: Release[]): Release | null {
    const pattern = channelConfig("staging").releaseTagPattern
    let best: Release | null = null
    for (const release of releases) {
        if (release.draft || !release.prerelease || !pattern.test(release.tag_name)) continue
        if (!best || compareVersions(release.tag_name, best.tag_name) > 0) best = release
    }
    return best
}

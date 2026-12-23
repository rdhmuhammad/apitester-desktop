import assert from "node:assert/strict"
import {mkdtempSync, rmSync, writeFileSync} from "node:fs"
import {tmpdir} from "node:os"
import path from "node:path"
import {test} from "node:test"
import {backendBinaryName} from "../dist-electron/backend.js"
import {channelConfig, resolveChannel} from "../dist-electron/channel.js"
import {compareVersions, findInstaller, pickLatestStagingRelease} from "../dist-electron/release.js"

const asset = {
    name: "Apitester-Setup-v0.3.0.exe",
    size: 120,
    digest: `sha256:${"a".repeat(64)}`,
    browser_download_url: "https://github.com/rdhmuhammad/apitester-desktop/releases/download/v0.3.0/Apitester-Setup-v0.3.0.exe",
}

test("only a newer stable release exposes the matching verified installer", () => {
    assert.ok(compareVersions("0.3.0", "0.2.9") > 0)
    assert.ok(compareVersions("0.2.9", "0.3.0") < 0)
    assert.equal(findInstaller({tag_name: "v0.3.0", assets: [asset]}, "0.3.0"), null)
    assert.deepEqual(findInstaller({tag_name: "v0.3.0", assets: [asset]}, "0.2.0"), {version: "0.3.0", asset})
    assert.throws(() => findInstaller({tag_name: "v0.3.0", assets: [{...asset, digest: ""}]}, "0.2.0"))
    assert.throws(() => findInstaller({tag_name: "v0.3.0", assets: [{...asset, browser_download_url: "https://evil.example/setup.exe"}]}, "0.2.0"))
    assert.throws(() => findInstaller({tag_name: "v0.3.0-beta", assets: [asset]}, "0.2.0"))
    assert.throws(() => findInstaller({tag_name: "0.3.0", assets: [asset]}, "0.2.0"))
})

const stagingAsset = (version) => ({
    name: `Apitester-Staging-Setup-v${version}.exe`,
    size: 120,
    digest: `sha256:${"b".repeat(64)}`,
    browser_download_url: `https://github.com/rdhmuhammad/apitester-desktop/releases/download/v${version}/Apitester-Staging-Setup-v${version}.exe`,
})

test("staging versions order by build number and below the plain release", () => {
    assert.ok(compareVersions("0.6.0-staging.2", "0.6.0-staging.1") > 0)
    assert.ok(compareVersions("0.6.0-staging.10", "0.6.0-staging.9") > 0)
    assert.ok(compareVersions("0.6.0", "0.6.0-staging.99") > 0)
    assert.ok(compareVersions("0.6.0-staging.1", "0.5.0") > 0)
    assert.equal(compareVersions("v0.6.0-staging.3", "0.6.0-staging.3"), 0)
    assert.throws(() => compareVersions("0.6.0-beta.1", "0.5.0"))
})

test("channels never accept each other's releases", () => {
    const staging = {tag_name: "v0.6.0-staging.2", prerelease: true, assets: [stagingAsset("0.6.0-staging.2")]}
    // Production rejects staging tags outright, so a staging prerelease can never update production.
    assert.throws(() => findInstaller(staging, "0.5.0", "production"))
    // Staging rejects plain production tags.
    assert.throws(() => findInstaller({tag_name: "v0.3.0", assets: [asset]}, "0.2.0", "staging"))
    // Staging picks the staging installer, not a production-named asset.
    assert.deepEqual(findInstaller(staging, "0.6.0-staging.1", "staging"), {version: "0.6.0-staging.2", asset: staging.assets[0]})
    assert.equal(findInstaller(staging, "0.6.0-staging.2", "staging"), null)
    assert.throws(() => findInstaller({...staging, assets: [{...asset, name: "Apitester-Setup-v0.6.0-staging.2.exe"}]}, "0.6.0-staging.1", "staging"))
})

test("pickLatestStagingRelease ignores drafts, stable releases and foreign tags", () => {
    const rel = (tag, extra = {}) => ({tag_name: tag, prerelease: true, draft: false, assets: [], ...extra})
    const picked = pickLatestStagingRelease([
        rel("v0.6.0-staging.2"),
        rel("v0.6.0-staging.10"),
        rel("v0.6.0-staging.11", {draft: true}),
        rel("v0.7.0", {prerelease: false}),
        rel("v0.7.0-beta.1"),
        rel("v0.6.0-staging.3", {prerelease: false}),
    ])
    assert.equal(picked?.tag_name, "v0.6.0-staging.10")
    assert.equal(pickLatestStagingRelease([rel("v0.7.0", {prerelease: false})]), null)
})

test("channel resolution: env override, packaged package.json, production default", () => {
    const dir = mkdtempSync(path.join(tmpdir(), "apitester-channel-"))
    try {
        assert.equal(resolveChannel({env: {}, appPath: dir}), "production")
        writeFileSync(path.join(dir, "package.json"), JSON.stringify({name: "apitester", apitesterChannel: "staging"}))
        assert.equal(resolveChannel({env: {}, appPath: dir}), "staging")
        assert.equal(resolveChannel({env: {APITESTER_CHANNEL: "production"}, appPath: dir}), "production")
        assert.equal(resolveChannel({env: {APITESTER_CHANNEL: "bogus"}, appPath: dir}), "staging")
        writeFileSync(path.join(dir, "package.json"), "{not json")
        assert.equal(resolveChannel({env: {}, appPath: dir}), "production")
    } finally {
        rmSync(dir, {recursive: true, force: true})
    }
    assert.equal(channelConfig("staging").productName, "Apitester Staging")
    assert.equal(channelConfig("production").productName, "Apitester")
    assert.equal(backendBinaryName("win32", "staging"), "apitester-staging-backend.exe")
    assert.equal(backendBinaryName("win32", "production"), "apitester-backend.exe")
    assert.equal(backendBinaryName("darwin"), "apitester-backend")
})

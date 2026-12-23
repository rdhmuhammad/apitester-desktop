# Staging Release Channel ("Apitester Staging")

**Summary**: A staging build ships as a separate Windows app, **Apitester Staging**, that installs, runs, updates and uninstalls side by side with production **Apitester** without touching it. One build-time channel switch changes every identity value.
**Sources**: `frontend/electron/channel.ts`, `frontend/electron/main.ts`, `frontend/electron/backend.ts`, `frontend/electron/release.ts`, `frontend/electron/updater.ts`, `frontend/electron/afterPack.cjs`, `frontend/electron-builder.staging.cjs`, `frontend/package.json`, `frontend/src/layout/components/header/TitleBar.tsx`, `deployment/desktop/setup.iss`, `.github/workflows/release.yml`, `RELEASE_NOTES_STAGING.md`
**Last updated**: 2026-12-23

---

## Decision

Pre-release builds need testing on real laptops that already have production installed. A staging build that shared production's install folder, data or process names would upgrade over production, kill its backend, or share its database. Staging is therefore a separate app with its own identity everywhere. The channel is decided at build time and is never inferred from the version alone.

## What differs per channel

| Item | Production | Staging |
|---|---|---|
| Product / window / Electron app name | `Apitester` | `Apitester Staging` |
| electron-builder `appId` | `com.apitester.app` | `com.apitester.app.staging` |
| Electron `userData` (holds the single-instance lock) | `%APPDATA%\Apitester` | `%APPDATA%\Apitester Staging` |
| Inno `AppId` (uninstall entry) | `{A1B2C3D4-…-EF1234567890}` | `{0EDACA60-AC5B-4C01-AAE5-284DA9027727}` |
| Install folder | `C:\Program Files\Apitester` | `C:\Program Files\Apitester Staging` |
| Data folder (`.env.prod` paths) | `C:\ProgramData\Apitester` | `C:\ProgramData\Apitester Staging` |
| UI executable | `apitester.exe` | `apitester-staging.exe` |
| Backend executable (`taskkill` target) | `apitester-backend.exe` | `apitester-staging-backend.exe` |
| Installer asset | `Apitester-Setup-vX.Y.Z.exe` | `Apitester-Staging-Setup-vX.Y.Z-staging.N.exe` |
| Tag / version | `vX.Y.Z` | `vX.Y.Z-staging.N` |
| GitHub release | normal, becomes "latest" | prerelease, never "latest" |
| Legacy `Apitester-backend` service cleanup | yes (v0.2.x–v0.5.0 upgrades) | compiled out |

## How the channel flows

1. **Build**: `pnpm build:electron:dist:staging` runs electron-builder with `electron-builder.staging.cjs`. That config takes `package.json`'s `build` section and overrides `appId`, `productName`, the output folder (`release-staging/`), and `extraMetadata` (`productName`, `apitesterChannel: "staging"`). The packaged `package.json` therefore carries the channel.
2. **Runtime**: `resolveChannel()` in `electron/channel.ts` reads `APITESTER_CHANNEL` (dev and tests), then the packaged `package.json`, and defaults to production. For staging, `main.ts` calls `app.setName()` and moves `userData` **before** `requestSingleInstanceLock()`, so the two apps never block each other. `resolveBackendPaths` picks the channel's backend executable name for packaged builds; dev builds always use `dist-backend/apitester-backend`.
3. **Renderer**: the `app-info` IPC (`electronAPI.getAppInfo()`) returns the channel, product name and version. `TitleBar.tsx` shows an amber **Staging** badge and sets `document.title`.
4. **Installer**: `ISCC /DStaging /DMyAppVersion=X.Y.Z-staging.N setup.iss` switches every identity `#define` (see table). The legacy-service helpers are inside `#ifndef Staging`, so a staging install can never stop or delete production's old service.
5. **Workflow**: `release.yml` accepts `vX.Y.Z` or `vX.Y.Z-staging.N` (and must equal `frontend/package.json`). The "Validate version and select channel" step exports the executable names, the electron-builder script, the ISCC flag and the installer name. Staging releases are created with `--prerelease --latest=false` and published with `prerelease=true`, `make_latest=false`. They use `RELEASE_NOTES_STAGING.md` when present.

## Updates stay in their channel

- **Production** reads `releases/latest`. GitHub never resolves that to a prerelease, and `findInstaller(…, "production")` also rejects any tag that isn't plain `vX.Y.Z`. Production installs, including v0.5.0 and older already in the field, never see a staging build.
- **Staging** lists `releases?per_page=30`, and `pickLatestStagingRelease` keeps only published (non-draft) prereleases tagged `vX.Y.Z-staging.N`. `findInstaller(…, "staging")` requires the `Apitester-Staging-Setup-v…` asset with a SHA-256 digest and the expected download URL.
- **Version order** (`compareVersions`): `0.6.0-staging.1 < 0.6.0-staging.2 < 0.6.0-staging.10 < 0.6.0`. A plain release ranks above every staging build of the same X.Y.Z, as in semver.

## Verification (2026-12-23)

- `electron/release.test.mjs`: version order, both directions of channel isolation, staging release selection, and channel resolution.
- Packaged Linux staging app plus the production dev build, launched at the same time under one shared HOME: both connected to their own backend, with separate `userData` (`Apitester Staging` vs the production folder), a Staging badge only in staging, and the title "Apitester Staging".
- Real Inno Setup 7 in Wine (`amake/innosetup`): both installers compile. Installed together, they produced two Program Files folders, two ProgramData folders, two uninstall keys, and separate shortcuts. Uninstalling staging left production's files, data and uninstall entry intact. Uninstall now also removes the code-written `.env.prod` (an `[UninstallDelete]` entry), so the install folder no longer stays behind.
- The workflow's PowerShell, run in `pwsh`: channel selection for staging and production, rejection of `-beta` and mismatched tags, and the exact `gh` calls (prerelease and non-latest for staging only).

## Limits

- The first staging install cannot update itself to production. Users install production separately when it is released.
- Both apps can open the same project folder on disk. Collection files are then shared, but each app keeps its own database and history.
- The `afterPack` resource step uses X.Y.Z for the numeric Windows file version, so `0.6.0-staging.1` shows as `0.6.0.0` in Explorer's numeric field. The product version string keeps the full value.

## Related pages

- [[decisions/github-release-updates]]
- [[decisions/desktop-production-build]]
- [[decisions/electron-managed-backend-process]]
- [[decisions/self-signed-windows-release-signing]]

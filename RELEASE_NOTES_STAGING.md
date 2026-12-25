### Apitester Staging 0.6.0-staging.2

This is a **staging build** for testing the new engine before it reaches production. It installs as a
separate app, **Apitester Staging**, and does not touch an existing **Apitester** install:

- Own install folder (`C:\Program Files\Apitester Staging`), Start menu entry, desktop shortcut and uninstall entry.
- Own data folder (`C:\ProgramData\Apitester Staging`): collections and history are not shared with production.
- Own process names (`apitester-staging.exe`, `apitester-staging-backend.exe`), so installing, updating or
  uninstalling staging never stops or removes the production app, and vice versa.
- Updates only from newer staging prereleases; production installs never see staging builds.
- A **Staging** badge in the title bar tells the two apps apart.

### Changes since 0.6.0-staging.1

- No changes to the app. This build only adds a fix to an internal UI test.

### What's new compared with Apitester 0.5.0

- The backend now talks to the app over gRPC instead of local HTTP/Socket.IO. Electron starts and supervises it
  directly, so the separate Windows service from v0.5.0 and earlier is gone.
- Requests are sent by the Go backend instead of the renderer: custom `Host`, `Cookie` and `User-Agent` headers are
  sent as entered, and gzip, deflate and Brotli responses are decoded.
- Pre-request and test scripts run in a sandboxed WebAssembly (QuickJS) engine with a 5 second and 64 MiB limit per
  script.
- Query parameters are sent in the order shown in the Params table.
- Responses larger than 50 MiB show a notice that only the first 50 MiB is displayed.
- If the backend crashes repeatedly right after starting, the app stops retrying after 3 attempts and shows an error
  instead of restarting forever.

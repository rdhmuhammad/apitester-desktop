### What's Fixed
- Fixed HTTP 500 panic when opening requests whose saved example `response` items omit `originalRequest` (common in generated Postman collections), which caused empty/disabled URL inputs, missing `Content-Type` headers, locked `"Body disabled"` state, and `GET` fallback in the method dropdown
- Fixed dot-file JSON caches (such as `.apitester-cache.json`) being scanned and registered as duplicate collections during project discovery and rescan
- Fixed request configuration tabs (`Headers`, `Params`, `Auth`, `Body`) reading non-reactive cache snapshots and silently masking request fetch errors; added an inline error alert with retry and reactive active-collection updates

### What's Changed
- Refactored backend controller/service bootstrap wiring (`cmd/bootstrap`), shared collection persistence (`shared/base`), and expanded Go test coverage across controllers, sockets, services, and packages

### What's Fixed
- Fixed query parameter double-encoding when sending requests with already percent-encoded values (such as URL-encoded date strings like `%3A` from Postman collections), unified across Electron, browser dev proxy, and `buildRawRequest`
- Fixed query parameter serialization when `endpoint` is empty so `baseURL` path segments are preserved

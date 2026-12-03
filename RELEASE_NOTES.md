### What's New

- Create WebSocket and Socket.IO requests inside collections, with reusable messages and saved Socket.IO event listeners.
- Connect, send messages, and inspect per-tab transcripts in the request editor.
- Configure socket handshake headers and use the same base URL selector and request controls as HTTP requests.

### What's Fixed

- Electron development reads the backend port from `.env.stag`, while installed builds use the selected port from `.env.prod`.

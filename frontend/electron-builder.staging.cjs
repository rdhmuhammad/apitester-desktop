// electron-builder config for the staging channel: the production config from package.json with
// a separate identity, so "Apitester Staging" installs and runs side by side with "Apitester".
// The channel itself is read at runtime from the packaged package.json (electron/channel.ts).
const base = require("./package.json").build

module.exports = {
    ...base,
    appId: "com.apitester.app.staging",
    productName: "Apitester Staging",
    directories: {...base.directories, output: "release-staging"},
    extraMetadata: {
        ...(base.extraMetadata || {}),
        productName: "Apitester Staging",
        apitesterChannel: "staging",
    },
}

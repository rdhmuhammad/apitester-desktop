const path = require("path")
const fs = require("fs")

const { load } = require("resedit/cjs")

exports.default = async function afterPack(context) {
  const ResEdit = await load()

  const appOutDir = context.appOutDir
  const productName = context.packager.appInfo.productName
  const version = context.packager.appInfo.version
  // Windows file versions are numeric: use X.Y.Z from versions like 0.6.0-staging.1.
  const parts = version.split("-")[0].split(".").map(Number)
  if (parts.length !== 3 || parts.some(n => !Number.isInteger(n) || n < 0)) {
    throw new Error(`[afterPack] unsupported version for Windows resources: ${version}`)
  }
  // e.g. "Apitester" -> "apitester", "Apitester Staging" -> "apitester-staging"
  const internalName = productName.toLowerCase().replace(/\s+/g, "-")
  const exePath = path.join(appOutDir, `${productName}.exe`)

  if (!fs.existsSync(exePath)) {
    console.warn(`[afterPack] exe not found: ${exePath}`)
    return
  }

  const exeBuffer = fs.readFileSync(exePath)
  const exe = ResEdit.NtExecutable.from(exeBuffer)
  const res = ResEdit.NtExecutableResource.from(exe)
  const viList = ResEdit.Resource.VersionInfo.fromEntries(res.entries)

  if (!viList.length) {
    console.warn(`[afterPack] no version info found in ${exePath}`)
    return
  }

  const vi = viList[0]
  const langs = vi.getAllLanguagesForStringValues()

  for (const lang of langs) {
    vi.setStringValues(
      { lang, codepage: 1200 },
      {
        FileDescription: "Development tools",
        ProductName: productName,
        CompanyName: "Ridho Muhammad",
        LegalCopyright: "Ridho muhammad 2026",
        InternalName: internalName,
        OriginalFilename: `${internalName}.exe`,
        FileVersion: version,
        ProductVersion: version,
      }
    )
  }

  vi.setFileVersion(parts[0], parts[1], parts[2], 0)
  vi.setProductVersion(parts[0], parts[1], parts[2], 0)
  vi.outputToResourceEntries(res.entries)

  res.outputResource(exe)
  const newBuffer = exe.generate()
  fs.writeFileSync(exePath, Buffer.from(newBuffer))

  console.log(`[afterPack] resedit applied to ${exePath}`)
}

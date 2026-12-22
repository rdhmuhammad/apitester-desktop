import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { existsSync, mkdirSync, readFileSync, statSync, writeFileSync } from "node:fs";
import { homedir } from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

const scriptDir = path.dirname(fileURLToPath(import.meta.url));
const runtimeDir = path.resolve(scriptDir, "..");
const distDir = path.join(scriptDir, "dist");
const bundlePath = path.join(distDir, "index.cjs");
const wasmPath = path.join(runtimeDir, "scripthost.wasm");
const shaPath = path.join(runtimeDir, "scripthost.sha256");

const localBinDir = path.join(homedir(), ".local", "bin");
const extismBin = process.platform === "win32" ? "extism-js.exe" : "extism-js";
const esbuildBin = path.join(
  scriptDir,
  "node_modules",
  ".bin",
  process.platform === "win32" ? "esbuild.cmd" : "esbuild",
);

function resolveExtismExecutable() {
  const localCandidate = path.join(localBinDir, extismBin);
  if (existsSync(localCandidate)) return localCandidate;
  return extismBin;
}

function buildEnv() {
  const sep = process.platform === "win32" ? ";" : ":";
  const currentPath = process.env.PATH || "";
  if (existsSync(localBinDir) && !currentPath.includes(localBinDir)) {
    return { ...process.env, PATH: `${localBinDir}${sep}${currentPath}` };
  }
  return process.env;
}

function computeSourceHash() {
  const hash = createHash("sha256");
  for (const name of ["index.js", "index.d.ts"]) {
    const content = readFileSync(path.join(scriptDir, name), "utf8").replace(/\r\n/g, "\n");
    hash.update(`${name}\n`);
    hash.update(content);
    hash.update("\n");
  }
  return hash.digest("hex");
}

mkdirSync(distDir, { recursive: true });
execFileSync(
  esbuildBin,
  ["index.js", "--bundle", "--format=cjs", "--target=es2020", `--outfile=${bundlePath}`],
  { cwd: scriptDir, stdio: "inherit", shell: process.platform === "win32" },
);

execFileSync(
  resolveExtismExecutable(),
  [bundlePath, "-i", "index.d.ts", "-o", wasmPath],
  { cwd: scriptDir, env: buildEnv(), stdio: "inherit" },
);

const sourceHash = computeSourceHash();
writeFileSync(shaPath, `${sourceHash}\n`, "utf8");
console.log(`Built ${wasmPath} (${statSync(wasmPath).size} bytes), sha256=${sourceHash}`);

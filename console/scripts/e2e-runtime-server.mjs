#!/usr/bin/env node
/** Build (if needed) and start simulith for Playwright — avoids `go run` module fetch on every e2e boot. */
import { execFileSync, spawn } from "node:child_process";
import { mkdirSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const consoleRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const runtimeRoot = path.join(consoleRoot, "..", "runtime");
const stateDir = path.join(consoleRoot, ".e2e-state");
mkdirSync(stateDir, { recursive: true });

const bin = path.join(stateDir, process.platform === "win32" ? "simulith.exe" : "simulith");
const host = process.env.SIMULITH_HOST || "127.0.0.1";
const port = process.env.SIMULITH_PORT || "14566";

console.error("[e2e-runtime] go build →", bin);
execFileSync("go", ["build", "-o", bin, "./cmd/simulith"], {
  cwd: runtimeRoot,
  stdio: "inherit",
  env: process.env,
});

console.error(`[e2e-runtime] simulith start --host ${host} --port ${port}`);
const child = spawn(bin, ["start", "--host", host, "--port", port], {
  cwd: runtimeRoot,
  stdio: "inherit",
  env: process.env,
});

function shutdown(signal) {
  if (!child.killed) child.kill(signal);
}

process.on("SIGINT", () => shutdown("SIGINT"));
process.on("SIGTERM", () => shutdown("SIGTERM"));

child.on("exit", (code, signal) => {
  if (signal) process.exit(1);
  process.exit(code ?? 0);
});

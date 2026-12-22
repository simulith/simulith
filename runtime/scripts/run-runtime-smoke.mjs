#!/usr/bin/env node
/**
 * Run runtime MVP smoke tests from repo root.
 *
 *   node runtime/scripts/run-runtime-smoke.mjs
 *       Go TestSmoke_MVP (no server needed)
 *
 *   node runtime/scripts/run-runtime-smoke.mjs --cli
 *       AWS CLI smoke-cli.sh (server must already be running; you must stop it yourself)
 *
 *   node runtime/scripts/run-runtime-smoke.mjs --cli --managed
 *       seed → start → smoke-cli.sh → stop server (use for validation/review; no leftover process)
 */
import fs from "node:fs";
import { spawn, spawnSync } from "node:child_process";
import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(__dirname, "../..");
const runtimeDir = path.join(repoRoot, "runtime");
const healthURL = "http://127.0.0.1:4566/health";

const args = process.argv.slice(2);
const cliMode = args.includes("--cli");
const managed = args.includes("--managed") || args.includes("--cli-managed");

function toGitBashPath(absPath) {
  const norm = path.resolve(absPath).replace(/\\/g, "/");
  const m = norm.match(/^([A-Za-z]):\/(.*)$/);
  if (m) return `/${m[1].toLowerCase()}/${m[2]}`;
  return norm;
}

function resolveBash() {
  if (process.platform !== "win32") return "bash";
  for (const p of [
    process.env.BASH_PATH,
    "C:\\Program Files\\Git\\bin\\bash.exe",
    "C:\\Program Files (x86)\\Git\\bin\\bash.exe",
  ]) {
    if (p && fs.existsSync(p)) return p;
  }
  return "bash";
}

function run(cmd, cmdArgs, opts = {}) {
  const r = spawnSync(cmd, cmdArgs, {
    cwd: opts.cwd ?? repoRoot,
    stdio: "inherit",
    shell: false,
    windowsHide: true,
    env: { ...process.env, ...opts.env },
  });
  if (r.status !== 0) {
    process.exit(r.status ?? 1);
  }
}

function port4566InUse() {
  if (process.platform === "win32") {
    const r = spawnSync("netstat", ["-ano"], { encoding: "utf8", shell: true });
    return /:4566\s+.*LISTENING/i.test(r.stdout || "");
  }
  const r = spawnSync("sh", [
    "-c",
    "command -v ss >/dev/null && ss -lnt '( sport = :4566 )' | grep -q 4566 || netstat -lnt 2>/dev/null | grep -q ':4566'",
  ]);
  return r.status === 0;
}

async function waitForHealth(timeoutMs = 45000) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    try {
      const res = await fetch(healthURL, { signal: AbortSignal.timeout(3000) });
      if (res.ok) return true;
    } catch {
      /* retry */
    }
    await new Promise((r) => setTimeout(r, 300));
  }
  return false;
}

function stopServerProcess(child) {
  if (!child?.pid) return;
  console.log("→ stop server (PID %s)", child.pid);
  if (process.platform === "win32") {
    spawnSync("taskkill", ["/PID", String(child.pid), "/T", "/F"], {
      stdio: "ignore",
      shell: true,
    });
  } else {
    try {
      process.kill(-child.pid, "SIGTERM");
    } catch {
      try {
        child.kill("SIGTERM");
      } catch {
        /* ignore */
      }
    }
  }
}

async function runManagedCliSmoke() {
  if (port4566InUse()) {
    console.error(
      "\nPort 4566 is already in use. Stop the existing Simulith process, then re-run:\n" +
        "  node runtime/scripts/run-runtime-smoke.mjs --cli --managed\n",
    );
    process.exit(1);
  }

  console.log("\n→ Managed CLI smoke (seed → start → smoke-cli → stop)\n");

  console.log("→ seed");
  run("go", ["run", "./cmd/simulith", "seed"], { cwd: runtimeDir });

  console.log("→ start (subprocess)");
  const isWin = process.platform === "win32";
  const child = spawn("go", ["run", "./cmd/simulith", "start"], {
    cwd: runtimeDir,
    stdio: "ignore",
    detached: !isWin,
    shell: false,
    env: process.env,
  });

  if (!isWin && child.pid) {
    child.unref();
  }

  try {
    if (!(await waitForHealth())) {
      console.error("\nServer did not respond on %s within timeout.\n", healthURL);
      process.exit(1);
    }

    const bash = resolveBash();
    const rt = toGitBashPath(runtimeDir);
    console.log("\n→ CLI smoke (smoke-cli.sh)\n");
    run(bash, ["-lc", `cd '${rt}' && ./scripts/smoke-cli.sh`], { cwd: runtimeDir });
  } finally {
    stopServerProcess(child);
  }
}

if (cliMode && managed) {
  await runManagedCliSmoke();
} else if (cliMode) {
  const bash = resolveBash();
  const rt = toGitBashPath(runtimeDir);
  console.log("\n→ CLI smoke (server must already be running; stop it yourself when done)\n");
  console.log("  Tip: use --managed to start/stop automatically.\n");
  run(bash, ["-lc", `cd '${rt}' && ./scripts/smoke-cli.sh`], { cwd: runtimeDir });
} else {
  console.log("\n→ Go smoke TestSmoke_MVP\n");
  run("go", ["test", "./internal/runtime", "-run", "TestSmoke_MVP", "-count=1"], {
    cwd: runtimeDir,
  });
}

console.log("\nSmoke finished OK.\n");

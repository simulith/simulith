#!/usr/bin/env node
// 10 Real-World GitHub Projects Benchmark Runner for Simulith
// Runs real-world repositories against Simulith using harness principles
// and monitors execution with Live Request Inspector telemetry.

import { spawn } from "node:child_process";
import { access, mkdir, readFile, rm } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";

const scriptDir = path.dirname(fileURLToPath(import.meta.url));
const runtimeRoot = path.resolve(scriptDir, "..");
const defaultCatalogPath = path.join(runtimeRoot, "benchmarks", "top10", "catalog.json");
const workRoot = path.join(runtimeRoot, "artifacts", "external-benchmarks");

function endpointURL() {
  return process.env.SIMULITH_ENDPOINT || process.env.AWS_ENDPOINT_URL || "http://127.0.0.1:4566";
}

function expandEnv(value, endpoint) {
  return String(value).split("${SIMULITH_ENDPOINT}").join(endpoint);
}

function venvPython(venvDir) {
  return process.platform === "win32"
    ? path.join(venvDir, "Scripts", "python.exe")
    : path.join(venvDir, "bin", "python");
}

function resolveArgv(argv, pythonPath, endpoint) {
  return argv.map((part) => {
    let resolved = expandEnv(part, endpoint);
    if (pythonPath && (resolved === "python" || resolved === "python3")) {
      return pythonPath;
    }
    return resolved;
  });
}

function run(cmd, args, options) {
  let executable = cmd;
  let useShell = Boolean(options.shell);
  if (process.platform === "win32") {
    if (executable === "npm") {
      executable = "npm.cmd";
      useShell = true;
    } else if (executable === "npx") {
      executable = "npx.cmd";
      useShell = true;
    } else if (executable.endsWith(".cmd") || executable.endsWith(".bat")) {
      useShell = true;
    }
  }
  return new Promise((resolve) => {
    const child = spawn(executable, args, { ...options, shell: useShell, windowsHide: true });
    let stdout = "";
    let stderr = "";
    child.stdout?.on("data", (chunk) => {
      stdout += chunk;
      if (options.stdio === "inherit") process.stdout.write(chunk);
    });
    child.stderr?.on("data", (chunk) => {
      stderr += chunk;
      if (options.stdio === "inherit") process.stderr.write(chunk);
    });
    child.on("error", (error) => resolve({ code: 1, error, stdout, stderr }));
    child.on("close", (code) => resolve({ code: code ?? 1, stdout, stderr }));
  });
}

async function git(cwd, args) {
  const result = await run("git", args, { cwd });
  if (result.error) {
    throw new Error(`git ${args.join(" ")}: ${result.error.message}`);
  }
  if (result.code !== 0) {
    throw new Error(`git ${args.join(" ")} exited ${result.code}: ${result.stderr}`);
  }
}

function gitOutput(cwd, args) {
  return new Promise((resolve) => {
    const child = spawn("git", args, { cwd, windowsHide: true });
    let out = "";
    child.stdout?.on("data", (chunk) => {
      out += chunk;
    });
    child.on("error", () => resolve(""));
    child.on("close", (code) => resolve(code === 0 ? out.trim() : ""));
  });
}

async function prepareCheckout(repo) {
  const src = path.join(workRoot, repo.id, "src");
  let head = "";
  try {
    head = await gitOutput(src, ["rev-parse", "HEAD"]);
  } catch {}
  if (head === repo.sha) {
    return src;
  }
  await rm(path.join(workRoot, repo.id), { recursive: true, force: true });
  await mkdir(src, { recursive: true });
  await git(src, ["init"]);
  await git(src, ["remote", "add", "origin", repo.url]);
  await git(src, ["fetch", "--depth", "1", "origin", repo.sha]);
  await git(src, ["checkout", "--detach", "FETCH_HEAD"]);
  return src;
}

async function assertHealthy(endpoint) {
  const health = new URL("/health", endpoint.endsWith("/") ? endpoint : `${endpoint}/`);
  const response = await fetch(health);
  if (!response.ok) {
    throw new Error(`${health} returned ${response.status}`);
  }
  const body = await response.text();
  if (!body.includes('"status":"ok"') && !body.includes('"status": "ok"')) {
    throw new Error(`${health} body was not ok: ${body.slice(0, 200)}`);
  }
}

async function clearInspector(endpoint) {
  try {
    const clearUrl = new URL("/_simulith/v1/inspector/clear", endpoint.endsWith("/") ? endpoint : `${endpoint}/`);
    await fetch(clearUrl, { method: "POST" });
  } catch {
    // Ignore if running against older runtime without inspector
  }
}

async function fetchInspectorStats(endpoint) {
  try {
    const inspectUrl = new URL("/_simulith/v1/inspector/requests?limit=1000", endpoint.endsWith("/") ? endpoint : `${endpoint}/`);
    const res = await fetch(inspectUrl);
    if (!res.ok) return null;
    return await res.json();
  } catch {
    return null;
  }
}

function childEnv(repo, endpoint) {
  const env = { ...process.env };
  delete env.AWS_PROFILE;
  delete env.AWS_SESSION_TOKEN;
  delete env.AWS_SECURITY_TOKEN;
  env.AWS_ACCESS_KEY_ID = "test";
  env.AWS_SECRET_ACCESS_KEY = "test";
  env.AWS_DEFAULT_REGION = "us-east-1";
  env.AWS_REGION = "us-east-1";
  env.AWS_EC2_METADATA_DISABLED = "true";
  env.AWS_ENDPOINT_URL = endpoint;
  env.SIMULITH_ENDPOINT = endpoint;
  env.PIP_DISABLE_PIP_VERSION_CHECK = "1";
  for (const [key, value] of Object.entries(repo.env || {})) {
    env[key] = expandEnv(value, endpoint);
  }
  return env;
}

async function main() {
  const checkOnly = process.argv.includes("--check");
  const catalogFile = process.env.CATALOG_PATH || defaultCatalogPath;
  const raw = await readFile(catalogFile, "utf8");
  const catalog = JSON.parse(raw);

  if (checkOnly) {
    if (!catalog || catalog.version !== 1 || !Array.isArray(catalog.repos) || catalog.repos.length !== 10) {
      console.error(`Invalid catalog: expected version 1 and 10 repos, got version ${catalog?.version} and ${catalog?.repos?.length} repos`);
      process.exit(1);
    }
    console.log(`top10 catalog ok: ${catalog.repos.map((r) => r.id).join(", ")}`);
    return;
  }

  const endpoint = endpointURL();
  await assertHealthy(endpoint);
  console.log(`=======================================================`);
  console.log(`🚀 Simulith Top-10 Real-World Open Source Benchmark Suite`);
  console.log(`Target Endpoint: ${endpoint}`);
  console.log(`Catalog:         ${catalogFile} (${catalog.repos.length} repos)`);
  console.log(`=======================================================\n`);

  // Clear live inspector
  await clearInspector(endpoint);

  const results = [];
  let index = 0;

  for (const repo of catalog.repos) {
    index += 1;
    const prefix = `[${index}/${catalog.repos.length}]`;
    console.log(`\n${prefix} → ${repo.id} (${repo.service.toUpperCase()}) - ${repo.name}`);
    console.log(`      Source: ${repo.url} @ ${repo.sha.slice(0, 8)}`);

    const t0 = Date.now();
    let status = "PASS";
    let failureReason = null;

    try {
      const src = await prepareCheckout(repo);
      const targetDir = repo.cwd && repo.cwd !== "." ? path.join(src, repo.cwd) : src;
      const env = childEnv(repo, endpoint);

      let pythonPath = null;
      if (repo.runtime === "python") {
        const venv = path.join(workRoot, repo.id, "venv");
        pythonPath = venvPython(venv);
        let pythonReady = false;
        try {
          await access(pythonPath);
          pythonReady = true;
        } catch {}

        if (!pythonReady) {
          const created = await run("python", ["-m", "venv", venv], { cwd: targetDir });
          if (created.code !== 0) {
            throw new Error(`venv creation failed: ${created.stderr}`);
          }
          if (Array.isArray(repo.setup) && repo.setup.length > 0) {
            const setupArgv = resolveArgv(repo.setup, pythonPath, endpoint);
            const setup = await run(setupArgv[0], setupArgv.slice(1), { cwd: targetDir, env, stdio: "inherit" });
            if (setup.code !== 0) {
              throw new Error(`setup failed with code ${setup.code}`);
            }
          }
        }
      } else if (repo.runtime === "node") {
        if (Array.isArray(repo.setup) && repo.setup.length > 0) {
          const setupArgv = resolveArgv(repo.setup, null, endpoint);
          const setup = await run(setupArgv[0], setupArgv.slice(1), { cwd: targetDir, env, stdio: "inherit" });
          if (setup.code !== 0) {
            throw new Error(`setup failed with code ${setup.code}`);
          }
        }
      }

      const testArgv = resolveArgv(repo.test, pythonPath, endpoint);
      const tested = await run(testArgv[0], testArgv.slice(1), { cwd: targetDir, env, stdio: "inherit" });
      if (tested.code !== 0) {
        throw new Error(`test exited with status code ${tested.code}`);
      }

    } catch (err) {
      status = "FAIL";
      failureReason = err.message || String(err);
      console.error(`      ❌ ERROR: ${failureReason}`);
    }

    const elapsed = Date.now() - t0;
    results.push({
      id: repo.id,
      name: repo.name,
      service: repo.service,
      category: repo.category,
      status,
      elapsedMs: elapsed,
      failureReason,
    });

    if (status === "PASS") {
      console.log(`      ✅ RESULT: PASS in ${(elapsed / 1000).toFixed(2)}s`);
    }
  }

  // Fetch telemetry from Request Inspector
  const inspector = await fetchInspectorStats(endpoint);

  console.log(`\n\n=======================================================`);
  console.log(`📊 BENCHMARK EXECUTION SUMMARY`);
  console.log(`=======================================================`);

  let passedCount = 0;
  for (const res of results) {
    const symbol = res.status === "PASS" ? "🟢 PASS" : "🔴 FAIL";
    if (res.status === "PASS") passedCount += 1;
    console.log(`${symbol.padEnd(8)} | ${res.id.padEnd(28)} | ${res.service.toUpperCase().padEnd(10)} | ${(res.elapsedMs / 1000).toFixed(2)}s | ${res.name}`);
    if (res.failureReason) {
      console.log(`         ↳ Reason: ${res.failureReason}`);
    }
  }

  const passRate = ((passedCount / results.length) * 100).toFixed(1);
  console.log(`-------------------------------------------------------`);
  console.log(`TOTAL: ${passedCount}/${results.length} PASSED (${passRate}%)`);
  console.log(`=======================================================\n`);

  if (inspector && inspector.requests) {
    console.log(`=======================================================`);
    console.log(`📡 SIMULITH RUNTIME REQUEST INSPECTOR TELEMETRY`);
    console.log(`=======================================================`);
    console.log(`Total AWS API Requests Recorded: ${inspector.totalRecorded}`);
    console.log(`Error Requests (HTTP >= 400):   ${inspector.errorCount}`);

    // Break down by service and action
    const byService = {};
    const byAction = {};
    const byStatus = {};
    for (const req of inspector.requests) {
      byService[req.service] = (byService[req.service] || 0) + 1;
      const actionKey = `${req.service}.${req.action}`;
      byAction[actionKey] = (byAction[actionKey] || 0) + 1;
      byStatus[req.statusCode] = (byStatus[req.statusCode] || 0) + 1;
    }

    console.log(`\n→ Requests By AWS Service:`);
    for (const [srv, count] of Object.entries(byService)) {
      console.log(`   - ${srv.toUpperCase().padEnd(12)}: ${count} requests`);
    }

    console.log(`\n→ Requests By Status Code:`);
    for (const [code, count] of Object.entries(byStatus)) {
      console.log(`   - HTTP ${code}: ${count} requests`);
    }

    console.log(`\n→ Top AWS API Operations Tested:`);
    const sortedActions = Object.entries(byAction).sort((a, b) => b[1] - a[1]);
    for (const [act, count] of sortedActions.slice(0, 15)) {
      console.log(`   - ${act.padEnd(30)}: ${count} calls`);
    }

    if (inspector.errorCount > 0) {
      console.log(`\n→ Recorded Errors (Detailed Diagnostic):`);
      const seen = new Set();
      for (const req of inspector.requests) {
        if (req.statusCode >= 400) {
          const key = `${req.service}.${req.action}:${req.statusCode}`;
          if (!seen.has(key)) {
            seen.add(key);
            console.log(`   [${req.statusCode}] ${req.service}.${req.action}`);
            console.log(`      Response: ${req.responseBody.slice(0, 160)}`);
          }
        }
      }
    }
    console.log(`=======================================================\n`);
  }

  if (passedCount !== results.length) {
    process.exit(1);
  }
}

main().catch((err) => {
  console.error("Fatal:", err);
  process.exit(1);
});

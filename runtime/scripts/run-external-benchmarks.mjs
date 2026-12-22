#!/usr/bin/env node
// Clone the three pinned repositories in runtime/benchmarks/external/catalog.json
// and run each upstream integration test against a Simulith endpoint.
// The runner does not edit files inside the checkout.

import { spawn } from "node:child_process";
import { access, mkdir, rm } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { readFile } from "node:fs/promises";

const scriptDir = path.dirname(fileURLToPath(import.meta.url));
const runtimeRoot = path.resolve(scriptDir, "..");
const catalogPath = path.join(runtimeRoot, "benchmarks", "external", "catalog.json");
const workRoot = path.join(runtimeRoot, "artifacts", "external-benchmarks");

const shaRe = /^[0-9a-f]{40}$/;
const urlRe = /^https:\/\/github\.com\/(?!simulith\/)[A-Za-z0-9_.-]+\/[A-Za-z0-9_.-]+(?:\.git)?$/;
const services = new Set(["dynamodb", "sqs", "s3"]);

export function validateCatalog(catalog) {
  const errors = [];
  if (!catalog || catalog.version !== 1) {
    errors.push("version must be 1");
  }
  const repos = Array.isArray(catalog?.repos) ? catalog.repos : null;
  if (!repos || repos.length !== 3) {
    errors.push("repos must contain exactly 3 entries");
    return errors;
  }
  const ids = new Set();
  const seenServices = new Set();
  for (const repo of repos) {
    if (!repo.id || ids.has(repo.id)) {
      errors.push(`duplicate or empty id: ${repo.id || ""}`);
    }
    ids.add(repo.id);
    if (!urlRe.test(repo.url || "")) {
      errors.push(`${repo.id}: url must be https://github.com/<org>/<repo>.git outside the simulith org`);
    }
    if (!shaRe.test(repo.sha || "")) {
      errors.push(`${repo.id}: sha must be 40 lowercase hex characters`);
    }
    if (!services.has(repo.service)) {
      errors.push(`${repo.id}: service must be dynamodb, sqs, or s3`);
    }
    seenServices.add(repo.service);
    if (!Array.isArray(repo.setup) || repo.setup.length === 0 || repo.setup.some((part) => typeof part !== "string" || part === "")) {
      errors.push(`${repo.id}: setup must be a non-empty argv`);
    }
    if (!Array.isArray(repo.test) || repo.test.length === 0 || repo.test.some((part) => typeof part !== "string" || part === "")) {
      errors.push(`${repo.id}: test must be a non-empty argv`);
    }
  }
  for (const service of services) {
    if (!seenServices.has(service)) {
      errors.push(`missing service ${service}`);
    }
  }
  return errors;
}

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

function resolveArgv(argv, pythonPath) {
  const [bin, ...rest] = argv;
  if (bin === "python" || bin === "python3") {
    return [pythonPath, ...rest];
  }
  return [bin, ...rest];
}

function run(cmd, args, options) {
  return new Promise((resolve) => {
    const child = spawn(cmd, args, { ...options, stdio: "inherit", windowsHide: true });
    child.on("error", (error) => resolve({ code: 1, error }));
    child.on("close", (code) => resolve({ code: code ?? 1 }));
  });
}

async function git(cwd, args) {
  const result = await run("git", args, { cwd });
  if (result.error) {
    throw new Error(`git ${args.join(" ")}: ${result.error.message}`);
  }
  if (result.code !== 0) {
    throw new Error(`git ${args.join(" ")} exited ${result.code}`);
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
  const head = await gitOutput(src, ["rev-parse", "HEAD"]);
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

function childEnv(repo, endpoint) {
  const env = { ...process.env };
  delete env.AWS_PROFILE;
  delete env.AWS_SESSION_TOKEN;
  delete env.AWS_SECURITY_TOKEN;
  env.AWS_ACCESS_KEY_ID = "test";
  env.AWS_SECRET_ACCESS_KEY = "test";
  env.AWS_DEFAULT_REGION = "us-east-1";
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
  const raw = await readFile(catalogPath, "utf8");
  const catalog = JSON.parse(raw);
  const errors = validateCatalog(catalog);
  if (errors.length > 0) {
    console.error(errors.join("\n"));
    process.exit(1);
  }
  if (checkOnly) {
    console.log(`catalog ok: ${catalog.repos.map((repo) => repo.id).join(", ")}`);
    return;
  }

  const endpoint = endpointURL();
  await assertHealthy(endpoint);
  console.log(`endpoint ${endpoint}`);

  let failed = 0;
  for (const repo of catalog.repos) {
    console.log(`\n→ ${repo.id} ${repo.sha.slice(0, 12)} (${repo.service})`);
    const src = await prepareCheckout(repo);
    const venv = path.join(workRoot, repo.id, "venv");
    const pythonPath = venvPython(venv);
    const env = childEnv(repo, endpoint);
    let pythonReady = false;
    try {
      await access(pythonPath);
      pythonReady = true;
    } catch {
      pythonReady = false;
    }
    if (!pythonReady) {
      const created = await run("python", ["-m", "venv", venv], { cwd: src });
      if (created.code !== 0) {
        console.error(`${repo.id}: venv failed`);
        failed += 1;
        continue;
      }
      const setupArgv = resolveArgv(repo.setup, pythonPath);
      const setup = await run(setupArgv[0], setupArgv.slice(1), { cwd: src, env });
      if (setup.code !== 0) {
        console.error(`${repo.id}: setup failed`);
        failed += 1;
        continue;
      }
    }
    const testArgv = resolveArgv(repo.test, pythonPath);
    const tested = await run(testArgv[0], testArgv.slice(1), { cwd: src, env });
    if (tested.code !== 0) {
      console.error(`${repo.id}: test failed`);
      failed += 1;
      continue;
    }
    console.log(`${repo.id}: pass`);
  }

  if (failed > 0) {
    console.error(`\n${failed} benchmark(s) failed`);
    process.exit(1);
  }
  console.log("\nexternal benchmarks: pass");
}

const isDirect = process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url);
if (isDirect) {
  main().catch((error) => {
    console.error(error.message || error);
    process.exit(1);
  });
}

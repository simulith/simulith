#!/usr/bin/env node
// Apply and destroy five pinned public Terraform modules against Simulith.
// The modules are fetched unmodified from GitHub. This script only writes a
// throwaway root (provider endpoints + the minimum arguments) under artifacts/.

import { spawn } from "node:child_process";
import { mkdir, readFile, rm, writeFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";

const scriptDir = path.dirname(fileURLToPath(import.meta.url));
const runtimeRoot = path.resolve(scriptDir, "..");
const catalogPath = path.join(runtimeRoot, "benchmarks", "iac-corpus", "catalog.json");

const shaRe = /^[0-9a-f]{40}$/;
const urlRe = /^https:\/\/github\.com\/(?!simulith\/)[A-Za-z0-9_.-]+\/[A-Za-z0-9_.-]+\.git$/;
const requiredServices = ["sqs", "dynamodb", "s3", "ssm", "sns"];

const endpointServices = ["dynamodb", "iam", "kms", "s3", "sns", "sqs", "ssm", "sts"];

export function validateCatalog(catalog) {
  const errors = [];
  if (!catalog || catalog.version !== 1) {
    errors.push("version must be 1");
  }
  const modules = Array.isArray(catalog?.modules) ? catalog.modules : null;
  if (!modules || modules.length !== requiredServices.length) {
    errors.push(`modules must contain exactly ${requiredServices.length} entries`);
    return errors;
  }
  const ids = new Set();
  const seen = new Set();
  for (const mod of modules) {
    if (!mod.id || ids.has(mod.id)) {
      errors.push(`duplicate or empty id: ${mod.id || ""}`);
    }
    ids.add(mod.id);
    if (!urlRe.test(mod.url || "")) {
      errors.push(`${mod.id}: url must be https://github.com/<org>/<repo>.git outside the simulith org`);
    }
    if (!shaRe.test(mod.sha || "")) {
      errors.push(`${mod.id}: sha must be 40 lowercase hex characters`);
    }
    if (!requiredServices.includes(mod.service)) {
      errors.push(`${mod.id}: service must be one of ${requiredServices.join(", ")}`);
    }
    seen.add(mod.service);
    if (typeof mod.module_hcl !== "string" || mod.module_hcl.trim() === "") {
      errors.push(`${mod.id}: module_hcl must be a non-empty string`);
    } else if (/\bsource\s*=/.test(mod.module_hcl)) {
      errors.push(`${mod.id}: module_hcl must not set source`);
    }
  }
  for (const service of requiredServices) {
    if (!seen.has(service)) {
      errors.push(`missing service ${service}`);
    }
  }
  return errors;
}

export function renderRoot(mod, endpoint) {
  const source = `git::${mod.url}?ref=${mod.sha}`;
  const endpoints = endpointServices.map((name) => `    ${name} = ${JSON.stringify(endpoint)}`).join("\n");
  const main = `module "corpus" {\n  source = ${JSON.stringify(source)}\n${indent(mod.module_hcl.trimEnd())}\n}\n`;
  const versions = `terraform {\n  required_version = ">= 1.5.0"\n  required_providers {\n    aws = {\n      source  = "hashicorp/aws"\n      version = ">= 5.0.0, < 6.0.0"\n    }\n  }\n}\n`;
  const provider = `provider "aws" {\n  region                      = "us-east-1"\n  access_key                  = "test"\n  secret_key                  = "test"\n  skip_credentials_validation = true\n  skip_metadata_api_check     = true\n  skip_requesting_account_id  = true\n  s3_use_path_style           = true\n\n  endpoints {\n${endpoints}\n  }\n}\n`;
  return { main, versions, provider };
}

function indent(hcl) {
  return hcl
    .split("\n")
    .map((line) => (line.length ? `  ${line}` : line))
    .join("\n");
}

export function summarize(results) {
  const services = {};
  for (const service of requiredServices) {
    services[service] = { passed: 0, failed: 0, modules: [] };
  }
  let passed = 0;
  let failed = 0;
  for (const row of results) {
    const bucket = services[row.service] || { passed: 0, failed: 0, modules: [] };
    services[row.service] = bucket;
    const ok = row.apply === "pass" && row.destroy === "pass";
    if (ok) {
      bucket.passed += 1;
      passed += 1;
    } else {
      bucket.failed += 1;
      failed += 1;
    }
    bucket.modules.push({
      id: row.id,
      apply: row.apply,
      destroy: row.destroy,
      error: row.error || "",
    });
  }
  return { schema: 1, summary: { passed, failed }, services };
}

function endpointURL() {
  return process.env.SIMULITH_ENDPOINT || process.env.AWS_ENDPOINT_URL || "http://127.0.0.1:4566";
}

function run(cmd, args, cwd) {
  return new Promise((resolve) => {
    const child = spawn(cmd, args, {
      cwd,
      env: { ...process.env, TF_IN_AUTOMATION: "1", TF_INPUT: "0" },
      windowsHide: true,
    });
    let out = "";
    child.stdout?.on("data", (chunk) => {
      out += chunk;
      process.stdout.write(chunk);
    });
    child.stderr?.on("data", (chunk) => {
      out += chunk;
      process.stderr.write(chunk);
    });
    child.on("error", (error) => resolve({ code: 1, out: `${out}${error.message}` }));
    child.on("close", (code) => resolve({ code: code ?? 1, out }));
  });
}

function clip(text) {
  const trimmed = text.trim();
  if (trimmed.length <= 2000) return trimmed;
  return trimmed.slice(-2000);
}

async function applyModule(mod, endpoint, workRoot) {
  const dir = path.join(workRoot, mod.id);
  await rm(dir, { recursive: true, force: true });
  await mkdir(dir, { recursive: true });
  const files = renderRoot(mod, endpoint);
  await writeFile(path.join(dir, "main.tf"), files.main);
  await writeFile(path.join(dir, "versions.tf"), files.versions);
  await writeFile(path.join(dir, "provider.tf"), files.provider);

  const row = { id: mod.id, service: mod.service, apply: "fail", destroy: "skipped", error: "" };
  console.log(`\n→ ${mod.id} (${mod.service}) ${mod.sha.slice(0, 12)}`);
  const init = await run("terraform", ["init", "-input=false", "-no-color"], dir);
  if (init.code !== 0) {
    row.error = clip(init.out);
    return row;
  }
  const apply = await run("terraform", ["apply", "-auto-approve", "-input=false", "-no-color"], dir);
  row.apply = apply.code === 0 ? "pass" : "fail";
  if (apply.code !== 0) {
    row.error = clip(apply.out);
  }
  const destroy = await run("terraform", ["destroy", "-auto-approve", "-input=false", "-no-color"], dir);
  row.destroy = destroy.code === 0 ? "pass" : "fail";
  if (destroy.code !== 0) {
    row.error = clip(`${row.error}\n${destroy.out}`);
  }
  return row;
}

async function main() {
  const catalog = JSON.parse(await readFile(catalogPath, "utf8"));
  const errors = validateCatalog(catalog);
  if (errors.length) {
    for (const error of errors) console.error(error);
    process.exit(1);
  }
  const endpoint = endpointURL();
  const workRoot = path.join(runtimeRoot, "artifacts", "iac-corpus", "work");
  const reportPath = path.join(runtimeRoot, "artifacts", "iac-corpus", "report.json");
  await mkdir(workRoot, { recursive: true });
  const results = [];
  for (const mod of catalog.modules) {
    results.push(await applyModule(mod, endpoint, workRoot));
  }
  const report = { ...summarize(results), endpoint };
  await mkdir(path.dirname(reportPath), { recursive: true });
  await writeFile(reportPath, `${JSON.stringify(report, null, 2)}\n`);
  console.log(`\nreport ${reportPath}`);
  console.log(`${report.summary.passed} passed, ${report.summary.failed} failed`);
  for (const [service, bucket] of Object.entries(report.services)) {
    console.log(`  ${service}: ${bucket.passed} passed, ${bucket.failed} failed`);
  }
  if (report.summary.failed > 0) process.exit(1);
}

const isDirect = process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url);
if (isDirect) {
  main().catch((error) => {
    console.error(error);
    process.exit(1);
  });
}

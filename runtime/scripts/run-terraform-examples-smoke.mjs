#!/usr/bin/env node
/**
 * Terraform examples smoke — apply + destroy against a running Simulith.
 *
 *   node runtime/scripts/run-terraform-examples-smoke.mjs
 *       Requires Simulith on :4566 (see --managed)
 *
 *   node runtime/scripts/run-terraform-examples-smoke.mjs --managed
 *       seed → start → terraform smoke → stop
 *
 *   node runtime/scripts/run-terraform-examples-smoke.mjs --module lambda
 *       Single module only (… | s3-terraform-state-min | s3-multi-root-min | all)
 */
import dns from "node:dns/promises";
import fs from "node:fs";
import net from "node:net";
import path from "node:path";
import { spawn, spawnSync } from "node:child_process";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(__dirname, "../..");
const runtimeDir = path.join(repoRoot, "runtime");
const healthURL = "http://127.0.0.1:4566/health";

const args = process.argv.slice(2);
const managed = args.includes("--managed");
const moduleArg = args.find((a) => a.startsWith("--module="))?.split("=")[1]
  ?? (args.includes("--module") ? args[args.indexOf("--module") + 1] : "all");

const MODULES = {
  lambda: {
    dir: "runtime/examples/terraform/lambda",
    parallelism: 1,
  },
  apigateway: {
    dir: "runtime/examples/terraform/apigateway",
    parallelism: 1,
  },
  "secretsmanager-lambda": {
    dir: "runtime/examples/terraform/secretsmanager-lambda",
    parallelism: 1,
  },
  "dynamodb-sqs": {
    dir: "runtime/examples/terraform/dynamodb-sqs",
    parallelism: 1,
  },
  s3: {
    dir: "runtime/examples/terraform/s3",
    parallelism: 1,
  },
  "s3-lambda": {
    dir: "runtime/examples/terraform/s3-lambda",
    parallelism: 1,
  },
  "ssm-path": {
    dir: "runtime/examples/terraform/ssm/parameters",
    parallelism: 1,
    varFile: "dev.tfvars",
    varFileExample: "dev.tfvars.native.example",
  },
  vpc: {
    dir: "runtime/examples/terraform/vpc/network-min",
    parallelism: 1,
  },
  "vpc-interface-endpoint-min": {
    dir: "runtime/examples/terraform/vpc/interface-endpoint-min",
    parallelism: 1,
  },
  "vpc-nat-gateway-min": {
    dir: "runtime/examples/terraform/vpc/nat-gateway-min",
    parallelism: 1,
  },
  "vpc-network-acl-min": {
    dir: "runtime/examples/terraform/vpc/network-acl-min",
    parallelism: 1,
  },
  "rds-postgres-min": {
    dir: "runtime/examples/terraform/rds/postgres-min",
    parallelism: 1,
  },
  "rds-vpc-rds-proxy-min": {
    dir: "runtime/examples/terraform/rds/vpc-rds-proxy-min",
    parallelism: 1,
  },
  "lambda-transaction-min": {
    dir: "runtime/examples/terraform/lambda-vpc-rds/transaction-min",
    parallelism: 1,
  },
  "iam-lambda-roles-min": {
    dir: "runtime/examples/terraform/iam/lambda-roles-min",
    parallelism: 1,
  },
  cognito: {
    dir: "runtime/examples/terraform/cognito",
    parallelism: 1,
  },
  sns: {
    dir: "runtime/examples/terraform/sns",
    parallelism: 1,
  },
  "kms-cmk-min": {
    dir: "runtime/examples/terraform/kms/cmk-min",
    parallelism: 1,
  },
  "route53-zone-min": {
    dir: "runtime/examples/terraform/route53/zone-min",
    parallelism: 1,
  },
  "cloudwatch-log-group-min": {
    dir: "runtime/examples/terraform/cloudwatch",
    parallelism: 1,
  },
  "cloudwatch-metrics-min": {
    dir: "runtime/examples/terraform/cloudwatch-metrics",
    parallelism: 1,
  },
  "cloudwatch-metric-alarm-min": {
    dir: "runtime/examples/terraform/cloudwatch-alarms",
    parallelism: 1,
  },
  "acm-cert-min": {
    dir: "runtime/examples/terraform/acm/cert-min",
    parallelism: 1,
  },
  "cloudfront-cdn-min": {
    dir: "runtime/examples/terraform/cloudfront/cdn-min",
    parallelism: 1,
  },
  "cloudfront-web-prod-min": {
    dir: "runtime/examples/terraform/cloudfront/web-prod-min",
    parallelism: 1,
  },
  "s3-terraform-state-min": {
    dir: "runtime/examples/terraform/s3/terraform-state-min",
    parallelism: 1,
    backendProbe: "backend-probe",
  },
  "s3-multi-root-min": {
    chain: [
      { dir: "runtime/examples/terraform/s3/terraform-state-min", parallelism: 1 },
      { dir: "runtime/examples/terraform/s3/multi-root-min/01-network", parallelism: 1, s3Backend: true },
      { dir: "runtime/examples/terraform/s3/multi-root-min/02-dependent", parallelism: 1, s3Backend: true },
    ],
  },
};

function run(cmd, cmdArgs, opts = {}) {
  const r = spawnSync(cmd, cmdArgs, {
    cwd: opts.cwd ?? repoRoot,
    stdio: "inherit",
    shell: false,
    windowsHide: true,
    env: { ...process.env, ...opts.env },
  });
  if (r.status !== 0) {
    if (opts.allowFail) return r.status ?? 1;
    process.exit(r.status ?? 1);
  }
  return 0;
}

function ensureTerraform() {
  const r = spawnSync("terraform", ["version"], { encoding: "utf8", shell: true });
  if (r.status !== 0) {
    console.error("\nterraform not found on PATH — install Terraform >= 1.6\n");
    process.exit(1);
  }
}

function cleanTerraformCruft(moduleDir) {
  for (const name of ["terraform.tfstate", "terraform.tfstate.backup", "terraform.tfvars"]) {
    const p = path.join(moduleDir, name);
    if (fs.existsSync(p)) {
      fs.unlinkSync(p);
      console.log("→ removed leftover %s", path.relative(repoRoot, p));
    }
  }
}

function ensureNativeTfvars(moduleDir, spec = {}) {
  const tfvarsName = spec.varFile ?? "terraform.tfvars";
  const nativeName = spec.varFileExample ?? "terraform.tfvars.native.example";
  const tfvars = path.join(moduleDir, tfvarsName);
  const native = path.join(moduleDir, nativeName);
  if (!fs.existsSync(tfvars) && fs.existsSync(native)) {
    fs.copyFileSync(native, tfvars);
    console.log("→ copied %s → %s", nativeName, tfvarsName);
  }
}

/** Hostname Terraform uses for S3 (virtual-hosted remote state cannot use a raw IP). */
let terraformEndpoint = process.env.SIMULITH_S3_VIRTUAL_ENDPOINT || null;

function listenURL() {
  return process.env.SIMULITH_ENDPOINT || `http://127.0.0.1:${process.env.SIMULITH_PORT || "4566"}`;
}

async function hostnameResolvesToLoopback(hostname) {
  try {
    const records = await dns.lookup(hostname, { all: true });
    return records.some((r) => r.address === "127.0.0.1" || r.address === "::1");
  } catch {
    return false;
  }
}

async function resolveVirtualHostedEndpoint() {
  if (process.env.SIMULITH_S3_VIRTUAL_ENDPOINT) {
    return process.env.SIMULITH_S3_VIRTUAL_ENDPOINT;
  }
  const raw = listenURL();
  let parsed;
  try {
    parsed = new URL(raw);
  } catch {
    return raw;
  }
  if (parsed.pathname && parsed.pathname !== "/") {
    return raw;
  }
  if (!net.isIP(parsed.hostname)) {
    return raw;
  }
  const port = parsed.port || (parsed.protocol === "https:" ? "443" : "80");
  const probe = "demo-bucket";
  const candidates = [];
  if (parsed.hostname === "127.0.0.1" || parsed.hostname === "::1" || parsed.hostname === "0.0.0.0") {
    candidates.push("localhost");
  }
  if (net.isIPv4(parsed.hostname)) {
    candidates.push(`${parsed.hostname}.sslip.io`);
    candidates.push(`${parsed.hostname}.nip.io`);
  }
  for (const host of candidates) {
    if (await hostnameResolvesToLoopback(`${probe}.${host}`)) {
      const endpoint = `${parsed.protocol}//${host}:${port}`;
      console.log("→ terraform S3 endpoint (virtual-hosted): %s", endpoint);
      return endpoint;
    }
  }
  throw new Error(
    "No virtual-hosted S3 hostname resolved to loopback. Set SIMULITH_S3_VIRTUAL_ENDPOINT " +
      "to a hostname that wildcard-resolves to 127.0.0.1 (localhost on macOS/Linux; " +
      "127.0.0.1.sslip.io on Windows). Raw IPs make Terraform request http://<bucket>.<ip>/ " +
      "which does not resolve."
  );
}

async function ensureTerraformEndpoint() {
  if (!terraformEndpoint) {
    terraformEndpoint = await resolveVirtualHostedEndpoint();
  }
  return terraformEndpoint;
}

/** Env Terraform honors for S3 backend + terraform_remote_state (no in-file endpoints). */
function simulithAwsEnv() {
  const endpoint = terraformEndpoint || process.env.SIMULITH_ENDPOINT || "http://127.0.0.1:4566";
  return {
    AWS_ENDPOINT_URL: endpoint,
    AWS_ENDPOINT_URL_S3: endpoint,
    AWS_ENDPOINT_URL_DYNAMODB: endpoint,
    AWS_ACCESS_KEY_ID: "test",
    AWS_SECRET_ACCESS_KEY: "secret",
    AWS_DEFAULT_REGION: "us-east-1",
    AWS_EC2_METADATA_DISABLED: "true",
  };
}

function s3BackendInitArgs(endpoint, extra = {}) {
  const args = [
    "init",
    "-input=false",
    "-reconfigure",
    `-backend-config=endpoints={s3="${endpoint}",dynamodb="${endpoint}"}`,
    "-backend-config=skip_credentials_validation=true",
    "-backend-config=skip_requesting_account_id=true",
    "-backend-config=skip_metadata_api_check=true",
    "-backend-config=use_path_style=true",
    "-backend-config=access_key=test",
    "-backend-config=secret_key=secret",
  ];
  for (const [key, value] of Object.entries(extra)) {
    args.push(`-backend-config=${key}=${value}`);
  }
  return args;
}

function terraformArgs(spec, action) {
  const args = [action, "-auto-approve", "-input=false"];
  if (spec.varFile) args.push(`-var-file=${spec.varFile}`);
  if (spec.tfVars) {
    for (const [key, value] of Object.entries(spec.tfVars)) {
      args.push("-var", `${key}=${value}`);
    }
  }
  if (spec.parallelism) args.push(`-parallelism=${spec.parallelism}`);
  return args;
}

async function applyOne(step) {
  const moduleDir = path.join(repoRoot, step.dir);
  if (!fs.existsSync(path.join(moduleDir, "main.tf"))) {
    console.error("Missing module:", moduleDir);
    process.exit(1);
  }

  console.log("\n→ Terraform apply: %s\n", step.dir);
  cleanTerraformCruft(moduleDir);
  ensureNativeTfvars(moduleDir, step);

  const initArgs = step.s3Backend
    ? s3BackendInitArgs(terraformEndpoint || process.env.SIMULITH_ENDPOINT || "http://127.0.0.1:4566", step.backendConfig)
    : ["init", "-input=false"];
  const tfEnv = simulithAwsEnv();
  const initStatus = run("terraform", initArgs, { cwd: moduleDir, env: tfEnv, allowFail: true });
  if (initStatus !== 0) {
    throw new Error(`terraform init failed in ${step.dir}`);
  }

  const applyStatus = run("terraform", terraformArgs(step, "apply"), {
    cwd: moduleDir,
    env: tfEnv,
    allowFail: true,
  });
  if (applyStatus !== 0) {
    throw new Error(`terraform apply failed in ${step.dir}`);
  }
}

async function destroyOne(step) {
  const moduleDir = path.join(repoRoot, step.dir);
  console.log("\n→ Terraform destroy: %s\n", step.dir);
  const destroyArgs = terraformArgs(step, "destroy");
  const tfEnv = simulithAwsEnv();
  const destroyStatus = run("terraform", destroyArgs, { cwd: moduleDir, env: tfEnv, allowFail: true });
  if (destroyStatus !== 0) {
    console.log("\n→ destroy retry (Simulith SQS delete can exceed first waiter — see terraform-integration.md)\n");
    await new Promise((r) => setTimeout(r, 5000));
    run("terraform", destroyArgs, { cwd: moduleDir, env: tfEnv });
  }
}

async function runTerraformChain(key, steps) {
  const suffix = String(Date.now());
  const bucket = `demo-tf-smoke-${suffix}`;
  const lock = `demo_tf_lock_${suffix}`;
  console.log("\n→ Terraform smoke chain: %s (%d roots) bucket=%s\n", key, steps.length, bucket);

  const isolated = steps.map((step, i) => {
    if (i === 0) {
      return { ...step, tfVars: { bucket_name: bucket, lock_table_name: lock } };
    }
    const extra = {
      ...step,
      backendConfig: { bucket, dynamodb_table: lock },
    };
    if (step.dir.includes("02-dependent")) {
      extra.tfVars = { state_bucket: bucket, lock_table_name: lock };
    }
    return extra;
  });

  const started = [];
  let failed = null;
  try {
    for (const step of isolated) {
      started.push(step);
      await applyOne(step);
    }
  } catch (err) {
    failed = err;
    console.error("\n%s\n", err.message || err);
  } finally {
    for (const step of [...started].reverse()) {
      if (step.skipDestroy) {
        console.log("\n→ skip destroy %s\n", step.dir);
        continue;
      }
      await destroyOne(step);
    }
  }
  if (failed) process.exit(1);
}

async function runTerraformModule(key, spec) {
  if (spec.chain) {
    await runTerraformChain(key, spec.chain);
    return;
  }

  const moduleDir = path.join(repoRoot, spec.dir);
  if (!fs.existsSync(path.join(moduleDir, "main.tf"))) {
    console.error("Missing module:", moduleDir);
    process.exit(1);
  }

  console.log("\n→ Terraform smoke: %s (%s)\n", key, spec.dir);
  cleanTerraformCruft(moduleDir);
  ensureNativeTfvars(moduleDir, spec);

  run("terraform", ["init", "-input=false"], { cwd: moduleDir });

  run("terraform", terraformArgs(spec, "apply"), { cwd: moduleDir });
  if (spec.backendProbe) {
    runBackendProbe(moduleDir, spec.backendProbe);
  }
  await destroyOne(spec);
}

function runBackendProbe(moduleDir, probeRel) {
  const probeDir = path.join(moduleDir, probeRel);
  const endpoint = terraformEndpoint || process.env.SIMULITH_ENDPOINT || "http://127.0.0.1:4566";
  console.log("\n→ S3 backend init probe (%s) endpoint=%s\n", probeRel, endpoint);
  run("terraform", s3BackendInitArgs(endpoint), { cwd: probeDir, env: simulithAwsEnv() });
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

async function runSmoke() {
  ensureTerraform();
  await ensureTerraformEndpoint();
  const keys = moduleArg === "all" ? Object.keys(MODULES) : [moduleArg];
  for (const key of keys) {
    if (!MODULES[key]) {
      console.error("Unknown module: %s (use lambda, apigateway, secretsmanager-lambda, dynamodb-sqs, s3, s3-lambda, ssm-path, vpc, vpc-interface-endpoint-min, vpc-nat-gateway-min, vpc-network-acl-min, rds-postgres-min, rds-vpc-rds-proxy-min, lambda-transaction-min, iam-lambda-roles-min, cognito, kms-cmk-min, route53-zone-min, cloudwatch-log-group-min, cloudwatch-metrics-min, cloudwatch-metric-alarm-min, acm-cert-min, cloudfront-cdn-min, cloudfront-web-prod-min, s3-terraform-state-min, s3-multi-root-min, or all)", moduleArg);
      process.exit(1);
    }
    await runTerraformModule(key, MODULES[key]);
  }
}

async function runManaged() {
  if (port4566InUse()) {
    console.error(
      "\nPort 4566 is already in use. Stop the existing Simulith process, then re-run:\n" +
        "  node runtime/scripts/run-terraform-examples-smoke.mjs --managed\n",
    );
    process.exit(1);
  }

  console.log("\n→ Managed Terraform examples smoke\n");
  run("go", ["run", "./cmd/simulith", "seed"], { cwd: runtimeDir });

  const isWin = process.platform === "win32";
  const child = spawn("go", ["run", "./cmd/simulith", "start"], {
    cwd: runtimeDir,
    stdio: "ignore",
    detached: !isWin,
    shell: false,
  });
  if (!isWin && child.pid) child.unref();

  try {
    if (!(await waitForHealth())) {
      console.error("\nServer did not respond on %s\n", healthURL);
      process.exit(1);
    }
    await runSmoke();
  } finally {
    stopServerProcess(child);
  }
}

if (managed) {
  await runManaged();
} else {
  if (!port4566InUse()) {
    console.error(
      "\nSimulith is not listening on :4566.\n" +
        "  Start it manually, or use --managed to start/stop automatically.\n",
    );
    process.exit(1);
  }
  await runSmoke();
}

console.log("\nTerraform examples smoke finished OK.\n");

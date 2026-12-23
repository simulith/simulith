#!/usr/bin/env node
/**
 * Which verify commands and per-service benchmark catalogs a diff should run.
 *
 *   node runtime/scripts/ci-affected-services.mjs [--github-output] < files.txt
 *   node runtime/scripts/ci-affected-services.mjs path/a path/b
 *
 * Prints:
 *   verify_services=all|none|svc,svc
 *   benchmark_services=all|none|svc,svc
 *
 * "all" for verify means every name in ci-verify-services.sh.
 * "all" for benchmarks means every runtime/benchmarks/per-service/<svc>/catalog.json.
 * Shared runtime (server, protocol, state, contracts, cmd, go.mod) selects both.
 * ci.yml, the verify scripts, and packaging select every verify and no benchmark fan-out.
 */
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

/** @typedef {{ verify: string[], benchmark: string[] }} Target */

/** Directory name → verify commands and benchmark catalog folder names. */
const SERVICE_TARGETS = {
  acm: { verify: ["acm"], benchmark: ["acm"] },
  apigateway: { verify: ["apigateway"], benchmark: ["apigateway"] },
  autoscaling: { verify: ["ec2", "vpc"], benchmark: ["ec2"] },
  cloudformation: { verify: [], benchmark: ["cloudformation"] },
  cloudfront: { verify: ["cloudfront"], benchmark: ["cloudfront"] },
  cloudwatch: { verify: ["cloudwatch"], benchmark: ["cloudwatch"] },
  cloudwatchalarms: { verify: ["cloudwatch-alarms"], benchmark: [] },
  cloudwatchdashboards: { verify: ["cloudwatch-dashboards"], benchmark: [] },
  cloudwatchmetrics: { verify: ["cloudwatch-metrics"], benchmark: ["cloudwatch-metrics"] },
  cognito: { verify: ["cognito"], benchmark: ["cognito"] },
  cost: { verify: ["cost"], benchmark: ["cost-explorer"] },
  costexplorer: { verify: ["cost"], benchmark: ["cost-explorer"] },
  dynamodb: { verify: ["dynamodb"], benchmark: ["dynamodb"] },
  ec2: { verify: ["ec2"], benchmark: ["ec2"] },
  eventbridge: { verify: ["eventbridge"], benchmark: ["eventbridge"] },
  iam: { verify: ["iam"], benchmark: ["iam"] },
  kms: { verify: ["kms"], benchmark: ["kms"] },
  lambda: { verify: ["lambda"], benchmark: ["lambda"] },
  monitoring: {
    verify: ["cloudwatch-alarms", "cloudwatch-dashboards", "cloudwatch-metrics"],
    benchmark: ["cloudwatch-metrics"],
  },
  rds: { verify: ["rds"], benchmark: ["rds"] },
  route53: { verify: ["route53"], benchmark: ["route53"] },
  s3: { verify: ["s3"], benchmark: ["s3"] },
  schemas: { verify: [], benchmark: ["schemas"] },
  secretsmanager: { verify: ["secretsmanager"], benchmark: ["secretsmanager"] },
  ses: { verify: ["ses"], benchmark: ["ses"] },
  sns: { verify: ["sns"], benchmark: ["sns"] },
  sqs: { verify: ["sqs"], benchmark: ["sqs"] },
  ssm: { verify: ["ssm"], benchmark: ["ssm"] },
  vpc: { verify: ["vpc"], benchmark: ["vpc"] },
};

const DIR_ALIASES = {
  "cloudwatch-alarms": "cloudwatchalarms",
  "cloudwatch-dashboards": "cloudwatchdashboards",
  "cloudwatch-metrics": "cloudwatchmetrics",
  "cost-explorer": "costexplorer",
  secrets: "secretsmanager",
  postgresdb: "rds",
  proxydb: "rds",
  subnets: "vpc",
  "vpc-root": "vpc",
};

/** Terraform example folders that touch more than one service. */
const EXAMPLE_COMBOS = {
  "dynamodb-sqs": ["dynamodb", "sqs"],
  "s3-lambda": ["s3", "lambda"],
  "lambda-vpc-rds": ["lambda", "vpc", "rds"],
  "secretsmanager-lambda": ["secretsmanager", "lambda"],
};

const SHARED_BOTH = [
  /^runtime\/internal\/runtime\//,
  /^runtime\/internal\/protocol\//,
  /^runtime\/internal\/state\//,
  /^runtime\/internal\/contracts\//,
  /^runtime\/cmd\//,
  /^runtime\/go\.(mod|sum)$/,
];

const SHARED_BENCHMARK_FANOUT = [
  /^runtime\/scripts\/ci-per-service-benchmark-shards\.(mjs|json)$/,
];

const SHARED_VERIFY_ONLY = [
  /^runtime\/cli\//,
  /^runtime\/internal\/verify\/(compare|opmap|report)\//,
  /^runtime\/Dockerfile/,
  /^runtime\/\.dockerignore$/,
  /^runtime\/docker-compose/,
  /^runtime\/nodejs\//,
  /^runtime\/scripts\/ci-verify-smoke(-docker)?\.sh$/,
  /^runtime\/scripts\/ci-verify-services\.sh$/,
  /^runtime\/scripts\/ci-affected-services\.mjs$/,
  /^runtime\/scripts\/ci-per-service-benchmarks\.sh$/,
  /^\.github\/workflows\/ci\.yml$/,
];

/**
 * @param {string[]} files repo-relative paths
 * @returns {{ verify_services: string, benchmark_services: string }}
 */
export function classify(files) {
  let verifyAll = false;
  let benchmarkAll = false;
  /** @type {Set<string>} */
  const verify = new Set();
  /** @type {Set<string>} */
  const benchmark = new Set();

  for (const raw of files) {
    const file = raw.replace(/\\/g, "/").replace(/^\.\//, "");
    if (!file || file.endsWith(".md")) continue;
    if (SHARED_BOTH.some((re) => re.test(file))) {
      verifyAll = true;
      benchmarkAll = true;
      continue;
    }
    if (SHARED_BENCHMARK_FANOUT.some((re) => re.test(file))) {
      benchmarkAll = true;
      continue;
    }
    if (SHARED_VERIFY_ONLY.some((re) => re.test(file))) {
      verifyAll = true;
      continue;
    }
    // Any other package under internal/ is shared runtime code.
    if (/^runtime\/internal\/(?!services\/|verify\/)/.test(file)) {
      verifyAll = true;
      benchmarkAll = true;
      continue;
    }
    const hit = matchServicePath(file);
    if (!hit) continue;
    if (hit.allVerify) {
      verifyAll = true;
      continue;
    }
    for (const svc of hit.verify) verify.add(svc);
    for (const svc of hit.benchmark) benchmark.add(svc);
  }

  return {
    verify_services: verifyAll ? "all" : formatSet(verify),
    benchmark_services: benchmarkAll ? "all" : formatSet(benchmark),
  };
}

/**
 * @param {string} file
 * @returns {{ verify: string[], benchmark: string[], allVerify?: boolean } | null}
 */
function matchServicePath(file) {
  let kind = "";
  let dir = "";
  let m =
    /^runtime\/internal\/services\/([^/]+)\//.exec(file) ||
    /^runtime\/internal\/verify\/([^/]+)\//.exec(file);
  if (m) {
    kind = file.includes("/internal/services/") ? "services" : "verify";
    dir = m[1];
  } else if ((m = /^runtime\/benchmarks\/per-service\/([^/]+)\//.exec(file))) {
    kind = "benchmark";
    dir = m[1];
  } else if ((m = /^runtime\/examples\/terraform\/([^/]+)\//.exec(file))) {
    if (dir === ".terraform" || m[1] === ".terraform") return null;
    kind = "terraform";
    dir = m[1];
  } else {
    return null;
  }

  if (kind === "services" && dir === "ec2") {
    return { verify: ["ec2", "vpc"], benchmark: ["ec2", "ebs", "vpc"] };
  }
  if (kind === "benchmark" && dir === "ebs") {
    return { verify: ["ec2"], benchmark: ["ebs"] };
  }
  // Examples do not select benchmark catalogs. A Terraform-only diff stays out of
  // the runtime job (area detection drops examples/); catalogs run when service code moves.
  if (kind === "terraform" && Object.prototype.hasOwnProperty.call(EXAMPLE_COMBOS, dir)) {
    const verify = [];
    for (const name of EXAMPLE_COMBOS[dir]) {
      verify.push(...targetFor(name).verify);
    }
    return { verify, benchmark: [] };
  }
  if (kind === "terraform" && dir === "multi-root-green-path") {
    return { verify: [], benchmark: [], allVerify: true };
  }

  const target = targetFor(dir);
  if (!target) {
    // A service tree we do not recognise yet still has to run verify, or a new
    // package would skip the smoke that used to run for every runtime change.
    if (kind === "services" || kind === "verify") {
      return { verify: [], benchmark: [], allVerify: true };
    }
    return null;
  }
  if (kind === "terraform") {
    return { verify: target.verify, benchmark: [] };
  }
  return { verify: target.verify, benchmark: target.benchmark };
}

/** @param {string} dir @returns {Target | null} */
function targetFor(dir) {
  const key = DIR_ALIASES[dir] || dir;
  return SERVICE_TARGETS[key] || null;
}

/** @param {Set<string>} set */
function formatSet(set) {
  if (set.size === 0) return "none";
  return [...set].sort().join(",");
}

function readFiles(argv) {
  const paths = argv.filter((arg) => arg !== "--github-output");
  if (paths.length > 0) return paths;
  const stdin = fs.readFileSync(0, "utf8");
  return stdin.split(/\r?\n/).map((line) => line.trim()).filter(Boolean);
}

function main() {
  const githubOutput = process.argv.includes("--github-output");
  const result = classify(readFiles(process.argv.slice(2)));
  const lines = [
    `verify_services=${result.verify_services}`,
    `benchmark_services=${result.benchmark_services}`,
  ];
  const text = `${lines.join("\n")}\n`;
  if (githubOutput) {
    const dest = process.env.GITHUB_OUTPUT;
    if (!dest) {
      console.error("GITHUB_OUTPUT is not set");
      process.exit(1);
    }
    fs.appendFileSync(dest, text);
  }
  process.stdout.write(text);
}

const isDirect =
  process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url);
if (isDirect) {
  main();
}

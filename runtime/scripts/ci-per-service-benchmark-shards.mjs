#!/usr/bin/env node
/**
 * Shard definitions for CI per-service benchmarks. The union of every shard must
 * equal every runtime/benchmarks/per-service/<svc>/catalog.json folder.
 */
import { existsSync, readdirSync, readFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const scriptDir = path.dirname(fileURLToPath(import.meta.url));
const runtimeRoot = path.resolve(scriptDir, "..");
const configPath = path.join(scriptDir, "ci-per-service-benchmark-shards.json");

/** @returns {Set<string>} */
export function listCatalogServices() {
  const root = path.join(runtimeRoot, "benchmarks", "per-service");
  const out = new Set();
  for (const name of readdirSync(root, { withFileTypes: true })) {
    if (!name.isDirectory()) continue;
    const catalog = path.join(root, name.name, "catalog.json");
    if (existsSync(catalog)) {
      out.add(name.name);
    }
  }
  return out;
}

/** @returns {{ version: number, shards: { shard: number, services: string[] }[] }} */
export function loadShardConfig(file = configPath) {
  const data = JSON.parse(readFileSync(file, "utf8"));
  if (data.version !== 1 || !Array.isArray(data.shards)) {
    throw new Error(`${file}: invalid version or shards`);
  }
  return data;
}

/**
 * @param {{ shards: { shard: number, services: string[] }[] }} config
 * @returns {string[]}
 */
export function validateShardCoverage(config, catalog = listCatalogServices()) {
  const errors = [];
  const union = new Set();
  const seenShard = new Set();

  for (const row of config.shards) {
    if (seenShard.has(row.shard)) {
      errors.push(`duplicate shard id ${row.shard}`);
    }
    seenShard.add(row.shard);
    const local = new Set();
    for (const svc of row.services) {
      if (local.has(svc)) {
        errors.push(`shard ${row.shard}: duplicate service ${svc}`);
      }
      local.add(svc);
      if (union.has(svc)) {
        errors.push(`service ${svc} appears in more than one shard`);
      }
      union.add(svc);
      if (!catalog.has(svc)) {
        errors.push(`shard ${row.shard}: unknown or missing catalog for ${svc}`);
      }
    }
  }

  for (const svc of catalog) {
    if (!union.has(svc)) {
      errors.push(`catalog ${svc} is not assigned to any shard`);
    }
  }
  for (const svc of union) {
    if (!catalog.has(svc)) {
      errors.push(`shard lists ${svc} but no catalog.json exists`);
    }
  }
  return errors;
}

/**
 * @param {string} selection all|none|svc,svc
 * @param {string[]} shardServices
 * @returns {string}
 */
export function resolveShardSelection(selection, shardServices) {
  const shard = new Set(shardServices);
  if (!selection || selection === "none") {
    return "";
  }
  if (selection === "all") {
    return [...shard].sort().join(",");
  }
  const picked = selection
    .split(",")
    .map((s) => s.trim())
    .filter(Boolean)
    .filter((s) => shard.has(s));
  return [...new Set(picked)].sort().join(",");
}

function usage() {
  console.error("Usage: ci-per-service-benchmark-shards.mjs --check");
  console.error("       ci-per-service-benchmark-shards.mjs --resolve --selection <all|svc,...> --shard <n>");
  process.exit(2);
}

function main() {
  const args = process.argv.slice(2);
  if (args.includes("--check")) {
    const config = loadShardConfig();
    const errors = validateShardCoverage(config);
    if (errors.length) {
      for (const line of errors) {
        console.error(line);
      }
      process.exit(1);
    }
    console.log(`OK — ${config.shards.length} shards cover ${listCatalogServices().size} catalogs`);
    return;
  }

  const resolveIdx = args.indexOf("--resolve");
  if (resolveIdx !== -1) {
    const selIdx = args.indexOf("--selection");
    const shardIdx = args.indexOf("--shard");
    if (selIdx === -1 || shardIdx === -1) usage();
    const selection = args[selIdx + 1];
    const shardNum = Number(args[shardIdx + 1]);
    const config = loadShardConfig();
    const row = config.shards.find((s) => s.shard === shardNum);
    if (!row) {
      console.error(`unknown shard ${shardNum}`);
      process.exit(1);
    }
    const resolved = resolveShardSelection(selection, row.services);
    process.stdout.write(resolved);
    return;
  }

  usage();
}

const isDirect =
  process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url);
if (isDirect) {
  main();
}
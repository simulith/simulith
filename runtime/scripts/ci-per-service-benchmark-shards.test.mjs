import test from "node:test";
import assert from "node:assert/strict";
import {
  loadShardConfig,
  listCatalogServices,
  resolveShardSelection,
  validateShardCoverage,
} from "./ci-per-service-benchmark-shards.mjs";

test("shard union equals every per-service catalog", () => {
  const config = loadShardConfig();
  const errors = validateShardCoverage(config);
  assert.deepEqual(errors, []);
  const union = new Set(config.shards.flatMap((s) => s.services));
  assert.deepEqual(union, listCatalogServices());
});

test("resolve intersects diff selection with shard list", () => {
  const config = loadShardConfig();
  const shard3 = config.shards.find((s) => s.shard === 3);
  assert.ok(shard3);
  assert.equal(resolveShardSelection("sqs,ssm", shard3.services), "sqs");
  assert.equal(resolveShardSelection("all", shard3.services), shard3.services.slice().sort().join(","));
  assert.equal(resolveShardSelection("none", shard3.services), "");
});
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import test from "node:test";
import assert from "node:assert/strict";
import { classify } from "./ci-affected-services.mjs";

const scriptsDir = path.dirname(fileURLToPath(import.meta.url));

test("one service runs only that verify and catalog", () => {
  const got = classify(["runtime/internal/services/sqs/handler.go"]);
  assert.equal(got.verify_services, "sqs");
  assert.equal(got.benchmark_services, "sqs");
});

test("two services stay scoped", () => {
  const got = classify([
    "runtime/internal/services/sqs/handler.go",
    "runtime/internal/verify/ssm/scenarios.go",
  ]);
  assert.equal(got.verify_services, "sqs,ssm");
  assert.equal(got.benchmark_services, "sqs,ssm");
});

test("shared runtime runs every verify and every catalog", () => {
  const got = classify([
    "runtime/internal/services/sqs/handler.go",
    "runtime/internal/protocol/json.go",
  ]);
  assert.equal(got.verify_services, "all");
  assert.equal(got.benchmark_services, "all");
});

test("state, contracts, cmd, and go.mod are shared", () => {
  for (const file of [
    "runtime/internal/state/db.go",
    "runtime/internal/contracts/shape.go",
    "runtime/internal/runtime/server.go",
    "runtime/cmd/simulith/main.go",
    "runtime/go.mod",
    "runtime/go.sum",
  ]) {
    const got = classify([file]);
    assert.equal(got.verify_services, "all", file);
    assert.equal(got.benchmark_services, "all", file);
  }
});

test("cli, packaging, and ci.yml run every verify and no benchmark fan-out", () => {
  for (const file of [
    "runtime/cli/verify.go",
    "runtime/Dockerfile",
    "runtime/docker-compose.yml",
    "runtime/nodejs/package.json",
    "runtime/scripts/ci-verify-smoke.sh",
    "runtime/internal/verify/compare/diff.go",
    ".github/workflows/ci.yml",
  ]) {
    const got = classify([file]);
    assert.equal(got.verify_services, "all", file);
    assert.equal(got.benchmark_services, "none", file);
  }
});

test("docs and the external catalog do not select verify or benchmarks", () => {
  const got = classify([
    "runtime/docs/sqs.md",
    "runtime/benchmarks/external/catalog.json",
    "runtime/scripts/check-docs-parity-sync.py",
    "console/src/pages/SQS.tsx",
  ]);
  assert.equal(got.verify_services, "none");
  assert.equal(got.benchmark_services, "none");
});

test("ec2 handlers also cover vpc and ebs catalogs", () => {
  const got = classify(["runtime/internal/services/ec2/volumes.go"]);
  assert.equal(got.verify_services, "ec2,vpc");
  assert.equal(got.benchmark_services, "ebs,ec2,vpc");
});

test("verify/ec2 stays on ec2", () => {
  const got = classify(["runtime/internal/verify/ec2/scenarios.go"]);
  assert.equal(got.verify_services, "ec2");
  assert.equal(got.benchmark_services, "ec2");
});

test("monitoring maps to the three cloudwatch verify commands", () => {
  const got = classify(["runtime/internal/services/monitoring/alarms_params.go"]);
  assert.equal(
    got.verify_services,
    "cloudwatch-alarms,cloudwatch-dashboards,cloudwatch-metrics",
  );
  assert.equal(got.benchmark_services, "cloudwatch-metrics");
});

test("cost explorer uses verify cost and the cost-explorer catalog", () => {
  const got = classify(["runtime/internal/services/costexplorer/pricing.go"]);
  assert.equal(got.verify_services, "cost");
  assert.equal(got.benchmark_services, "cost-explorer");
});

test("schemas and cloudformation have catalogs and no CI verify command", () => {
  assert.deepEqual(classify(["runtime/internal/services/schemas/handler.go"]), {
    verify_services: "none",
    benchmark_services: "schemas",
  });
  assert.deepEqual(classify(["runtime/internal/services/cloudformation/handler.go"]), {
    verify_services: "none",
    benchmark_services: "cloudformation",
  });
});

test("an unmapped service package runs every verify", () => {
  const got = classify(["runtime/internal/services/newthing/handler.go"]);
  assert.equal(got.verify_services, "all");
  assert.equal(got.benchmark_services, "none");
});

test("terraform example folders map onto services", () => {
  const combo = classify(["runtime/examples/terraform/dynamodb-sqs/main.tf"]);
  assert.equal(combo.verify_services, "dynamodb,sqs");
  assert.equal(combo.benchmark_services, "none");
  const multi = classify(["runtime/examples/terraform/multi-root-green-path/main.tf"]);
  assert.equal(multi.verify_services, "all");
  assert.equal(multi.benchmark_services, "none");
});

test("per-service catalog touch selects that service", () => {
  const got = classify(["runtime/benchmarks/per-service/ebs/catalog.json"]);
  assert.equal(got.verify_services, "ec2");
  assert.equal(got.benchmark_services, "ebs");
});

test("benchmark shard config selects every catalog", () => {
  const got = classify(["runtime/scripts/ci-per-service-benchmark-shards.json"]);
  assert.equal(got.verify_services, "none");
  assert.equal(got.benchmark_services, "all");
});

test("classifier verify ids are a subset of HOST_VERIFY_SERVICES", () => {
  const shell = fs.readFileSync(path.join(scriptsDir, "ci-verify-services.sh"), "utf8");
  const block = shell.match(/HOST_VERIFY_SERVICES=\(([^)]*)\)/);
  assert.ok(block, "HOST_VERIFY_SERVICES block");
  const known = new Set(block[1].split(/\s+/).filter(Boolean));
  const samples = [
    "runtime/internal/services/sqs/x.go",
    "runtime/internal/services/ec2/x.go",
    "runtime/internal/services/monitoring/x.go",
    "runtime/internal/services/costexplorer/x.go",
    "runtime/internal/services/autoscaling/x.go",
    "runtime/internal/verify/cloudwatchmetrics/x.go",
    "runtime/examples/terraform/cloudwatch-alarms/main.tf",
    "runtime/examples/terraform/lambda-vpc-rds/main.tf",
  ];
  for (const file of samples) {
    const got = classify([file]);
    if (got.verify_services === "all" || got.verify_services === "none") continue;
    for (const svc of got.verify_services.split(",")) {
      assert.ok(known.has(svc), `${file} emitted unknown verify id ${svc}`);
    }
  }
});

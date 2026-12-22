import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { renderRoot, summarize, validateCatalog } from "./run-iac-corpus.mjs";

const catalogPath = path.join(
  path.dirname(fileURLToPath(import.meta.url)),
  "..",
  "benchmarks",
  "iac-corpus",
  "catalog.json",
);

const sample = {
  id: "terraform-aws-sqs",
  service: "sqs",
  url: "https://github.com/terraform-aws-modules/terraform-aws-sqs.git",
  sha: "debb3cbca57ace668e0b79d9708c7308bc591d44",
  module_hcl: "name = \"q\"\n",
};

test("catalog pins five public modules", async () => {
  const catalog = JSON.parse(await readFile(catalogPath, "utf8"));
  assert.deepEqual(validateCatalog(catalog), []);
});

test("catalog rejects a simulith url, a short sha, and a source override", () => {
  const catalog = {
    version: 1,
    modules: [
      { ...sample, url: "https://github.com/simulith/terraform-aws-sqs.git" },
      { ...sample, id: "ddb", service: "dynamodb", sha: "abc" },
      { ...sample, id: "s3", service: "s3", module_hcl: "source = \"../local\"\n" },
      { ...sample, id: "ssm", service: "ssm" },
      { ...sample, id: "sns", service: "sns" },
    ],
  };
  const errors = validateCatalog(catalog);
  assert.ok(errors.some((line) => line.includes("simulith org")));
  assert.ok(errors.some((line) => line.includes("sha")));
  assert.ok(errors.some((line) => line.includes("must not set source")));
});

test("root points the module at the pinned git ref and Simulith", () => {
  const files = renderRoot(sample, "http://127.0.0.1:4566");
  assert.match(files.main, /git::https:\/\/github.com\/terraform-aws-modules\/terraform-aws-sqs\.git\?ref=debb3cbca57ace668e0b79d9708c7308bc591d44/);
  assert.match(files.provider, /sqs = "http:\/\/127.0.0.1:4566"/);
  assert.match(files.provider, /s3_use_path_style\s+= true/);
  assert.doesNotMatch(files.main, /simulith-iac-corpus/);
});

test("summary counts failures per service", () => {
  const report = summarize([
    { id: "a", service: "sqs", apply: "pass", destroy: "pass" },
    { id: "b", service: "s3", apply: "fail", destroy: "pass", error: "boom" },
  ]);
  assert.equal(report.summary.passed, 1);
  assert.equal(report.summary.failed, 1);
  assert.equal(report.services.sqs.passed, 1);
  assert.equal(report.services.s3.failed, 1);
  assert.equal(report.services.s3.modules[0].error, "boom");
  assert.equal(report.services.dynamodb.passed, 0);
});

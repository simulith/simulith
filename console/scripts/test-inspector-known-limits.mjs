import assert from "node:assert/strict";
import {
  isFailedInspectorRequest,
  lookupKnownLimit,
} from "../src/lib/inspector-known-limits.mjs";

// Documented partial limit (CloudWatch Alarms)
const partial = lookupKnownLimit("cloudwatch", "PutMetricAlarm");
assert.ok(partial, "expected known limit for CloudWatch alarm operation");
assert.match(partial.message, /partial/i);
assert.match(partial.matrixUrl, /compatibility-matrix\.md#cloudwatch-metrics/);

assert.ok(lookupKnownLimit("cloudwatch", "Alarms"));
assert.ok(lookupKnownLimit("cloudwatch", "DescribeAlarms"));

// Available operation in the same matrix section — must not show limit phrase
assert.equal(lookupKnownLimit("cloudwatch", "PutMetricData"), null);

// Success responses are not "failed" requests
assert.equal(isFailedInspectorRequest({ statusCode: 200 }), false);
assert.equal(isFailedInspectorRequest({ statusCode: 404, error: "NotFound" }), true);

console.log("test-inspector-known-limits: OK");

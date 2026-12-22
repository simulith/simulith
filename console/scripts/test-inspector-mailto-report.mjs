import assert from "node:assert/strict";
import {
  buildInspectorFailureMailto,
  buildInspectorFailureReport,
  INSPECTOR_REPORT_EMAIL,
  shouldOfferFailureReport,
} from "../src/lib/inspector-mailto-report.mjs";

/** @param {string} href */
function parseMailto(href) {
  const match = href.match(/^mailto:([^?]+)\?(.*)$/);
  assert.ok(match, "expected mailto href");
  const params = new URLSearchParams(match[2]);
  return {
    to: match[1],
    subject: params.get("subject") ?? "",
    body: params.get("body") ?? "",
  };
}

const sensitiveReq = {
  statusCode: 500,
  service: "dynamodb",
  action: "GetItem",
  error: "ResourceNotFoundException: Requested resource not found",
  clientIp: "203.0.113.99",
  headers: { Authorization: "AWS4-HMAC-SHA256 secret" },
  requestBody: '{"TableName":"Music","Key":{"id":{"S":"x"}}}',
  responseBody: '{"__type":"ResourceNotFoundException","message":"table"}',
  path: "/",
  method: "POST",
  timestamp: new Date().toISOString(),
  durationMs: 12,
  id: "test",
};

assert.equal(shouldOfferFailureReport(sensitiveReq), true);
const href = buildInspectorFailureMailto(sensitiveReq, "0.300.0");
assert.ok(href);
const mail = parseMailto(href);
assert.equal(mail.to, INSPECTOR_REPORT_EMAIL);
assert.equal(mail.to, "simulithcloud@gmail.com");
assert.match(mail.body, /Simulith version: 0\.300\.0/);
assert.match(mail.body, /Service: dynamodb/);
assert.match(mail.body, /HTTP status: 500/);
assert.match(mail.body, /AWS error: ResourceNotFoundException/);
assert.doesNotMatch(mail.body, /203\.0\.113\.99/);
assert.doesNotMatch(mail.body, /Authorization/);
assert.doesNotMatch(mail.body, /Music/);
assert.doesNotMatch(mail.body, /"TableName"/);

const knownLimitReq = {
  ...sensitiveReq,
  service: "cloudwatch",
  action: "PutMetricAlarm",
  error: "AccessDenied",
};
assert.equal(shouldOfferFailureReport(knownLimitReq), false);
assert.equal(buildInspectorFailureMailto(knownLimitReq), null);

const report = buildInspectorFailureReport(sensitiveReq, "0.300.0");
assert.ok(report);
assert.match(report.gmailComposeHref, /^https:\/\/mail\.google\.com\/mail\/\?/);
assert.match(report.gmailComposeHref, /simulithcloud%40gmail\.com|to=simulithcloud/);

console.log("test-inspector-mailto-report: OK");

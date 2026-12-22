import pkg from "../../package.json" with { type: "json" };
import {
  isFailedInspectorRequest,
  lookupKnownLimit,
} from "./inspector-known-limits.mjs";

export const INSPECTOR_REPORT_EMAIL = "simulithcloud@gmail.com";
export const CONSOLE_PACKAGE_VERSION = pkg.version;

/**
 * @param {string | undefined} error
 * @returns {string | null}
 */
export function extractAwsErrorCode(error) {
  if (!error?.trim()) return null;
  const exception = error.match(/\b([A-Z][a-zA-Z0-9]*Exception)\b/);
  if (exception) return exception[1];
  const jsonType = error.match(/"(?:__type|Code)"\s*:\s*"([^"]+)"/);
  if (jsonType) return jsonType[1];
  return null;
}

/**
 * @param {{ service: string; action: string; statusCode: number; error?: string | null }} req
 */
export function shouldOfferFailureReport(req) {
  if (!isFailedInspectorRequest(req)) return false;
  if (lookupKnownLimit(req.service, req.action)) return false;
  return true;
}

/**
 * @param {{ service: string; action: string; statusCode: number; error?: string | null }} req
 * @param {string} [simulithVersion]
 * @returns {{ to: string; subject: string; body: string; mailtoHref: string } | null}
 */
export function buildInspectorFailureReport(req, simulithVersion = CONSOLE_PACKAGE_VERSION) {
  if (!shouldOfferFailureReport(req)) return null;

  const lines = [
    `Simulith version: ${simulithVersion}`,
    `Service: ${req.service}`,
    `Operation: ${req.action}`,
    `HTTP status: ${req.statusCode}`,
  ];

  const awsCode = extractAwsErrorCode(req.error);
  if (awsCode) {
    lines.push(`AWS error: ${awsCode}`);
  }
  if (req.error?.trim()) {
    lines.push(`Error: ${req.error.trim()}`);
  }

  const subject = `Simulith inspector failure: ${req.service} ${req.action}`;
  const body = lines.join("\n");
  const params = new URLSearchParams({ subject, body });
  const mailtoHref = `mailto:${INSPECTOR_REPORT_EMAIL}?${params.toString()}`;
  return {
    to: INSPECTOR_REPORT_EMAIL,
    subject,
    body,
    mailtoHref,
    gmailComposeHref: buildGmailComposeHref({
      to: INSPECTOR_REPORT_EMAIL,
      subject,
      body,
    }),
  };
}

/**
 * @param {{ to: string; subject: string; body: string }} fields
 * @returns {string}
 */
export function buildGmailComposeHref({ to, subject, body }) {
  const params = new URLSearchParams({
    view: "cm",
    fs: "1",
    to,
    su: subject,
    body,
  });
  return `https://mail.google.com/mail/?${params.toString()}`;
}

/**
 * @param {{ service: string; action: string; statusCode: number; error?: string | null }} req
 * @param {string} [simulithVersion]
 * @returns {string | null}
 */
export function buildInspectorFailureMailto(req, simulithVersion = CONSOLE_PACKAGE_VERSION) {
  return buildInspectorFailureReport(req, simulithVersion)?.mailtoHref ?? null;
}

/** @param {string} mailtoHref */
export function formatInspectorFailureReportPlainText(report) {
  return `To: ${report.to}\nSubject: ${report.subject}\n\n${report.body}`;
}

/**
 * Opens the OS mail client. Browsers (and embedded IDE webviews) often ignore
 * styled links; a synthetic anchor click or location assign is more reliable.
 * @param {string} mailtoHref
 */
/** Opens the OS default mail client. Must run from a direct user click (mailto: is blocked otherwise). */
export function openInspectorFailureMailto(mailtoHref) {
  if (typeof window === "undefined" || !mailtoHref) return;
  window.location.href = mailtoHref;
}

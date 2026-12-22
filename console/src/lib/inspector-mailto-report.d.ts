import type { InspectorRequest } from "@/services/admin";

export const INSPECTOR_REPORT_EMAIL: string;
export const CONSOLE_PACKAGE_VERSION: string;

export function extractAwsErrorCode(error: string | undefined): string | null;

export function shouldOfferFailureReport(req: InspectorRequest): boolean;

export type InspectorFailureReport = {
  to: string;
  subject: string;
  body: string;
  mailtoHref: string;
  gmailComposeHref: string;
};

export function buildGmailComposeHref(fields: {
  to: string;
  subject: string;
  body: string;
}): string;

export function buildInspectorFailureReport(
  req: InspectorRequest,
  simulithVersion?: string,
): InspectorFailureReport | null;

export function buildInspectorFailureMailto(
  req: InspectorRequest,
  simulithVersion?: string,
): string | null;

export function formatInspectorFailureReportPlainText(
  report: InspectorFailureReport,
): string;

export function openInspectorFailureMailto(mailtoHref: string): void;

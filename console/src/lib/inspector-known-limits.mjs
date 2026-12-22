import limitsData from "../data/inspector-known-limits.json" with { type: "json" };

/** @typedef {{ matrixSection: string; services: string[]; operation: string; status: string; message: string; matrixAnchor: string }} KnownLimitEntry */

/** @typedef {{ message: string; matrixUrl: string }} KnownLimitMatch */

/**
 * @param {string} action
 * @param {KnownLimitEntry} entry
 */
function actionMatchesLimit(action, entry) {
  const op = action.trim();
  if (!op) return false;
  if (op.localeCompare(entry.operation, undefined, { sensitivity: "accent" }) === 0) {
    return true;
  }
  if (entry.operation === "Alarms" && /alarm/i.test(op)) {
    return true;
  }
  return false;
}

/**
 * @param {string} service
 * @param {string} action
 * @returns {KnownLimitMatch | null}
 */
export function lookupKnownLimit(service, action) {
  const svc = service.trim().toLowerCase();
  if (!svc || !action?.trim()) return null;

  for (const entry of limitsData.entries) {
    const services = entry.services.map((s) => s.toLowerCase());
    if (!services.includes(svc)) continue;
    if (!actionMatchesLimit(action, entry)) continue;

    const anchor = entry.matrixAnchor?.trim();
    const base = limitsData.matrixUrl.replace(/\/$/, "");
    const matrixUrl = anchor ? `${base}#${anchor}` : base;
    return { message: entry.message, matrixUrl };
  }
  return null;
}

/**
 * @param {{ statusCode: number; error?: string | null }} req
 */
export function isFailedInspectorRequest(req) {
  return req.statusCode >= 400 || Boolean(req.error?.trim());
}

export { limitsData };

#!/usr/bin/env node
/**
 * All-in-one Compose smoke — single entry port + Console v2 contract.
 *
 * Prerequisites: stack running from runtime/
 *   docker compose -f docker-compose.all-in-one.yml up --build -d
 *
 *   node runtime/scripts/run-compose-all-in-one-smoke.mjs
 *   node runtime/scripts/run-compose-all-in-one-smoke.mjs --base http://127.0.0.1:9080
 */
import { spawnSync } from 'node:child_process';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(__dirname, '../..');

const args = process.argv.slice(2);
const baseIdx = args.indexOf('--base');
const demoBase = baseIdx >= 0 ? args[baseIdx + 1] : 'http://127.0.0.1:9080';
const demoPort = new URL(demoBase).port || '9080';

async function hostReachable(url, expectOk = true) {
  try {
    const res = await fetch(url, { signal: AbortSignal.timeout(5000) });
    return expectOk ? res.ok : !res.ok;
  } catch {
    return !expectOk;
  }
}

async function main() {
  console.log(`\n→ All-in-one Compose smoke (${demoBase})\n`);

  const health = await fetch(`${demoBase.replace(/\/$/, '')}/runtime/health`);
  if (!health.ok) throw new Error('runtime health via Console /runtime proxy failed');
  console.log('  runtime health via single entry port OK');

  const direct4566 = await hostReachable('http://127.0.0.1:4566/health', true);
  if (direct4566) {
    console.log('  note: :4566 is reachable (runtime-port overlay may be active)');
  } else {
    console.log('  :4566 not published on host (expected for default all-in-one)');
  }

  const consoleSmoke = path.join(repoRoot, 'runtime', 'scripts', 'run-console-v2-smoke.mjs');
  const r = spawnSync(process.execPath, [consoleSmoke, '--base', demoBase], {
    stdio: 'inherit',
    cwd: repoRoot,
  });
  if (r.status !== 0) {
    throw new Error('run-console-v2-smoke.mjs failed');
  }

  console.log(`\nAll-in-one smoke finished OK (entry port ${demoPort}).\n`);
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});

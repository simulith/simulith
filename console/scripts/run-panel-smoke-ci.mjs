#!/usr/bin/env node
/**
 * CI helper: boot runtime + Vite on dedicated ports (not Playwright's 14566/19080), run SDK smoke, exit.
 */
import { spawn } from 'node:child_process';
import { mkdirSync, unlinkSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const consoleRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const repoRoot = path.join(consoleRoot, '..');
const runtimePort = process.env.SIMULITH_PORT || '14567';
const consolePort = process.env.CONSOLE_SMOKE_PORT || '19081';
const runtimeURL = `http://127.0.0.1:${runtimePort}`;
const consoleURL = `http://127.0.0.1:${consolePort}`;
const statePath = path.join(consoleRoot, '.e2e-state', 'state.db');

const children = [];

function track(child) {
  children.push(child);
  return child;
}

async function waitFor(url, timeoutMs = 360_000) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    try {
      const res = await fetch(url);
      if (res.ok) return;
    } catch {
      /* retry */
    }
    await new Promise((resolve) => setTimeout(resolve, 500));
  }
  throw new Error(`timeout waiting for ${url}`);
}

async function shutdown() {
  for (const child of children) {
    if (child.exitCode != null || child.killed) continue;
    if (process.platform !== 'win32' && child.pid) {
      try {
        process.kill(-child.pid, 'SIGTERM');
      } catch {
        child.kill('SIGTERM');
      }
    } else {
      child.kill('SIGTERM');
    }
  }
  await new Promise((resolve) => setTimeout(resolve, 1500));
  for (const child of children) {
    if (child.exitCode != null || child.killed) continue;
    if (process.platform !== 'win32' && child.pid) {
      try {
        process.kill(-child.pid, 'SIGKILL');
      } catch {
        child.kill('SIGKILL');
      }
    } else {
      child.kill('SIGKILL');
    }
  }
}

process.on('SIGINT', shutdown);
process.on('SIGTERM', shutdown);

async function main() {
  const runtimeEnv = {
    ...process.env,
    SIMULITH_STATE_PATH: statePath,
    SIMULITH_HOST: '127.0.0.1',
    SIMULITH_PORT: runtimePort,
  };
  track(
    spawn('node', ['scripts/e2e-runtime-server.mjs'], {
      cwd: consoleRoot,
      env: runtimeEnv,
      stdio: 'inherit',
      detached: process.platform !== 'win32',
    }),
  );
  await waitFor(`${runtimeURL}/health`);

  const viteEnv = {
    ...process.env,
    VITE_RUNTIME_PROXY: runtimeURL,
    PORT: consolePort,
  };
  track(
    spawn('npx', ['vite', '--host', '127.0.0.1', '--port', consolePort, '--strictPort'], {
      cwd: consoleRoot,
      env: viteEnv,
      stdio: 'inherit',
      shell: true,
      detached: process.platform !== 'win32',
    }),
  );
  await waitFor(consoleURL);

  const smokeScript = path.join(repoRoot, 'runtime', 'scripts', 'run-console-v2-smoke.mjs');
  const smoke = spawn('node', [smokeScript, '--base', consoleURL], {
    cwd: repoRoot,
    stdio: 'inherit',
  });
  const code = await new Promise((resolve) => {
    smoke.on('exit', (exitCode) => resolve(exitCode ?? 1));
  });
  await shutdown();
  process.exit(code);
}

main().catch(async (err) => {
  console.error(err);
  await shutdown();
  process.exit(1);
});
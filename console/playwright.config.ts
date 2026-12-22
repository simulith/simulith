import path from 'node:path';

import { defineConfig, devices } from '@playwright/test';

const runtimePort = '14566';
const consolePort = '19080';
const runtimeURL = `http://127.0.0.1:${runtimePort}`;
const reelConsoleUrl = process.env.MARKETING_REEL_CONSOLE_URL?.replace(/\/$/, '');
const consoleURL = reelConsoleUrl ?? `http://127.0.0.1:${consolePort}`;
const statePath = path.join(process.cwd(), '.e2e-state', 'state.db');

function withEnv(extra: Record<string, string>): Record<string, string> {
  const base: Record<string, string> = {};
  for (const [key, value] of Object.entries(process.env)) {
    if (value !== undefined) {
      base[key] = value;
    }
  }
  return { ...base, ...extra };
}

// Bare `playwright test` (no --project) should match CI: chromium only unless E2E_WORKSHOP=1.
const ciChromiumOnly = process.env.CI === 'true' && process.env.E2E_WORKSHOP !== '1';

export default defineConfig({
  testDir: 'e2e',
  testIgnore: ciChromiumOnly ? ['**/workshop-full.spec.ts'] : undefined,
  fullyParallel: false,
  workers: 1,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,
  reporter: process.env.CI ? 'github' : 'list',
  timeout: 60_000,
  use: {
    baseURL: consoleURL,
    trace: 'on-first-retry',
    screenshot: 'only-on-failure',
  },
  projects: [
    {
      name: 'chromium',
      testIgnore: ['**/workshop-full.spec.ts'],
      use: { ...devices['Desktop Chrome'] },
    },
    {
      name: 'workshop',
      testMatch: ['**/workshop-full.spec.ts'],
      timeout: 60 * 60 * 1000,
      use: { ...devices['Desktop Chrome'] },
    },
  ],
  webServer: reelConsoleUrl
    ? undefined
    : [
        {
          command: 'node scripts/e2e-runtime-server.mjs',
          url: `${runtimeURL}/health`,
          reuseExistingServer: !process.env.CI,
          // Cold `go build` on a fresh module cache can exceed 3m (Windows / first CI run).
          timeout: 360_000,
          env: withEnv({
            SIMULITH_STATE_PATH: statePath,
            SIMULITH_HOST: '127.0.0.1',
            SIMULITH_PORT: runtimePort,
          }),
        },
        {
          command: `npx vite --host 127.0.0.1 --port ${consolePort} --strictPort`,
          url: `http://127.0.0.1:${consolePort}`,
          reuseExistingServer: !process.env.CI,
          timeout: 120_000,
          env: withEnv({
            VITE_RUNTIME_PROXY: runtimeURL,
          }),
        },
      ],
});

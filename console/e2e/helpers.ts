import { expect, type Locator, type Page } from '@playwright/test';

/** Demo metric fields formerly prefilled in CloudWatch Put metric dialog. */
export async function fillPutMetricDemoFields(
  dialog: Locator,
  namespace: string,
  metricName = 'Latency',
  value = '120',
): Promise<void> {
  await dialog.getByLabel('Namespace').fill(namespace);
  await dialog.getByLabel('Metric name').fill(metricName);
  await dialog.getByLabel('Value').fill(value);
}

/** Demo metric fields formerly prefilled in Create metric alarm dialog. */
export async function fillCreateAlarmDemoMetricFields(
  dialog: Locator,
  namespace = 'Simulith/Demo',
  metricName = 'Latency',
): Promise<void> {
  await dialog.getByLabel('Namespace').fill(namespace);
  await dialog.getByLabel('Metric name').fill(metricName);
}

/** Schedule expression formerly prefilled for EventBridge Create rule. */
export async function fillEventBridgeScheduleRule(
  dialog: Locator,
  expression = 'rate(5 minutes)',
): Promise<void> {
  await dialog.getByLabel('Schedule expression').fill(expression);
}

/** Direct AWS SDK traffic for e2e — must match `playwright.config.ts` runtime port (not :4566). */
export const e2eRuntimeEndpoint =
  process.env.AWS_ENDPOINT_URL ?? 'http://127.0.0.1:14566';

/** Resets runtime state from the dashboard so panel tests start empty. */
export async function resetRuntimeFromDashboard(page: Page): Promise<void> {
  await expect(async () => {
    await page.goto('/', { waitUntil: 'domcontentloaded' });
    await expect(page.getByRole('heading', { name: 'Dashboard' })).toBeVisible();
    await expect(page.getByRole('main').getByText('Connected', { exact: true })).toBeVisible();
  }).toPass({ timeout: 45_000 });

  await page.getByRole('button', { name: 'Reset local state' }).click();
  const resetDialog = page.getByRole('dialog', { name: 'Reset local state?' });
  await Promise.all([
    page.waitForResponse(
      (res) => res.url().includes('/_simulith/v1/reset') && res.status() === 200,
      { timeout: 60_000 },
    ),
    resetDialog.getByRole('button', { name: 'Reset state' }).click(),
  ]);
  await expect(page.getByText('Local runtime state reset')).toBeVisible({ timeout: 15_000 });
}

/** Loads the default demo fixture (see runtime/docs/seed.md). */
export async function seedDemoFromDashboard(page: Page): Promise<void> {
  await expect(async () => {
    await page.goto('/', { waitUntil: 'domcontentloaded' });
    await expect(page.getByRole('heading', { name: 'Dashboard' })).toBeVisible();
    await expect(page.getByRole('main').getByText('Connected', { exact: true })).toBeVisible();
  }).toPass({ timeout: 45_000 });

  await page.getByRole('button', { name: 'Seed demo data' }).click();
  const seedDialog = page.getByRole('dialog', { name: 'Seed demo data?' });
  await Promise.all([
    page.waitForResponse(
      (res) => res.url().includes('/_simulith/v1/seed') && res.status() === 200,
      { timeout: 180_000 },
    ),
    seedDialog.getByRole('button', { name: 'Seed data' }).click(),
  ]);
  // Seed applies a large fixture (RDS sidecar, etc.) — CI can exceed the default 5s locator timeout.
  await expect(page.getByText('Default demo fixture seeded successfully')).toBeVisible({
    timeout: 15_000,
  });
}

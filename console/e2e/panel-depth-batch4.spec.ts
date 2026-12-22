import { expect, test } from '@playwright/test';

import { resetRuntimeFromDashboard } from './helpers';

/** Gap B batch 4 — Route 53, ACM, CloudFront, Cognito, SES. */
test.describe('panel depth batch 4', () => {
  test.beforeEach(async ({ page }) => {
    await resetRuntimeFromDashboard(page);
  });

  test('Route 53 creates hosted zone', async ({ page }) => {
    const zoneName = `e2e-${Date.now()}.local`;

    await page.getByRole('link', { name: 'Route 53' }).first().click();
    await expect(page.getByRole('heading', { name: 'Route 53', exact: true }).first()).toBeVisible();

    await page.getByRole('button', { name: 'Create zone' }).click();
    const dialog = page.getByRole('dialog', { name: 'Create hosted zone' });
    await dialog.getByLabel('Zone name').fill(zoneName);
    await dialog.getByRole('button', { name: 'Create zone' }).click();

    await expect(page.getByText('Hosted zone created')).toBeVisible();
    await expect(page.locator('strong', { hasText: zoneName })).toBeVisible();
  });

  test('ACM requests certificate', async ({ page }) => {
    const domain = `e2e-acm-${Date.now()}.example.com`;

    await page.getByRole('link', { name: 'ACM' }).first().click();
    await expect(page.getByRole('heading', { name: 'ACM', exact: true }).first()).toBeVisible();

    await page.getByRole('button', { name: 'Request certificate' }).click();
    const dialog = page.getByRole('dialog', { name: 'Request certificate' });
    await dialog.getByLabel('Domain').fill(domain);
    await dialog.getByRole('button', { name: 'Request certificate' }).click();

    await expect(page.getByText(`Requested certificate for ${domain}`)).toBeVisible();
    await expect(page.getByRole('cell', { name: domain, exact: true }).getByText(domain)).toBeVisible();
  });

  test('CloudFront creates distribution', async ({ page }) => {
    await page.getByRole('link', { name: 'CloudFront' }).first().click();
    await expect(page.getByRole('heading', { name: 'CloudFront', exact: true }).first()).toBeVisible();

    await page.getByRole('button', { name: 'Create distribution' }).click();
    const dialog = page.getByRole('dialog', { name: 'Create distribution' });
    await dialog.getByRole('button', { name: 'Create distribution' }).click();

    const created = page.getByText(/^Created distribution /);
    await expect(created).toBeVisible();
    const domain = ((await created.textContent()) ?? '').replace(/^Created distribution\s+/, '').trim();
    await expect(page.locator('code', { hasText: domain }).first()).toBeVisible();
  });

  test('Cognito creates user pool', async ({ page }) => {
    const poolName = `E2ePool${Date.now()}`;

    await page.getByRole('link', { name: 'Cognito' }).first().click();
    await expect(page.getByRole('heading', { name: 'Cognito', exact: true }).first()).toBeVisible();

    await page.getByRole('button', { name: 'Create user pool' }).click();
    const dialog = page.getByRole('dialog', { name: 'Create user pool' });
    await dialog.getByLabel('User pool name').fill(poolName);
    await dialog.getByRole('button', { name: 'Create' }).click();

    await expect(page.getByText(`User pool ${poolName} created`)).toBeVisible();
    await expect(page.getByRole('cell', { name: poolName, exact: true }).getByText(poolName)).toBeVisible();
  });

  test('SES creates verified identity', async ({ page }) => {
    const email = `e2e-ses-${Date.now()}@example.com`;

    await page.getByRole('link', { name: 'SES' }).first().click();
    await expect(page.getByRole('heading', { name: 'SES', exact: true }).first()).toBeVisible();

    await page.getByRole('button', { name: 'Create identity' }).click();
    const dialog = page.getByRole('dialog', { name: 'Create identity' });
    await dialog.getByLabel('Email address or domain').fill(email);
    await dialog.getByRole('button', { name: 'Create' }).click();

    await expect(page.getByText(`Verified identity ${email} (local)`)).toBeVisible();
    await expect(page.getByRole('cell', { name: email, exact: true }).getByText(email)).toBeVisible();
  });
});
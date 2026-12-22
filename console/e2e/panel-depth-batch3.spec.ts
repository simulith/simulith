import { expect, test } from '@playwright/test';

import { resetRuntimeFromDashboard } from './helpers';

/** Gap B batch 3 — CloudWatch logs, IAM role, KMS key. */
test.describe('panel depth batch 3', () => {
  test.beforeEach(async ({ page }) => {
    await resetRuntimeFromDashboard(page);
  });

  test('CloudWatch creates log group', async ({ page }) => {
    const groupName = `/e2e/cw-${Date.now()}`;

    await page.getByRole('link', { name: 'CloudWatch' }).first().click();
    await expect(page.getByRole('heading', { name: 'CloudWatch', exact: true }).first()).toBeVisible();
    await expect(page.getByRole('tab', { name: 'Logs' })).toHaveAttribute('aria-selected', 'true');

    await page.getByRole('button', { name: 'Create log group' }).click();
    const dialog = page.getByRole('dialog', { name: 'Create log group' });
    await dialog.getByLabel('Log group name').fill(groupName);
    await dialog.getByRole('button', { name: 'Create' }).click();

    await expect(page.getByText(`Created log group ${groupName}`)).toBeVisible();
    await expect(page.getByRole('cell', { name: groupName, exact: true }).getByRole('code')).toBeVisible();

    await page.getByRole('button', { name: 'Delete log group' }).click();
    const deleteDialog = page.getByRole('dialog', { name: new RegExp(`Delete log group ${groupName}`) });
    await deleteDialog.getByRole('button', { name: 'Delete log group', exact: true }).click();
    await expect(page.getByText(`Deleted log group ${groupName}`)).toBeVisible();
    await expect(page.getByRole('cell', { name: groupName, exact: true })).toHaveCount(0);
  });

  test('IAM creates role', async ({ page }) => {
    const roleName = `E2eRole${Date.now()}`;

    await page.getByRole('link', { name: 'IAM' }).first().click();
    await expect(page.getByRole('heading', { name: 'IAM', exact: true }).first()).toBeVisible();

    await page.getByRole('button', { name: 'Create role' }).click();
    const dialog = page.getByRole('dialog', { name: 'Create role' });
    await dialog.getByLabel('Name').fill(roleName);
    await dialog.getByRole('button', { name: 'Create' }).click();

    await expect(page.getByText(`Role ${roleName} created`)).toBeVisible();
    await expect(page.getByRole('cell', { name: roleName, exact: true }).getByRole('code')).toBeVisible();
  });

  test('KMS creates customer managed key', async ({ page }) => {
    const alias = `e2e-kms-${Date.now()}`;

    await page.getByRole('link', { name: 'KMS' }).first().click();
    await expect(page.getByRole('heading', { name: 'KMS', exact: true }).first()).toBeVisible();

    await page.getByRole('button', { name: 'Create key' }).click();
    const dialog = page.getByRole('dialog', { name: 'Create key' });
    await dialog.getByLabel('Alias').fill(alias);
    await dialog.getByRole('button', { name: 'Create key' }).click();

    await expect(page.getByText('Key created')).toBeVisible();
    await expect(page.getByRole('cell', { name: `alias/${alias}`, exact: true }).getByRole('code')).toBeVisible();
  });
});
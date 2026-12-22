import { expect, test } from '@playwright/test';

import { fillEventBridgeScheduleRule, resetRuntimeFromDashboard } from './helpers';

/** Gap B batch 1 — primary create/read flows after route shells. */
test.describe('panel depth batch 1', () => {
  test.beforeEach(async ({ page }) => {
    await resetRuntimeFromDashboard(page);
  });

  test('S3 multipart upload for large object', async ({ page }) => {
    test.setTimeout(120_000);
    const bucketName = `e2e-s3-mp-${Date.now()}`;
    const objectKey = 'large.bin';

    await page.getByRole('link', { name: 'S3' }).first().click();
    await page.getByRole('button', { name: 'Create bucket' }).click();
    let dialog = page.getByRole('dialog', { name: 'Create bucket' });
    await dialog.locator('input[placeholder="my-bucket"]').fill(bucketName);
    await dialog.getByRole('button', { name: 'Create bucket' }).click();
    await expect(page.getByText(`Bucket ${bucketName} created`)).toBeVisible();
    await page.getByRole('button', { name: bucketName }).click();

    const fileInput = page.locator('input[type="file"]').first();
    await fileInput.setInputFiles({
      name: 'large.bin',
      mimeType: 'application/octet-stream',
      buffer: Buffer.alloc(6 * 1024 * 1024),
    });

    await expect(page.getByText(`Uploaded ${objectKey} (multipart)`)).toBeVisible({ timeout: 60_000 });
    await expect(page.getByText(objectKey, { exact: true })).toBeVisible();
  });

  test('S3 create bucket appears in list', async ({ page }) => {
    const bucketName = `e2e-s3-${Date.now()}`;

    await page.getByRole('link', { name: 'S3' }).first().click();
    await expect(page.getByRole('heading', { name: 'S3' })).toBeVisible();

    await page.getByRole('button', { name: 'Create bucket' }).click();
    const dialog = page.getByRole('dialog', { name: 'Create bucket' });
    await dialog.locator('input[placeholder="my-bucket"]').fill(bucketName);
    await dialog.getByRole('button', { name: 'Create bucket' }).click();

    await expect(page.getByText(`Bucket ${bucketName} created`)).toBeVisible();
    await expect(page.getByRole('button', { name: bucketName })).toBeVisible();
  });

  test('SNS create topic appears in list', async ({ page }) => {
    const topicName = `e2e-sns-${Date.now()}`;

    await page.getByRole('link', { name: 'SNS' }).first().click();
    await expect(page.getByRole('heading', { name: 'SNS' })).toBeVisible();

    await page.getByRole('button', { name: 'Create topic' }).click();
    const dialog = page.getByRole('dialog', { name: 'Create topic' });
    await dialog.getByLabel('Name').fill(topicName);
    await dialog.getByRole('button', { name: 'Create topic' }).click();

    await expect(page.getByText(`Created topic ${topicName}`)).toBeVisible();
    await expect(page.getByRole('cell', { name: topicName, exact: true }).first()).toBeVisible();
  });

  test('Billing loads cost estimate without error', async ({ page }) => {
    await page.getByRole('link', { name: 'Billing' }).first().click();
    await expect(page.getByRole('heading', { name: 'Billing' })).toBeVisible();
    await expect(page.getByText('Estimated total')).toBeVisible();
    await expect(page.getByText('Live', { exact: true })).toBeVisible({ timeout: 30_000 });
    await expect(page.getByText('Failed to load cost data')).toHaveCount(0);
  });

  test('Secrets Manager stores a new secret', async ({ page }) => {
    const secretName = `e2e/secret-${Date.now()}`;

    await page.getByRole('link', { name: 'Secrets Manager' }).first().click();
    await expect(page.getByRole('heading', { name: 'Secrets Manager' })).toBeVisible();

    await page.getByRole('button', { name: 'Store a new secret' }).click();
    const dialog = page.getByRole('dialog', { name: 'Store a new secret' });
    await dialog.getByLabel('Secret name').fill(secretName);
    await dialog.getByLabel('Secret value').fill('{"e2e":"playwright"}');
    await dialog.getByRole('button', { name: 'Store' }).click();

    await expect(page.getByText(`Secret ${secretName} stored`)).toBeVisible();
    await expect(page.getByRole('cell', { name: secretName, exact: true }).getByRole('code')).toBeVisible();
  });

  test('EventBridge create schedule rule appears in list', async ({ page }) => {
    const ruleName = `E2eRule${Date.now()}`;

    await page.getByRole('link', { name: 'EventBridge' }).first().click();
    await expect(page.getByRole('heading', { name: 'EventBridge' })).toBeVisible();

    await page.getByRole('button', { name: 'Create rule' }).click();
    const dialog = page.getByRole('dialog', { name: 'Create rule' });
    await dialog.getByLabel('Name').fill(ruleName);
    await fillEventBridgeScheduleRule(dialog);
    await dialog.getByRole('button', { name: 'Create rule' }).click();

    await expect(page.getByText(`Rule ${ruleName} created`)).toBeVisible();
    await expect(page.getByRole('cell', { name: ruleName, exact: true }).getByRole('code')).toBeVisible();
  });

  test('EventBridge creates and deletes custom event bus', async ({ page }) => {
    const busName = `e2e-bus-${Date.now()}`;

    await page.getByRole('link', { name: 'EventBridge' }).first().click();
    await expect(page.getByRole('heading', { name: 'EventBridge' })).toBeVisible();

    await page.getByRole('button', { name: 'Create event bus' }).click();
    const createDialog = page.getByRole('dialog', { name: 'Create event bus' });
    await createDialog.getByLabel('Name').fill(busName);
    await createDialog.getByRole('button', { name: 'Create', exact: true }).click();
    await expect(page.getByText(`Event bus ${busName} created`)).toBeVisible();
    const busRow = page.getByRole('row').filter({ hasText: busName });
    await expect(busRow.getByRole('code')).toBeVisible();

    await busRow.getByRole('button', { name: 'Delete event bus' }).click();
    const deleteDialog = page.getByRole('dialog', { name: new RegExp(`Delete event bus ${busName}`) });
    await deleteDialog.getByRole('button', { name: 'Delete event bus', exact: true }).click();
    await expect(page.getByText(`Event bus ${busName} deleted`)).toBeVisible();
    await expect(page.getByRole('row').filter({ hasText: busName })).toHaveCount(0);
  });

  test('API Gateway create REST API appears in list', async ({ page }) => {
    const apiName = `e2e-api-${Date.now()}`;

    await page.getByRole('link', { name: 'API Gateway' }).first().click();
    await expect(page.getByRole('heading', { name: 'API Gateway' })).toBeVisible();

    await page.getByRole('button', { name: 'Create API' }).click();
    const dialog = page.getByRole('dialog', { name: 'Create REST API' });
    await dialog.getByLabel('API name').fill(apiName);
    await dialog.getByRole('button', { name: 'Create API' }).click();

    await expect(page.getByText(`REST API "${apiName}" created`)).toBeVisible();
    await expect(page.locator('code').filter({ hasText: apiName })).toBeVisible();
  });
});
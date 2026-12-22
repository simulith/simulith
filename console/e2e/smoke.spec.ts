import { expect, test } from '@playwright/test';

import { resetRuntimeFromDashboard } from './helpers';

test('dashboard connects, reset clears state, and a queue can be created', async ({ page }) => {
  const queueName = `e2e-sqs-${Date.now()}`;

  await resetRuntimeFromDashboard(page);

  await page.getByRole('link', { name: 'SQS' }).first().click();
  await expect(page.getByRole('heading', { name: 'SQS' })).toBeVisible();
  await expect(page.getByText('No queues')).toBeVisible();

  await page.getByRole('button', { name: 'Create queue' }).click();
  const createDialog = page.getByRole('dialog', { name: 'Create queue' });
  await createDialog.getByLabel('Name').fill(queueName);
  await createDialog.getByRole('button', { name: 'Create queue' }).click();

  await expect(page.getByText(`Queue ${queueName} created`)).toBeVisible();
  await expect(page.locator('td').filter({ hasText: queueName })).toBeVisible();
});

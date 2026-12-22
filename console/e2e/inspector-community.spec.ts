import { expect, test } from '@playwright/test';

import { resetRuntimeFromDashboard } from './helpers';

test('inspector offers mailto report for an undocumented failure', async ({ page, request }) => {
  await resetRuntimeFromDashboard(page);

  const failRes = await request.post('/runtime/', {
    headers: {
      'Content-Type': 'application/x-amz-json-1.0',
      'X-Amz-Target': 'DynamoDB_20120810.GetItem',
    },
    data: {
      TableName: 'e2e-inspector-no-such-table',
      Key: { id: { S: 'smoke' } },
    },
  });
  expect(failRes.status()).toBeGreaterThanOrEqual(400);

  await page.goto('/inspector');
  await expect(page.getByRole('heading', { name: 'Request Inspector' })).toBeVisible();

  const row = page
    .locator('tbody tr')
    .filter({ hasText: /GetItem/i })
    .filter({ hasText: /dynamodb/i })
    .first();
  await expect(row).toBeVisible({ timeout: 15_000 });
  await row.click();

  const reportBlock = page.getByTestId('inspector-failure-report');
  await expect(reportBlock).toBeVisible();
  await expect(page.getByTestId('inspector-failure-compose')).toBeVisible();
  await expect(page.getByRole('button', { name: 'Open in Gmail' })).toBeVisible();
  const href = await reportBlock.getAttribute('data-mailto-href');
  expect(href).toMatch(/^mailto:simulithcloud@gmail.com/i);
  const decoded = decodeURIComponent(href ?? '');
  expect(decoded).toMatch(/dynamodb/i);
  expect(decoded).not.toMatch(/e2e-inspector-no-such-table|"S":"smoke"/);
  expect(decoded).not.toMatch(/127\.0\.0\.1|Authorization|request body/i);
});

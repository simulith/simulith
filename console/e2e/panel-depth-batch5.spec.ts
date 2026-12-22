import { expect, test } from '@playwright/test';

import {
  fillCreateAlarmDemoMetricFields,
  fillPutMetricDemoFields,
  resetRuntimeFromDashboard,
} from './helpers';

const VERIFY_REPORT_JSON = JSON.stringify({
  version: 1,
  service: 'sqs',
  mode: 'parity',
  timestamp: '2026-11-20T12:00:00.000Z',
  summary: { total: 1, passed: 1, failed: 0, compatibilityPercent: 100 },
  scenarios: [{ name: 'e2e panel depth', passed: true }],
});

/** Gap B batch 5 — RDS, CloudFormation, Verify, CloudWatch (Metrics/Alarms/Dashboards/Insights). */
test.describe('panel depth batch 5', () => {
  test.beforeEach(async ({ page }) => {
    await resetRuntimeFromDashboard(page);
  });

  test('RDS creates database instance', async ({ page }) => {
    test.setTimeout(120_000);
    const dbId = `e2edb${Date.now()}`;

    await page.getByRole('link', { name: 'RDS' }).first().click();
    await expect(page.getByRole('heading', { name: 'RDS', exact: true }).first()).toBeVisible();

    await page.getByRole('button', { name: 'Create database' }).click();
    const dialog = page.getByRole('dialog', { name: 'Create database' });
    await dialog.getByLabel('DB instance identifier').fill(dbId);
    await dialog.getByLabel('Master password').fill('E2ePwdLocal1!');
    await dialog.getByRole('button', { name: 'Create' }).click();

    await expect(page.getByText(`Database ${dbId} created`)).toBeVisible({ timeout: 60_000 });
    await expect(page.getByRole('cell', { name: dbId, exact: true }).getByText(dbId)).toBeVisible();
  });

  test('CloudFormation creates stack from template', async ({ page }) => {
    test.setTimeout(180_000);
    const stackName = `E2eStack${Date.now()}`;
    const minimalTemplate = JSON.stringify({
      Resources: {
        E2eWait: { Type: 'AWS::CloudFormation::WaitConditionHandle' },
      },
    });

    await page.getByRole('link', { name: 'CloudFormation' }).first().click();
    await expect(page.getByRole('heading', { name: 'CloudFormation', exact: true }).first()).toBeVisible();

    await page.getByRole('button', { name: 'Create stack' }).click();
    const dialog = page.getByRole('dialog', { name: 'Create stack' });
    await dialog.getByLabel('Stack name').fill(stackName);
    await dialog.getByLabel('Template (JSON)').fill(minimalTemplate);
    await dialog.getByLabel('Parameters (JSON)').fill('{}');
    await dialog.getByRole('button', { name: 'Create stack' }).click();

    await expect(page.getByText(`Stack ${stackName} created`)).toBeVisible({ timeout: 120_000 });
    await expect(page.locator('code', { hasText: stackName })).toBeVisible();
  });

  test('Verify imports pasted compatibility JSON', async ({ page }) => {
    await page.getByRole('link', { name: 'Verify' }).first().click();
    await expect(page.getByRole('heading', { name: 'Verify', exact: true }).first()).toBeVisible();

    await page.getByPlaceholder('{"version": 1, "service": "dynamodb", ...}').fill(VERIFY_REPORT_JSON);
    await page.getByRole('button', { name: 'Import JSON' }).click();

    await expect(page.getByText('Loaded sqs report from JSON')).toBeVisible();
    await expect(page.getByText('All passed')).toBeVisible();
  });

  test('CloudWatch Metrics publishes datapoint', async ({ page }) => {
    const namespace = `Simulith/E2e${Date.now()}`;

    await page.getByRole('link', { name: 'CloudWatch' }).first().click();
    await expect(page.getByRole('heading', { name: 'CloudWatch', exact: true }).first()).toBeVisible();
    await page.getByRole('tab', { name: 'Metrics' }).click();

    await page.getByRole('button', { name: 'Put metric data' }).click();
    const dialog = page.getByRole('dialog', { name: 'Put metric data' });
    await fillPutMetricDemoFields(dialog, namespace);
    await dialog.getByRole('button', { name: 'Put' }).click();

    await expect(page.getByText('Metric datapoint published')).toBeVisible();
    await expect(page.getByLabel('Select metric')).toContainText(namespace, { timeout: 15_000 });
    await expect(page.getByRole('cell', { name: /\d{2}:\d{2}:\d{2}/ }).first()).toBeVisible({
      timeout: 15_000,
    });
  });

  test('CloudWatch Alarms creates metric alarm', async ({ page }) => {
    const alarmName = `e2e-alarm-${Date.now()}`;

    await page.getByRole('link', { name: 'CloudWatch' }).first().click();
    await page.getByRole('tab', { name: 'Alarms' }).click();

    await page.getByRole('button', { name: 'Create alarm' }).click();
    const dialog = page.getByRole('dialog', { name: 'Create metric alarm' });
    await dialog.getByLabel('Alarm name').fill(alarmName);
    await fillCreateAlarmDemoMetricFields(dialog);
    await dialog.getByRole('button', { name: 'Create' }).click();

    await expect(page.getByText(`Alarm ${alarmName} created`)).toBeVisible();
    await expect(page.getByRole('cell', { name: alarmName, exact: true }).getByText(alarmName)).toBeVisible();
  });

  test('CloudWatch Alarms sets alarm state manually', async ({ page }) => {
    // Avoid "alarm" in the name — Playwright text matchers are case-insensitive and match ALARM.
    const alarmName = `e2e-cwst-${Date.now()}`;

    await page.getByRole('link', { name: 'CloudWatch' }).first().click();
    await page.getByRole('tab', { name: 'Alarms' }).click();

    await page.getByRole('button', { name: 'Create alarm' }).click();
    const createDialog = page.getByRole('dialog', { name: 'Create metric alarm' });
    await createDialog.getByLabel('Alarm name').fill(alarmName);
    await fillCreateAlarmDemoMetricFields(createDialog);
    await createDialog.getByRole('button', { name: 'Create' }).click();
    await expect(page.getByText(`Alarm ${alarmName} created`)).toBeVisible();
    await page.getByRole('cell', { name: alarmName, exact: true }).click();

    await page.locator('.panel-stack').getByRole('button', { name: 'Set state' }).click();
    const stateDialog = page.getByRole('dialog', { name: 'Set alarm state' });
    await stateDialog.getByLabel('State value').selectOption('ALARM');
    await stateDialog.getByRole('button', { name: 'Set state' }).click();

    await expect(page.getByText(`Alarm ${alarmName} set to ALARM`)).toBeVisible();
    const dataRow = page.locator('tr.clickable-row').filter({
      has: page.locator('code', { hasText: alarmName }),
    });
    await expect(dataRow.locator('.status-badge')).toHaveText('ALARM');
  });

  test('CloudWatch Alarms stores SNS alarm action ARN', async ({ page }) => {
    const topicName = `e2e-cw-sns-${Date.now()}`;
    const alarmName = `e2e-alarm-sns-${Date.now()}`;

    await page.getByRole('link', { name: 'SNS' }).first().click();
    await page.getByRole('button', { name: 'Create topic' }).click();
    let dialog = page.getByRole('dialog', { name: 'Create topic' });
    await dialog.getByLabel('Name').fill(topicName);
    await dialog.getByRole('button', { name: 'Create topic' }).click();
    await expect(page.getByText(`Created topic ${topicName}`)).toBeVisible();
    const topicArn = await page
      .getByRole('row')
      .filter({ hasText: topicName })
      .locator('code')
      .nth(1)
      .innerText();

    await page.getByRole('link', { name: 'CloudWatch' }).first().click();
    await page.getByRole('tab', { name: 'Alarms' }).click();
    await page.getByRole('button', { name: 'Create alarm' }).click();
    dialog = page.getByRole('dialog', { name: 'Create metric alarm' });
    await dialog.getByLabel('Alarm name').fill(alarmName);
    await fillCreateAlarmDemoMetricFields(dialog);
    await dialog.getByLabel('Alarm SNS action').selectOption(topicArn);
    await dialog.getByRole('button', { name: 'Create' }).click();
    await expect(page.getByText(`Alarm ${alarmName} created`)).toBeVisible();
    await expect(page.getByText(topicArn)).toBeVisible();
  });

  test('CloudWatch Alarms stores InsufficientDataActions SNS ARN', async ({ page }) => {
    const topicName = `e2e-cw-idata-${Date.now()}`;
    const alarmName = `e2e-alarm-idata-${Date.now()}`;

    await page.getByRole('link', { name: 'SNS' }).first().click();
    await page.getByRole('button', { name: 'Create topic' }).click();
    let dialog = page.getByRole('dialog', { name: 'Create topic' });
    await dialog.getByLabel('Name').fill(topicName);
    await dialog.getByRole('button', { name: 'Create topic' }).click();
    await expect(page.getByText(`Created topic ${topicName}`)).toBeVisible();
    const topicArn = await page
      .getByRole('row')
      .filter({ hasText: topicName })
      .locator('code')
      .nth(1)
      .innerText();

    await page.getByRole('link', { name: 'CloudWatch' }).first().click();
    await page.getByRole('tab', { name: 'Alarms' }).click();
    await page.getByRole('button', { name: 'Create alarm' }).click();
    dialog = page.getByRole('dialog', { name: 'Create metric alarm' });
    await dialog.getByLabel('Alarm name').fill(alarmName);
    await fillCreateAlarmDemoMetricFields(dialog);
    await dialog.getByLabel('Insufficient data SNS action').selectOption(topicArn);
    await dialog.getByRole('button', { name: 'Create' }).click();
    await expect(page.getByText(`Alarm ${alarmName} created`)).toBeVisible();
    await expect(page.getByText(topicArn)).toBeVisible();
  });

  test('CloudWatch Dashboards creates dashboard', async ({ page }) => {
    const dashboardName = `e2e-dash-${Date.now()}`;

    await page.getByRole('link', { name: 'CloudWatch' }).first().click();
    await page.getByRole('tab', { name: 'Dashboards' }).click();

    await page.getByRole('button', { name: 'Create dashboard' }).click();
    const dialog = page.getByRole('dialog', { name: 'Create dashboard' });
    await dialog.getByLabel('Dashboard name').fill(dashboardName);
    await dialog.getByRole('button', { name: 'Create' }).click();

    await expect(page.getByText(`Dashboard ${dashboardName} created`)).toBeVisible();
    await expect(page.getByRole('cell', { name: dashboardName, exact: true })).toBeVisible();
  });

  test('CloudWatch Insights runs query on log group', async ({ page }) => {
    const groupName = `/e2e/insights-${Date.now()}`;

    await page.getByRole('link', { name: 'CloudWatch' }).first().click();
    await page.getByRole('tab', { name: 'Logs' }).click();
    await page.getByRole('button', { name: 'Create log group' }).click();
    let dialog = page.getByRole('dialog', { name: 'Create log group' });
    await dialog.getByLabel('Log group name').fill(groupName);
    await dialog.getByRole('button', { name: 'Create' }).click();
    await expect(page.getByText(`Created log group ${groupName}`)).toBeVisible();

    await page.getByRole('tab', { name: 'Insights' }).click();
    await page.getByRole('button', { name: 'Run query' }).click();

    await expect(page.getByText(/^Query Complete/)).toBeVisible({ timeout: 15_000 });
  });
});
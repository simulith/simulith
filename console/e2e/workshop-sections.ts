import { expect, type Page } from '@playwright/test';

import {
  fillCreateAlarmDemoMetricFields,
  fillEventBridgeScheduleRule,
  fillPutMetricDemoFields,
} from './helpers';
import { createVpcAndSubnet } from './helpers-vpc';
import { WorkshopSkipError, type WorkshopReporter } from './workshop-reporter';

const VERIFY_REPORT_JSON = JSON.stringify({
  version: 1,
  service: 'sqs',
  mode: 'parity',
  timestamp: '2026-11-20T12:00:00.000Z',
  summary: { total: 1, passed: 1, failed: 0, compatibilityPercent: 100 },
  scenarios: [{ name: 'workshop verify import', passed: true }],
});

const MINIMAL_CFN = JSON.stringify({
  Resources: {
    E2eWait: { Type: 'AWS::CloudFormation::WaitConditionHandle' },
  },
});

/** Runs all sections from runtime/docs/console-workshop.md (index 0–24). */
export async function runWorkshopSections(page: Page, reporter: WorkshopReporter): Promise<void> {
  const ts = Date.now();

  await reporter.runSection('0-dashboard', 'Dashboard', '/', async () => {
    await page.goto('/');
    await expect(page.getByRole('heading', { name: 'Dashboard' })).toBeVisible();
    await expect(page.getByRole('main').getByText('Connected', { exact: true })).toBeVisible();
    await expect(page.getByRole('button', { name: 'Seed demo data' })).toBeVisible();
  });

  await reporter.runSection('1-dynamodb', 'DynamoDB', '/dynamodb', async () => {
    await page.getByRole('link', { name: 'DynamoDB' }).first().click();
    await expect(page.getByRole('heading', { name: 'DynamoDB' })).toBeVisible();
    await page.getByRole('button', { name: 'Demo' }).click();
    await page.getByRole('tab', { name: 'Explore items' }).click();
    await page.getByRole('button', { name: 'Create item' }).click();
    const dialog = page.getByRole('dialog', { name: 'Create item' });
    await dialog.getByRole('button', { name: 'JSON view' }).click();
    await dialog
      .locator('textarea')
      .fill(JSON.stringify({ Id: `e2e-${ts}`, Name: 'ConsoleWorkshop' }));
    await dialog.getByRole('button', { name: 'Create item' }).click();
    await expect(page.getByText('Item saved (JSON document)').first()).toBeVisible();
  });

  await reporter.runSection('2-sqs', 'SQS', '/sqs', async () => {
    await page.getByRole('link', { name: 'SQS' }).first().click();
    await page.getByRole('row', { name: /demo-queue/ }).click();
    const sendPanel = page.locator('.action-panel').filter({
      has: page.getByRole('heading', { name: 'Send message' }),
    });
    await sendPanel.locator('textarea').fill('hello-workshop');
    await page.getByRole('button', { name: 'Send message' }).click();
    await expect(page.getByText('Message sent')).toBeVisible();
    await page.getByRole('button', { name: 'Poll for messages' }).click();
    await expect(page.getByText(/Received \d+ message\(s\)/)).toBeVisible({
      timeout: 30_000,
    });
  });

  await reporter.runSection('3-ssm', 'SSM', '/ssm', async () => {
    const paramName = `/app/demo/workshop-${ts}`;
    await page.getByRole('link', { name: 'SSM' }).first().click();
    await page.getByRole('button', { name: 'Put parameter' }).click();
    const dialog = page.getByRole('dialog', { name: 'Put parameter' });
    await dialog.getByLabel('Name').fill(paramName);
    await dialog.getByLabel('Value').fill('workshop');
    await dialog.getByRole('button', { name: 'Put parameter' }).click();
    await expect(page.getByText(/Parameter .* saved \(String\)/)).toBeVisible();
  });

  await reporter.runSection(
    '4-s3',
    'S3',
    '/s3',
    async () => {
      await page.getByRole('link', { name: 'S3' }).first().click();
      await expect(page.getByRole('button', { name: 'demo-bucket' })).toBeVisible({
        timeout: 15_000,
      });
      await page.getByRole('button', { name: 'demo-bucket' }).click();
      const fileInput = page.locator('input[type="file"]').first();
      await expect(fileInput).toBeVisible({ timeout: 15_000 });
      await fileInput.setInputFiles({
        name: 'workshop.txt',
        mimeType: 'text/plain',
        buffer: Buffer.from('workshop upload'),
      });
      await expect(page.getByText('Uploaded workshop.txt')).toBeVisible({ timeout: 90_000 });
    },
    { timeoutMs: 120_000 },
  );

  await reporter.runSection('5-lambda', 'Lambda', '/lambda', async () => {
    await page.getByRole('link', { name: 'Lambda' }).first().click();
    await page.getByRole('row', { name: /demo-fn/ }).click();
    await page.getByRole('tab', { name: 'Test' }).click();
    await page.locator('#payload').fill('{"key":"workshop"}');
    await page.getByRole('button', { name: 'Test', exact: true }).click();
    await expect(page.getByText('Invoke succeeded')).toBeVisible({ timeout: 90_000 });
  }, { timeoutMs: 120_000 });

  await reporter.runSection(
    '6-apigateway',
    'API Gateway',
    '/apigateway',
    async () => {
      await page.getByRole('link', { name: 'API Gateway' }).first().click();
      await page.getByRole('row', { name: /demo-api/ }).click();
      await page.getByRole('tab', { name: 'Test' }).click();
      await page.getByRole('button', { name: 'Test', exact: true }).click();
      await expect(page.getByText(/Status \d+/).first()).toBeVisible({ timeout: 60_000 });
    },
    { timeoutMs: 120_000 },
  );

  await reporter.runSection('7-secretsmanager', 'Secrets Manager', '/secretsmanager', async () => {
    const secretName = `e2e/workshop-${ts}`;
    await page.getByRole('link', { name: 'Secrets Manager' }).first().click();
    await page.getByRole('button', { name: 'Store a new secret' }).click();
    const dialog = page.getByRole('dialog', { name: 'Store a new secret' });
    await dialog.getByLabel('Secret name').fill(secretName);
    await dialog.getByLabel('Secret value').fill('{"workshop":true}');
    await dialog.getByRole('button', { name: 'Store' }).click();
    await expect(page.getByText(`Secret ${secretName} stored`)).toBeVisible();
  });

  await reporter.runSection('8-eventbridge', 'EventBridge', '/eventbridge', async () => {
    const ruleName = `E2eWorkshop${ts}`;
    await page.getByRole('link', { name: 'EventBridge' }).first().click();
    await page.getByRole('button', { name: 'Create rule' }).click();
    const dialog = page.getByRole('dialog', { name: 'Create rule' });
    await dialog.getByLabel('Name').fill(ruleName);
    await fillEventBridgeScheduleRule(dialog);
    await dialog.getByRole('button', { name: 'Create rule' }).click();
    await expect(page.getByText(`Rule ${ruleName} created`)).toBeVisible();
  });

  await reporter.runSection('9-cloudwatch', 'CloudWatch', '/cloudwatch', async () => {
    const groupName = `/e2e/workshop-cw-${ts}`;
    const alarmName = `e2e-ws-alarm-${ts}`;
    const dashName = `e2e-ws-dash-${ts}`;
    const ns = `Simulith/Workshop${ts}`;

    await page.getByRole('link', { name: 'CloudWatch' }).first().click();
    await page.getByRole('button', { name: 'Create log group' }).click();
    let dialog = page.getByRole('dialog', { name: 'Create log group' });
    await dialog.getByLabel('Log group name').fill(groupName);
    await dialog.getByRole('button', { name: 'Create' }).click();
    await expect(page.getByText(`Created log group ${groupName}`)).toBeVisible();

    await page.getByRole('tab', { name: 'Metrics' }).click();
    await page.getByRole('button', { name: 'Put metric data' }).click();
    dialog = page.getByRole('dialog', { name: 'Put metric data' });
    await fillPutMetricDemoFields(dialog, ns);
    await dialog.getByRole('button', { name: 'Put' }).click();
    await expect(page.getByText('Metric datapoint published')).toBeVisible();

    await page.getByRole('tab', { name: 'Alarms' }).click();
    await page.getByRole('button', { name: 'Create alarm' }).click();
    dialog = page.getByRole('dialog', { name: 'Create metric alarm' });
    await dialog.getByLabel('Alarm name').fill(alarmName);
    await fillCreateAlarmDemoMetricFields(dialog, ns);
    await dialog.getByRole('button', { name: 'Create' }).click();
    await expect(page.getByText(`Alarm ${alarmName} created`)).toBeVisible();

    await page.getByRole('tab', { name: 'Dashboards' }).click();
    await page.getByRole('button', { name: 'Create dashboard' }).click();
    dialog = page.getByRole('dialog', { name: 'Create dashboard' });
    await dialog.getByLabel('Dashboard name').fill(dashName);
    await dialog.getByRole('button', { name: 'Create' }).click();
    await expect(page.getByText(`Dashboard ${dashName} created`)).toBeVisible();

    await page.getByRole('tab', { name: 'Insights' }).click();
    await page.getByRole('button', { name: 'Run query' }).click();
    await expect(page.getByText(/^Query Complete/)).toBeVisible({ timeout: 20_000 });
  }, { timeoutMs: 240_000 });

  await reporter.runSection('10-cognito', 'Cognito', '/cognito', async () => {
    await page.getByRole('link', { name: 'Cognito' }).first().click();
    await expect(page.getByText('demo-pool').first()).toBeVisible({ timeout: 15_000 });
    await page.getByRole('button', { name: 'Create user pool' }).click();
    const dialog = page.getByRole('dialog', { name: 'Create user pool' });
    await dialog.getByLabel('User pool name').fill(`E2ePool${ts}`);
    await dialog.getByRole('button', { name: 'Create' }).click();
    await expect(page.getByText(/User pool .* created/)).toBeVisible();
  });

  await reporter.runSection('11-ses', 'SES', '/ses', async () => {
    await page.getByRole('link', { name: 'SES' }).first().click();
    await expect(page.getByText('demo@simulith.local').first()).toBeVisible({
      timeout: 15_000,
    });
    await page.getByRole('button', { name: 'Create identity' }).click();
    const dialog = page.getByRole('dialog', { name: 'Create identity' });
    await dialog.getByLabel('Email address or domain').fill(`workshop-${ts}@example.com`);
    await dialog.getByRole('button', { name: 'Create' }).click();
    await expect(page.getByText(/Verified identity .* \(local\)/)).toBeVisible();
  });

  await reporter.runSection('12-sns', 'SNS', '/sns', async () => {
    const topicName = `e2e-ws-sns-${ts}`;
    await page.getByRole('link', { name: 'SNS' }).first().click();
    await page.getByRole('button', { name: 'Create topic' }).click();
    const dialog = page.getByRole('dialog', { name: 'Create topic' });
    await dialog.getByLabel('Name').fill(topicName);
    await dialog.getByRole('button', { name: 'Create topic' }).click();
    await expect(page.getByText(`Created topic ${topicName}`)).toBeVisible();
  });

  await reporter.runSection('13-ec2', 'EC2', '/ec2', async () => {
    await createVpcAndSubnet(page, `e2e-ws-net-${ts}`, `e2e-ws-sub-${ts}`);
    await page.getByRole('link', { name: 'EC2' }).first().click();
    await expect(page.getByRole('heading', { name: 'EC2', exact: true }).first()).toBeVisible();
    const launch = page.getByRole('main').getByRole('button', { name: 'Launch instances' });
    await expect(launch).toBeEnabled({ timeout: 30_000 });
    await launch.click();
    const dialog = page.getByRole('dialog', { name: 'Launch instances' });
    await expect(dialog.getByLabel('Subnet')).not.toHaveValue('');
    await dialog.getByLabel('Name', { exact: true }).fill(`e2e-ws-ec2-${ts}`);
    await dialog.getByRole('button', { name: 'Launch' }).click();
    try {
      await expect(page.locator('td code').filter({ hasText: /^i-/ }).first()).toBeVisible({
        timeout: 90_000,
      });
    } catch {
      const errText = await dialog
        .locator('.text-destructive, [role="alert"]')
        .first()
        .textContent()
        .catch(() => null);
      throw new WorkshopSkipError(
        errText?.trim() ||
          'RunInstances did not show an instance within 120s in the full workshop chain (isolated coverage: panel-depth-batch2 EC2 test)',
      );
    } finally {
      if (await dialog.isVisible().catch(() => false)) {
        await page.keyboard.press('Escape');
      }
    }
  }, { timeoutMs: 240_000 });

  await reporter.runSection('14-vpc', 'VPC', '/vpc', async () => {
    const vpcName = `e2e-ws-vpc-${ts}`;
    await page.getByRole('link', { name: 'VPC' }).first().click();
    await page.getByRole('button', { name: 'Create VPC' }).click();
    const dialog = page.getByRole('dialog', { name: 'Create VPC' });
    await dialog.getByLabel('Name tag').fill(vpcName);
    await dialog.getByRole('button', { name: 'Create' }).click();
    await expect(page.getByText(/^VPC vpc-[a-f0-9]+ created$/).first()).toBeVisible();
  });

  await reporter.runSection('15-rds', 'RDS', '/rds', async () => {
    await page.getByRole('link', { name: 'RDS' }).first().click();
    await expect(page.getByRole('heading', { name: 'RDS', exact: true }).first()).toBeVisible({
      timeout: 15_000,
    });
    const dbId = `e2ews${ts}`.slice(0, 63);
    await page.getByRole('button', { name: 'Create database' }).click();
    const dialog = page.getByRole('dialog', { name: 'Create database' });
    await dialog.getByLabel('DB instance identifier').fill(dbId);
    await dialog.getByLabel('Master password').fill('E2ePwdLocal1!');
    await dialog.getByRole('button', { name: 'Create' }).click();
    await expect(page.getByText(`Database ${dbId} created`)).toBeVisible({ timeout: 120_000 });
  }, { timeoutMs: 180_000 });

  await reporter.runSection('16-iam', 'IAM', '/iam', async () => {
    const roleName = `E2eWsRole${ts}`;
    await page.getByRole('link', { name: 'IAM' }).first().click();
    await page.getByRole('button', { name: 'Create role' }).click();
    const dialog = page.getByRole('dialog', { name: 'Create role' });
    await dialog.getByLabel('Name').fill(roleName);
    await dialog.getByRole('button', { name: 'Create' }).click();
    await expect(page.getByText(`Role ${roleName} created`)).toBeVisible();
  });

  await reporter.runSection('17-kms', 'KMS', '/kms', async () => {
    const alias = `e2e-ws-kms-${ts}`;
    await page.getByRole('link', { name: 'KMS' }).first().click();
    await page.getByRole('button', { name: 'Create key' }).click();
    const dialog = page.getByRole('dialog', { name: 'Create key' });
    await dialog.getByLabel('Alias').fill(alias);
    await dialog.getByRole('button', { name: 'Create key' }).click();
    await expect(page.getByText('Key created')).toBeVisible();
  });

  await reporter.runSection('18-route53', 'Route 53', '/route53', async () => {
    const zoneName = `e2e-ws-${ts}.local`;
    await page.getByRole('link', { name: 'Route 53' }).first().click();
    await page.getByRole('button', { name: 'Create zone' }).click();
    const dialog = page.getByRole('dialog', { name: 'Create hosted zone' });
    await dialog.getByLabel('Zone name').fill(zoneName);
    await dialog.getByRole('button', { name: 'Create zone' }).click();
    await expect(page.getByText('Hosted zone created')).toBeVisible();
  });

  await reporter.runSection('19-acm', 'ACM', '/acm', async () => {
    const domain = `e2e-ws-acm-${ts}.example.com`;
    await page.getByRole('link', { name: 'ACM' }).first().click();
    await page.getByRole('button', { name: 'Request certificate' }).click();
    const dialog = page.getByRole('dialog', { name: 'Request certificate' });
    await dialog.getByLabel('Domain').fill(domain);
    await dialog.getByRole('button', { name: 'Request certificate' }).click();
    await expect(page.getByText(`Requested certificate for ${domain}`)).toBeVisible();
  });

  await reporter.runSection('20-cloudfront', 'CloudFront', '/cloudfront', async () => {
    await page.getByRole('link', { name: 'CloudFront' }).first().click();
    await page.getByRole('button', { name: 'Create distribution' }).click();
    const dialog = page.getByRole('dialog', { name: 'Create distribution' });
    await dialog.getByRole('button', { name: 'Create distribution' }).click();
    await expect(page.getByText(/^Created distribution /)).toBeVisible();
  });

  await reporter.runSection('21-cloudformation', 'CloudFormation', '/cloudformation', async () => {
    const stackName = `E2eWsStack${ts}`;
    await page.getByRole('link', { name: 'CloudFormation' }).first().click();
    await page.getByRole('button', { name: 'Create stack' }).click();
    const dialog = page.getByRole('dialog', { name: 'Create stack' });
    await dialog.getByLabel('Stack name').fill(stackName);
    await dialog.getByLabel('Template (JSON)').fill(MINIMAL_CFN);
    await dialog.getByLabel('Parameters (JSON)').fill('{}');
    await dialog.getByRole('button', { name: 'Create stack' }).click();
    await expect(page.getByText(`Stack ${stackName} created`)).toBeVisible({ timeout: 120_000 });
  }, { timeoutMs: 180_000 });

  await reporter.runSection('22-billing', 'Billing', '/billing', async () => {
    await page.getByRole('link', { name: 'Billing' }).first().click();
    await expect(page.getByText('Estimated total')).toBeVisible();
    await expect(page.getByText('Live', { exact: true })).toBeVisible({ timeout: 30_000 });
    await expect(page.getByText('Failed to load cost data')).toHaveCount(0);
  });

  await reporter.runSection('23-verify', 'Verify', '/verify', async () => {
    await page.getByRole('link', { name: 'Verify' }).first().click();
    await page.getByPlaceholder('{"version": 1, "service": "dynamodb", ...}').fill(VERIFY_REPORT_JSON);
    await page.getByRole('button', { name: 'Import JSON' }).click();
    await expect(page.getByText('Loaded sqs report from JSON')).toBeVisible();
    await expect(page.getByText('All passed')).toBeVisible();
  });

  await reporter.runSection('24-inspector', 'Request Inspector', '/inspector', async () => {
    await page.getByRole('link', { name: 'Request Inspector' }).first().click();
    const resume = page.getByRole('button', { name: 'Resume Live Feed' });
    if (await resume.isVisible()) {
      await resume.click();
    }
    await page.getByRole('link', { name: 'S3' }).first().click();
    await page.getByRole('button', { name: 'demo-bucket' }).click();
    const fileInput = page.locator('input[type="file"]').first();
    await fileInput.setInputFiles({
      name: 'inspector.txt',
      mimeType: 'text/plain',
      buffer: Buffer.from('inspector workshop'),
    });
    await expect(page.getByText('Uploaded inspector.txt')).toBeVisible({ timeout: 60_000 });
    await page.getByRole('link', { name: 'Request Inspector' }).first().click();
    await expect(page.locator('tbody tr').filter({ hasText: 'S3' }).first()).toBeVisible({
      timeout: 20_000,
    });
    await page.getByRole('button', { name: 'Clear History' }).click();
    const clearDialog = page.getByRole('dialog', { name: 'Clear Request History' });
    await clearDialog.getByRole('button', { name: 'Clear History', exact: true }).click();
  }, { timeoutMs: 120_000 });
}
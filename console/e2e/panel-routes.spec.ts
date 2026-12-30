import { expect, test } from '@playwright/test';

/** Nav labels from `src/config/nav.ts` — shell-only (Gap class B). */
const PANEL_ROUTES: { to: string; heading: string }[] = [
  { to: '/', heading: 'Dashboard' },
  { to: '/inspector', heading: 'Request Inspector' },
  { to: '/verify', heading: 'Verify' },
  { to: '/billing', heading: 'Billing' },
  { to: '/dynamodb', heading: 'DynamoDB' },
  { to: '/s3', heading: 'S3' },
  { to: '/sqs', heading: 'SQS' },
  { to: '/sns', heading: 'SNS' },
  { to: '/eventbridge', heading: 'EventBridge' },
  { to: '/ses', heading: 'SES' },
  { to: '/ec2', heading: 'EC2' },
  { to: '/lambda', heading: 'Lambda' },
  { to: '/apigateway', heading: 'API Gateway' },
  { to: '/ssm', heading: 'SSM' },
  { to: '/cloudformation', heading: 'CloudFormation' },
  { to: '/cloudwatch', heading: 'CloudWatch' },
  { to: '/secretsmanager', heading: 'Secrets Manager' },
  { to: '/cognito', heading: 'Cognito' },
  { to: '/iam', heading: 'IAM' },
  { to: '/kms', heading: 'KMS' },
  { to: '/vpc', heading: 'VPC' },
  { to: '/rds', heading: 'RDS' },
  { to: '/route53', heading: 'Route 53' },
  { to: '/acm', heading: 'ACM' },
  { to: '/cloudfront', heading: 'CloudFront' },
];

test('console tab uses the Simulith brand favicon', async ({ page }) => {
  await page.goto('/');
  await expect(page.locator('link[rel="icon"]')).toHaveAttribute('href', '/favicon.svg');
  const favicon = await page.request.get('/favicon.svg');
  expect(favicon.ok()).toBeTruthy();
  const svg = await favicon.text();
  expect(svg).toContain('aria-label="Simulith"');
  expect(svg).not.toContain('M8 22V10h3.2v4.8L16 10h3.8l-5.2 6.2L20.5 22H16l-3.8-5.2L8 22z');
});

test.describe('panel route shells', () => {
  for (const { to, heading } of PANEL_ROUTES) {
    test(`${to} renders ${heading}`, async ({ page }) => {
      await page.goto(to);
      await expect(page.getByRole('heading', { name: heading }).first()).toBeVisible();
      await expect(page.getByRole('main')).toBeVisible();
    });
  }
});
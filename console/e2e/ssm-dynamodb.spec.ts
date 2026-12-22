import { CreateTableCommand, DynamoDBClient } from '@aws-sdk/client-dynamodb';
import { expect, test } from '@playwright/test';

import { e2eRuntimeEndpoint, resetRuntimeFromDashboard } from './helpers';

const ddb = new DynamoDBClient({
  region: 'us-east-1',
  endpoint: e2eRuntimeEndpoint,
  credentials: { accessKeyId: 'test', secretAccessKey: 'test' },
});

async function createProvisionedTableWithGsi(tableName: string, indexName: string): Promise<void> {
  await ddb.send(
    new CreateTableCommand({
      TableName: tableName,
      BillingMode: 'PROVISIONED',
      ProvisionedThroughput: { ReadCapacityUnits: 5, WriteCapacityUnits: 5 },
      AttributeDefinitions: [
        { AttributeName: 'id', AttributeType: 'S' },
        { AttributeName: 'status', AttributeType: 'S' },
      ],
      KeySchema: [{ AttributeName: 'id', KeyType: 'HASH' }],
      GlobalSecondaryIndexes: [
        {
          IndexName: indexName,
          KeySchema: [{ AttributeName: 'status', KeyType: 'HASH' }],
          Projection: { ProjectionType: 'ALL' },
          ProvisionedThroughput: { ReadCapacityUnits: 2, WriteCapacityUnits: 2 },
        },
      ],
    }),
  );
}

test('SSM put parameter creates a visible row', async ({ page }) => {
  const paramName = `/app/demo/e2e-${Date.now()}`;
  const paramValue = 'playwright-smoke';

  await resetRuntimeFromDashboard(page);

  await page.getByRole('link', { name: 'SSM' }).first().click();
  await expect(page.getByRole('heading', { name: 'SSM' })).toBeVisible();

  await page.getByRole('button', { name: 'Put parameter' }).click();
  const dialog = page.getByRole('dialog', { name: 'Put parameter' });
  await dialog.getByLabel('Name').fill(paramName);
  await dialog.getByLabel('Value').fill(paramValue);
  await dialog.getByRole('button', { name: 'Put parameter' }).click();

  await expect(page.getByText(/Parameter .* saved \(String\)/)).toBeVisible();
  await expect(page.locator('code.cell-value').filter({ hasText: paramName })).toBeVisible();
});

test('SSM DescribeParameters Name BeginsWith loads matching rows', async ({ page }) => {
  const prefix = `/app/e2e-describe-${Date.now()}`;
  const paramA = `${prefix}/alpha`;
  const paramB = `${prefix}/beta`;
  const otherName = `/app/other-${Date.now()}`;

  await resetRuntimeFromDashboard(page);

  await page.getByRole('link', { name: 'SSM' }).first().click();
  await expect(page.getByRole('heading', { name: 'SSM' })).toBeVisible();

  for (const [name, value] of [
    [paramA, 'a'],
    [paramB, 'b'],
    [otherName, 'other'],
  ] as const) {
    await page.getByRole('button', { name: 'Put parameter' }).click();
    const dialog = page.getByRole('dialog', { name: 'Put parameter' });
    await dialog.getByLabel('Name').fill(name);
    await dialog.getByLabel('Value').fill(value);
    await dialog.getByRole('button', { name: 'Put parameter' }).click();
    await expect(page.getByText(`Parameter ${name} saved (String)`)).toBeVisible();
  }

  const runDescribe = page.getByRole('button', { name: 'Run describe' });
  await expect(runDescribe).toBeEnabled({ timeout: 15_000 });

  await page.getByLabel('Name filter option').selectOption('BeginsWith');
  await page.getByLabel('Name filter value').fill(prefix);
  await runDescribe.click();

  await expect(page.getByText('Loaded via DescribeParameters (server filter).')).toBeVisible();
  await expect(page.locator('code.cell-value').filter({ hasText: paramA })).toBeVisible();
  await expect(page.locator('code.cell-value').filter({ hasText: paramB })).toBeVisible();
  await expect(page.locator('code.cell-value').filter({ hasText: otherName })).toHaveCount(0);

  await expect(runDescribe).toBeEnabled();
  await page.getByLabel('Name filter option').selectOption('Equals');
  await page.getByLabel('Name filter value').fill(paramA);
  await runDescribe.click();

  await expect(page.locator('code.cell-value').filter({ hasText: paramA })).toBeVisible();
  await expect(page.locator('code.cell-value').filter({ hasText: paramB })).toHaveCount(0);
});

test('SSM put StringList parameter', async ({ page }) => {
  const paramName = `/app/demo/e2e-list-${Date.now()}`;
  const paramValue = 'alpha,beta,gamma';

  await resetRuntimeFromDashboard(page);

  await page.getByRole('link', { name: 'SSM' }).first().click();
  await expect(page.getByRole('heading', { name: 'SSM' })).toBeVisible();

  await page.getByRole('button', { name: 'Put parameter' }).click();
  const dialog = page.getByRole('dialog', { name: 'Put parameter' });
  await dialog.getByLabel('Name').fill(paramName);
  await dialog.getByLabel('Value').fill(paramValue);
  await dialog.getByLabel('Parameter type').selectOption('StringList');
  await dialog.getByRole('button', { name: 'Put parameter' }).click();

  await expect(page.getByText(/Parameter .* saved \(StringList\)/)).toBeVisible();
  await expect(page.getByText('StringList').first()).toBeVisible();
  await expect(page.getByText(paramValue).first()).toBeVisible();
});

test('DynamoDB create table appears in the tables list', async ({ page }) => {
  const tableName = `E2eTable${Date.now()}`;

  await resetRuntimeFromDashboard(page);

  await page.getByRole('link', { name: 'DynamoDB' }).first().click();
  await expect(page.getByRole('heading', { name: 'DynamoDB' })).toBeVisible();

  await page.getByRole('button', { name: 'Create table' }).click();
  const dialog = page.getByRole('dialog', { name: 'Create table' });
  await dialog.getByLabel('Table name').fill(tableName);
  await dialog.getByRole('button', { name: 'Create table' }).click();

  await expect(page.getByText(`Table ${tableName} created`)).toBeVisible();
  await expect(page.getByRole('button', { name: tableName })).toBeVisible();
});

test('DynamoDB GSI scan and delete index', async ({ page }) => {
  test.setTimeout(120_000);
  const tableName = `E2eGsi${Date.now()}`;
  const indexName = `e2e-gsi-${Date.now()}`;

  await resetRuntimeFromDashboard(page);

  await page.getByRole('link', { name: 'DynamoDB' }).first().click();
  await expect(page.getByRole('heading', { name: 'DynamoDB' })).toBeVisible();

  await page.getByRole('button', { name: 'Create table' }).click();
  const createTable = page.getByRole('dialog', { name: 'Create table' });
  await createTable.getByLabel('Table name').fill(tableName);
  await createTable.getByRole('button', { name: 'Create table' }).click();
  await expect(page.getByText(`Table ${tableName} created`)).toBeVisible();
  await page.getByRole('button', { name: tableName }).click();
  await page.getByRole('tab', { name: 'Explore items' }).click();

  await page.getByRole('button', { name: 'Create item' }).click();
  const createItem = page.getByRole('dialog', { name: 'Create item' });
  await createItem.locator('textarea').fill(JSON.stringify({ id: 'item-1', status: 'active' }));
  await createItem.getByRole('button', { name: 'Create item' }).click();
  await expect(page.getByText('Item saved (JSON document)').first()).toBeVisible();

  await page.getByRole('button', { name: 'Create item' }).click();
  const createItem2 = page.getByRole('dialog', { name: 'Create item' });
  await createItem2.locator('textarea').fill(JSON.stringify({ id: 'item-2' }));
  await createItem2.getByRole('button', { name: 'Create item' }).click();
  await expect(page.getByText('Item saved (JSON document)').last()).toBeVisible();

  await page.getByRole('tab', { name: 'Indexes' }).click();
  await page.getByRole('button', { name: 'Create index' }).click();
  const createIndex = page.getByRole('dialog', { name: 'Create index' });
  await createIndex.getByLabel('Index name').fill(indexName);
  await createIndex.getByRole('textbox', { name: /^Partition key/ }).fill('status');
  await createIndex.getByRole('button', { name: 'Create index' }).click();
  await expect(page.getByText(`Index ${indexName} created`)).toBeVisible();

  await page.getByRole('tab', { name: 'Explore items' }).click();
  await page.getByLabel('Table or index').selectOption({ value: indexName });
  await page.getByRole('button', { name: 'Scan', exact: true }).click();
  await page.getByRole('button', { name: 'Run' }).click();
  await expect(page.getByText('Running scan…')).toBeHidden({ timeout: 30_000 });
  await expect(page.getByRole('button', { name: 'item-1', exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: 'item-2', exact: true })).toBeHidden();

  await page.getByRole('tab', { name: 'Indexes' }).click();
  await page.getByRole('button', { name: `Delete index ${indexName}` }).click();
  const deleteDialog = page.getByRole('dialog', { name: `Delete index ${indexName}?` });
  await expect(deleteDialog).toBeVisible();
  await deleteDialog.getByRole('button', { name: 'Delete index' }).click();
  await expect(page.getByText(`Index ${indexName} deleted`)).toBeVisible();
  await expect(page.locator('code', { hasText: indexName })).toHaveCount(0);
});

test('DynamoDB scan filter contains and attribute_exists', async ({ page }) => {
  test.setTimeout(90_000);
  const tableName = `E2eFilter${Date.now()}`;

  await resetRuntimeFromDashboard(page);
  await page.getByRole('link', { name: 'DynamoDB' }).first().click();
  await page.getByRole('button', { name: 'Create table' }).click();
  const createTable = page.getByRole('dialog', { name: 'Create table' });
  await createTable.getByLabel('Table name').fill(tableName);
  await createTable.getByRole('button', { name: 'Create table' }).click();
  await expect(page.getByText(`Table ${tableName} created`)).toBeVisible();
  await page.getByRole('button', { name: tableName }).click();
  await page.getByRole('tab', { name: 'Explore items' }).click();

  for (const [id, status] of [
    ['match-1', 'active'],
    ['match-2', 'idle'],
    ['nope', 'inactive'],
  ] as const) {
    await page.getByRole('button', { name: 'Create item' }).click();
    const dlg = page.getByRole('dialog', { name: 'Create item' });
    await dlg
      .locator('textarea')
      .fill(JSON.stringify({ id, status }));
    await dlg.getByRole('button', { name: 'Create item' }).click();
    await expect(page.getByText('Item saved (JSON document)').last()).toBeVisible();
  }

  await page.getByRole('button', { name: 'Scan', exact: true }).click();
  await page.getByRole('button', { name: 'Add filter' }).click();
  const filters = page.getByText('Filters – optional').locator('..');
  await filters.getByPlaceholder('Attribute name').fill('status');
  await filters.locator('select.native-select').first().selectOption('contains');
  await filters.getByPlaceholder('Value').fill('act');
  await page.getByRole('button', { name: 'Run' }).click();
  await expect(page.getByText('Running scan…')).toBeHidden({ timeout: 30_000 });
  await expect(page.getByRole('button', { name: 'match-1', exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: 'match-2', exact: true })).toBeHidden();
  await expect(page.getByRole('button', { name: 'nope', exact: true })).toBeVisible();
});

test('DynamoDB GSI throughput edit on provisioned table', async ({ page }) => {
  test.setTimeout(90_000);
  const tableName = `E2eGsiPt${Date.now()}`;
  const indexName = `e2e-pt-${Date.now()}`;

  await resetRuntimeFromDashboard(page);
  await createProvisionedTableWithGsi(tableName, indexName);

  await page.getByRole('link', { name: 'DynamoDB' }).first().click();
  await page.getByRole('button', { name: tableName }).click();
  await page.getByRole('tab', { name: 'Indexes' }).click();
  await expect(page.getByRole('cell', { name: '2', exact: true }).first()).toBeVisible();

  await page.getByRole('button', { name: `Edit throughput for ${indexName}` }).click();
  const dialog = page.getByRole('dialog', { name: `Edit throughput — ${indexName}` });
  await dialog.getByLabel('Read capacity units').fill('7');
  await dialog.getByLabel('Write capacity units').fill('8');
  await dialog.getByRole('button', { name: 'Save throughput' }).click();

  await expect(page.getByText(`Index ${indexName} throughput updated`)).toBeVisible();
  await expect(page.getByRole('cell', { name: '7', exact: true }).first()).toBeVisible();
  await expect(page.getByRole('cell', { name: '8', exact: true }).first()).toBeVisible();
});

test('DynamoDB enable and disable stream on Streams tab', async ({ page }) => {
  test.setTimeout(90_000);
  const tableName = `E2eStream${Date.now()}`;

  await resetRuntimeFromDashboard(page);

  await page.getByRole('link', { name: 'DynamoDB' }).first().click();
  await page.getByRole('button', { name: 'Create table' }).click();
  const createTable = page.getByRole('dialog', { name: 'Create table' });
  await createTable.getByLabel('Table name').fill(tableName);
  await createTable.getByRole('button', { name: 'Create table' }).click();
  await expect(page.getByText(`Table ${tableName} created`)).toBeVisible();
  await page.getByRole('button', { name: tableName }).click();

  await page.getByRole('tab', { name: 'Streams' }).click();
  await page.getByRole('button', { name: 'Enable stream' }).click();
  const enableDialog = page.getByRole('dialog', { name: new RegExp(`Enable stream on ${tableName}`) });
  await enableDialog.getByRole('button', { name: 'Enable stream', exact: true }).click();
  await expect(page.getByText(new RegExp(`Stream enabled on ${tableName}`))).toBeVisible();
  await expect(page.locator('code').filter({ hasText: /^ENABLED$/ }).first()).toBeVisible();

  await page.getByRole('button', { name: 'Disable stream' }).click();
  const disableDialog = page.getByRole('dialog', { name: new RegExp(`Disable stream on ${tableName}`) });
  await disableDialog.getByRole('button', { name: 'Disable stream', exact: true }).click();
  await expect(page.getByText(`Stream disabled on ${tableName}`)).toBeVisible();
  await expect(page.getByRole('button', { name: 'Enable stream' })).toBeVisible();
});

import path from 'node:path';
import { fileURLToPath } from 'node:url';

import { expect, test } from '@playwright/test';

import { createVpcAndSubnet } from './helpers-vpc';
import { resetRuntimeFromDashboard } from './helpers';

const fixtureDir = path.dirname(fileURLToPath(import.meta.url));
const layerZip = path.join(fixtureDir, 'fixtures', 'minimal-layer.zip');

/** Gap B batch 2 — Lambda (layers), EC2 launch, VPC create. */
test.describe('panel depth batch 2', () => {
  test.beforeEach(async ({ page }) => {
    await resetRuntimeFromDashboard(page);
  });

  test('VPC create network wizard creates vpc subnet and sg', async ({ page }) => {
    const vpcName = `e2e-net-${Date.now()}`;
    const subnetName = `${vpcName}-subnet`;

    await page.getByRole('link', { name: 'VPC' }).first().click();
    await page.getByRole('button', { name: 'Create network' }).click();
    const dialog = page.getByRole('dialog', { name: 'Create network' });
    await dialog.getByLabel('Name tag').fill(vpcName);
    await dialog.getByLabel('Subnet name (optional)').fill(subnetName);
    await dialog.getByRole('button', { name: 'Create' }).click();

    await expect(page.getByText(/^Network created \(vpc-[a-f0-9]+ \+ subnet \+ security group\)$/)).toBeVisible();
    await expect(page.getByRole('cell', { name: vpcName, exact: true })).toBeVisible();
    await expect(page.getByRole('cell', { name: subnetName, exact: true })).toBeVisible();
  });

  test('VPC create appears in list', async ({ page }) => {
    const vpcName = `e2e-vpc-${Date.now()}`;

    await page.getByRole('link', { name: 'VPC' }).first().click();
    await expect(page.getByRole('heading', { name: 'VPC', exact: true }).first()).toBeVisible();

    await page.getByRole('button', { name: 'Create VPC' }).click();
    const dialog = page.getByRole('dialog', { name: 'Create VPC' });
    await dialog.getByLabel('Name tag').fill(vpcName);
    await dialog.getByRole('button', { name: 'Create' }).click();

    await expect(page.getByText(/^VPC vpc-[a-f0-9]+ created$/)).toBeVisible();
    await expect(page.getByRole('cell', { name: vpcName, exact: true })).toBeVisible();
  });

  test('EC2 launch instance after VPC subnet', async ({ page }) => {
    test.setTimeout(120_000);
    const suffix = Date.now();
    const instanceName = `e2e-ec2-${suffix}`;
    await createVpcAndSubnet(page, `e2e-net-${suffix}`, `e2e-subnet-${suffix}`);

    await page.getByRole('link', { name: 'EC2' }).first().click();
    await expect(page.getByRole('heading', { name: 'EC2', exact: true }).first()).toBeVisible();
    await expect(page.getByRole('button', { name: 'Launch instances' })).toBeEnabled();

    await page.getByRole('button', { name: 'Launch instances' }).click();
    const dialog = page.getByRole('dialog', { name: 'Launch instances' });
    await expect(dialog.getByLabel('Subnet')).not.toHaveValue('');
    await dialog.getByLabel('Name', { exact: true }).fill(instanceName);
    await dialog.getByRole('button', { name: 'Launch' }).click();

    await expect(page.getByText(/Launched \d+ instance\(s\) via RunInstances/)).toBeVisible({
      timeout: 90_000,
    });
    await expect(page.locator('td code').filter({ hasText: /^i-/ }).first()).toBeVisible({
      timeout: 30_000,
    });
  });

  test('Lambda publish layer version', async ({ page }) => {
    const layerName = `e2e_layer_${Date.now()}`;

    await page.getByRole('link', { name: 'Lambda' }).first().click();
    await expect(page.getByRole('heading', { name: 'Lambda' })).toBeVisible();
    await page.getByRole('tab', { name: 'Layers' }).click();

    await page.getByRole('button', { name: 'Publish layer version' }).click();
    const dialog = page.getByRole('dialog', { name: 'Publish layer version' });
    await dialog.locator('#publish-layer-name').fill(layerName);
    await dialog.locator('#publish-layer-zip').setInputFiles(layerZip);
    await dialog.getByRole('button', { name: 'Publish' }).click();

    await expect(page.getByText(new RegExp(`Published ${layerName} version \\d+`))).toBeVisible();
    await expect(page.getByRole('cell', { name: layerName, exact: true }).getByRole('code')).toBeVisible();
  });
});
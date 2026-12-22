import { expect, type Page } from '@playwright/test';

/** Creates a VPC and one subnet so EC2 launch has network context after reset. */
export async function createVpcAndSubnet(
  page: Page,
  vpcName: string,
  subnetName: string,
): Promise<void> {
  await page.getByRole('link', { name: 'VPC' }).first().click();
  await expect(page.getByRole('heading', { name: 'VPC', exact: true }).first()).toBeVisible();

  await page.getByRole('button', { name: 'Create VPC' }).click();
  const vpcDialog = page.getByRole('dialog', { name: 'Create VPC' });
  await vpcDialog.getByLabel('Name tag').fill(vpcName);
  await vpcDialog.getByRole('button', { name: 'Create' }).click();
  await expect(page.getByText(/^VPC vpc-[a-f0-9]+ created$/).first()).toBeVisible();

  await page.getByRole('button', { name: 'Create subnet' }).click();
  const subnetDialog = page.getByRole('dialog', { name: 'Create subnet' });
  await subnetDialog.getByLabel('Name tag').fill(subnetName);
  await subnetDialog.getByRole('button', { name: 'Create' }).click();
  await expect(page.getByText('Subnet created')).toBeVisible();
}
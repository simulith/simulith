import { expect, test } from '@playwright/test';

import { resetRuntimeFromDashboard, seedDemoFromDashboard } from './helpers';
import { runWorkshopSections } from './workshop-sections';
import { WorkshopReporter } from './workshop-reporter';

/** Full manual workshop flow — see runtime/docs/console-workshop.md (sections 0–24). */
test.describe('console workshop full', () => {
  test('sections 0–24 with workshop-report.json', async ({ page }) => {
    test.setTimeout(60 * 60 * 1000);

    await resetRuntimeFromDashboard(page);
    await seedDemoFromDashboard(page);

    const reporter = new WorkshopReporter(page, {
      consoleBaseURL: test.info().project.use.baseURL ?? '',
    });
    await runWorkshopSections(page, reporter);
    const report = reporter.writeReport();

    const failed = report.sections.filter((s) => s.status === 'fail');
    expect(
      failed,
      `Workshop had ${failed.length} failure(s). Report: ${reporter.reportFilePath()}`,
    ).toEqual([]);
    // Skips (e.g. EC2 sidecar slow) are recorded in the report but do not fail CI for this opt-in spec.
  });
});
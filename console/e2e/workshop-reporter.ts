import fs from 'node:fs';
import path from 'node:path';

import type { Page } from '@playwright/test';

export type WorkshopSectionStatus = 'pass' | 'fail' | 'skip';

/** Thrown from a section runner to record skip without a failure screenshot. */
export class WorkshopSkipError extends Error {
  constructor(message: string) {
    super(message);
    this.name = 'WorkshopSkipError';
  }
}

export interface WorkshopSectionResult {
  id: string;
  name: string;
  route: string;
  status: WorkshopSectionStatus;
  durationMs: number;
  error?: string;
  skipReason?: string;
  screenshot?: string;
}

export interface WorkshopReport {
  version: 1;
  source: 'console-workshop.md';
  startedAt: string;
  finishedAt: string;
  consoleBaseURL: string;
  summary: {
    total: number;
    passed: number;
    failed: number;
    skipped: number;
  };
  sections: WorkshopSectionResult[];
}

function defaultArtifactsDir(): string {
  return process.env.WORKSHOP_ARTIFACTS_DIR ?? path.join(process.cwd(), 'e2e-artifacts');
}

export class WorkshopReporter {
  private readonly sections: WorkshopSectionResult[] = [];
  private readonly startedAt = new Date();
  private readonly artifactsDir: string;
  private readonly screenshotDir: string;
  private readonly reportPath: string;
  private readonly consoleBaseURL: string;

  constructor(
    private readonly page: Page,
    opts?: { artifactsDir?: string; reportPath?: string; consoleBaseURL?: string },
  ) {
    this.consoleBaseURL =
      opts?.consoleBaseURL ?? process.env.PLAYWRIGHT_BASE_URL ?? '';
    this.artifactsDir = opts?.artifactsDir ?? defaultArtifactsDir();
    this.screenshotDir = path.join(this.artifactsDir, 'workshop-screenshots');
    this.reportPath =
      opts?.reportPath ?? path.join(this.artifactsDir, 'workshop-report.json');
    fs.mkdirSync(this.screenshotDir, { recursive: true });
  }

  async runSection(
    id: string,
    name: string,
    route: string,
    fn: () => Promise<void>,
    opts?: { timeoutMs?: number },
  ): Promise<void> {
    const t0 = Date.now();
    const timeoutMs = opts?.timeoutMs ?? 180_000;
    try {
      await Promise.race([
        fn(),
        new Promise<never>((_, reject) => {
          setTimeout(
            () => reject(new Error(`Section exceeded ${timeoutMs}ms`)),
            timeoutMs,
          );
        }),
      ]);
      this.sections.push({
        id,
        name,
        route,
        status: 'pass',
        durationMs: Date.now() - t0,
      });
    } catch (err) {
      if (err instanceof WorkshopSkipError) {
        this.sections.push({
          id,
          name,
          route,
          status: 'skip',
          durationMs: Date.now() - t0,
          skipReason: err.message,
        });
        return;
      }
      const message = err instanceof Error ? err.message : String(err);
      const screenshotFile = `${id}.png`;
      const screenshotPath = path.join(this.screenshotDir, screenshotFile);
      try {
        await this.page.screenshot({ path: screenshotPath, fullPage: true });
      } catch {
        // Screenshot failure should not hide the original error.
      }
      this.sections.push({
        id,
        name,
        route,
        status: 'fail',
        durationMs: Date.now() - t0,
        error: message,
        screenshot: path.relative(process.cwd(), screenshotPath),
      });
      try {
        await this.page.goto('/');
      } catch {
        // Best-effort reset so the next section is not blocked by dialogs or hung uploads.
      }
    }
  }

  skipSection(id: string, name: string, route: string, reason: string): void {
    this.sections.push({
      id,
      name,
      route,
      status: 'skip',
      durationMs: 0,
      skipReason: reason,
    });
  }

  writeReport(): WorkshopReport {
    const finishedAt = new Date();
    const passed = this.sections.filter((s) => s.status === 'pass').length;
    const failed = this.sections.filter((s) => s.status === 'fail').length;
    const skipped = this.sections.filter((s) => s.status === 'skip').length;
    const report: WorkshopReport = {
      version: 1,
      source: 'console-workshop.md',
      startedAt: this.startedAt.toISOString(),
      finishedAt: finishedAt.toISOString(),
      consoleBaseURL: this.consoleBaseURL,
      summary: {
        total: this.sections.length,
        passed,
        failed,
        skipped,
      },
      sections: this.sections,
    };
    fs.mkdirSync(this.artifactsDir, { recursive: true });
    fs.writeFileSync(this.reportPath, `${JSON.stringify(report, null, 2)}\n`);
    return report;
  }

  reportFilePath(): string {
    return this.reportPath;
  }

  hasFailures(): boolean {
    return this.sections.some((s) => s.status === 'fail');
  }
}
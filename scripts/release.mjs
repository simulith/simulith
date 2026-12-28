#!/usr/bin/env node
/**
 * Release helper (maintainers). See RELEASING.md.
 *
 *   node scripts/release.mjs prepare [--version X.Y.Z | --bump minor|patch] [--dry-run]
 *     Branches from origin/main, updates the changelog, version pins and parity
 *     history, and opens the "Release vX.Y.Z" pull request.
 *
 *   node scripts/release.mjs check
 *     Prints the version of this tree and fails if its release files disagree.
 *     Run by .github/workflows/release-tag.yml before it creates the tag.
 *
 * Needs git and an authenticated gh CLI. No npm dependencies.
 */

import fs from "node:fs";
import path from "node:path";
import { execFileSync } from "node:child_process";
import { fileURLToPath } from "node:url";

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const BASE = "main";

const FILES = {
  changelog: "CHANGELOG.md",
  consolePkg: "console/package.json",
  consoleLock: "console/package-lock.json",
  history: "runtime/docs/parity-release-history.md",
  overview: "runtime/docs/aws-parity-overview.md",
};
const PINNED = [
  "setup-action/README.md",
  "runtime/docs/github-actions.md",
  "runtime/dockerhub/simulith/README.md",
];

// Commit types that do not belong in user-facing release notes.
const INTERNAL_TYPES = new Set(["build", "chore", "ci", "docs", "refactor", "style", "test", "verify"]);

// ── pure helpers (covered by release.test.mjs) ──

export function parseVersion(v) {
  const m = /^v?(\d+)\.(\d+)\.(\d+)$/.exec(String(v).trim());
  if (!m) throw new Error(`Invalid version: ${v}`);
  return m.slice(1).map(Number);
}

export function compareVersions(a, b) {
  const x = parseVersion(a);
  const y = parseVersion(b);
  for (let i = 0; i < 3; i += 1) if (x[i] !== y[i]) return x[i] - y[i];
  return 0;
}

export function bumpVersion(current, kind) {
  const [major, minor, patch] = parseVersion(current);
  if (kind === "minor") return `${major}.${minor + 1}.0`;
  if (kind === "patch") return `${major}.${minor}.${patch + 1}`;
  throw new Error(`Unknown bump: ${kind} (use minor or patch)`);
}

/** "feat(s3)!: text (#12)" → { type, breaking, text }. Free-form subjects get type null. */
export function parseSubject(subject) {
  const m = /^([a-z]+)(?:\([^)]*\))?(!)?:\s+(.+)$/i.exec(subject.trim());
  if (!m) return { type: null, breaking: false, text: subject.trim() };
  return { type: m[1].toLowerCase(), breaking: Boolean(m[2]), text: m[3] };
}

/** On the 0.x line a feature or a breaking change bumps minor; anything else is a patch. */
export function bumpFromSubjects(subjects) {
  const minor = subjects.map(parseSubject).some((s) => s.type === "feat" || s.breaking);
  return minor ? "minor" : "patch";
}

export function notesFromSubjects(subjects) {
  const groups = { Added: [], Changed: [], Fixed: [] };
  for (const subject of subjects) {
    const s = parseSubject(subject);
    if (INTERNAL_TYPES.has(s.type) && !s.breaking) continue;
    const group = s.type === "feat" ? "Added" : s.type === "fix" ? "Fixed" : "Changed";
    const text = s.type === "feat" || s.type === "fix" ? s.text : subject.trim();
    groups[group].push(`- ${s.breaking ? "**Breaking:** " : ""}${text}`);
  }
  const out = Object.entries(groups)
    .filter(([, items]) => items.length)
    .map(([name, items]) => `### ${name}\n\n${items.join("\n")}`);
  return out.length ? out.join("\n\n") : "### Changed\n\n- Maintenance release: internal changes only.";
}

const UNRELEASED = /^## \[Unreleased\][^\n]*\n([\s\S]*?)(?=^## \[|(?![\s\S]))/m;

export function unreleasedNotes(changelog) {
  const m = UNRELEASED.exec(changelog);
  if (!m) throw new Error("CHANGELOG.md has no '## [Unreleased]' section");
  return m[1].trim();
}

export function hasChangelogSection(changelog, version) {
  return changelog.split("\n").some((line) => line.startsWith(`## [${version}]`));
}

export function releaseChangelog(changelog, version, date, notes) {
  if (hasChangelogSection(changelog, version)) throw new Error(`CHANGELOG.md already has ${version}`);
  unreleasedNotes(changelog);
  // Replacement function: notes may contain "$" sequences.
  return changelog.replace(UNRELEASED, () => `## [Unreleased]\n\n## [${version}] - ${date}\n\n${notes}\n\n`);
}

export function bumpPins(text, version) {
  return text
    .replace(/simulith\/setup-action@v\d+\.\d+\.\d+/g, `simulith/setup-action@v${version}`)
    .replace(/version: v\d+\.\d+\.\d+/g, `version: v${version}`)
    .replace(/simulith\/simulith:\d+\.\d+\.\d+/g, `simulith/simulith:${version}`)
    .replace(/SIMULITH_VERSION=\d+\.\d+\.\d+/g, `SIMULITH_VERSION=${version}`);
}

/** Totals come from the overview's executive summary, never from a guess. */
export function paritySummary(overview) {
  const start = overview.indexOf("## Executive summary");
  if (start < 0) throw new Error("aws-parity-overview.md: executive summary not found");
  const rows = [];
  for (const line of overview.slice(start).split("\n")) {
    if (line.startsWith("|")) rows.push(line.split("|").slice(1, -1).map((c) => c.replace(/\*/g, "").trim()));
    else if (rows.length) break;
  }
  const body = rows.slice(2);
  const total = body.find((r) => r[0].toLowerCase() === "total");
  const ops = Number.parseInt(total?.[1] ?? "", 10);
  if (!Number.isFinite(ops)) throw new Error("aws-parity-overview.md: total row not found");
  return { ops, services: body.length - 1 };
}

export function appendHistory(history, version, date, { ops, services }) {
  if (history.includes(`| v${version} |`)) return history;
  const lines = history.split("\n");
  const last = lines.findLastIndex((l) => /^\| v\d/.test(l));
  if (last < 0) throw new Error("parity-release-history.md: release table not found");
  lines.splice(last + 1, 0, `| v${version} | ${date} | ${ops} | — | — | ${services} |`);
  return lines.join("\n").replace(/^Last updated: .*$/m, `Last updated: ${date}.`);
}

// ── IO ──

const read = (file) => fs.readFileSync(path.join(ROOT, file), "utf8");
const write = (file, text) => fs.writeFileSync(path.join(ROOT, file), text);

function run(cmd, args) {
  return execFileSync(cmd, args, { cwd: ROOT, encoding: "utf8", stdio: ["ignore", "pipe", "inherit"] }).trim();
}

function parseArgs(argv) {
  const out = { dryRun: false };
  for (let i = 0; i < argv.length; i += 1) {
    if (argv[i] === "--dry-run") out.dryRun = true;
    else if ((argv[i] === "--version" || argv[i] === "--bump") && argv[i + 1]) out[argv[i].slice(2)] = argv[++i];
    else throw new Error(`Unknown or incomplete argument: ${argv[i]}`);
  }
  if (out.version && out.bump) throw new Error("Use --version or --bump, not both");
  return out;
}

function check() {
  const version = JSON.parse(read(FILES.consolePkg)).version;
  parseVersion(version);
  const lock = JSON.parse(read(FILES.consoleLock));
  const problems = [];
  if (lock.version !== version || lock.packages[""].version !== version) problems.push(`${FILES.consoleLock} is not at ${version}`);
  if (!hasChangelogSection(read(FILES.changelog), version)) problems.push(`${FILES.changelog} has no section for ${version}`);
  for (const file of PINNED) {
    if (bumpPins(read(file), version) !== read(file)) problems.push(`${file} pins another version`);
  }
  if (problems.length) throw new Error(problems.join("\n"));
  return version;
}

function prepare(args) {
  if (run("git", ["status", "--porcelain"])) throw new Error("Working tree is not clean. Commit or stash first.");
  run("git", ["fetch", "--quiet", "--tags", "origin", BASE]);

  const original = run("git", ["branch", "--show-current"]) || run("git", ["rev-parse", "HEAD"]);
  const current = JSON.parse(run("git", ["show", `origin/${BASE}:${FILES.consolePkg}`])).version;
  if (!run("git", ["tag", "--list", `v${current}`])) {
    throw new Error(`v${current} is on ${BASE} but not tagged. Finish that release first (RELEASING.md).`);
  }
  const subjects = run("git", ["log", "--format=%s", `v${current}..origin/${BASE}`]).split("\n").filter(Boolean);
  if (!subjects.length) throw new Error(`Nothing to release: ${BASE} is at v${current}.`);

  const version = args.version
    ? parseVersion(args.version).join(".")
    : bumpVersion(current, args.bump ?? bumpFromSubjects(subjects));
  if (compareVersions(version, current) <= 0) throw new Error(`${version} is not newer than ${current}`);

  const changelog = run("git", ["show", `origin/${BASE}:${FILES.changelog}`]) + "\n";
  const written = unreleasedNotes(changelog);
  const notes = written || notesFromSubjects(subjects);
  const tag = `v${version}`;

  console.log(`Release v${current} -> ${tag}\n\nCommits:\n${subjects.map((s) => `  ${s}`).join("\n")}`);
  console.log(`\nNotes (${written ? "from [Unreleased]" : "generated from commits"}):\n\n${notes}\n`);
  if (args.dryRun) {
    console.log("Dry run: nothing was changed.");
    return;
  }

  const branch = `release/${tag}`;
  const date = new Date().toISOString().slice(0, 10);
  run("git", ["switch", "--quiet", "--create", branch, `origin/${BASE}`]);
  try {
    write(FILES.changelog, releaseChangelog(read(FILES.changelog), version, date, notes));
    write(FILES.consolePkg, read(FILES.consolePkg).replace(/("version":\s*")[^"]+(")/, `$1${version}$2`));
    const lock = JSON.parse(read(FILES.consoleLock));
    lock.version = version;
    lock.packages[""].version = version;
    write(FILES.consoleLock, `${JSON.stringify(lock, null, 2)}\n`);
    write(FILES.history, appendHistory(read(FILES.history), version, date, paritySummary(read(FILES.overview))));
    for (const file of PINNED) write(file, bumpPins(read(file), version));
    check();

    const changed = [FILES.changelog, FILES.consolePkg, FILES.consoleLock, FILES.history, ...PINNED];
    run("git", ["add", "--", ...changed]);
    run("git", ["commit", "--quiet", "--signoff", "-m", `Release ${tag}`]);
    run("git", ["push", "--quiet", "--set-upstream", "origin", branch]);
    const body = `${notes}\n\n---\nMerging this pull request tags \`${tag}\` and starts the Release workflow.`;
    console.log(run("gh", ["pr", "create", "--base", BASE, "--head", branch, "--title", `Release ${tag}`, "--body", body]));
  } finally {
    // On failure this keeps the edits visible instead of discarding them.
    if (!run("git", ["status", "--porcelain"])) run("git", ["switch", "--quiet", original]);
  }
}

function main() {
  const [command, ...rest] = process.argv.slice(2);
  if (command === "prepare") prepare(parseArgs(rest));
  else if (command === "check") console.log(check());
  else throw new Error("Usage: node scripts/release.mjs prepare [--version X.Y.Z | --bump minor|patch] [--dry-run] | check");
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  try {
    main();
  } catch (err) {
    console.error(`ERROR: ${err.message}`);
    process.exit(1);
  }
}

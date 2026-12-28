import assert from "node:assert/strict";
import fs from "node:fs";
import { test } from "node:test";

import {
  appendHistory,
  bumpFromSubjects,
  bumpPins,
  bumpVersion,
  compareVersions,
  hasChangelogSection,
  notesFromSubjects,
  paritySummary,
  releaseChangelog,
  unreleasedNotes,
} from "./release.mjs";

const repoFile = (p) => fs.readFileSync(new URL(`../${p}`, import.meta.url), "utf8");

test("version bumps", () => {
  assert.equal(bumpVersion("0.407.1", "patch"), "0.407.2");
  assert.equal(bumpVersion("0.407.1", "minor"), "0.408.0");
  assert.ok(compareVersions("0.410.0", "0.99.9") > 0);
  assert.throws(() => bumpVersion("0.407", "patch"));
});

test("only a feature or a breaking change bumps minor", () => {
  assert.equal(bumpFromSubjects(["fix(s3): a (#1)", "dynamodb: support b (#2)"]), "patch");
  assert.equal(bumpFromSubjects(["fix: a", "feat(console): b (#3)"]), "minor");
  assert.equal(bumpFromSubjects(["fix(api)!: a"]), "minor");
});

test("generated notes skip internal commits", () => {
  const notes = notesFromSubjects(["feat(sqs): peek (#1)", "fix: crash (#2)", "ci: shard (#3)", "s3: ranges (#4)"]);
  assert.match(notes, /### Added\n\n- peek \(#1\)/);
  assert.match(notes, /### Fixed\n\n- crash \(#2\)/);
  assert.match(notes, /### Changed\n\n- s3: ranges \(#4\)/);
  assert.doesNotMatch(notes, /shard/);
  assert.match(notesFromSubjects(["ci: shard (#3)"]), /Maintenance release/);
});

test("changelog moves Unreleased under the new version", () => {
  const before = "# Changelog\n\n## [Unreleased]\n\n### Fixed\n\n- costs $1 and $& more\n\n## [0.1.0] - 2026-01-01\n\n- old\n";
  const after = releaseChangelog(before, "0.1.1", "2026-02-02", unreleasedNotes(before));
  assert.equal(unreleasedNotes(after), "");
  assert.ok(after.includes("## [0.1.1] - 2026-02-02\n\n### Fixed\n\n- costs $1 and $& more\n\n## [0.1.0]"));
  assert.throws(() => releaseChangelog(after, "0.1.1", "2026-02-02", "x"));
  assert.equal(hasChangelogSection(after, "0.1"), false);
});

test("Unreleased may be the last section", () => {
  assert.equal(unreleasedNotes("# C\n\n## [Unreleased]\n\n- a\n"), "- a");
});

test("pins", () => {
  const text = "simulith/setup-action@v0.1.0 simulith/simulith:0.1.0 SIMULITH_VERSION=0.1.0 version: v0.1.0 simulith/simulith:latest";
  assert.equal(
    bumpPins(text, "0.2.0"),
    "simulith/setup-action@v0.2.0 simulith/simulith:0.2.0 SIMULITH_VERSION=0.2.0 version: v0.2.0 simulith/simulith:latest",
  );
});

test("the repository files keep the format this script relies on", () => {
  unreleasedNotes(repoFile("CHANGELOG.md"));
  const summary = paritySummary(repoFile("runtime/docs/aws-parity-overview.md"));
  assert.ok(summary.ops > 0 && summary.services > 0);
  const history = repoFile("runtime/docs/parity-release-history.md");
  const next = appendHistory(history, "99.0.0", "2099-01-01", summary);
  assert.equal(next.split("\n").length, history.split("\n").length + 1);
  assert.ok(next.includes(`| v99.0.0 | 2099-01-01 | ${summary.ops} | — | — | ${summary.services} |\n\n`));
  assert.equal(appendHistory(next, "99.0.0", "2099-01-01", summary), next);
});

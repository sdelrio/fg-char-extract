import assert from "node:assert/strict";
import test from "node:test";

import {
	hasLabel,
	linkedIssue,
	parseArgs,
	parseNumber,
	parseNumberList,
	selectPRForIssue,
} from "./finish-issue.mjs";

test("parseNumber accepts bare and hash-prefixed numbers", () => {
	for (const [raw, want] of [
		[41, 41],
		["41", 41],
		["#41", 41],
		["  #41 ", 41],
	]) {
		assert.equal(parseNumber(raw, "issue"), want);
	}
});

test("parseNumber rejects non-numeric input", () => {
	for (const raw of ["", "abc", "#", "41.5", "-1", null, undefined]) {
		assert.throws(() => parseNumber(raw, "issue"), /must be a number/);
	}
});

test("parseArgs understands the supported forms", () => {
	assert.deepEqual(parseArgs(["41"]), {
		issue: 41,
		pr: null,
		keepBranch: false,
		dryRun: false,
		help: false,
	});
	assert.deepEqual(parseArgs(["#41", "--dry-run", "--keep-branch"]), {
		issue: 41,
		pr: null,
		keepBranch: true,
		dryRun: true,
		help: false,
	});
	assert.deepEqual(parseArgs(["--pr", "46"]), {
		issue: null,
		pr: 46,
		keepBranch: false,
		dryRun: false,
		help: false,
	});
	assert.deepEqual(parseArgs(["--issue", "41", "--pr", "46"]), {
		issue: 41,
		pr: 46,
		keepBranch: false,
		dryRun: false,
		help: false,
	});
	assert.deepEqual(parseArgs(["--help"]), {
		issue: null,
		pr: null,
		keepBranch: false,
		dryRun: false,
		help: true,
	});
});

test("parseArgs rejects missing or conflicting arguments", () => {
	assert.throws(() => parseArgs([]), /pass an issue number or --pr/);
	assert.throws(() => parseArgs(["--pr"]), /--pr requires a value/);
	assert.throws(() => parseArgs(["--pr", "--dry-run"]), /--pr requires a value/);
	assert.throws(() => parseArgs(["--bogus"]), /unknown argument/);
	assert.throws(() => parseArgs(["41", "42"]), /unexpected argument/);
});

test("linkedIssue uses the PR closing references unless overridden", () => {
	const single = { number: 46, closingIssuesReferences: [{ number: 41 }] };
	assert.equal(linkedIssue(single), 41);
	assert.equal(linkedIssue(single, 7), 7);
});

test("linkedIssue refuses ambiguous PRs", () => {
	assert.throws(
		() => linkedIssue({ number: 46, closingIssuesReferences: [] }),
		/closes no issue/,
	);
	assert.throws(
		() =>
			linkedIssue({
				number: 46,
				closingIssuesReferences: [{ number: 41 }, { number: 42 }],
			}),
		/closes multiple issues/,
	);
});

test("selectPRForIssue prefers an open PR over merged ones", () => {
	const prs = [
		{ number: 45, state: "MERGED", mergedAt: "2026-01-01T00:00:00Z", closingIssuesReferences: [{ number: 41 }] },
		{ number: 46, state: "OPEN", mergedAt: null, closingIssuesReferences: [{ number: 41 }] },
	];
	assert.equal(selectPRForIssue(prs, 41).number, 46);
});

test("selectPRForIssue falls back to the newest merged PR", () => {
	const prs = [
		{ number: 45, state: "MERGED", mergedAt: "2026-01-01T00:00:00Z", closingIssuesReferences: [{ number: 41 }] },
		{ number: 46, state: "MERGED", mergedAt: "2026-02-01T00:00:00Z", closingIssuesReferences: [{ number: 41 }] },
	];
	assert.equal(selectPRForIssue(prs, 41).number, 46);
});

test("selectPRForIssue ignores unrelated PRs and errors when none match", () => {
	const prs = [
		{ number: 46, state: "OPEN", closingIssuesReferences: [{ number: 42 }] },
	];
	assert.throws(() => selectPRForIssue(prs, 41), /no open or merged PR closes #41/);
});

test("hasLabel reads object and string labels", () => {
	assert.equal(hasLabel([{ name: "in-progress" }], "in-progress"), true);
	assert.equal(hasLabel(["in-progress", "enhancement"], "in-progress"), true);
	assert.equal(hasLabel([{ name: "enhancement" }], "in-progress"), false);
	assert.equal(hasLabel(undefined, "in-progress"), false);
});

test("parseNumberList reads gh api number output", () => {
	assert.deepEqual(parseNumberList(""), []);
	assert.deepEqual(parseNumberList("12"), [12]);
	assert.deepEqual(parseNumberList("12\n13\n"), [12, 13]);
	assert.deepEqual(parseNumberList(" 12 \n\n13 "), [12, 13]);
});

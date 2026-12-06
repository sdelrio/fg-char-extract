#!/usr/bin/env node
// Finish the /implement-issue workflow after manual review: squash-merge the
// issue's PR, then close the issue, remove the in-progress label, drop the
// blocked_by edges from dependent issues, and sync main.
//
// Usage:
//   node scripts/finish-issue.mjs 41
//   node scripts/finish-issue.mjs --pr 46
//   node scripts/finish-issue.mjs 41 --dry-run
//
// The script only reads and writes through `gh` and `git`; it never touches the
// working tree beyond switching to main and deleting the merged PR branch.

import { execFileSync } from "node:child_process";
import path from "node:path";
import { pathToFileURL } from "node:url";

const MAIN_BRANCH = "main";
const IN_PROGRESS_LABEL = "in-progress";
const CLOSE_WAIT_MS = 10_000;
const CLOSE_POLL_MS = 1_000;

const PR_FIELDS = [
	"number",
	"title",
	"state",
	"url",
	"headRefName",
	"baseRefName",
	"mergedAt",
	"closingIssuesReferences",
];

function usage() {
	console.log(`Usage: node scripts/finish-issue.mjs <issue> [options]
       node scripts/finish-issue.mjs --pr <number> [--issue <number>] [options]

Squash-merge the reviewed PR for an issue, then clean up the workflow: close the
issue if GitHub did not, remove the in-progress label, and drop the blocked_by
edges from issues this one blocked.

Arguments:
  <issue>            Issue number, for example 41 or #41.

Options:
  --pr <number>      Merge this PR instead of resolving it from the issue.
  --issue <number>   Issue to clean up when --pr is given.
  --keep-branch      Keep the local and remote PR branch.
  --dry-run          Show the plan without merging or editing anything.
  -h, --help         Show this help.

Examples:
  node scripts/finish-issue.mjs 41
  node scripts/finish-issue.mjs --pr 46
  node scripts/finish-issue.mjs 41 --dry-run`);
}

// parseNumber accepts 41, "#41", and whitespace around either.
export function parseNumber(raw, label) {
	const text = String(raw ?? "").trim().replace(/^#/, "");
	if (!/^\d+$/.test(text)) {
		throw new Error(`${label} must be a number like 41 or #41 (got ${raw})`);
	}
	return Number(text);
}

function requireValue(argv, index, flag) {
	const value = argv[index];
	if (value === undefined || value.startsWith("-")) {
		throw new Error(`${flag} requires a value`);
	}
	return value;
}

export function parseArgs(argv) {
	const options = {
		issue: null,
		pr: null,
		keepBranch: false,
		dryRun: false,
		help: false,
	};

	for (let i = 0; i < argv.length; i++) {
		const arg = argv[i];
		switch (arg) {
			case "--pr":
				options.pr = parseNumber(requireValue(argv, ++i, "--pr"), "--pr");
				break;
			case "--issue":
				options.issue = parseNumber(requireValue(argv, ++i, "--issue"), "--issue");
				break;
			case "--keep-branch":
				options.keepBranch = true;
				break;
			case "--dry-run":
				options.dryRun = true;
				break;
			case "--help":
			case "-h":
				options.help = true;
				break;
			default:
				if (arg.startsWith("-")) {
					throw new Error(`unknown argument ${arg}`);
				}
				if (options.issue !== null) {
					throw new Error(`unexpected argument ${arg}`);
				}
				options.issue = parseNumber(arg, "issue");
		}
	}

	if (!options.help && options.issue === null && options.pr === null) {
		throw new Error("pass an issue number or --pr");
	}
	return options;
}

// linkedIssue returns the single issue a PR closes unless the caller overrides
// it explicitly.
export function linkedIssue(pr, override = null) {
	if (override !== null) {
		return override;
	}
	const refs = pr.closingIssuesReferences ?? [];
	if (refs.length === 1) {
		return refs[0].number;
	}
	if (refs.length === 0) {
		throw new Error(`PR #${pr.number} closes no issue; pass --issue`);
	}
	throw new Error(`PR #${pr.number} closes multiple issues; pass --issue`);
}

// selectPRForIssue prefers the open PR that closes the issue, then the newest
// merged one so a rerun can finish cleanup.
export function selectPRForIssue(prs, issue) {
	const linked = prs.filter((pr) =>
		(pr.closingIssuesReferences ?? []).some((ref) => ref.number === issue),
	);

	const open = linked
		.filter((pr) => pr.state === "OPEN")
		.sort((a, b) => b.number - a.number);
	if (open.length > 0) {
		return open[0];
	}

	const merged = linked
		.filter((pr) => pr.state === "MERGED")
		.sort(
			(a, b) =>
				Date.parse(b.mergedAt ?? 0) - Date.parse(a.mergedAt ?? 0) ||
				b.number - a.number,
		);
	if (merged.length > 0) {
		return merged[0];
	}

	throw new Error(`no open or merged PR closes #${issue}`);
}

export function hasLabel(labels, name) {
	return (labels ?? []).some((label) =>
		typeof label === "string" ? label === name : label.name === name,
	);
}

// parseNumberList reads the line-oriented output of `gh api --jq '.[].number'`.
export function parseNumberList(output) {
	return String(output ?? "")
		.split(/\s+/)
		.filter((value) => /^\d+$/.test(value))
		.map(Number);
}

function run(command, args, { allowFailure = false } = {}) {
	try {
		return execFileSync(command, args, {
			encoding: "utf8",
			stdio: ["ignore", "pipe", "pipe"],
		}).trim();
	} catch (error) {
		if (allowFailure) {
			return null;
		}
		const stderr = error.stderr?.toString().trim();
		const detail = stderr ? `: ${stderr}` : "";
		throw new Error(`${command} ${args.join(" ")} failed${detail}`);
	}
}

function ghJSON(args) {
	return JSON.parse(run("gh", args));
}

function currentBranch() {
	return run("git", ["branch", "--show-current"]);
}

function hasLocalBranch(name) {
	return (
		run("git", ["show-ref", "--verify", "--quiet", `refs/heads/${name}`], {
			allowFailure: true,
		}) !== null
	);
}

function hasRemoteBranch(name) {
	const output = run("git", ["ls-remote", "--heads", "origin", name], {
		allowFailure: true,
	});
	return Boolean(output);
}

function ensureCleanTree() {
	const dirty = run("git", ["status", "--porcelain"]);
	if (dirty !== "") {
		throw new Error(`working tree is not clean; commit or stash first:\n${dirty}`);
	}
}

function fetchPR(number) {
	return ghJSON([
		"pr",
		"view",
		String(number),
		"--json",
		PR_FIELDS.join(","),
	]);
}

function issueDetails(number) {
	return ghJSON([
		"issue",
		"view",
		String(number),
		"--json",
		"number,title,state,labels",
	]);
}

function sleep(ms) {
	return new Promise((resolve) => setTimeout(resolve, ms));
}

async function waitForClosed(issueNumber) {
	const deadline = Date.now() + CLOSE_WAIT_MS;
	while (Date.now() < deadline) {
		const state = run("gh", [
			"issue",
			"view",
			String(issueNumber),
			"--json",
			"state",
			"--jq",
			".state",
		]);
		if (state === "CLOSED") {
			return true;
		}
		await sleep(CLOSE_POLL_MS);
	}
	return false;
}

function deleteBranches(pr, activeBranch, { keepBranch, dryRun }) {
	if (keepBranch || pr.headRefName === MAIN_BRANCH) {
		return;
	}
	if (dryRun) {
		const exists =
			hasRemoteBranch(pr.headRefName) || hasLocalBranch(pr.headRefName);
		if (exists) {
			console.log(`Would delete branch ${pr.headRefName} (local and remote)`);
		} else {
			console.log(`Branch ${pr.headRefName} is already gone`);
		}
		return;
	}
	if (hasRemoteBranch(pr.headRefName)) {
		const deleted = run(
			"git",
			["push", "origin", "--delete", pr.headRefName],
			{ allowFailure: true },
		);
		if (deleted === null) {
			console.warn(`Could not delete remote branch ${pr.headRefName}`);
		} else {
			console.log(`Deleted remote branch ${pr.headRefName}`);
		}
	}
	if (activeBranch !== pr.headRefName && hasLocalBranch(pr.headRefName)) {
		const deleted = run("git", ["branch", "-D", pr.headRefName], {
			allowFailure: true,
		});
		if (deleted === null) {
			console.warn(`Could not delete local branch ${pr.headRefName}`);
		} else {
			console.log(`Deleted local branch ${pr.headRefName}`);
		}
	}
}

function syncMain(activeBranch, { dryRun }) {
	if (dryRun) {
		console.log(`Would update local ${MAIN_BRANCH}`);
		return;
	}
	if (activeBranch === MAIN_BRANCH) {
		run("git", ["pull", "--ff-only"]);
		console.log(`Updated ${MAIN_BRANCH}`);
		return;
	}
	const fetched = run(
		"git",
		["fetch", "origin", `${MAIN_BRANCH}:${MAIN_BRANCH}`],
		{ allowFailure: true },
	);
	if (fetched === null) {
		console.warn(
			`Could not fast-forward local ${MAIN_BRANCH}; run git pull on ${MAIN_BRANCH} manually`,
		);
		return;
	}
	console.log(`Updated local ${MAIN_BRANCH}`);
}

async function mergeAndSync(pr, { keepBranch, dryRun }) {
	const branch = currentBranch();
	if (dryRun) {
		if (pr.state === "OPEN") {
			console.log(`Would squash-merge PR #${pr.number} into ${pr.baseRefName}`);
		} else {
			console.log(`PR #${pr.number} is already ${pr.state.toLowerCase()}`);
		}
		if (branch === pr.headRefName) {
			console.log(`Would switch from ${branch} to ${MAIN_BRANCH}`);
		}
		deleteBranches(pr, branch, { keepBranch, dryRun });
		syncMain(branch, { dryRun });
		return;
	}

	ensureCleanTree();
	let activeBranch = branch;
	if (activeBranch === pr.headRefName) {
		run("git", ["switch", MAIN_BRANCH]);
		activeBranch = MAIN_BRANCH;
	}

	if (pr.state === "OPEN") {
		console.log(`Squash-merging PR #${pr.number} into ${pr.baseRefName}...`);
		run("gh", ["pr", "merge", String(pr.number), "--squash"]);
		console.log(`Merged ${pr.url}`);
	} else {
		console.log(`PR #${pr.number} is already ${pr.state.toLowerCase()}; skipping merge`);
	}

	deleteBranches(pr, activeBranch, { keepBranch, dryRun });
	syncMain(activeBranch, { dryRun });
}

async function cleanupIssue(repo, issueNumber, { dryRun }) {
	let issue = issueDetails(issueNumber);
	console.log(`Issue #${issue.number}: ${issue.title}`);

	if (issue.state === "OPEN") {
		if (dryRun) {
			console.log(`Would close issue #${issue.number} if the merge does not`);
		} else {
			const closed = await waitForClosed(issue.number);
			if (!closed) {
				run("gh", [
					"issue",
					"close",
					String(issue.number),
					"--reason",
					"completed",
				]);
				console.log(`Closed issue #${issue.number}`);
			} else {
				console.log(`Issue #${issue.number} closed by the merge`);
			}
			issue = issueDetails(issue.number);
		}
	} else {
		console.log(`Issue #${issue.number} is already closed`);
	}

	if (hasLabel(issue.labels, IN_PROGRESS_LABEL)) {
		if (dryRun) {
			console.log(`Would remove label ${IN_PROGRESS_LABEL} from #${issue.number}`);
		} else {
			run("gh", [
				"issue",
				"edit",
				String(issue.number),
				"--remove-label",
				IN_PROGRESS_LABEL,
			]);
			console.log(`Removed label ${IN_PROGRESS_LABEL} from #${issue.number}`);
		}
	}

	const blocked = parseNumberList(
		run("gh", [
			"api",
			`repos/${repo}/issues/${issue.number}/dependencies/blocking`,
			"--paginate",
			"--jq",
			".[].number",
		]),
	);
	if (blocked.length === 0) {
		console.log("No dependent issues to unblock");
		return;
	}

	if (dryRun) {
		console.log(
			`Would remove blocked_by edges from ${blocked.map((n) => `#${n}`).join(", ")}`,
		);
		return;
	}

	const blockerID = run("gh", [
		"api",
		`repos/${repo}/issues/${issue.number}`,
		"--jq",
		".id",
	]);
	for (const blockedNumber of blocked) {
		run(
			"gh",
			[
				"api",
				"--method",
				"DELETE",
				`repos/${repo}/issues/${blockedNumber}/dependencies/blocked_by/${blockerID}`,
			],
			{ allowFailure: true },
		);
	}

	const remaining = parseNumberList(
		run("gh", [
			"api",
			`repos/${repo}/issues/${issue.number}/dependencies/blocking`,
			"--paginate",
			"--jq",
			".[].number",
		]),
	);
	if (remaining.length > 0) {
		throw new Error(
			`could not remove blocked_by edges from ${remaining.map((n) => `#${n}`).join(", ")}`,
		);
	}
	console.log(`Unblocked ${blocked.map((n) => `#${n}`).join(", ")}`);
}

async function main(argv = process.argv.slice(2)) {
	const options = parseArgs(argv);
	if (options.help) {
		usage();
		return;
	}

	const repo = run("gh", [
		"repo",
		"view",
		"--json",
		"nameWithOwner",
		"-q",
		".nameWithOwner",
	]);
	console.log(`Repository: ${repo}`);
	if (options.dryRun) {
		console.log("DRY RUN: nothing will be merged or edited");
	}

	let pr;
	if (options.pr !== null) {
		pr = fetchPR(options.pr);
	} else {
		const prs = ghJSON([
			"pr",
			"list",
			"--state",
			"all",
			"--limit",
			"200",
			"--json",
			PR_FIELDS.join(","),
		]);
		pr = selectPRForIssue(prs, options.issue);
	}

	if (pr.baseRefName !== MAIN_BRANCH) {
		throw new Error(
			`PR #${pr.number} targets ${pr.baseRefName}; this workflow only merges into ${MAIN_BRANCH}`,
		);
	}
	if (pr.headRefName === MAIN_BRANCH) {
		throw new Error(`PR #${pr.number} has ${MAIN_BRANCH} as its head branch`);
	}
	if (pr.state === "CLOSED") {
		throw new Error(`PR #${pr.number} is closed without being merged`);
	}

	const issueNumber = linkedIssue(pr, options.issue);
	console.log(`PR #${pr.number} (${pr.state}): ${pr.title}`);
	console.log(`URL: ${pr.url}`);
	console.log(`Issue: #${issueNumber}`);

	await mergeAndSync(pr, options);
	await cleanupIssue(repo, issueNumber, options);

	console.log("Done.");
}

const invokedDirectly =
	process.argv[1] !== undefined &&
	pathToFileURL(path.resolve(process.argv[1])).href === import.meta.url;

if (invokedDirectly) {
	main().catch((error) => {
		console.error(`finish-issue: ${error.message}`);
		process.exitCode = 1;
	});
}

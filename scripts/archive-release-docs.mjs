#!/usr/bin/env node
/**
 * Generates the docs archive for a release tag and prepares a reviewable PR.
 *
 * Release-please creates the tag and updates the manifest, but it does not know
 * about the docs site. This script:
 *
 *   1. derives the docs version (`v0.3.0` -> `0.3`, `v0.3`) from the tag;
 *   2. adds it to `docs-site/src/lib/docs-versions.json`;
 *   3. builds the docs from the release tag in a temporary worktree so the
 *      archive matches the release, not a later `main`;
 *   4. copies the generated `<slug>/` archive and version config into the
 *      current checkout.
 *
 * The workflow then commits those files to a branch and opens a PR. Merging the
 * PR triggers the normal Pages deploy. This script never pushes or opens a PR.
 *
 * Usage:
 *   node scripts/archive-release-docs.mjs --tag fg-char-extract-v0.3.0
 *   node scripts/archive-release-docs.mjs --tag fg-char-extract-v0.3.0 --dry-run
 *
 * Writes `slug`, `label`, `branch`, and `changed` to `$GITHUB_OUTPUT` when that
 * variable is set.
 */
import { spawnSync } from 'node:child_process';
import {
	appendFileSync,
	cpSync,
	existsSync,
	mkdtempSync,
	readFileSync,
	rmSync,
	writeFileSync,
} from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';

const REPO_ROOT = path.resolve(import.meta.dirname, '..');
const DOCS_DIR = path.join(REPO_ROOT, 'docs-site');
const VERSIONS_FILE = path.join(DOCS_DIR, 'src', 'lib', 'docs-versions.json');
const DOCS_CONTENT = path.join(DOCS_DIR, 'src', 'content', 'docs');
const VERSION_CONFIG = path.join(DOCS_DIR, 'src', 'content', 'versions');

const TAG_PATTERN = /^(?:([a-z0-9]+(?:-[a-z0-9]+)*-))?v?(\d+)\.(\d+)\.(\d+)$/i;

/**
 * Parses a release-please tag into the docs slug and label.
 *
 * Accepted forms: `fg-char-extract-v0.3.0`, `v0.3.0`, `0.3.0`. Prereleases and
 * arbitrary prefixes without a `v` are rejected because the docs archive
 * convention is a minor release.
 */
export function parseReleaseTag(tag) {
	const value = String(tag ?? '').trim();
	const match = TAG_PATTERN.exec(value);

	if (!match) {
		throw new Error(
			`Unsupported release tag "${tag}"; expected fg-char-extract-vX.Y.Z, vX.Y.Z, or X.Y.Z`,
		);
	}

	const [, prefix, major, minor, patch] = match;
	if (prefix !== undefined && !value.slice(prefix.length).startsWith('v')) {
		throw new Error(
			`Unsupported release tag "${tag}"; prefixed tags must use the vX.Y.Z form`,
		);
	}

	return {
		version: `${major}.${minor}.${patch}`,
		slug: `${major}.${minor}`,
		label: `v${major}.${minor}`,
	};
}

/** Numeric comparison of `major.minor` docs slugs. */
export function compareDocsVersions(left, right) {
	const leftParts = left.split('.').map(Number);
	const rightParts = right.split('.').map(Number);
	const length = Math.max(leftParts.length, rightParts.length);

	for (let index = 0; index < length; index += 1) {
		const difference = (leftParts[index] ?? 0) - (rightParts[index] ?? 0);
		if (difference !== 0) return difference;
	}

	return 0;
}

/** Inserts a docs version, keeping the list newest first and idempotent. */
export function addDocsVersion(versions, next) {
	if (versions.some((version) => version.slug === next.slug)) return versions;

	return [...versions, next].sort((left, right) =>
		compareDocsVersions(right.slug, left.slug),
	);
}

/** Branch name used by the release workflow for the docs PR. */
export function branchName(slug) {
	return `docs/release-${slug}`;
}

function readVersions(file = VERSIONS_FILE) {
	return JSON.parse(readFileSync(file, 'utf8'));
}

function writeVersions(versions, file = VERSIONS_FILE) {
	writeFileSync(file, `${JSON.stringify(versions, null, '\t')}\n`);
}

function run(command, args, options = {}) {
	const result = spawnSync(command, args, {
		cwd: REPO_ROOT,
		encoding: 'utf8',
		stdio: 'inherit',
		...options,
	});

	if (result.status !== 0) {
		throw new Error(`${command} ${args.join(' ')} failed with exit code ${result.status}`);
	}
}

function emitOutput(key, value) {
	if (process.env.GITHUB_OUTPUT) {
		appendFileSync(process.env.GITHUB_OUTPUT, `${key}=${value}\n`);
	}
}

function parseArgs(argv) {
	let tag;
	let dryRun = false;

	for (let index = 0; index < argv.length; index += 1) {
		const argument = argv[index];

		if (argument === '--tag') {
			tag = argv[(index += 1)];
		} else if (argument === '--dry-run') {
			dryRun = true;
		} else if (!argument.startsWith('-') && tag === undefined) {
			tag = argument;
		} else {
			throw new Error(`Unknown argument "${argument}"`);
		}
	}

	if (!tag) throw new Error('Missing release tag; pass --tag <tag>');

	return { tag, dryRun };
}

function buildArchiveFromTag({ tag, slug, label }) {
	const parent = mkdtempSync(path.join(tmpdir(), 'fgce-release-docs-'));
	const worktree = path.join(parent, 'repo');
	const worktreeDocs = path.join(worktree, 'docs-site');
	const worktreeVersions = path.join(worktreeDocs, 'src', 'lib', 'docs-versions.json');

	try {
		run('git', ['worktree', 'add', '--detach', worktree, tag]);

		if (!existsSync(worktreeVersions)) {
			throw new Error(
				`Release tag ${tag} predates docs-site/src/lib/docs-versions.json; archive this release manually`,
			);
		}

		// Use the tag's archive list plus the new version. This keeps a
		// maintenance release from trying to generate versions that only exist
		// on main.
		writeVersions(
			addDocsVersion(readVersions(worktreeVersions), { slug, label }),
			worktreeVersions,
		);

		run('npm', ['ci', '--ignore-scripts'], { cwd: worktreeDocs });
		run('npm', ['run', 'build'], { cwd: worktreeDocs });

		const generatedArchive = path.join(worktreeDocs, 'src', 'content', 'docs', slug);
		const generatedConfig = path.join(worktreeDocs, 'src', 'content', 'versions', `${slug}.json`);

		if (!existsSync(generatedArchive)) {
			throw new Error(`The docs build did not generate ${generatedArchive}`);
		}
		if (!existsSync(generatedConfig)) {
			throw new Error(`The docs build did not generate ${generatedConfig}`);
		}

		cpSync(generatedArchive, path.join(DOCS_CONTENT, slug), { recursive: true });
		cpSync(generatedConfig, path.join(VERSION_CONFIG, `${slug}.json`));
	} finally {
		try {
			run('git', ['worktree', 'remove', '--force', worktree]);
		} catch {
			// The worktree may not have been created; the temp directory removal
			// below still cleans up.
		}
		rmSync(parent, { recursive: true, force: true });
	}
}

function main(argv) {
	const { tag, dryRun } = parseArgs(argv);
	const release = parseReleaseTag(tag);
	const versions = readVersions();
	const archiveDir = path.join(DOCS_CONTENT, release.slug);
	const archiveConfig = path.join(VERSION_CONFIG, `${release.slug}.json`);
	const hasVersion = versions.some((version) => version.slug === release.slug);
	const hasArchive = existsSync(archiveDir) && existsSync(archiveConfig);
	const nextVersions = addDocsVersion(versions, {
		slug: release.slug,
		label: release.label,
	});
	const changed = !hasVersion || !hasArchive;

	emitOutput('slug', release.slug);
	emitOutput('label', release.label);
	emitOutput('branch', branchName(release.slug));
	emitOutput('changed', String(changed));

	if (!changed) {
		console.log(`${release.label} docs are already archived; nothing to do.`);
		return 0;
	}

	if (dryRun) {
		console.log(
			`Would archive ${release.label} from ${tag} into docs-site/src/content/docs/${release.slug}/`,
		);
		return 0;
	}

	if (!hasArchive) {
		buildArchiveFromTag({
			tag,
			slug: release.slug,
			label: release.label,
		});
	}

	if (!hasVersion) {
		writeVersions(nextVersions);
	}

	console.log(`Archived ${release.label} docs from ${tag}.`);
	return 0;
}

if (import.meta.url === `file://${process.argv[1]}`) {
	process.exitCode = main(process.argv.slice(2));
}

#!/usr/bin/env node
/**
 * Guards the versioned documentation build (#54).
 *
 * Modes:
 *   node scripts/check-docs-versions.mjs           clean-tree guard + build output checks
 *   node scripts/check-docs-versions.mjs --build   snapshot, build, compare, output checks
 *   node scripts/check-docs-versions.mjs --dist    build output checks only
 *
 * The clean-tree guard fails when the committed version sources differ from
 * `HEAD`, which is how a stale or overwritten archive shows up in CI. `--build`
 * compares the status before and after `npm run build`, so in-flight local edits
 * to unversioned pages do not trip the guard.
 */
import { spawnSync } from 'node:child_process';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import path from 'node:path';

const BASE = '/fg-char-extract';
const DOCS_DIR = 'docs-site';
// Resolve from the script location so `task docs-build` (cwd `docs-site/`) and
// a repo-root `npm run build` guard behave the same.
const REPO_ROOT = path.resolve(import.meta.dirname, '..');
const DIST_DIR = path.join(REPO_ROOT, DOCS_DIR, 'dist');
const VERSIONS_DIR = path.join(REPO_ROOT, DOCS_DIR, 'src', 'content', 'versions');
const DOCS_VERSIONS_FILE = path.join(REPO_ROOT, DOCS_DIR, 'src', 'lib', 'docs-versions.json');

/** Directories whose committed contents a build must never rewrite. */
export const VERSION_DIRS = [
	path.posix.join(DOCS_DIR, 'src', 'content', 'docs'),
	path.posix.join(DOCS_DIR, 'src', 'content', 'versions'),
	path.posix.join(DOCS_DIR, 'src', 'lib', 'docs-versions.json'),
	path.posix.join(DOCS_DIR, 'public'),
];

const IMAGE_EXTENSIONS = new Set([
	'.avif',
	'.gif',
	'.ico',
	'.jpeg',
	'.jpg',
	'.png',
	'.svg',
	'.webp',
]);

/** Splits `git status --porcelain` output into its non-empty lines. */
export function parsePorcelain(output) {
	return output
		.split('\n')
		.map((line) => line.trimEnd())
		.filter((line) => line !== '');
}

/** Status lines that appeared after a build. */
export function newChanges(before, after) {
	const baseline = new Set(before);

	return after.filter((line) => !baseline.has(line));
}

/**
 * Files that duplicate shared images inside an archived version.
 *
 * `starlight-versions` copies referenced public assets when it archives the
 * current docs; this repo keeps images shared, so a copy means a raw Markdown
 * `<img>` slipped back in.
 */
export function versionedImageCopies(files, slugs) {
	const slugSet = new Set(slugs);

	return files.filter((file) => {
		const segments = file.split('/');
		const extension = path.posix.extname(file).toLowerCase();

		for (let index = 0; index < segments.length; index += 1) {
			const segment = segments[index];
			const next = segments[index + 1];

			if (slugSet.has(segment) && (next === 'images' || IMAGE_EXTENSIONS.has(extension))) {
				return true;
			}

			if (segment === 'images' && next !== undefined && slugSet.has(next)) {
				return true;
			}
		}

		return false;
	});
}

/** Matches `href="…"` and the unquoted `href=…` emitted by `set:html`. */
function hasHref(html, href) {
	return new RegExp(`href=(?:"${href}"|${href})(?=[\\s>])`).test(html);
}

/** Matches a version-selector `<option value="…">`. */
function hasOptionValue(html, value) {
	return new RegExp(`value=(?:"${value}"|${value})(?=[\\s>])`).test(html);
}

/** Checks the rendered HTML for the version switcher and its cross-links. */
export function checkDistHtml({ canaryHtml, archivedHtml, slug, latestSlug = slug }) {
	const problems = [];
	const archivedUrl = `${BASE}/${slug}/`;

	if (!canaryHtml.includes('starlight-version-select')) {
		problems.push(`canary page is missing the version selector`);
	} else if (!hasOptionValue(canaryHtml, archivedUrl)) {
		problems.push(`canary version selector is missing ${archivedUrl}`);
	}

	if (slug === latestSlug && !hasHref(canaryHtml, archivedUrl)) {
		problems.push(`canary page is missing the "Latest release" indicator to ${archivedUrl}`);
	}

	if (!hasHref(archivedHtml, `${BASE}/`)) {
		problems.push(`archived page ${slug} does not link back to the latest docs`);
	}

	if (!canaryHtml.includes('data-version="current"')) {
		problems.push(`search on canary is not scoped to the current docs`);
	}

	if (!archivedHtml.includes(`data-version="${slug}"`)) {
		problems.push(`search on ${slug} is not scoped to the archived version`);
	}

	return problems;
}

function run(command, args, options = {}) {
	return spawnSync(command, args, { encoding: 'utf8', ...options });
}

function gitStatus() {
	const result = run('git', ['status', '--porcelain', '--', ...VERSION_DIRS], {
		cwd: REPO_ROOT,
	});

	if (result.status !== 0) {
		throw new Error(`git status failed: ${result.stderr.trim()}`);
	}

	return parsePorcelain(result.stdout);
}

function archivedSlugs() {
	return readdirSync(VERSIONS_DIR)
		.filter((entry) => entry.endsWith('.json'))
		.map((entry) => entry.slice(0, -'.json'.length))
		.sort();
}

/** Newest archive from the single docs version list, if available. */
function latestArchivedSlug() {
	try {
		const versions = JSON.parse(readFileSync(DOCS_VERSIONS_FILE, 'utf8'));

		return Array.isArray(versions) ? versions[0]?.slug : undefined;
	} catch {
		return undefined;
	}
}

function listFiles(directory, prefix = '') {
	const entries = readdirSync(directory, { withFileTypes: true });
	const files = [];

	for (const entry of entries) {
		const relativePath = prefix === '' ? entry.name : `${prefix}/${entry.name}`;
		if (entry.isDirectory()) {
			files.push(...listFiles(path.join(directory, entry.name), relativePath));
		} else {
			files.push(relativePath);
		}
	}

	return files;
}

function distProblems() {
	if (!isDirectory(DIST_DIR)) {
		return [`no docs build found at ${DIST_DIR}; run \`npm run build\` in ${DOCS_DIR}`];
	}

	const canaryPath = path.join(DIST_DIR, 'index.html');
	if (!isFile(canaryPath)) {
		return [`missing ${canaryPath}`];
	}

	const problems = [];
	const canaryHtml = readFileSync(canaryPath, 'utf8');
	const slugs = archivedSlugs();
	const latestSlug = latestArchivedSlug();

	for (const slug of slugs) {
		const archivedPath = path.join(DIST_DIR, slug, 'index.html');

		if (!isFile(archivedPath)) {
			problems.push(`missing archived page ${archivedPath}`);
			continue;
		}

		problems.push(
			...checkDistHtml({
				canaryHtml,
				archivedHtml: readFileSync(archivedPath, 'utf8'),
				slug,
				latestSlug,
			}),
		);
	}

	const copies = versionedImageCopies(listFiles(DIST_DIR), slugs);
	for (const copy of copies) {
		problems.push(`versioned image copy ${path.join(DIST_DIR, copy)}; use DocFigure`);
	}

	return problems;
}

function isFile(filePath) {
	try {
		return statSync(filePath).isFile();
	} catch {
		return false;
	}
}

function isDirectory(directory) {
	try {
		return statSync(directory).isDirectory();
	} catch {
		return false;
	}
}

function report(title, problems) {
	if (problems.length === 0) return true;

	console.error(`check-docs-versions: ${title}`);
	for (const problem of problems) console.error(`  - ${problem}`);

	return false;
}

function build() {
	const result = run('npm', ['run', 'build'], {
		cwd: path.join(REPO_ROOT, DOCS_DIR),
		stdio: 'inherit',
	});

	return result.status ?? 1;
}

function main(argv) {
	const buildMode = argv.includes('--build');
	const distOnly = argv.includes('--dist');
	let ok = true;

	if (buildMode) {
		const before = gitStatus();
		const exitCode = build();
		if (exitCode !== 0) return exitCode;
		ok = report('the build changed committed version files', newChanges(before, gitStatus())) && ok;
	} else if (!distOnly) {
		ok = report('versioned sources differ from HEAD; commit or revert them', gitStatus()) && ok;
	}

	ok = report('docs build output is incomplete', distProblems()) && ok;

	if (ok) console.log('check-docs-versions: OK');

	return ok ? 0 : 1;
}

if (import.meta.url === `file://${process.argv[1]}`) {
	process.exitCode = main(process.argv.slice(2));
}

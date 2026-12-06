#!/usr/bin/env node
/**
 * Measures the hardcoded base-path surface for the latest-release-default
 * docs spike (#55).
 *
 * The production docs deploy at `/fg-char-extract/`. Moving Canary to
 * `/fg-char-extract/canary/`, or serving a release snapshot at the root, means
 * every internal link that hardcodes the base path has to move with it. This
 * script turns that surface into reproducible counts instead of an estimate.
 *
 * Usage:
 *   node scripts/docs-base-surface.mjs          Markdown summary
 *   node scripts/docs-base-surface.mjs --json   machine-readable summary
 */
import { readdirSync, readFileSync, statSync } from 'node:fs';
import path from 'node:path';

const BASE = '/fg-char-extract';
const REPO_ROOT = path.resolve(import.meta.dirname, '..');
const DOCS_ROOT = path.join(REPO_ROOT, 'docs-site');
const DOCS_CONTENT = path.join(DOCS_ROOT, 'src', 'content', 'docs');
const DOCS_COMPONENTS = path.join(DOCS_ROOT, 'src', 'components');
const DOCS_STYLES = path.join(DOCS_ROOT, 'src', 'styles');

const DOC_LINK_PATTERN = /(?:href\s*=\s*["']|link:\s*|\]\()\s*(\/fg-char-extract\/[^"')\s]*)/g;
const RELATIVE_IMPORT_PATTERN = /from\s+['"](\.\.\/\.\.\/components\/[^'"]+)['"]/g;
const CSS_BASE_URL_PATTERN = /url\(\s*['"]?(\/fg-char-extract\/[^'")]+)['"]?\s*\)/g;
const BASE_URL_USAGE_PATTERN = /import\.meta\.env\.BASE_URL/g;
const CONFIG_BASE_PATTERN = /const\s+BASE_PATH\s*=\s*['"]([^'"]+)['"]/g;

/** Internal docs links written directly in MDX or HTML. */
export function matchDocLinks(text) {
	return [...text.matchAll(DOC_LINK_PATTERN)].map((match) => match[1]);
}

/** Relative component imports that gain a directory level when nested. */
export function matchRelativeImports(text) {
	return [...text.matchAll(RELATIVE_IMPORT_PATTERN)].map((match) => match[1]);
}

/** Stylesheet asset URLs that hardcode the deployed base path. */
export function matchCssBaseUrls(text) {
	return [...text.matchAll(CSS_BASE_URL_PATTERN)].map((match) => match[1]);
}

/** Base-aware component references (`import.meta.env.BASE_URL`). */
export function matchBaseUrlUsages(text) {
	return [...text.matchAll(BASE_URL_USAGE_PATTERN)].length;
}

/** Astro config base-path constants. */
export function matchConfigBasePaths(text) {
	return [...text.matchAll(CONFIG_BASE_PATTERN)].map((match) => match[1]);
}

function isArchivedDoc(filePath) {
	return /\/src\/content\/docs\/\d[^/]*\//.test(filePath);
}

function pushMatches(target, file, values) {
	for (const value of values) target.push({ path: file, value });
}

/** Summarizes a list of `{ path, text }` records into surface buckets. */
export function summarize(files) {
	const result = {
		currentDocLinks: [],
		archivedDocLinks: [],
		relativeImports: [],
		baseUrlUsages: [],
		cssBaseUrls: [],
		configBasePaths: [],
	};

	for (const file of files) {
		if (file.path.endsWith('.mdx')) {
			const links = matchDocLinks(file.text);
			pushMatches(isArchivedDoc(file.path) ? result.archivedDocLinks : result.currentDocLinks, file.path, links);
			pushMatches(result.relativeImports, file.path, matchRelativeImports(file.text));
		}

		if (file.path.endsWith('.astro')) {
			const usages = matchBaseUrlUsages(file.text);
			for (let index = 0; index < usages; index += 1) {
				result.baseUrlUsages.push({ path: file.path, value: 'import.meta.env.BASE_URL' });
			}
		}

		if (file.path.endsWith('.css')) {
			pushMatches(result.cssBaseUrls, file.path, matchCssBaseUrls(file.text));
		}

		if (/[/\\]astro\.config\.mjs$/.test(file.path)) {
			pushMatches(result.configBasePaths, file.path, matchConfigBasePaths(file.text));
		}
	}

	return result;
}

function walk(directory, out = []) {
	for (const entry of readdirSync(directory)) {
		const fullPath = path.join(directory, entry);

		if (statSync(fullPath).isDirectory()) {
			walk(fullPath, out);
		} else {
			out.push({ path: fullPath, text: readFileSync(fullPath, 'utf8') });
		}
	}

	return out;
}

function readSurface() {
	const files = [
		...walk(DOCS_CONTENT),
		...walk(DOCS_COMPONENTS),
		...walk(DOCS_STYLES),
		{ path: path.join(DOCS_ROOT, 'astro.config.mjs'), text: readFileSync(path.join(DOCS_ROOT, 'astro.config.mjs'), 'utf8') },
	];

	return summarize(files);
}

function relative(filePath) {
	return path.relative(REPO_ROOT, filePath);
}

function countByFile(entries) {
	const counts = new Map();

	for (const entry of entries) {
		counts.set(entry.path, (counts.get(entry.path) ?? 0) + 1);
	}

	return [...counts.entries()]
		.map(([filePath, count]) => [relative(filePath), count])
		.sort(([a], [b]) => a.localeCompare(b));
}

/** Markdown report used by the spike decision record. */
export function renderReport(surface) {
	const rows = [
		['Current-doc internal links', surface.currentDocLinks],
		['Frozen-archive internal links', surface.archivedDocLinks],
		['Relative component imports', surface.relativeImports],
		['`import.meta.env.BASE_URL` usages', surface.baseUrlUsages],
		['CSS base-path asset URLs', surface.cssBaseUrls],
		['Astro config base constants', surface.configBasePaths],
	];

	const lines = ['| Surface | Count | Files |', '| --- | ---: | --- |'];
	for (const [label, entries] of rows) {
		const files = countByFile(entries);
		lines.push(`| ${label} | ${entries.length} | ${files.length} |`);
	}

	for (const [label, entries] of rows) {
		const files = countByFile(entries);
		if (files.length === 0) continue;

		lines.push('', `### ${label}`, '', '| File | Count |', '| --- | ---: |');
		for (const [filePath, count] of files) lines.push(`| \`${filePath}\` | ${count} |`);
	}

	return `${lines.join('\n')}\n`;
}

function main(argv) {
	const surface = readSurface();

	if (argv.includes('--json')) {
		console.log(JSON.stringify(surface, null, 2));
		return 0;
	}

	process.stdout.write(renderReport(surface));
	return 0;
}

if (import.meta.url === `file://${process.argv[1]}`) {
	process.exitCode = main(process.argv.slice(2));
}

export { BASE };

import assert from 'node:assert/strict';
import { describe, test } from 'node:test';

import {
	VERSION_DIRS,
	checkDistHtml,
	newChanges,
	parsePorcelain,
	versionedImageCopies,
} from './check-docs-versions.mjs';

describe('parsePorcelain', () => {
	test('lists changed paths', () => {
		const out = [' M docs-site/src/content/docs/index.mdx', '?? docs-site/public/images/0.2/x.png', ''].join(
			'\n',
		);

		assert.deepEqual(parsePorcelain(out), [
			' M docs-site/src/content/docs/index.mdx',
			'?? docs-site/public/images/0.2/x.png',
		]);
	});

	test('returns nothing for an empty status', () => {
		assert.deepEqual(parsePorcelain(''), []);
		assert.deepEqual(parsePorcelain('\n'), []);
	});
});

describe('newChanges', () => {
	test('reports only entries that appeared after the build', () => {
		const before = ['?? docs-site/src/content/versions/0.3.json'];
		const after = [
			'?? docs-site/src/content/versions/0.3.json',
			' M docs-site/src/content/docs/0.3/index.mdx',
		];

		assert.deepEqual(newChanges(before, after), [' M docs-site/src/content/docs/0.3/index.mdx']);
	});

	test('reports nothing when the build left the tree unchanged', () => {
		assert.deepEqual(newChanges([''], ['']), []);
	});
});

describe('versionedImageCopies', () => {
	test('flags images nested under an archived version', () => {
		assert.deepEqual(
			versionedImageCopies(
				['0.2/index.html', '0.2/images/quickstart-library.png', 'images/screenshots/x.png'],
				['0.2'],
			),
			['0.2/images/quickstart-library.png'],
		);
	});

	test('flags versioned directories inside the shared image tree', () => {
		assert.deepEqual(versionedImageCopies(['images/0.2/cover.png'], ['0.2']), ['images/0.2/cover.png']);
	});

	test('accepts an archive made of HTML only', () => {
		assert.deepEqual(
			versionedImageCopies(['0.2/index.html', 'images/cover-demo.png', '_astro/x.css'], ['0.2']),
			[],
		);
	});
});

describe('checkDistHtml', () => {
	const goodCanary = `
		<header><starlight-version-select>
			<option value="/fg-char-extract/0.2/">v0.2</option>
		</starlight-version-select>
		<a href="/fg-char-extract/0.2/">Latest release: v0.2</a></header>
		<site-search data-version="current"></site-search>`;
	const goodArchived = `
		<header><starlight-version-select></starlight-version-select></header>
		<p>Older version. Read the <a href="/fg-char-extract/">latest docs</a>.</p>
		<site-search data-version="0.2"></site-search>`;

	test('requires version-scoped search metadata', () => {
		const problems = checkDistHtml({
			canaryHtml: goodCanary.replace('data-version="current"', ''),
			archivedHtml: goodArchived.replace('data-version="0.2"', ''),
			slug: '0.2',
		});

		assert.equal(problems.length, 2);
		assert.match(problems[0], /search on canary/);
		assert.match(problems[1], /search on 0.2/);
	});

	test('accepts a build with the switcher and both directions of links', () => {
		assert.deepEqual(
			checkDistHtml({ canaryHtml: goodCanary, archivedHtml: goodArchived, slug: '0.2' }),
			[],
		);
	});

	test('accepts older archives that are only in the selector', () => {
		const canaryHtml = `
			<starlight-version-select>
				<option value="/fg-char-extract/0.3/">v0.3</option>
				<option value="/fg-char-extract/0.2/">v0.2</option>
			</starlight-version-select>
			<a href="/fg-char-extract/0.3/">Latest release: v0.3</a>
			<site-search data-version="current"></site-search>`;

		assert.deepEqual(
			checkDistHtml({
				canaryHtml,
				archivedHtml: goodArchived,
				slug: '0.2',
				latestSlug: '0.3',
			}),
			[],
		);
	});

	test('requires the selector option for an older archive', () => {
		const canaryHtml = `
			<starlight-version-select>
				<option value="/fg-char-extract/0.3/">v0.3</option>
			</starlight-version-select>
			<a href="/fg-char-extract/0.3/">Latest release: v0.3</a>
			<site-search data-version="current"></site-search>`;

		const problems = checkDistHtml({
			canaryHtml,
			archivedHtml: goodArchived,
			slug: '0.2',
			latestSlug: '0.3',
		});

		assert.equal(problems.length, 1);
		assert.match(problems[0], /version selector/);
	});

	test('accepts unquoted attributes emitted by set:html', () => {
		assert.deepEqual(
			checkDistHtml({
				canaryHtml:
					'<starlight-version-select>' +
					'<option value=/fg-char-extract/0.2/>v0.2</option>' +
					'</starlight-version-select>' +
					'<a href=/fg-char-extract/0.2/>Latest release: v0.2</a>' +
					'<site-search data-version="current"></site-search>',
				archivedHtml:
					'<a href=/fg-char-extract/>latest version</a>' +
					'<site-search data-version="0.2"></site-search>',
				slug: '0.2',
			}),
			[],
		);
	});

	test('requires the version selector on canary', () => {
		const problems = checkDistHtml({
			canaryHtml:
				'<option value="/fg-char-extract/0.2/">v0.2</option>' +
				'<a href="/fg-char-extract/0.2/">Latest release: v0.2</a>' +
				'<site-search data-version="current"></site-search>',
			archivedHtml: goodArchived,
			slug: '0.2',
		});

		assert.equal(problems.length, 1);
		assert.match(problems[0], /version selector/);
	});

	test('requires the canary release indicator', () => {
		const problems = checkDistHtml({
			canaryHtml:
				'<starlight-version-select>' +
				'<option value="/fg-char-extract/0.2/">v0.2</option>' +
				'</starlight-version-select>' +
				'<site-search data-version="current"></site-search>',
			archivedHtml: goodArchived,
			slug: '0.2',
		});

		assert.equal(problems.length, 1);
		assert.match(problems[0], /Latest release/);
	});

	test('requires archived pages to link back to canary', () => {
		const problems = checkDistHtml({
			canaryHtml: goodCanary,
			archivedHtml:
				'<starlight-version-select></starlight-version-select>' +
				'<site-search data-version="0.2"></site-search>',
			slug: '0.2',
		});

		assert.equal(problems.length, 1);
		assert.match(problems[0], /latest docs/);
	});
});

describe('VERSION_DIRS', () => {
	test('covers the committed version sources', () => {
		assert.ok(VERSION_DIRS.includes('docs-site/src/content/docs'));
		assert.ok(VERSION_DIRS.includes('docs-site/src/content/versions'));
		assert.ok(VERSION_DIRS.includes('docs-site/src/lib/docs-versions.json'));
		assert.ok(VERSION_DIRS.includes('docs-site/public'));
	});
});

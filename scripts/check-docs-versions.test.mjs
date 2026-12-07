import assert from 'node:assert/strict';
import { describe, test } from 'node:test';

import {
	VERSION_DIRS,
	checkDistHtml,
	newChanges,
	parsePorcelain,
	versionMenu,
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
		<header><div class="fgce-dropdown fgce-version">
			<button class="fgce-nav-link fgce-nav-toggle" type="button">Latest</button>
			<div class="fgce-dropdown-menu fgce-version-menu" data-fgce-version-menu>
				<a href="/fg-char-extract/" class="fgce-dropdown-link">Latest</a>
				<a href="/fg-char-extract/0.2/" class="fgce-dropdown-link">v0.2</a>
			</div>
		</div></header>
		<site-search data-version="current"></site-search>`;
	const goodArchived = `
		<header><div class="fgce-dropdown fgce-version">
			<div class="fgce-dropdown-menu fgce-version-menu" data-fgce-version-menu>
				<a href="/fg-char-extract/">Latest</a>
				<a href="/fg-char-extract/0.2/">v0.2</a>
			</div>
		</div></header>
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

	test('accepts older archives that are only in the switcher', () => {
		const canaryHtml = `
			<div class="fgce-dropdown-menu fgce-version-menu" data-fgce-version-menu>
				<a href="/fg-char-extract/0.3/">v0.3</a>
				<a href="/fg-char-extract/0.2/">v0.2</a>
			</div>
			<site-search data-version="current"></site-search>`;

		assert.deepEqual(
			checkDistHtml({ canaryHtml, archivedHtml: goodArchived, slug: '0.2' }),
			[],
		);
	});

	test('requires the switcher entry for an older archive', () => {
		const canaryHtml = `
			<div class="fgce-dropdown-menu fgce-version-menu" data-fgce-version-menu>
				<a href="/fg-char-extract/0.3/">v0.3</a>
			</div>
			<site-search data-version="current"></site-search>`;

		const problems = checkDistHtml({ canaryHtml, archivedHtml: goodArchived, slug: '0.2' });

		assert.equal(problems.length, 1);
		assert.match(problems[0], /version selector/);
	});

	test('accepts unquoted attributes emitted by set:html', () => {
		assert.deepEqual(
			checkDistHtml({
				canaryHtml:
					'<div class=fgce-version-menu data-fgce-version-menu>' +
					'<a href=/fg-char-extract/0.2/>v0.2</a>' +
					'</div>' +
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
				'<a href="/fg-char-extract/0.2/">v0.2</a>' +
				'<site-search data-version="current"></site-search>',
			archivedHtml: goodArchived,
			slug: '0.2',
		});

		assert.equal(problems.length, 1);
		assert.match(problems[0], /version selector/);
	});

	test('requires archived pages to link back to canary', () => {
		const problems = checkDistHtml({
			canaryHtml: goodCanary,
			archivedHtml: '<site-search data-version="0.2"></site-search>',
			slug: '0.2',
		});

		assert.equal(problems.length, 1);
		assert.match(problems[0], /latest docs/);
	});
});

describe('versionMenu', () => {
	test('returns the switcher markup only', () => {
		const html =
			'<header><div data-fgce-version-menu><a href="/x/">v0.3</a></div>' +
			'<a href="/y/">release</a></header>';

		assert.equal(versionMenu(html), ' data-fgce-version-menu><a href="/x/">v0.3</a>');
	});

	test('returns undefined when the switcher is absent', () => {
		assert.equal(versionMenu('<header><a href="/x/">v0.3</a></header>'), undefined);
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

/**
 * Unit tests for the version-aware URL helpers.
 *
 * Run with `node --test src/lib/version-url.test.ts` from `docs-site/`.
 */
import assert from 'node:assert/strict';
import { describe, test } from 'node:test';

import {
	activeVersion,
	archivedHref,
	CURRENT_VERSION_LABEL,
	DOCS_VERSIONS,
	normalizeBase,
	versionHref,
	type DocsVersion,
} from './version-url.ts';

const BASE = '/fg-char-extract/';
const CANARY = '/fg-char-extract/';
const ARCHIVED = '/fg-char-extract/0.2/'; // #54: v0.2 archive
const VERSIONS: readonly DocsVersion[] = [{ slug: '0.2', label: 'v0.2' }];

describe('docs version list', () => {
	test('labels the current docs "Latest" in the switcher', () => {
		assert.equal(CURRENT_VERSION_LABEL, 'Latest');
	});

	test('lists the archives newest first', () => {
		assert.ok(DOCS_VERSIONS.length > 0);
		assert.deepEqual(DOCS_VERSIONS[0], VERSIONS[0]);
	});
});

describe('normalizeBase', () => {
	test('adds the leading and trailing slash', () => {
		assert.equal(normalizeBase('fg-char-extract'), '/fg-char-extract/');
		assert.equal(normalizeBase('/fg-char-extract'), '/fg-char-extract/');
		assert.equal(normalizeBase('/fg-char-extract/'), '/fg-char-extract/');
	});

	test('keeps the root base', () => {
		assert.equal(normalizeBase(''), '/');
		assert.equal(normalizeBase('/'), '/');
	});
});

describe('activeVersion', () => {
	test('returns the archived version for its own paths', () => {
		assert.equal(activeVersion(ARCHIVED, BASE, VERSIONS)?.slug, '0.2');
		assert.equal(activeVersion(`${ARCHIVED}index.html`, BASE, VERSIONS)?.slug, '0.2');
	});

	test('returns undefined on canary pages', () => {
		assert.equal(activeVersion(CANARY, BASE, VERSIONS), undefined);
		assert.equal(activeVersion(`${BASE}quickstart/`, BASE, VERSIONS), undefined);
	});

	test('matches whole segments only', () => {
		assert.equal(activeVersion(`${BASE}0.20/`, BASE, VERSIONS), undefined);
		assert.equal(activeVersion(`${BASE}0.2-notes/`, BASE, VERSIONS), undefined);
	});

	test('ignores version-like segments outside the docs base', () => {
		assert.equal(activeVersion('/other/0.2/', BASE, VERSIONS), undefined);
	});

	test('accepts a base without a trailing slash', () => {
		assert.equal(activeVersion(ARCHIVED, '/fg-char-extract', VERSIONS)?.slug, '0.2');
	});
});

describe('versionHref', () => {
	test('keeps external, protocol-relative, mail and anchor links untouched', () => {
		for (const href of [
			'https://github.com/sdelrio/fg-char-extract',
			'http://example.com/x',
			'//cdn.example.com/x',
			'mailto:someone@example.com',
			'#faq',
		]) {
			assert.equal(versionHref(href, ARCHIVED, BASE, VERSIONS), href);
		}
	});

	test('resolves relative paths against canary', () => {
		assert.equal(versionHref('quickstart/', CANARY, BASE, VERSIONS), `${BASE}quickstart/`);
		assert.equal(versionHref('/', CANARY, BASE, VERSIONS), CANARY);
		assert.equal(
			versionHref('quickstart/#optional-local-web-ui', CANARY, BASE, VERSIONS),
			`${BASE}quickstart/#optional-local-web-ui`,
		);
	});

	test('resolves base-prefixed paths against canary without doubling the base', () => {
		assert.equal(
			versionHref('/fg-char-extract/quickstart/', CANARY, BASE, VERSIONS),
			`${BASE}quickstart/`,
		);
	});

	test('keeps the selected version for relative paths', () => {
		assert.equal(versionHref('quickstart/', ARCHIVED, BASE, VERSIONS), `${ARCHIVED}quickstart/`);
		assert.equal(versionHref('/', ARCHIVED, BASE, VERSIONS), ARCHIVED);
		assert.equal(
			versionHref('usage-examples/#local-web-ui', ARCHIVED, BASE, VERSIONS),
			`${ARCHIVED}usage-examples/#local-web-ui`,
		);
	});

	test('rewrites base-prefixed paths into the selected version', () => {
		assert.equal(
			versionHref('/fg-char-extract/quickstart/', ARCHIVED, BASE, VERSIONS),
			`${ARCHIVED}quickstart/`,
		);
		assert.equal(versionHref('/fg-char-extract/', ARCHIVED, BASE, VERSIONS), ARCHIVED);
	});

	test('never double-prefixes a path that already targets an archived version', () => {
		assert.equal(versionHref('0.2/', CANARY, BASE, VERSIONS), ARCHIVED);
		assert.equal(versionHref('/fg-char-extract/0.2/', ARCHIVED, BASE, VERSIONS), ARCHIVED);
	});

	test('leaves site-absolute paths outside the docs base alone', () => {
		assert.equal(versionHref('/favicon.svg', ARCHIVED, BASE, VERSIONS), '/favicon.svg');
	});

	test('works with a base that has no trailing slash', () => {
		assert.equal(
			versionHref('quickstart/', ARCHIVED, '/fg-char-extract', VERSIONS),
			`${ARCHIVED}quickstart/`,
		);
	});
});

describe('archivedHref', () => {
	test('builds an absolute archive URL', () => {
		assert.equal(archivedHref(VERSIONS[0]!, BASE), ARCHIVED);
		assert.equal(archivedHref(VERSIONS[0]!, BASE, 'index.html'), `${ARCHIVED}index.html`);
	});
});

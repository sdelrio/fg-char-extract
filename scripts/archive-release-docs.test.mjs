import assert from 'node:assert/strict';
import { test } from 'node:test';

import {
	addDocsVersion,
	branchName,
	compareDocsVersions,
	parseReleaseTag,
} from './archive-release-docs.mjs';

test('parseReleaseTag handles release-please and bare tags', () => {
	assert.deepEqual(parseReleaseTag('fg-char-extract-v0.3.0'), {
		version: '0.3.0',
		slug: '0.3',
		label: 'v0.3',
	});
	assert.deepEqual(parseReleaseTag('v10.4.2'), {
		version: '10.4.2',
		slug: '10.4',
		label: 'v10.4',
	});
	assert.deepEqual(parseReleaseTag('0.3.0'), {
		version: '0.3.0',
		slug: '0.3',
		label: 'v0.3',
	});
});

test('parseReleaseTag rejects prereleases and malformed tags', () => {
	for (const tag of ['v0.3', 'v0.3.0-beta.1', 'release-0.3.0', '']) {
		assert.throws(() => parseReleaseTag(tag), /release tag/i, tag);
	}
});

test('compareDocsVersions orders numeric segments, not strings', () => {
	assert.ok(compareDocsVersions('0.10', '0.9') > 0);
	assert.ok(compareDocsVersions('0.9', '0.10') < 0);
	assert.equal(compareDocsVersions('0.3', '0.3'), 0);
});

test('addDocsVersion inserts newest first and is idempotent', () => {
	const versions = [
		{ slug: '0.2', label: 'v0.2' },
		{ slug: '0.9', label: 'v0.9' },
	];

	assert.deepEqual(addDocsVersion(versions, { slug: '0.10', label: 'v0.10' }), [
		{ slug: '0.10', label: 'v0.10' },
		{ slug: '0.9', label: 'v0.9' },
		{ slug: '0.2', label: 'v0.2' },
	]);

	assert.deepEqual(addDocsVersion(versions, { slug: '0.9', label: 'v0.9' }), versions);
});

test('branchName is deterministic per docs version', () => {
	assert.equal(branchName('0.3'), 'docs/release-0.3');
});

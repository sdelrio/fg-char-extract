import assert from 'node:assert/strict';
import { test } from 'node:test';

import {
	matchBaseUrlUsages,
	matchCssBaseUrls,
	matchDocLinks,
	matchRelativeImports,
	summarize,
} from './docs-base-surface.mjs';

test('matchDocLinks finds Markdown, HTML, and frontmatter links only', () => {
	const text = [
		'See [Installation](/fg-char-extract/installation/).',
		'<a href="/fg-char-extract/quickstart/">Quickstart</a>',
		'link: /fg-char-extract/',
		'[GitHub](https://github.com/sdelrio/fg-char-extract/issues)',
		'[External](https://example.com/fg-char-extract/)',
	].join('\n');

	assert.deepEqual(matchDocLinks(text), [
		'/fg-char-extract/installation/',
		'/fg-char-extract/quickstart/',
		'/fg-char-extract/',
	]);
});

test('matchRelativeImports finds component imports that break when nested', () => {
	const text = [
		"import Card from '../../components/Card.astro';",
		"import DocFigure from '../../components/DocFigure.astro';",
		"import { Tabs } from '@astrojs/starlight/components';",
		"import Logo from '../components/Logo.astro';",
	].join('\n');

	assert.deepEqual(matchRelativeImports(text), [
		'../../components/Card.astro',
		'../../components/DocFigure.astro',
	]);
});

test('matchCssBaseUrls finds hardcoded stylesheet asset URLs', () => {
	const text = [
		"background: url('/fg-char-extract/images/blue-texture.jpg');",
		'background: url(/fg-char-extract/images/green-texture.jpg);',
		"background: url('/images/local.png');",
	].join('\n');

	assert.deepEqual(matchCssBaseUrls(text), [
		'/fg-char-extract/images/blue-texture.jpg',
		'/fg-char-extract/images/green-texture.jpg',
	]);
});

test('matchBaseUrlUsages counts base-aware component references', () => {
	const text = 'const base = import.meta.env.BASE_URL;\nconst other = import.meta.env.BASE_URL;';

	assert.equal(matchBaseUrlUsages(text), 2);
});

test('summarize separates current docs from frozen archives', () => {
	const files = [
		{ path: 'docs-site/src/content/docs/quickstart.mdx', text: '[Install](/fg-char-extract/installation/)' },
		{ path: 'docs-site/src/content/docs/0.2/index.mdx', text: '[Old](/fg-char-extract/0.2/)' },
		{ path: 'docs-site/src/components/Header.astro', text: 'import.meta.env.BASE_URL' },
		{ path: 'docs-site/src/styles/custom.css', text: "url('/fg-char-extract/images/a.png')" },
		{ path: 'docs-site/astro.config.mjs', text: "const BASE_PATH = '/fg-char-extract';" },
	];

	const result = summarize(files);

	assert.deepEqual(result.currentDocLinks, [
		{ path: 'docs-site/src/content/docs/quickstart.mdx', value: '/fg-char-extract/installation/' },
	]);
	assert.deepEqual(result.archivedDocLinks, [
		{ path: 'docs-site/src/content/docs/0.2/index.mdx', value: '/fg-char-extract/0.2/' },
	]);
	assert.equal(result.relativeImports.length, 0);
	assert.equal(result.baseUrlUsages.length, 1);
	assert.equal(result.cssBaseUrls.length, 1);
	assert.equal(result.configBasePaths.length, 1);
});

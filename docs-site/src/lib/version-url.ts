/**
 * Version-aware URL helpers for the hand-written docs chrome.
 *
 * `starlight-versions` rewrites Markdown links, `<a>` elements, images, and
 * imports, but not component props or the links built inside Astro components.
 * The custom header, footer, cards, and home sections therefore resolve every
 * internal link through these helpers so an archived page never jumps back to
 * Canary (#54).
 */

import docsVersions from './docs-versions.json' with { type: 'json' };

export interface DocsVersion {
	readonly slug: string;
	readonly label: string;
}

/**
 * Archived documentation versions, newest first. This JSON file is the single
 * source of truth for both the version selector and the custom chrome links;
 * `scripts/archive-release-docs.mjs` inserts a new entry after each release.
 */
export const DOCS_VERSIONS: readonly DocsVersion[] = docsVersions;

/** Label for the unreleased docs built from `main`. */
export const CURRENT_VERSION_LABEL = 'Canary';

/** Newest released docs, used by the Canary "Latest release" indicator. */
export const LATEST_RELEASE_VERSION: DocsVersion = DOCS_VERSIONS[0]!;

/** Ensures exactly one leading and one trailing slash. */
export function normalizeBase(base: string): string {
	const trimmed = base.replace(/^\/+|\/+$/g, '');

	return trimmed === '' ? '/' : `/${trimmed}/`;
}

/** The path inside the docs tree, or `undefined` outside the configured base. */
function pathWithinBase(pathname: string, base: string): string | undefined {
	const normalizedBase = normalizeBase(base);
	const bareBase = normalizedBase === '/' ? '' : normalizedBase.slice(0, -1);

	if (pathname === bareBase) return '';
	if (pathname.startsWith(normalizedBase)) return pathname.slice(normalizedBase.length);

	return undefined;
}

/** The archived version a pathname belongs to, or `undefined` on Canary. */
export function activeVersion(
	pathname: string,
	base: string,
	versions: readonly DocsVersion[] = DOCS_VERSIONS,
): DocsVersion | undefined {
	const withinBase = pathWithinBase(pathname, base);
	if (withinBase === undefined) return undefined;

	const [firstSegment] = withinBase.split('/');

	return versions.find((version) => version.slug === firstSegment);
}

/** The URL prefix for internal links on the current page. */
export function versionPrefix(
	pathname: string,
	base: string,
	versions: readonly DocsVersion[] = DOCS_VERSIONS,
): string {
	const version = activeVersion(pathname, base, versions);

	return version === undefined ? normalizeBase(base) : `${normalizeBase(base)}${version.slug}/`;
}

function isExternal(href: string): boolean {
	return /^(?:[a-z][a-z\d+.-]*:|\/\/)/i.test(href);
}

/** Absolute URL for an archived version root or page. */
export function archivedHref(
	version: DocsVersion,
	base: string,
	path = '',
): string {
	return `${normalizeBase(base)}${version.slug}/${path.replace(/^\/+/, '')}`;
}

/**
 * Resolves an internal docs link against the active version.
 *
 * External links, protocol-relative URLs, `mailto:`-style URLs, and
 * same-page `#anchor` links are returned unchanged.
 */
export function versionHref(
	href: string,
	pathname: string,
	base: string,
	versions: readonly DocsVersion[] = DOCS_VERSIONS,
): string {
	if (isExternal(href) || href.startsWith('#')) return href;

	const normalizedBase = normalizeBase(base);

	let target: string;
	if (href === '/') {
		target = '';
	} else if (pathWithinBase(href, normalizedBase) !== undefined) {
		target = pathWithinBase(href, normalizedBase)!;
	} else if (href.startsWith('/')) {
		// Site-absolute links outside the docs base (for example `/favicon.svg`).
		return href;
	} else {
		target = href;
	}

	target = target.replace(/^\/+/, '');

	const alreadyVersioned = versions.some(
		(version) => target === version.slug || target.startsWith(`${version.slug}/`),
	);

	if (alreadyVersioned) return `${normalizedBase}${target}`;

	return `${versionPrefix(pathname, normalizedBase, versions)}${target}`;
}

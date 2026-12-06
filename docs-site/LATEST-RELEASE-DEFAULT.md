# Latest release as the default docs (spike #55)

**Status:** investigation complete; recommendation recorded; **no production
deployment change is included in this spike.** The live site still serves Canary
at `/fg-char-extract/` and released snapshots under `/<slug>/` (SPEC D-48).

## Why this spike exists

`starlight-versions` always serves the docs built from `main` at `/` and puts
released snapshots under `/<slug>/`. It cannot mark an archived release as the
default (upstream
[HiDeoo/starlight-versions#54](https://github.com/HiDeoo/starlight-versions/issues/54)
is still open). The desired end state is:

- `https://sdelrio.github.io/fg-char-extract/` serves the **latest released**
  docs;
- Canary (`main`) docs live at `/fg-char-extract/canary/`;
- the version selector, search, canonical URLs, and the `/fg-char-extract` base
  path keep working;
- the Pages workflow stays maintainable and needs no new secrets.

## Current shape

- Astro + Starlight, base `/fg-char-extract`, Pages deployed from `main` with
  `docs-site/astro.config.mjs` and `.github/workflows/pages.yml`.
- `starlight-versions` 0.10.2: Canary at `/`, v0.2 at `/0.2/`.
- Archived sources are committed in `src/content/docs/<slug>/` with
  `src/content/versions/<slug>.json`; the build must never rewrite them.
- The custom `Header`, `Footer`, `Card`, `DocFigure`, and home components resolve
  links through `src/lib/version-url.ts`.
- `scripts/check-docs-versions.mjs` guards the archive build (clean tree,
  selector, release link/notice, search metadata, no versioned images).

Two repo-specific constraints matter:

1. `docsLoader()` in `@astrojs/starlight` always reads `src/content/docs/`
   (`node_modules/@astrojs/starlight/dist/loaders.js`), so a stable build cannot
   point the loader at `src/content/docs/0.3/` directly. A build step has to
   stage the archive as the docs root.
2. `starlight-versions` only transforms content when it **creates** a new
   archive from the current docs: it adds the version slug to internal links and
   prefixes relative component imports with `../` (`libs/markdown.ts`). The
   inverse transform is needed when an archive becomes the root.

## Measured base-path surface

Measured on the current tree with
`node scripts/docs-base-surface.mjs` (new helper, covered by
`scripts/docs-base-surface.test.mjs`):

| Surface | Count | Files |
| --- | ---: | --- |
| Current-doc internal links | 22 | 10 |
| Frozen-archive internal links | 0 | 0 |
| Relative component imports | 27 | 10 |
| `import.meta.env.BASE_URL` usages | 22 | 10 |
| CSS base-path asset URLs | 9 | 2 |
| Astro config base constants | 1 | 1 |

Breakdown:

- 22 current-doc links: `404.mdx` (3), `building-the-project.mdx` (3),
  `command-reference.mdx` (2), `contributing-guide.mdx` (2),
  `installation.mdx` (1), `introduction.mdx` (1), `output-format.mdx` (2),
  `quickstart.mdx` (4), `testing-guide.mdx` (2), `usage-examples.mdx` (2).
- 27 relative imports across 10 MDX files (`../../components/...`). These only
  matter if Canary content is nested one level deeper (`canary/`), not in a
  dual-build where Canary stays at the docs root.
- 22 `import.meta.env.BASE_URL` usages across the chrome components are already
  base-aware; they need no rewrite.
- 9 CSS `url('/fg-char-extract/...')` entries across `custom.css` (4) and
  `fg-char-extract.css` (5). The images are shared and identical across
  versions, so leaving them rooted at the stable path is acceptable; they would
  need rewriting only if Canary ever ships distinct art.
- The one-page v0.2 archive has 0 internal links (only an external GitHub
  README link), so it is not representative of a full 0.3 archive.

## Options compared

| Option | Shape | Repo-specific trade-offs | Verdict |
| --- | --- | --- | --- |
| **A. Dual build + combined artifact** | Build stable from the latest archive at `/`; build Canary at `/canary/`; copy both into one Pages artifact. | Lowest rewrite cost: Canary stays at the docs root, so the 27 relative imports do not change. Costs two Astro builds, a duplicated public/images tree and Pagefind index, and a custom cross-link because the canary build's plugin selector cannot point at the stable root. Prototype: 7.9 MB artifact, 24 HTML files, 0 broken internal links. | Feasible fallback. |
| **A′. Single staged build** | Stage the latest archive as the root docs and current docs as the `canary` version, then build once. | Native `starlight-versions` selector, version notice, and version-scoped search. One artifact and one Pagefind index. Requires reversible staging: strip `/<slug>/` from the stable copy and add `/canary/` plus one `../` to the Canary copy; add `canary` to `version-url.ts`. Prototype: 5.0 MB, 23 HTML files, 0 broken internal links, 2.55 s build. | **Recommended.** |
| **B. Separate Canary preview deployment** | Stable at `/`; deploy Canary to a second host (Netlify/Cloudflare/another Pages target). | Adds hosting, integration, and possibly secrets, which the issue explicitly wants to avoid. The hardcoded-link problem does not disappear: a host at a different root still needs base-aware links or the same rewrite. | Reject for now. |
| **C. Wait for upstream** | Contribute to or wait for starlight-versions#54. | #54 asks for a “latest” banner designation, not for serving an archived version at `/`. Even if it lands, routing still needs the staging/build work. The issue is open with no timeline. | Not sufficient alone; monitor. |
| **D. Status quo** | Canary stays at `/`; latest release is one selector click away. | Cheapest and already guarded, but does not meet the desired outcome. | Reject as the end state. |

The issue asked for A–D; **A′ is a refinement of A** that keeps the single
artifact and native version UX. It is the recommendation unless implementation
shows the staging rewrite is too brittle.

## Throwaway prototype

The prototype was run in `/tmp` against a copy of `docs-site` and is not
committed (the issue forbids shipping the deployment change). v0.3 does not
exist yet, so the stable snapshot was simulated by copying the current docs and
the Canary version by copying them again with the rewrites below.

### A′ (recommended shape)

1. Stable root: a copy of the simulated release snapshot.
2. `src/content/docs/canary/`: a copy of the current docs with:
   - `/fg-char-extract/` links prefixed to `/fg-char-extract/canary/`
     (Markdown links, `href=` anchors, and frontmatter `hero.actions[].link`);
   - `../../components/...` imports rewritten to
     `../../../components/...`;
   - `slug: canary` on the index page;
   - nested version archives removed.
3. `src/content/versions/canary.json` = `{"excluded": []}`.
4. `astro.config.mjs`: `current: { label: 'v0.3' }`,
   `versions: [{ slug: 'canary', label: 'Canary' }, { slug: '0.2', ... }]`.
5. `src/lib/version-url.ts`: add `CANARY_VERSION` to the recognized versions and
   keep `LATEST_RELEASE_VERSION` as the newest non-Canary version.
6. `npm run build` once.

Resulting evidence:

- `/` is the stable snapshot; `/canary/` is Canary; `/0.2/` still works.
- The selector on every page lists v0.3, Canary, and v0.2, preserving the current
  page where possible. On Canary it offers `/quickstart/` (stable) and
  `/canary/quickstart/` (current), so no custom release chip is needed.
- Canary pages carry the plugin notice “This content is for Canary. Switch to
  the latest version” pointing at `/fg-char-extract/quickstart/`.
- Search metadata is version-scoped: `data-version="current"` on stable,
  `data-version="canary"` on Canary, `data-version="0.2"` on the archive.
- Canonical URLs are `…/`, `…/canary/`, `…/0.2/`.
- Header, footer, card, and home links stay inside Canary after adding
  `CANARY_VERSION` to `version-url.ts`; the only cross-variant link is the
  intentional “latest version” notice (and the selector).
- Crawl of the built HTML: **23 HTML files, 22 unique internal anchor links, 0
  broken**.
- Artifact: **5.0 MB**, 89 files; build **2.55 s** warm (one build).
- One sitemap is produced; it currently includes `/canary/…` and
  `/canary/404/`, so the follow-up should add a sitemap filter or `noindex` for
  Canary.

### A (dual build, for comparison)

- Stable build at `/fg-char-extract` (4.0 MB) and Canary build at
  `/fg-char-extract/canary` (4.0 MB), combined to **7.9 MB**, 24 HTML files.
- Canary links were rewritten with a small remark plugin; frontmatter
  `hero.actions[].link` values were not handled by the plugin and needed a
  separate rewrite. That is a concrete warning for any source-rewrite approach:
  cover body links, HTML anchors, and frontmatter.
- The stable selector can list a committed `canary` stub and link to
  `/fg-char-extract/canary/`; the canary build's plugin selector cannot point
  outside its base, so it needs a custom “Latest release” chip to `/`.
- Crawl: 24 HTML files, 22 unique internal anchor links, 0 broken; canonical
  URLs correct; separate Pagefind indexes per build.
- This shape works but doubles build time, artifact size, and selector logic.

## Recommendation

Adopt **Option A′: a single staged build** for the follow-up implementation.

It is the only shape that keeps one Pages artifact and gets the plugin's native
selector, version notice, and version-scoped search, while meeting the routing
requirement. It also avoids the duplicated public tree and Pagefind index of the
dual build. The measured rewrite surface is small and mechanical: 22 links and
27 relative imports in current docs, plus the inverse transform for the stable
archive.

## Implementation outline (follow-up issue)

1. **Staging script** (`scripts/stage-docs.mjs`, or an extension of
   `check-docs-versions.mjs`):
   - resolve the newest stable slug from `src/content/versions/*.json`
     (semver order, excluding `canary`);
   - build in a temporary `src` tree (or copy `docs-site` to a temp directory)
     so committed archive sources stay untouched;
   - stable root: copy `src/content/docs/<latest>/`, strip
     `/fg-char-extract/<latest>/` to `/fg-char-extract/`, remove one `../` from
     relative imports, drop the archive `slug` frontmatter, and drop nested
     version directories;
   - Canary version: copy the current docs to `canary/`, prefix
     `/fg-char-extract/` links (body, HTML anchors, frontmatter actions), add one
     `../` to relative imports, set `slug: canary`, and drop nested version
     directories;
   - write `src/content/versions/canary.json`; keep older archives;
   - fall back to the current single-build layout (Canary at `/`) and log a
     warning if no stable archive exists.
2. **Astro config**: current label = latest stable; `versions` = Canary plus
   older releases; keep `exclude: ['404.mdx']`; add a sitemap filter or
   `noindex` for `/canary/`.
3. **`version-url.ts`**: add `CANARY_VERSION`, include it in `activeVersion` /
   `versionPrefix` / `versionHref`, and derive `LATEST_RELEASE_VERSION` from the
   non-Canary entries. Extend `version-url.test.ts`.
4. **Header/footer**: review the “Latest release” chip. On the stable root it
   should be hidden (you are on the latest release) or point at the current
   stable; on Canary the selector already exposes stable. Keep the selector
   visible at 360px.
5. **Build guard**: extend `scripts/check-docs-versions.mjs` to assert:
   - `dist/index.html` is the stable release and `dist/canary/index.html` is
     Canary;
   - both selectors list stable, Canary, and old archives;
   - `data-version="current"` on stable and `data-version="canary"` on Canary;
   - the Canary notice links to the stable page;
   - canonical URLs and the sitemap policy are correct;
   - no Canary page links to a stable page except the notice/selector;
   - no versioned image copies.
   Add a built-HTML crawl that fails on any broken internal link.
6. **Workflow**: `npm run build` runs the staging step; Pages still uploads
   `docs-site/dist`. No new secrets. Update `docs-site/AGENTS.md` and SPEC D-48 /
   the new decision entry.
7. **Local dev**: keep `npm run dev` as Canary-at-root for authoring and add a
   `dev:pages` (or make `build` the production check) so contributors can
   preview stable-root/Canary-at-subpath without committing staged files.

Estimated effort: **3–4 engineer-days** including tests, guard updates, and
docs. The staging rewrite itself is the largest piece; the selector/search work
is small because A′ uses the plugin natively.

## Risks and mitigations

| Risk | Mitigation |
| --- | --- |
| Staging writes into committed archive sources | Build in a temp `src` tree; keep the clean-tree guard and fail on new generated files. |
| New hardcoded links miss the Canary prefix/strip | Generic transforms plus a built-HTML crawl and a canary→stable leak check in `check-docs-versions.mjs`. |
| Release archive missing or stale | Fall back to Canary-at-root with a warning; release process archives before deploy. |
| Canary indexed as duplicate content | `noindex` meta or sitemap filter for `/canary/`; canonical already points to the variant URL. |
| CSS images stay rooted at `/fg-char-extract/images/` | Acceptable while images are shared; revisit if Canary ships distinct art. |
| Plugin behavior changes on upgrade | Pin `starlight-versions`; the build guard covers selector/notice/search output. |

## SEO, search, and 404 notes

- **Canonical:** A′ emits the correct canonical per variant (`/`, `/canary/`,
  `/0.2/`). No change needed beyond the build.
- **Sitemap:** A′ emits one sitemap that includes Canary. Add an Astro sitemap
  `filter` for `/canary/` or a `noindex` robots meta on Canary pages. Decide in
  the follow-up; keeping Canary crawlable but not canonical is also defensible.
- **Search:** A′ has one Pagefind index and the plugin sets
  `data-version="canary"` / `"current"` / `"0.2"`, so the search UI stays scoped.
  This is a clear advantage over A's two indexes.
- **404:** Astro writes a root `404.html` and `canary/404/`. GitHub Pages serves
  only the root `404.html` for unknown paths, so a missing Canary URL falls back
  to the stable 404. That is acceptable; if desired, the root 404 can offer
  both stable and Canary links.
- **Base path:** A′ keeps the single `/fg-char-extract` base, so the 22
  `BASE_URL` component usages and the 9 shared CSS image URLs need no change.

## Rollback

Revert the staging script, `astro.config.mjs`, `version-url.ts`, the guard
changes, and the workflow step. The repository still contains Canary at the docs
root and the archived snapshots, so the current single-build deploy resumes with
no content migration. This is the main reason to keep Canary authored at the
docs root rather than moving it permanently.

## Deliberately not done

- No production deployment or `.github/workflows/pages.yml` change.
- No change to the live Canary-at-`/` routing or the version selector.
- No 0.3 archive; that happens at release time.
- No redesign of the docs site, navigation, or release-please behavior.
- The throwaway prototype is local-only and is not committed.

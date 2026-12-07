# docs-site Agent Notes

This directory holds the Astro + Starlight site published to
`https://sdelrio.github.io/fg-char-extract/`.

## Layout

- `src/content/docs/` — current (Canary) documentation pages (MDX, flat URLs)
- `src/content/docs/<slug>/` — frozen archived documentation (`0.2/` today)
- `src/content/versions/<slug>.json` — archived version config (`{"excluded": []}`)
- `src/components/` — Starlight component overrides (`Header`, `Footer`) plus the shared
  `Card` / `CardGrid` pair, `DocFigure`, and the inline SVG `Logo`
- `src/components/home/` — the Fantasy Grounds-style home page sections (`StartSteps`,
  `GamesGrid`, `PromoSection`, `BlurbSections`, `FeatureList`, `FaqSection`)
- `src/lib/version-url.ts` — version-aware URL helpers (+ colocated `node --test` specs)
- `src/lib/docs-versions.json` — archived versions, newest first; single source of truth for
  `astro.config.mjs` and `version-url.ts`
- `src/styles/custom.css` — Starlight token overrides (FG palette, type, docs chrome)
- `src/styles/fg-char-extract.css` — layout primitives cloned from fantasygrounds.com
- `public/images/` — Fantasy Grounds artwork used by the home page and footer
- `public/images/screenshots/` — committed Quickstart UI screenshots
- `astro.config.mjs` — base path, sidebar, plugins, font loading

## Rules

- Page URLs are flat (`/installation/`, not `/get-started/installation/`). Keep new pages at
  the top level of `src/content/docs/` and register them in the `sidebar` array.
- Starlight renders the frontmatter `title` as `<h1>`; never start a page with its own `#`
  heading.
- Internal links in Markdown content must include the `/fg-char-extract/` base path. In Astro
  components and `.astro` chrome, resolve internal links through `versionHref` /
  `versionPrefix` / `archivedHref` from `src/lib/version-url.ts`; only explicit “latest/current”
  links point at Canary. Images always use `import.meta.env.BASE_URL` and stay unversioned.
  The Starlight links validator is the safety net.
- Never render a raw `<img>` in MDX: use `DocFigure` so `starlight-versions` does not copy the
  image into an archived version.
- Prefer Starlight primitives over custom markup: `:::note` / `:::tip` / `:::caution` /
  `:::danger`, `<Tabs>`, `<TabItem>`, `<Steps>` (wrapping an ordered list).
- Use `<details><summary>` for collapsible sections (Starlight has no accordion component).
- Starlight renders its own mobile menu toggle (a popover over the sidebar). Do not add a second
  menu button in the `Header` override.
- Component overrides: never render extra siblings inside the `<slot name="header" />` of
  `PageFrame.astro` — it is a fixed-position element.
- Keep component styles inside `@layer starlight.core`. Theme token overrides in `:root` stay
  unlayered on purpose so they win over Starlight defaults. The one exception is `custom.css`
  docs geometry (the `--fgce-toc-width` column, `--sl-content-width`, and the `.main-pane` /
  `.right-sidebar-container` widths): Starlight sizes those in a layered rule that grows with the
  viewport, so the overrides stay unlayered and scoped to `html[data-has-toc]`.
- Global CSS background images must include the `/fg-char-extract/` base path (they are emitted
  from a bundled stylesheet, so `import.meta.env.BASE_URL` is not available): e.g.
  `url('/fg-char-extract/images/...')`.
- The home page uses the `splash` template and hides Starlight's title panel via
  `main:has(.fgce-home)`. Keep the `<h1 class="fgce-sr-only">` for accessibility.
- Describe the app as a **single binary with no external runtime**, not “zero
  dependencies”. Document `--serve` as the current UI (Campaign and Characters
  pages in the header nav, loader, campaign switching, browse, preview,
  single-character XML download, bulk filename patterns, extract, always-ZIP
  selection download including one-character selections, and the
  campaign-named archive such as `db-characters.zip`) and mention the
  non-loopback token requirement.
- Regenerating UI screenshots: run `task docs-screenshots` from the module root;
  it uses Playwright, rewrites `public/images/screenshots/`, and skips when the
  browser tooling is absent. Do not edit those PNGs by hand.
- Build and run commands come from the module root and target the entry point:
  `go build -o fg-char-extract ./cmd/fg-char-extract` and
  `go run ./cmd/fg-char-extract …`. The library code lives under `internal/`
  (`internal/character`, `internal/extract`, `internal/auth`, `internal/logging`,
  `internal/server`, `internal/views`, `internal/cli`) and test fixtures live in
  `testdata/`. Never reference a root `main.go` or a `tests/` directory; both were
  removed when the project adopted `cmd/` + `internal/`.

## Versioning

`starlight-versions` is pinned to `0.10.2`. The docs built from `main` are **Canary** in prose
but ship as the version labelled **Latest**, and stay at `/`; released snapshots live under their
slug (`/0.2/`). The version switcher is rendered in the custom header as a nav dropdown built
from `docs-versions.json` (the plugin normally injects its `<select>` through `ThemeSelect`,
which this site does not use, and a native popup cannot be styled like the other dropdowns).
There is deliberately no “Latest release” banner, chip, or pill: the archive list alone decides
which versions readers can reach, and the maintainer ships documentation archives on their own
schedule.

Spike #55 evaluated serving the latest release at `/` with Canary at `/canary/`. The decision
record lives in `LATEST-RELEASE-DEFAULT.md` and recommends a single staged build (“A′”); the
production layout is unchanged until the follow-up implementation lands (SPEC D-49). Run
`node ../scripts/docs-base-surface.mjs` from this directory to re-measure the hardcoded
base-path surface before changing any link convention.

- Archived pages and their sidebar config are committed: `src/content/docs/<slug>/` and
  `src/content/versions/<slug>.json`. A build must never create or rewrite them; a stale
  archive is a review diff, not a build artifact.
- `src/content/docs/<slug>/index.mdx` for a pre-existing version carries an explicit
  `slug: <slug>` frontmatter value. Without it Astro slugifies the dotted directory (`0.2` →
  `02`) and the page lands on the wrong route.
- Archived content is frozen: only link fixes and security fixes are allowed. New features and
  behaviour changes go to the current docs.
- Archived pages get the plugin's “This content is for vX” notice with a link back to Canary.
  Header, footer, card, and home-component links stay inside the selected version; the header
  nav only lists pages the selected version actually ships (the one-page v0.2 archive keeps
  Home and hides the page dropdowns).
- Images stay shared: use the `DocFigure` component (or the `home/*.astro` components), never a
  raw Markdown/HTML `<img>`. The plugin treats raw images as versioned media and copies them.
- Search is scoped per version by the plugin's `VersionSearch` override; the header renders
  `virtual:starlight/components/Search`, so it picks that up automatically.
- `task docs-build` runs `node scripts/check-docs-versions.mjs --build`, which snapshots the
  version sources, builds, fails on any new uncommitted generated file, and then verifies
  `dist/index.html` and `dist/<slug>/index.html` (the version switcher links, the archive notice
  link, per-version search metadata, and no versioned image copies). Every archive must appear in
  the switcher.

### Adding a release snapshot

`src/lib/docs-versions.json` is the single source of truth for the archive list. It is ordered
newest first and drives both `astro.config.mjs` and `DOCS_VERSIONS` in
`src/lib/version-url.ts`.

At release time, the `release-please` workflow runs
`node scripts/archive-release-docs.mjs --tag <tag>`. The script:

1. derives the minor slug (`fg-char-extract-v0.3.0` → `0.3`, label `v0.3`);
2. adds it to `src/lib/docs-versions.json`;
3. builds the docs from the release tag in a temporary worktree, so
   `starlight-versions` copies the release docs into `src/content/docs/<slug>/`, writes
   `src/content/versions/<slug>.json`, and rewrites links;
4. copies those generated files into the current checkout.

The workflow opens a PR with the archive and version-list change. Review it, then merge it; the
merge triggers the normal Pages deploy, which updates the version switcher. A patch
release reuses the existing minor archive and produces no docs PR. Set the optional
`RELEASE_DOCS_TOKEN` secret (a PAT) if the bot branch should trigger the normal PR checks; with
only `GITHUB_TOKEN`, GitHub suppresses workflow runs for the bot push, and the release job runs
the archive build and helper tests itself.

Manual fallback, if the automation is unavailable:

1. Add `{ "slug": "<minor>", "label": "v<minor>" }` to `src/lib/docs-versions.json` in the
   correct newest-first position.
2. Run `npm run build` so `starlight-versions` generates the archive and version config.
3. Review the copied pages, run the links validator, and commit the archive, version config, and
   `docs-versions.json` together.

Do not archive Canary (the current docs) ahead of a release. Only one missing version can be
generated per build.

## Commands

```bash
npm install
npm run dev
npm run build
npm run preview
node --test src/lib/version-url.test.ts
```

Refresh `package-lock.json` with the npm CI uses: the repo's `devbox shell`
provides Node 24.22.3 with npm 11.19.1 (pinned from `nixpkgs-unstable` in
`devbox.json` to match the GitHub runners). Without devbox, use
`npx --yes npm@11.19.1 install --ignore-scripts` and verify with
`npx --yes npm@11.19.1 ci --ignore-scripts`. Older npm versions (11.6 and
below) prune optional `@emnapi/*` wasm entries and drop `libc`/`peer` metadata,
so their lockfile passes a local `npm ci` but fails the docs job.

# docs-site Agent Notes

This directory holds the Astro + Starlight site published to
`https://sdelrio.github.io/fg-char-extract/`.

## Layout

- `src/content/docs/` — all documentation pages (MDX, flat URLs)
- `src/components/` — Starlight component overrides (`Header`, `Footer`) plus the shared
  `Card` / `CardGrid` pair and the inline SVG `Logo`
- `src/components/home/` — the Fantasy Grounds-style home page sections (`StartSteps`,
  `GamesGrid`, `PromoSection`, `BlurbSections`, `FeatureList`, `FaqSection`)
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
  components prefer `import.meta.env.BASE_URL`; the Starlight links validator is the safety net.
- Prefer Starlight primitives over custom markup: `:::note` / `:::tip` / `:::caution` /
  `:::danger`, `<Tabs>`, `<TabItem>`, `<Steps>` (wrapping an ordered list).
- Use `<details><summary>` for collapsible sections (Starlight has no accordion component).
- Starlight renders its own mobile menu toggle (a popover over the sidebar). Do not add a second
  menu button in the `Header` override.
- Component overrides: never render extra siblings inside the `<slot name="header" />` of
  `PageFrame.astro` — it is a fixed-position element.
- Keep component styles inside `@layer starlight.core`. Theme token overrides in `:root` stay
  unlayered on purpose so they win over Starlight defaults.
- Global CSS background images must include the `/fg-char-extract/` base path (they are emitted
  from a bundled stylesheet, so `import.meta.env.BASE_URL` is not available): e.g.
  `url('/fg-char-extract/images/...')`.
- The home page uses the `splash` template and hides Starlight's title panel via
  `main:has(.fgce-home)`. Keep the `<h1 class="fgce-sr-only">` for accessibility.
- Describe the app as a **single binary with no external runtime**, not “zero
  dependencies”. Document `--serve` as the current UI (loader, browse, preview,
  single-character XML download, extract, always-ZIP selection download including
  one-character selections, and the campaign-named archive such as
  `db-characters.zip`) and mention the non-loopback token requirement.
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

## Commands

```bash
npm install
npm run dev
npm run build
npm run preview
```

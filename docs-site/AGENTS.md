# docs-site Agent Notes

This directory holds the Astro + Starlight site published to
`https://sdelrio.github.io/fg-char-extract/`.

## Layout

- `src/content/docs/` — all documentation pages (MDX, flat URLs)
- `src/components/` — Starlight component overrides (`Header`, `Footer`, `ThemeProvider`)
  plus the shared `Card` / `CardGrid` pair
- `src/styles/custom.css` — theme tokens, hero, asides, cards
- `astro.config.mjs` — base path, sidebar, plugins

## Rules

- Page URLs are flat (`/installation/`, not `/get-started/installation/`). Keep new pages at
  the top level of `src/content/docs/` and register them in the `sidebar` array.
- Starlight renders the frontmatter `title` as `<h1>`; never start a page with its own `#`
  heading.
- Internal links must include the `/fg-char-extract/` base path.
- Prefer Starlight primitives over custom markup: `:::note` / `:::tip` / `:::caution` /
  `:::danger`, `<Tabs>`, `<TabItem>`, `<Steps>` (wrapping an ordered list).
- Use `<details><summary>` for collapsible sections (Starlight has no accordion component).
- Component overrides: never render extra siblings inside the `<slot name="header" />` of
  `PageFrame.astro` — it is a fixed-position element. Build mobile-only DOM in JS instead.
- Keep custom styles inside `@layer starlight.core` so they cooperate with Starlight's layers.

## Commands

```bash
npm install
npm run dev
npm run build
npm run preview
```

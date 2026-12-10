# DESIGN.md — Visual & Interaction System

Design contract for the documentation site and the htmx 4 UI that will ship
inside the Go binary. Both surfaces must feel like one product.

_Last updated: 2026-12-06_

**Contents:** [Principles](#1-principles) ·
[Source of Truth](#2-source-of-truth) · [Color](#3-color) ·
[Typography](#4-typography) · [Shape & Spacing](#5-shape-depth-spacing) ·
[Page Chrome](#6-page-chrome) · [Components](#7-component-library) ·
[Motion](#8-motion) · [htmx 4](#9-htmx-4-integration-contract) ·
[Content](#10-content-and-voice) · [Do / Don’t](#11-do--dont) ·
[Checklist](#12-new-screen-checklist) · [Resolved Decisions](#13-resolved-design-decisions)

## 1. Principles

1. **Fantasy Grounds tabletop, not generic SaaS.** Black chrome, gold rules,
   teal actions, painterly depth, condensed display type. The docs site uses
   raster texture; the binary reproduces the feel with CSS gradients.
2. **Dark only.** There is no light theme. Both Starlight themes already resolve
   to the dark palette; the binary UI sets `color-scheme: dark`.
3. **Content first.** Dense, readable text; decoration stays in bands, card
   headers, and artwork margins.
4. **One hypermedia stack.** Server-rendered HTML, htmx for partial updates, no
   client-side framework, and no CSS/JS bundler. `templ` views are generated
   into Go before `go build`.
5. **Tokens, not copied pixels.** Reuse the variables and component classes
   below. New one-off colors are a review failure.

## 2. Source of Truth

| Concern | Location |
| --- | --- |
| Palette + Starlight tokens | `docs-site/src/styles/custom.css` (`:root`) |
| Layout primitives + components | `docs-site/src/styles/fg-char-extract.css` |
| Header / footer / logo | `docs-site/src/components/{Header,Footer,Logo}.astro` |
| Home page composition | `docs-site/src/components/home/*.astro` |
| Docs cards | `docs-site/src/components/{Card,CardGrid}.astro` |
| Fonts + site config | `docs-site/astro.config.mjs` |
| Imagery | `docs-site/public/images/` |
| Docs screenshots | `docs-site/src/components/DocFigure.astro` (shared across versions) |
| Font licensing | `docs-site/FONT-LICENSES.md` |
| Binary views | `internal/views/*.templ` (page roots composed from shared button, panel, field, dialog, and character primitives declared once) + `components.go` (typed props) + `web/static/css/` (tokens/styles) + vendored Prism for XML highlighting |

The binary carries an extracted `tokens.css` plus an `app.css` that ports
the shared components, rendered through `templ` components in `internal/views/`. Do
not import Astro-scoped styles; Astro compiles and scopes them. If values change
in `custom.css`, update the binary copy in the same PR (or add a diff check).
Editing the docs site itself also requires `docs-site/AGENTS.md`.

## 3. Color

### Core tokens

```css
:root {
  color-scheme: dark;
  --fgce-black: #202020;        /* sidebar, deep bands */
  --fgce-body: #171a21;         /* page base */
  --fgce-slate: #3d4566;        /* gradient end, feature band */
  --fgce-gold: #daa520;         /* headings, active nav, accents */
  --fgce-gold-bright: #ffc229;  /* section headings, hovers */
  --fgce-gold-line: #c49a2a;    /* softer rules, section dividers */
  --fgce-teal: #006a74;         /* primary action */
  --fgce-teal-light: #7ac5cc;   /* links, accent text */
  --fgce-blue: #00bfff;         /* info edges, focus accents */
  --fgce-card: #282d43;         /* card base */
  --fgce-border: rgba(131, 131, 131, 0.7);
  --fgce-glow: 0 0 18px rgba(122, 197, 204, 0.6);
  --fgce-font-heading: 'Poppins', sans-serif;
  --fgce-font-body: 'Lato', sans-serif;
}
```

| Role | Value |
| --- | --- |
| Primary text | `#e9e9e9` |
| Heading / strong text | `#ffffff` |
| Muted text | `#b9b9b9` |
| Inline code text | `#ffd47d` |
| Success / positive | `#00d740`, deep `#4c6b22`, edge `#beee11` |
| Info / note | `#0084ff`, deep `#16286f`, button `#617ce8` |
| Caution | `#817200` band, `#daa520` edge |
| Danger | `#ff5b60` |
| Hover orange | `#d17600` (buttons only) |
| Dropdown surface | `#151515`, hover `#252525`, divider `#616161` |

Semantic mapping: gold = brand/selection, teal = primary action, blue = info,
green = success/extract/download, brown-gold = caution/share, red = error only.

### Background system

The docs page is never flat black. It is a fixed, viewport-sized art layer over a
vertical gradient:

```css
background-image:
  url('/images/fgce-body-bg-moon-book-sheet.webp'),
  linear-gradient(
    90deg,
    rgba(16, 16, 16, 0.35) 0%,
    rgba(16, 16, 16, 0) 14%,
    rgba(16, 16, 16, 0) 86%,
    rgba(16, 16, 16, 0.3) 100%
  ),
  linear-gradient(180deg, #5a5954 0%, #5a5954 80%, #202020 100%);
```

The opaque artwork sits above a horizontal vignette that darkens the left and
right 14% of the base gradient, blending it into the chrome without dimming the
image. `#5a5954` holds flat for the first 80% so it meets the artwork's grey
bottom edge without a seam, then fades to `#202020` to match the deep surfaces.
The FAQ section has no background of its own, so this gradient shows through it.
Use `body::before { position: fixed; inset: 0; z-index: -1; }` — never
`background-attachment: fixed`, which re-rasterises the full artwork on scroll.
On dense/app pages, wash the content pane with `rgba(13, 15, 21, 0.9)`.

Docs assets live under the `/fg-char-extract/` base path; the binary serves its
embedded assets from `/static/`. Keep those base paths in `app.css` and never
hardcode the docs base path into embedded UI URLs.

The docs site also paints `fgce-body-bg-moon-book-sheet.webp`; the binary does
**not** bundle that raster art, so `.fgce-bg` keeps the token gradient
(`#202020 → #171a21 → #3d4566`) plus a subtle radial vignette. The art-matched
`#5a5954` stop is docs-only; downloaded builds stay logo-and-gradient only
(SPEC D-11).

Section bands keep the home page moving without a flat background: the step band
is transparent so the fixed artwork gradient shows through behind it, the games
band runs `#201010 → #282b32`, and the promo band `#282b32 → #3d4566`,
separated by the softer 3px `--fgce-gold-line` rule for major transitions. The
step band's intro and notification sit on a rounded, non-interactive dark plate
so they stay legible over the artwork. The games and promo sections center their
content; no raster emblem sits behind the promo copy.

### Contrast guardrails

- Body text `#e9e9e9` on `#171a21`, gold headings, and teal-light links pass
  WCAG AA.
- White text on the `#d17600` hover orange is borderline for small text —
  darken the fill or use a dark label in new UI.
- Never signal status with color alone; pair it with text or an icon.

## 4. Typography

| Role | Font | Size / line | Treatment |
| --- | --- | --- | --- |
| Display / section heading | Poppins 700 | 32px / 1.2 | Uppercase in docs prose; home section headings keep their authored case, gold or gold-bright, centered |
| Page H1 | Poppins 700 | 32–40px / 1.2 | Uppercase, white |
| H2 (docs) | Poppins 700 | 1.75rem | Uppercase, gold, 1px gold underline |
| H3 | Poppins 700 | 1.3rem | Gold-bright |
| H4 / eyebrow | Poppins 700 | 1.1rem / 12px | Uppercase, teal-light or gold, +0.06em tracking |
| Card / panel title | Poppins 700 | 23–28px | White; home cards keep their authored case, binary panels uppercase |
| Body (docs) | Lato 400 | 17px / 1.7 | `#e9e9e9` |
| Lead / subtitle | Lato 400 | 18px / 24px | White, centered |
| UI body | Lato 400 | 16px / 24px | `#e9e9e9` |
| Small / helper | Lato 400 | 15px / 1.5 | `#b9b9b9` |
| Button label | Poppins 700 | 12–14px | Uppercase |
| Legal / meta | Lato 700 | 12px / 1.5 | Uppercase, white |
| Code | OS mono stack | 0.85em | `#ffd47d` on `#232838` |

- Headings use Poppins with `letter-spacing: 0.01em`; labels and nav use wider
  tracking (`0.04–0.06em`).
- Body copy is sentence case. Uppercase is reserved for labels, buttons, nav,
  and docs prose headings; the home page keeps authored title case for section
  headings and card titles.
- Links are `--fgce-teal-light` with a 45%-opacity underline; hover turns
  `--fgce-gold-bright` and solid.
- Fonts are OFL-1.1. For the binary, self-host WOFF2 files (Poppins 400/700/900,
  Lato 300/400/700/900) with `font-display: swap`; do not depend on Google
  Fonts at runtime. Ship `OFL.txt` beside them, as `FONT-LICENSES.md` requires.

## 5. Shape, Depth, Spacing

| Token | Value |
| --- | --- |
| FG card radius | `24px 24px 6px 6px` |
| Button radius | `24px` (docs home and binary buttons) |
| Input radius | `6–8px` |
| Panel radius | `10–16px` (docs), `24px 24px 6px 6px` (FG panels) |
| Hairline | `1px solid rgba(131, 131, 131, 0.35–0.7)` |
| Nav rule | `1.5px solid var(--fgce-gold-line)` |
| Menu shadow | `0 4px 8px 16px rgba(0, 0, 0, 0.3)` |
| Hover lift | `filter: brightness(1.08–1.1)`, `translateY(-1px)`, or `box-shadow: var(--fgce-glow)` |

Spacing scale: `4, 8, 12, 16, 24, 32, 40, 48, 64, 80, 120` px.
Containers: page `1400px` (24px gutters), section copy `1180–1240px`, docs prose
`54–66rem` (`clamp(54rem, 58vw, 66rem)`, so reference tables gain width from
~1500px up) beside a fixed `15rem` on-page TOC (nav and TOC chrome outside
that). Section padding is typically `40–80px` vertical; hero/feature bands may
reach `120px`.

Breakpoints: `479px`, `767–800px`, `900px`, `1024px`, `1200px`, `1440px`, `72rem`.
Mobile-first is preferred; the existing CSS uses max-width queries, so match the
same widths rather than inventing a second grid.

## 6. Page Chrome

### Header

- 61px black bar (`#000000` on the docs site, `--fgce-black` `#202020` in the
  binary), 1.5px gold bottom rule, `position` sticky/fixed as in docs.
- Brand: inline SVG logo at 46px high (52px in footer), left aligned.
- Three-zone header grid: brand left, nav centered, version/status right. The
  binary centers **Campaign**/**Characters**/Documentation/GitHub so the nav
  reads like the docs home instead of hugging the right edge.
- Nav: Poppins 15px uppercase white; hover/active gold; 13px below 1200px on
  the docs site. The binary uses the same padded nav-link style as the docs
  home (15px, `.55rem .7rem` padding, gold hover/active) and drops to 13px with
  tighter horizontal padding below 1440px.
- The binary uses the minimal product nav: **Campaign** (`/campaign`),
  **Characters** (`/`), **Documentation** (published docs site), and **GitHub**.
  The current page's link is gold with `aria-current="page"`. No dropdowns and
  no Download button.
- Version: the binary shows `Version <build version>` at the top right, matching
  the docs-site version switcher's position and type scale (12–13px Poppins
  uppercase). It is not repeated in the footer; the value comes from the same
  build injection as the CLI and defaults to `dev`.
- Download is a teal filled pill (`24px` radius, matching the home buttons) with
  white text on the docs site only; hover turns orange and adds the home glow.
- Search sits at the far right; at ≤900px collapse the binary nav into the
  hamburger `<details>` pattern from the docs home (40×40 bordered toggle, gold
  border when open, dark gold-bordered panel with divided links). Do not add a
  second menu button.
- Docs-site nav appears only where it fits the header (≥1201px). Below that the
  `<details>` menu carries the navigation, and Starlight's own sidebar toggle
  serves inner pages. The product header in the binary keeps its minimal nav at
  all widths.
- Docs version controls (docs site only): the version switcher is a nav
  dropdown, not `starlight-versions`' native `<select>` (the browser draws that
  popup itself, so it cannot inherit the header chrome). Its entries are
  **Latest** (the docs built from `main`, at `/`) followed by every archive,
  with the current one in teal. The trigger matches the nav items — Poppins
  uppercase label plus caret, gold on hover or when an archive is active — and
  its menu is the standard nav menu aligned to the header's right edge (12rem
  min width). There is no “Latest release” chip or banner: the switcher is the
  only version signal, and documentation archives ship on their own schedule
  (SPEC D-48, D-50). The switcher always stays visible, including at 360px.
  Spike #55 recommends the latest release at `/` and Canary at `/canary/` via a
  single staged build (SPEC D-49); the shipped UI stays as described here until
  that follow-up lands.
- Below 479px the header drops the modal-search trigger so the logo, switcher,
  and menu fit a 320px viewport.
- Dropdowns: `#151515`, gold border, 235px min width, uppercase Lato 13px
  links, `#252525` hover, gold active. Square corners; the panel has no radius.

### Footer

- `#101010` on the docs site; the binary footer uses `--fgce-black`
  (`#202020`). 40px/24px padding, 1400px row: logo, one-line disclaimer, GitHub
  icon + legal links.
- Disclaimer is mandatory: **“FG Character Extractor is an unofficial community
  tool and is not affiliated with SmiteWorks.”**
- Legal links: GitHub · Report an Issue · Releases · Fantasy Grounds, 12px
  uppercase, white → gold hover.

### App shell (binary)

Match the docs chrome exactly, then use a single 1400px content column:

```html
<body class="fgce-app">
  <div class="fgce-bg" aria-hidden="true"></div>
  <header class="fgce-topbar">…logo, nav, status…</header>
  <main id="main" class="fgce-container">
    <p class="fgce-eyebrow">Extract</p>
    <h1 class="fgce-page-title">Character Sheets</h1>
    <section class="fgce-panel">…htmx target…</section>
  </main>
  <footer class="fgce-footer">…</footer>
</body>
```

Use the same bands, page title block (gold eyebrow, white uppercase H1, lead
subtitle), and `fgce-panel` for tools/results. Keep app pages denser than the
marketing home page: no hero art behind forms.

**Loader state:** when no campaign is loaded, `GET /` redirects to the Campaign
page (`/campaign`), which centers one `fgce-panel` with the heading “Load a
Campaign”, a path input, a primary “Load” button, and a secondary “Browse…”
button. The same header and footer remain. The in-app file browser uses this
panel pattern: current path, parent link, directory rows, and file rows with a
“Use this file” action. Empty and error states keep the panel visible; never
render a blank page.

**Campaign page:** with a campaign loaded, `/campaign` shows one panel with the
path, character count, a note about replacement, and a secondary **Load
another…** action. Campaign metadata lives only here, never in the Characters
list heading, so the campaign panel and the extraction form do not compete for
vertical space.

**Characters page:** `/` holds the two-column list + preview layout and the
extraction toolbar. Its list heading shows only “Characters” and the count; it
does not repeat the campaign path or the switch action. Above the list, a
JavaScript-only toolbar adds the labeled **Filter characters** search field, a
**Sort characters** select, a polite live count, **Select shown**, and
**Clear**; non-matching rows are hidden rather than removed, and an inline
empty-filter row offers **Clear filter**. The toolbar is omitted entirely when
the roster has fewer than two characters. Filtering never changes checkbox,
filename, or directory state; sorting moves the existing rows and re-applies the
filter without resetting those values. The toolbar uses the existing panel,
input, helper, and secondary-button tokens.

**Switch loader:** a loaded campaign adds a secondary **Load another…** action to
the Campaign page. It opens the same loader panel with the current campaign path
prefilled, a gold `fgce-warning` note explaining that selection and filename
edits are discarded, a hidden `replace=1`, and a primary **Replace campaign**
button. The file browser stays available while a campaign is loaded and its
**Use this file** form carries the same `replace=1`; errors return to the switch
loader with the path and flag preserved.

## 7. Component Library

### Buttons

| Class | Spec |
| --- | --- |
| `.fgce-hero-button` | 170×48px, teal `#006a74`, 1px blue edge, 24px radius, 14px Poppins uppercase |
| `.fgce-hero-button--black` | `#010101` fill; hover teal |
| `.fgce-hero-button--purple` | `#490074` fill, `#aa00ff` edge |
| `.fgce-hero-button--wide` | 250px wide |
| `.fgce-button` | min 40px high, 8×14px padding, `24px` radius, 12px uppercase; the binary shares the docs-home radius |
| `.fgce-button--green` | `#4c6b22` fill, `#beee11` edge |
| `.fgce-button--blue` | `#16286f` fill, `#617ce8` edge |
| `.fgce-button--purple` | `#490074` fill, `#aa00ff` edge |

Action mapping: teal primary = “Load”, “Replace campaign”, and “Extract selected”;
black secondary = “Browse…”, “Load another…”, “Extract all”, and “Extract this
character”; green = the two download actions, “Download XML” and “Download ZIP”. “Download ZIP” always saves
`<campaign-stem>-characters.zip` (for example `db-characters.zip`), including a
one-character selection, with an explanatory helper line about macOS Safari
(D-33, D-40).

The docs home uses the small button for its step-card links (Quickstart,
Install, Examples, Local Web UI, Output Format, FAQ). Platform modifiers
(`--win`, `--mac`, `--linux`) are retired, and the game badge has no inner
action — the whole circular card is the link.

States: hover brightens or turns orange `#d17600` (hero), and every button —
docs home and binary — adds the outer glow (`box-shadow: var(--fgce-glow)`) with
a 0.15s ease transition. Active presses without moving layout; disabled is 45% opacity,
`cursor: not-allowed`, no hover; focus-visible is a 2px gold-bright outline with
2px offset. Every icon-only button needs an `aria-label`.

### Panels and cards

- **FG panel:** `24px 24px 6px 6px`, black base, 1px colored top edge, inner
  padding 28px. The docs site fills panels with `blue-texture.jpg` (or
  green/brown); the binary uses gradient equivalents so no raster art ships:
  blue `linear-gradient(180deg, rgba(0,106,116,.35), rgba(0,0,0,.9))`, green
  with `rgba(0,100,27,.35)`, brown with `rgba(129,114,0,.35)`.
- **Home step cards:** the three `.fgce-license-block` cards carry the same
  `0 6px 18px rgba(0, 0, 0, 0.35)` drop shadow as the intro/notification plates.
- **Panel header band:** full-bleed, 8px 20px padding, colored translucent fill
  (`rgba(0,106,116,.75)` blue, `rgba(0,100,27,.6)` green,
  `rgba(129,114,0,.6)` brown), white Poppins uppercase title.
- **Step badge:** 30px circle overlapping the header at `left: -16px`, 1px
  colored ring, radial fill.
- **Docs card:** 1px gray border, 10–16px radius, `#282d43` base, title white,
  description `#e9e9e9`, hover border `#67c1f5` + brightness. Grid: 1 / 2 / 3
  columns at 50rem / 72rem.
- **Home game badge:** 320px circle (`border-radius: 50%`), 1px gray border,
  game art cover, centered logo, and a pill `5E` tag. The whole card is the
  link; there is no inner “Browse Docs” button.
- **Home promo:** centered heading, copy, and action with no background emblem.
  The Go emblem appears only inside the “Do I need Go installed?” FAQ answer.
- Cards are links only when the whole card navigates; otherwise use a normal
  `div` and put actions in the footer.

### Forms

- Field background `rgba(0, 0, 0, 0.35)` or `#0d0f15`; 1px gray border;
  6–8px radius; white 16px Lato text; 12px vertical padding.
- Label: Poppins 12px uppercase, gold, 0.06em tracking, 8px below.
- Helper: 13–15px `#b9b9b9`. Error: `#ff5b60` text + 1px red border + icon.
- Focus: gold-bright border and 2px outline; never remove the outline.
- File inputs and selects follow the same surface; style the native control
  rather than hiding it.
- Pair every input with a visible label; placeholders are examples, not labels.

### Character list and preview

- The list badge and preview metadata show the character's classes as
  `<name> <level>` joined by ` / ` in document order (`Barbarian 4 / Wizard 3`).
- A character with no usable `<classes>` entries falls back to `Level <total>`;
  the preview label is `Class` only when a summary exists, otherwise `Level`.
- The badge is single-line (`white-space: nowrap`), capped at
  `min(16rem, 55vw)`, and truncates with ellipsis; its `title` carries the full
  summary so the value remains available at 360px and on hover.
- The character-level total still drives filenames and the fallback; class
  display never rewrites the extracted XML.
- The preview card shows ability modifiers as `STR` / `DEX` / `CON` / `INT` /
  `WIS` / `CHA` chips in that order, each with an explicit sign (`+3`, `+0`,
  `-1`). Abilities the character does not define are omitted, and the block is
  hidden when none are present.
- A **Skills** section follows **Abilities** and lists every `<skilllist>` entry
  in document order as a signed total plus name (`+5 Athletics`). Proficiency 1
  adds a quiet marker and screen-reader text “proficient”; proficiency 2 uses
  “expertise”. The marker is decorative (`aria-hidden`), so the level never
  depends on color alone. The section is omitted when the sheet has no skills.
  Totals come from the same formula the encoder uses and never rewrite the XML.
- Current XP and the XP needed for the next level appear as `XP` and
  `XP NEEDED` metadata rows when the parsed values are present. Values use
  thousands separators; a missing element hides only its row.
- Class, ID, and `PROF` rows use a two-column grid with baseline alignment so
  each label and value share a line at every width.
- Hovering a character row tints it teal and shows the gold left accent; the
  current row keeps the same accent. Transitions follow the 0.15s ease rule.
- Filtered XML sits in a native `<details>` disclosure that is closed by default,
  so the large document never dominates the preview. The summary reuses the
  disclosure spec (teal border, `+` / `–` marker) and keeps the `<pre><code>`
  block scrollable when opened. Hovering the summary mirrors the character-row
  selection treatment: teal tint plus the gold left accent.

### Filename field and save dialog

- Each character row shows a monospace filename input prefilled with
  `<campaign>_<ID>_<Level>.xml` (the campaign file stem), plus a small secondary
  “Browse…” button.
- The input uses the standard field surface, 8px radius, and `text-overflow:
  ellipsis`; it must remain readable at 360px (full width beneath the row
  metadata).
- Text fields set an explicit `line-height` (1.5) so the low underscore glyph
  in the monospace stack stays inside the input box in Chromium; without it,
  some platforms render `_` as a space at certain font sizes.
- The save dialog is a native `<dialog>`: dim backdrop
  (`rgba(10, 12, 18, 0.72)`), FG panel surface
  (`24px 24px 6px 6px`), gold 1px border, 560px max width, 24px padding.
- Dialog structure: header band “Save <character>”, current directory path,
  parent/directory rows (40px, folder glyph), filename field, and a footer with
  “Cancel” (ghost) and “Use this location” (primary teal).
- Clicking a directory navigates within the dialog via htmx; the filename field
  keeps its value. “Use this location” closes the dialog and fills the row's
  visible filename and hidden directory fields. It never submits or writes.
- The row's “Browse…” control carries `hx-get="/save-dialog"` with
  `hx-target="#save-dialog"` and `hx-swap="innerHTML"`. `app.js` adds the row's
  current filename and hidden directory to the request, opens the dialog after
  the swap, and copies the confirmed values back into the row.
- The global output directory has its own small secondary “Browse…” button in a
  flex row with the text field (stacked at 900px). It carries
  `hx-get="/output-dialog"`, `hx-target="#output-dialog"`, and
  `hx-swap="innerHTML"`, and `app.js` appends the current field value as `dir`.
- The output picker reuses the dialog shell and directory rows but lists
  directories only: title “Choose output directory”, current path,
  parent/directory rows, and a footer with “Cancel” (ghost) and “Use this
  directory” (primary teal). It has no filename field.
- Confirming the output picker copies the absolute directory into
  `#output-dir`, closes the dialog, and returns focus to the field. It never
  submits the extraction form or writes files. On an invalid path the dialog
  shows the error and still lists the working directory so the parent row can
  navigate away.
- The extraction actions gain a secondary JavaScript-only **Bulk rename…**
  button, disabled until a row is ticked. Its dialog reuses the dialog shell:
  title “Rename selected characters”, a scope line (“Applies to 2 selected
  characters”), a monospace **Filename pattern** field focused on open, a
  compact token legend for `{name}`, `{id}`, `{level}`, and `{campaign}`, the
  automatic-`.xml` note, a worked example, a monospace preview line for the
  first three expansions, and a `role="alert"` error line. **Cancel** is ghost;
  **Apply** is primary teal and disabled for an empty selection or invalid
  preview.
- The pattern field lives outside the extraction form, so Enter never submits
  `/extract`; `app.js` copies the live selection and edited filenames,
  directories, output directory, and preview into hidden inputs before
  submitting to `/filenames`.
- Without JavaScript, Browse buttons stay hidden (`fgce-js-only`, shown only
  when `app.js` adds `fgce-js` to `<html>`) and the inline fields work with the
  global output directory.
- The result panel swaps with `innerMorph` into `#extract-result`
  (`aria-live="polite"`), shows the final filename after auto-suffixing in
  monospace plus the resolved directory, and never navigates away.
- Mobile: dialog becomes a full-width sheet with 16px margins; actions stack.

### Tables

Black `#202020` header, Poppins 0.8rem uppercase white, 1px
`rgba(131,131,131,.28)` row rules, 10px radius with `overflow: hidden`.
Numeric columns right-align; use tabular figures if available. On narrow
screens, allow horizontal scroll inside a bordered container rather than
dropping columns.

### Code

Inline: `#232838`, 4px radius, `#ffd47d`, 0.85em. Blocks: `#0d0f15`, 10px
radius, 1px `rgba(131,131,131,.35)`, 1rem padding. Preserve whitespace and add
a copy affordance only if it is keyboard reachable. The filtered XML preview is
highlighted by the vendored Prism core + markup bundle: it loads locally with
`data-manual`, highlights lazily when the disclosure opens, and uses
`prism.css` (FG tokens) for tag, attribute, value, and comment colors.

### Asides

Note = blue panel + teal band + blue top edge; tip = green panel + green band;
caution = darkened brown panel + gold edge; danger = red left border. The docs
site uses textures; the binary uses the gradient equivalents from §7. Titles are
Poppins uppercase. Keep body text at AA contrast.

### Disclosure / FAQ

`<details>` with 1px teal border, `rgba(0,0,0,.45)` surface, 8px radius,
16px/20px summary padding, Poppins 1.35rem white summary, green `+` / `–`
marker (`#beee11`). Use native disclosure for FAQ and advanced options. The home
“Do I need Go installed?” answer shows the Go emblem only while the item is open:
a bounded image (max 220px) with an 18px bottom margin so it clears the section
border.

### Feedback states

- **Loading:** inline gold spinner + `role="status"` text (“Extracting…”);
  dim the target with 60% opacity, never blank the page.
- **Success:** green left edge, check icon, short result + next action.
- **Error:** red left edge, plain-language cause + recovery step; raw Go errors
  belong in logs, not the UI.
- **Empty:** project logo at ≤160px (or a CSS gradient emblem), Poppins
  heading, one sentence, primary action. No fake data. The docs site may use the
  emblem art; the binary must not.
- **Progress:** determinate bar for known counts; gold fill on `#0d0f15` track.

### Icons and imagery

Inline SVG only, 20–24px, 2px `currentColor` stroke, round caps/joins. Use the
project logo (dice + wordmark) everywhere; never redraw it. The docs site may
also use the moon-book background, blue/green/brown textures, books/engine-tree/
go emblems, covers, and D&D 5e game art. Artwork is accent material: keep text
off busy areas and add a dark overlay when necessary. Every `<img>` needs
dimensions, `alt` (empty for decorative), and lazy loading below the fold.

**Binary asset policy (SPEC D-11):** the distributed binary ships only the
project logo/favicon, self-hosted fonts, and CSS gradients. It does **not**
bundle Fantasy Grounds raster art, covers, textures, or emblems. Confirm
redistribution rights before changing this; docs-site clearance does not cover
an executable.

**Favicon:** `web/static/favicon.svg` is a verbatim copy of
`docs-site/public/favicon.svg` (never redraw the emblem) and is declared once in
`Layout` as `<link rel="icon" type="image/svg+xml">`. No ICO/PNG fallback, web
manifest, or `theme-color` (SPEC D-61).

**Asset delivery:** CSS, JavaScript, images, and fonts are served from
`/static/*` with `Cache-Control: public, max-age=86400`; HTML is always
`no-store`. Do not mark assets `immutable` unless their URLs carry a build
version. Changing a CSS file changes the same URL, so a 24-hour window is the
safe default.

## 8. Motion

- Color/border/background/glow: `0.15s ease`. Shadow/gap: `0.2s ease`.
- Hover lift: `translateY(-1px)` maximum; no bouncing or scale above 1.02.
- No parallax, autoplay, or scroll-jacking.
- Respect `prefers-reduced-motion: reduce`: disable transforms, view
  transitions, and non-essential transitions.
- htmx swaps should settle quickly; htmx 4 defaults to a 1ms settle delay. Do
  not add artificial delays.

## 9. htmx 4 Integration Contract

The binary embeds htmx 4.0.2 (vendored with its 0BSD license) and serves it
locally. No CDN, no inline scripts. htmx 4 is fetch-based, inherits attributes
only explicitly, and swaps error responses by default.

### Markup rules

- Put shared behavior on a container with the `:inherited` suffix, or repeat it
  on each control. Implicit inheritance from htmx 2 does not apply:

  ```html
  <section hx-target:inherited="#results" hx-swap:inherited="innerMorph">
    <button hx-get="/characters">Refresh</button>
  </section>
  ```

- Prefer `innerMorph` for result panels and forms that must preserve focus,
  scroll, and input state; `outerHTML` for replacing a whole panel;
  `beforeend` for append-only logs.
- Use real `href`, `action`, and `method` attributes so forms and links still
  work without JavaScript. htmx 4's `hx-action` / `hx-method` can enhance them,
  but progressive enhancement comes first.
- htmx 4 renames: `hx-ignore` opts out of processing; `hx-disable` disables the
  elements matched by its selector during a request (formerly
  `hx-disabled-elt`). Do not use htmx 2 names.
- Multi-target responses use `<hx-partial>` or `hx-swap-oob`; remember the main
  swap now happens before out-of-band swaps.
- `hx-delete` does not include enclosing form data; add
  `hx-include="closest form"` when needed.
- Use `hx-sync="this:drop"` (or `replace`) on forms to prevent duplicate
  submissions; the `queue` trigger modifier is gone.
- Views are `templ` components (SPEC §4.10). templ escapes interpolated values
  automatically; never use `templ.Raw` for character XML. Inject htmx attributes
  as normal templ attributes, and use `templ.URL` for dynamic URLs.
- The save dialog is a `GET /save-dialog` fragment rendered into a `<dialog>`.
  Directory rows use `hx-get`; confirming only copies values into the form via
  `app.js`. The server never writes from this route.
- Keep `style-src 'self'` workable: no inline `style` attributes or `<style>`
  blocks. Indicator and state styles live in `app.css`; configure htmx with
  `includeIndicatorCSS: false`.

### Request lifecycle

```html
<form hx-post="/extract"
      hx-target="#results"
      hx-swap="innerMorph"
      hx-disable="find button, find input"
      hx-indicator="#extract-spinner"
      hx-status:422="swap:innerHTML target:#form-errors">
  …
</form>

<div id="extract-spinner" class="htmx-indicator" role="status">
  <span class="fgce-spinner" aria-hidden="true"></span> Extracting…
</div>
```

- Return full HTML for normal navigation and fragments when
  `HX-Request: true`; set `Vary: HX-Request`.
- htmx 4 swaps `4xx`/`5xx` bodies. Return a styled error fragment with a
  meaningful status, or set `hx-status:5xx="swap:none"` for fatal failures.
  Use `422` + `hx-status:422` for validation summaries.
- `204` and `304` never swap; use `204` for “nothing changed”.
- The default request timeout is 60s. For long extractions prefer streaming
  (SSE extension) or polling; if raising the timeout, state it in the UI.
- htmx 4 drops the localStorage history cache; use `hx-push-url` only for
  states that can be re-fetched, and never for transient job progress.

### Feedback and accessibility

- Set `aria-busy="true"` on the busy region; announce completion via a polite
  `aria-live` region.
- Move focus to the result heading or first error after a swap; preserve focus
  inside morphing forms.
- Disabled controls must remain readable; combine `hx-disable` with visible
  loading text.
- Keep `htmx-indicator` styling in CSS (`.htmx-indicator` hidden by default,
  shown on `.htmx-request`), not inline styles.
- If a strict CSP is used, load htmx from `'self'` and either avoid `hx-on` or
  add the htmx CSP extension. No `unsafe-eval` in the default policy.

## 10. Content and Voice

- Direct, practical, tabletop-literate; second person (“you”, “your table”).
- Lead with the action: “Point the extractor at `db.xml`”, not “The tool
  facilitates extraction”.
- Uppercase for labels and section headings only; never set paragraphs in
  uppercase.
- Errors: what happened → why → what to do. No stack traces, exit codes alone,
  or raw decoder messages in the primary UI.
- Keep the unofficial/SmiteWorks disclaimer in the footer of every surface.
- Use the product name **FG Character Extractor**; `fg-char-extract` is the
  binary/module name.

## 11. Do / Don’t

| Do | Don’t |
| --- | --- |
| Reuse `--fgce-*` tokens and `fgce-` classes | Introduce Tailwind/Material/Bootstrap |
| Dark surfaces with gold rules | Light backgrounds or pure white panels |
| FG card radius `24/24/6/6` | Generic 32px rounded rectangles |
| Poppins headings + Lato body | New display/body typefaces |
| Gold focus outlines | Browser-default blue focus rings |
| Inline SVG icons from the existing set | Emoji as icons or an icon font |
| Server-rendered fragments | Client-side JSON rendering |
| Art as accent with overlay | Full-bleed art behind dense forms |
| Test at 360/768/1024/1440 | Assume desktop only |

## 12. New-Screen Checklist

- [ ] Tokens and `fgce-` component CSS loaded; no new hex values.
- [ ] Header 61px with gold rule and logo; docs nav or minimal product nav;
  mobile menu works and does not duplicate Starlight's toggle.
- [ ] Page title block: gold eyebrow, white uppercase H1, lead subtitle.
- [ ] Content capped at 1400px; docs prose `54–66rem` beside a 15rem TOC.
- [ ] Fixed background layer; content washed on dense pages; binary uses
  gradient only.
- [ ] Loader, file browser, empty preview, and no-campaign states designed.
- [ ] Output-directory field and “Download ZIP” action are visible and clearly
  optional; the preview offers a green “Download XML” action.
- [ ] Preview “Download XML” and toolbar “Download ZIP” share the green download
  treatment, while “Extract this character” matches the black “Extract all”
  secondary; both download paths work without JavaScript. The toolbar note
  explains that the action always saves an archive and mentions the macOS Safari
  “Open safe files after downloading” setting.
- [ ] Class summaries read `Name Level` in document order, fall back to
  `Level <total>`, and stay single-line with a full-text `title` at every width.
- [ ] Buttons, inputs, tables, asides, and disclosures use the specs above.
- [ ] Loading, success, error, empty, and disabled states designed.
- [ ] htmx 4 attributes only (`:inherited`, `hx-disable`, `hx-ignore`,
  `hx-status`), no htmx 2 names.
- [ ] Works without JavaScript via native forms and links.
- [ ] `aria-live`, focus management, `aria-busy`, and labels verified.
- [ ] Reduced-motion behavior verified.
- [ ] Footer disclaimer present; asset/font licenses respected.
- [ ] Checked at 360, 768, 1024, and 1440px with no horizontal scroll.
- [ ] Optional: `task ui-smoke` (Lightpanda) for DOM/JS/accessibility and
  `task ui-visual` (Playwright) for review screenshots; both skip when the tool
  is unavailable.

## 13. Resolved Design Decisions

All visual decisions are settled; the authoritative log is SPEC §11.

- **Nav:** minimal product nav — Library, Documentation, GitHub (D-07).
- **Artwork:** project logo + CSS gradients only in the binary; no raster
  Fantasy Grounds art (D-11).
- **Preview:** metadata + raw filtered XML (D-06). The proficiency row reads
  `PROF` followed by an explicit-sign value (`+2`, `+0`, `-1`) (D-38). The class
  row/badge reads `Barbarian 4 / Wizard 3` and falls back to `Level <total>`
  (D-39).
- **Stack:** `net/http` + `templ` components + embedded htmx 4 (D-13).
- **Loader:** path field + in-app server file browser, no upload (D-08).
- **Output:** directory field defaulting to CWD; “Download ZIP” is optional and
  user-triggered (D-09, D-02, D-33) and always returns a ZIP, including one
  character. The preview also has a green “Download XML” link that saves the one
  filtered sheet as a plain GET (D-32).

Log new design questions in SPEC §11 before implementing them.

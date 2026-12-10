# SPEC.md — FG Character Extractor

**Status:** Living specification (Spec-Driven Development)
**Baseline:** CLI implemented (v0.2.0) · **Phase 2:** `--serve` skeleton implemented · **Phase 3:** loader, browse, and preview implemented · **Phase 4:** selection, filenames, extraction, and ZIP implemented · **Phase 5:** token auth, hardening, tests, and docs implemented · **Phase 6:** single-character XML download implemented · **Phase 7:** single-selection ZIP clarity implemented · **Phase 8:** `cmd/` + `internal/` project layout implemented · **Phases 9–13:** preview, class, ZIP, filename, and finish-script work implemented · **Phase 14:** Zerolog diagnostics implemented · **Phase 15:** Go 1.27.4 toolchain implemented · **Phase 16:** dependency refresh and stable e2e shutdown implemented · **Phase 21:** preview skill totals implemented · **Phase 22:** campaign switching implemented · **Phase 23:** Campaign and Characters pages implemented
**Last updated:** 2026-12-07
**Design contract:** [DESIGN.md](DESIGN.md) · **Agent rules:** [AGENTS.md](AGENTS.md) · [docs-site/AGENTS.md](docs-site/AGENTS.md)
**View engine:** [`templ`](https://templ.guide/) v0.3.1118 (pinned with a `tool` directive)

## 1. Purpose

FG Character Extractor is a single-binary Go CLI that reads a Fantasy Grounds
`db.xml` campaign file and writes one standalone XML file per character. It
filters campaign/session metadata and enriches 5e-style skills with computed
totals. It is a single binary with no external runtime services; the web UI
compiles its views ahead of time with `templ`.

This spec covers:

1. The **implemented CLI baseline**, which must not regress.
2. The **`--serve` feature** (Phases 2–7): the binary serves a loopback web UI
   to load a campaign, browse characters, preview a sheet, choose which
   characters to write, download one sheet as XML, and download the selection
   as a ZIP (including a one-character selection).
3. The **SDD contract** for implementing and verifying that feature.

## 2. How to Use This Spec (SDD)

- Requirement IDs (`FR-*`, `NFR-*`, `API-*`) are normative. **Shall** marks a
  testable obligation.
- Change this spec before changing behavior. Update the requirement, its
  acceptance scenario, and its test in the same change.
- Every functional requirement maps to at least one automated test (see §7).
  Manual-only checks are listed separately.
- Implementation tasks in §9 are ordered; keep the build green after each phase.
- Status markers: `[x]` implemented, `[ ]` pending. The web UI is implemented
  through Phase 7 and the project layout through Phase 8; release status is
  tracked separately.
- When this spec and the code disagree, the code is wrong unless the spec is
  explicitly amended.
- Resolved design questions live in the decision log (§11). Do not reopen them
  without updating the log.

## 3. Implemented Baseline

### 3.1 CLI

```text
fg-char-extract [flags] [filename]
fg-char-extract --version | -v
fg-char-extract --serve [--addr host:port] [filename]
```

| Input | Behavior |
| --- | --- |
| no argument | Reads `db.xml` in the current directory |
| `filename` | Reads the given path |
| `--serve`, `-s` | Starts the local web UI (§4.4); without it, CLI extraction is unchanged |
| `--addr` | With `--serve`, binds exactly that address; without `--serve`, usage error (exit 2) |
| `--version`, `-v` | Prints `fg-char-extract version <vX.Y.Z>`; exits 0; takes precedence over input and server flags |
| `--help`, `-h` | Prints usage; exits 0 |
| usage error | Prints the error and usage to stderr; exits 2 |
| any failure | Logs to stderr with the internal logger; exits 1 |
| invalid campaign | Wrong document element, missing character section, or zero characters: logs the reason to stderr and exits 1 without writing |

Version defaults to `dev`; release builds inject it with
`-ldflags="-X main.version=<tag>"`. Release tags carry the component prefix
(`fg-char-extract-v0.3.0`), but `--version` and the UI header show only the
semantic version (`v0.3.0`, D-52). The `main` package lives in
`cmd/fg-char-extract`, so the flag targets it when building
`./cmd/fg-char-extract` (D-36). Output files are written to the current
working directory. The CLI loads and validates the whole campaign with
`character.LoadCampaign` before the first write, so a wrong file, an empty
campaign, or duplicate character IDs exits `1` and leaves the working directory
untouched (FR-42, NFR-33).

### 3.2 Extraction and Output Contract

- Stream-decode the input with `encoding/xml`.
- Locate the first `<charsheet>` or `<charsheets>`; each direct child is one
  character. The child element name is the character ID.
- Skip `public` and `holder*` elements and their subtrees at any depth.
- Capture direct child `<name>`, `<level>`, `<profbonus>`,
  `<abilities>/<ability>/<bonus>`, `<classes>/<id>/<name|level>`, and
  `<skilllist>/<id>/<name|stat|prof>` in document order. Class and skill
  entries keep document order, and successive `xml.CharData` chunks are appended
  for both character and class `<name>` values so split values are not truncated.
- Compute each `CharacterSkill.Total` at the character end tag with the shared
  `skillTotal(abilityBonus, prof, profBonus)` helper, because `<profbonus>` and
  `<abilities>` may appear after `<skilllist>`.
- Inject `<total type="number">ability bonus + (prof × proficiency bonus)</total>`
  after each `</stat>` inside `<skilllist>` using that same helper.
- Write `<campaign-stem>_<ID>_<Level>.xml`, where `<campaign-stem>` is the
  campaign file's basename without its extension; trim level and default it to
  `0`.
- Wrap content exactly as:

  ```xml
  <?xml version="1.0" encoding="UTF-8"?>
  <root version="3.1" release="7|CoreRPG:3">
  	<character>
  		<!-- filtered, enriched character content -->
  	</character>
  </root>
  ```

- Preserve token order, whitespace, and attributes. Escape `&`, `<`, `>` in
  character data and normalize `\r` to `\n`.
- Output is deterministic for identical input. Re-extraction overwrites.
- Assumptions: valid 5e/CoreRPG data, unique IDs, and skill `<stat>` values
  matching ability element names.

### 3.3 Repository Map

The project follows the Standard Go Project Layout with domain boundaries
(D-34): a thin `cmd/` entry point, library code under `internal/`, fixtures in
`testdata/`, and a tag-gated end-to-end suite. There is no `pkg/`.

| Path | Responsibility |
| --- | --- |
| `cmd/fg-char-extract/main.go` | entry point: `var version` and `main`; wiring only |
| `internal/cli/` | `CLI`, `New`, `Run`, `parseArgs`, usage, exit codes, CLI/server dispatch |
| `internal/character/` | `Character`, `CharacterClass`, `CharacterSkill`/`skillTotal`, `Parse`, `skipElement`, `Campaign`/`LoadCampaign`/`ByID`, `Encode`, `CampaignStem`, `Filename`, `FilenameFromPattern`, `NormalizeFilename`, `WriteFile`, `WriteToWorkingDir` |
| `internal/extract/` | `Target`, `Select`, `ResolveDir`, `BuildTargets`, `BuildDownloadTargets`, collision suffixes, `Write`, `Zip`, `Paths` |
| `internal/auth/` | `GenerateToken`, `TokensEqual`, `AuthenticatedURL`, `Authorize`, `SameOriginRequest`, `SetSecurityHeaders`, `RenderUnauthorized` |
| `internal/server/` | `Config`, `New`, `Serve`, router, campaign state/replacement, loader/switch/campaign/browse/preview/extract/download/save-dialog/output-dialog/filenames handlers, static handler, listener/port selection, shutdown |
| `internal/views/*.templ` | typed components (`Layout`, `Loader`, `Campaign`, `Browse`, `CharacterList`, `CharacterDetail`, `SaveDialog`, `OutputDialog`, `BulkRenameDialog`, `ExtractResult`, `ErrorPanel`) |
| `internal/views/*_templ.go` | generated Go views (committed) |
| `web/embed.go`, `web/static/` | `web.Static()` embedding `tokens.css`, `app.css`, `prism.css`, the bundled `app.js`, vendored htmx 4.0.2, Prism, logo, and `favicon.svg` (D-35, D-60, D-61) |
| `web/src/js/` | ESM sources for the custom UI: `app.js` entry, `roster.js`, `bulk-rename.js`, `dialogs.js`, `dom.js`, `xml.js`, and the pure `filter.js`/`sort.js`/`filename.js` (bundled by esbuild, D-60) |
| `package.json`, `package-lock.json` | tracked root npm project: pinned `esbuild` (bundle) and `@playwright/test` (optional browser tasks) (D-60) |
| `internal/**/*_test.go` | unit tests beside the code they cover: `package x_test` at public boundaries, white-box only for unexported helpers |
| `test/e2e/` | compiled-binary journeys behind the `e2e` build tag (D-36) |
| `testdata/` | `db.xml` fixture and expected output, plus the modern two-character `db-2-chars.xml` with its two goldens and `reference/` raw FG blocks (read only by the parity test, NFR-30, NFR-31) |
| `scripts/` | `finish-issue.mjs` (post-review squash merge, issue label/dependency cleanup, `main` sync); `update-htmx.mjs`; `check-docs-versions.mjs` (versioned-output guard, D-48); optional `ui-smoke.mjs` (Lightpanda + real Chrome form POSTs), `ui-visual.mjs` (Playwright), and `docs-screenshots.mjs` (committed Quickstart images) harnesses |
| `Taskfile.yml` | build, generate, generate-check, cross-build, test, test-e2e, UI smoke/visual, docs, clean |
| `docs-site/` | Astro/Starlight documentation (own rules): Canary at `/`, frozen archives under `/<slug>/`, version-aware link helpers in `src/lib/version-url.ts`, shared screenshots through `DocFigure.astro` (D-48) |
| `.github/workflows/` | PR checks, Pages, release-please |

### 3.4 Baseline Limitations

These remain true and are **not** in scope for `--serve`: 5e-specific skill
enrichment, fixed Fantasy Grounds release string, a single golden test, and no
CLI output-path option.

## 4. Feature: Local Web UI (`--serve`)

### 4.1 Goal

A game master starts one binary, opens a local page, loads a campaign, sees
every character, clicks one to inspect its sheet, downloads that one sheet as
XML, chooses which characters to write, and downloads the selection as a ZIP
(even when only one character is selected) — without changing the existing CLI
behavior or XML output.

### 4.2 User Stories

- **US-1:** I run `fg-char-extract --serve` and get a URL to open.
- **US-2:** If I did not pass a file, I can type a server-side path or browse for
  `db.xml` in the UI.
- **US-3:** I see all characters with name, class summary (or a level
  fallback), and ID.
- **US-4:** I click a character and preview its metadata and filtered XML without
  losing my checkbox selection.
- **US-5:** I choose which characters to write, edit each output filename, and
  choose the destination directory.
- **US-6:** I can download the selected characters as a ZIP using the same edited
  filenames, including when only one character is selected; this is never
  automatic.
- **US-7:** I can download just the previewed character's filtered XML without
  writing it to disk.
- **US-8:** If I bind to a non-loopback address, the UI requires a token.
- **US-9:** I can still use the CLI exactly as before.

### 4.3 Decided Behavior

| Decision | Value |
| --- | --- |
| Server flag | `--serve` (short `-s`) |
| Address | `--addr`, default scan `127.0.0.1:8080–9090`; explicit address binds exactly |
| CLI file | positional `filename`; loads at startup and fails fast if invalid |
| No CLI file | server starts empty and shows a loader screen |
| Input selection | server-side path field + in-app file browser; no upload |
| Campaign switching | restart the process; no reload button or file watching |
| Extraction target | UI field with a JavaScript-only directory picker, default current working directory; per-character override via save dialog; must already exist |
| Output filenames | per-character editable, default `<campaign-stem>_<ID>_<Level>.xml`; a JavaScript-only bulk rename applies a token pattern to the selection; duplicates auto-suffixed |
| Selection state | checkboxes in the form; no server-side session or persistence |
| Single-character download | optional GET from the preview; returns the filtered XML with no disk write |
| Selection download | optional, user-triggered `POST /download`; always a ZIP, including one-character selections; never automatic |
| Auth | none on loopback; random bearer token on non-loopback |
| Navigation | minimal product nav: Campaign, Characters, Documentation, GitHub (docs-home link chrome) |
| Binary artwork | project logo + CSS gradients only; no raster FG art |
| Preview | metadata (name, class summary or level fallback, ID, proficiency bonus, ability modifiers, current/needed XP) + raw filtered XML |
| Class display | List badge and preview row join each class as `<name> <level>` with ` / ` in document order; entries missing a name or level are skipped, and a character with no usable classes falls back to `Level <total>` |
| UI stack | Go `net/http` + `templ` + embedded htmx 4.x |
| View tooling | `github.com/a-h/templ` pinned with a `tool` directive; generated files committed |
| Auto-open browser | no; print the URL |

### 4.4 CLI Contract

```text
fg-char-extract [flags] [filename]

Flags:
  -s, --serve           Start the local web UI instead of CLI extraction
      --addr string     Listen address (default: scan 127.0.0.1:8080-9090)
  -v, --version         Print version and exit
  -h, --help            Print usage and exit
```

Rules:

- `--version`/`-v` takes precedence and exits before loading input or serving.
- Without `--serve`, behavior is exactly the CLI baseline; a missing filename
  means `db.xml`.
- With `--serve` and a filename, the file is parsed before listening; any read,
  parse, or duplicate-ID error exits 1.
- With `--serve` and no filename, the server starts empty; no implicit
  `db.xml` lookup. `GET /` shows the loader.
- `--addr` omitted: try `127.0.0.1:8080` through `127.0.0.1:9090`, in order,
  until one binds. If all are taken, exit 1 with a message to pass a free
  `--addr`.
- `--addr` present: bind exactly that address; fail if it is busy. Port `0`
  remains valid for tests and logs the actual port.
- `--addr` without `--serve` is a usage error (exit 2).
- Binding a non-loopback host generates a token and logs one authenticated URL
  (§4.8). The default scan only tries loopback.
- SIGINT/SIGTERM triggers graceful shutdown with a 5-second deadline.

### 4.5 UX Flow

#### Empty state (no campaign)

1. Start with `--serve` and no file; log the URL. The header nav shows
   **Campaign** (`/campaign`) and **Characters** (`/`).
2. `GET /campaign` renders the loader: title “Load a Campaign”, path field,
   “Load” button, and “Browse…” button. `GET /` redirects (`303`) to
   `/campaign`, so no empty character page exists.
3. “Browse…” opens the in-app server file browser at the working directory.
4. Browser lists parent, directories, and `*.xml` files. Directories navigate;
   a file row has a “Use this file” action that loads it.
5. A successful load redirects to `/` (Characters). A failed load re-renders
   the loader with an error and keeps the server alive. A non-campaign file
   shows “That file is not a Fantasy Grounds campaign database…” and an empty
   campaign shows “That campaign database has no characters to extract…”;
   unreadable or corrupt files keep the generic “Could not load that
   campaign…” message. The submitted path stays in the form and the technical
   reason is logged (FR-42).

#### Campaign page (campaign loaded)

1. `GET /campaign` shows one `fgce-panel`: the campaign path, the character
   count, a note that loading another campaign discards selection and filename
   edits, and a secondary **Load another…** action linking to `GET /load`.
2. Campaign metadata lives only here; the Characters page does not repeat the
   path or the switch action.

#### Switching campaigns

1. The campaign page offers the secondary **Load another…** action linking to
   `GET /load`.
2. `GET /load` renders the loader prefilled with the current campaign path, a
   warning that replacing discards the current selection and any filename
   edits, and a hidden `replace=1`.
3. Submitting the switch form replaces the campaign atomically under the
   existing mutex and redirects to `/`. The page reload resets the selection.
4. `POST /campaign` without `replace=1` keeps the `409` contract, so a stale tab
   cannot clobber a loaded campaign by accident.
5. **Browse…** stays available while a campaign is loaded; its **Use this file**
   form carries `replace=1` and returns to `/load` on error, so the browser can
   pick the replacement.
6. A failed replacement re-renders the switch loader with the error, the
   prefilled path, and `replace=1`; the current campaign stays loaded. The same
   non-campaign and empty-campaign messages apply, so an invalid replacement
   never clobbers the current campaign (FR-42).

#### Characters page (campaign loaded)

1. Header: logo left, **Campaign** / **Characters** (active) / Documentation /
   GitHub centered, and `Version <build version>` at the top right; footer: the
   disclaimer only.
2. Two-column layout: character list (left) and preview (right); stacked below
   900px. The list heading shows only “Characters” and the character count; the
   campaign path and switch action live on the Campaign page.
3. List row: checkbox, name (fallback ID), class badge (class summary or
   `Level <total>` when no classes exist), ID in muted text, an editable
   filename field prefilled with `<campaign-stem>_<ID>_<Level>.xml`, and a “Browse…”
   action. `aria-current` marks the active row. The badge stays on one line with
   ellipsis and exposes the full text through `title`.
4. A JavaScript-only toolbar above the list offers the **Filter characters**
   search field (name, ID, or class), a **Sort characters** select, a live
   `role="status"` count (`3 selected · 12 shown of 42`), **Select shown**, and
   **Clear**. Filtering toggles row visibility only: hidden rows keep their
   checkbox, filename, and directory state, so **Extract selected** and
   **Download ZIP** still submit them. Sorting moves the existing rows by
   document order, name, level, or class without resetting selection or edits,
   and is hidden for fewer than two rows. When nothing matches, an inline row
   offers **Clear filter**. The whole toolbar and empty-filter row are omitted
   for a roster with fewer than two characters, since there is nothing to filter
   or sort. Without JavaScript the toolbar and that row stay hidden, leaving the
   roster and its counts unchanged.
5. Clicking anywhere in a character row swaps only the preview
   (`hx-target="#detail"`), preserving checkbox state and any edited filenames.
6. Preview: name, a `Class` row with the same class summary (or `Level` plus
   `Level <total>` as the fallback), ID, `PROF` with the signed proficiency
   bonus (`+2`, `+0`, `-1`), ability modifiers (`STR` … `CHA`) in standard order,
   a **Skills** section listing every `<skilllist>` entry as a signed total plus
   name (`+5 Athletics`) in document order with a non-color-only proficiency
   marker, current and next-level XP (`XP`, `XP NEEDED`) when present, raw
   filtered XML in a closed-by-default `<details>` disclosure with a scrollable
   `<pre><code>` block, “Extract this character”, and a plain **Download XML**
   link that saves the same document without writing it to disk. The Skills
   section is omitted when the sheet has no skills.
7. “Browse…” opens an in-app save dialog for that character: the current output
   directory, parent/directory rows, a filename field prefilled with the current
   value, and “Use this location”. Confirming fills hidden `dir_<ID>` and
   `file_<ID>` fields. Without JavaScript the Browse action is hidden and the
   inline filename field remains usable with the global output directory.
8. Toolbar: global output directory field with **Browse…**, “Extract selected”,
   “Extract all”, **Bulk rename…**, and “Download ZIP”, with the note “Always
   saves <campaign-basename>-characters.zip.
   On macOS Safari, disable ‘Open safe files after downloading’ to keep the
   archive.” The shown name is the same one the response header uses. The
   download action is explicit and never runs as part of extraction. “Extract
   all” keeps its campaign-wide meaning and says so in its `title`, so it is not
   confused with “Select shown” followed by “Extract selected”.
9. **Bulk rename…** is JavaScript-only and disabled until at least one character
   is selected. It opens a dialog titled “Rename selected characters” that
   states the selected count, offers a **Filename pattern** field with the
   tokens `{name}`, `{id}`, `{level}`, and `{campaign}`, explains that `.xml` is
   appended automatically, and previews the first three expansions. Apply posts
   the live selection and per-row edits to `POST /filenames`; the server expands
   and validates every name and re-renders the library with selection,
   directories, output directory, other rows' edits, and the current preview
   preserved. It never extracts or writes files. Without JavaScript the control
   is absent and per-row filename fields remain the only rename path.
10. The global output directory defaults to the absolute working directory and
   has its own secondary **Browse…** action: a JavaScript-only picker titled
   “Choose output directory” with the current path, parent/directory rows,
   **Use this directory**, and **Cancel**. Confirming fills `#output-dir` with
   the absolute path, closes the dialog, and returns focus; it never submits the
   form or writes files. The directory must already exist and be writable.
11. Result panel: success/error, count, resolved directory and final filename for
   each written character (after auto-suffixing). No navigation away.
12. Empty preview: “Select a character to preview the sheet.”

Phase 3 implements the loader, the server-side browser, the character list, and
the read-only preview. Phase 4 adds the extraction form: checkboxes, per-row
filename fields, hidden `dir_<ID>` inputs, the global output directory, the
save-dialog fragment, extraction results, and the ZIP action. Phase 6 adds the
preview's single-character **Download XML** action. Phase 7 keeps the ZIP
response for every selection size, including one character, and adds a toolbar
note about macOS Safari's automatic ZIP extraction (issue #32). Phase 24 adds a
JavaScript-only roster toolbar: search, live count, **Select shown**, and
**Clear**, with hidden rows keeping their form state. Phase 25 adds a
**Sort characters** select that reorders the existing rows without resetting
selection, filenames, directories, or the active filter. Phase 26 adds a
JavaScript-only **Browse…** action beside the global output directory, backed by
`GET /output-dialog`, that fills `#output-dir` without submitting the form.
Phase 27 adds a JavaScript-only **Bulk rename…** dialog that expands a
constrained filename pattern for the selection through `POST /filenames` and
re-renders the library without writing files. Phase 28 moves the custom
JavaScript to ESM sources and ships one committed minified bundle. Detail links
still swap only `#detail`; extraction swaps only `#extract-result`, so checkbox
and filename state outside those targets survive. Browse controls are rendered for
JavaScript users only (`html.fgce-js`), while the inline filename fields and the
global output directory keep the no-JavaScript path working.

### 4.6 HTTP Contract

All dynamic responses are `text/html; charset=utf-8` with
`Cache-Control: no-store` and `Vary: HX-Request`. Static assets are the only
cacheable responses: `/static/*` uses `Cache-Control: public, max-age=86400`;
`dev` builds use `no-cache`. Every response also carries the §4.8 security
headers. Fragment responses are selected with `HX-Request: true`; without it,
the server renders the full page. Fragments are `templ` components; full pages
wrap them in `Layout`.

Phase 2 implements `GET /` (server skeleton showing campaign status) and
`GET /static/*`; unknown paths render an HTML 404, and wrong methods return 405.
Phase 3 adds `GET /` campaign/characters states, `POST /campaign`, `GET /browse`, and
`GET /characters/{id}` with `HX-Request` negotiation. Phase 4 adds
`GET /save-dialog`, `POST /extract`, and `POST /download`. Phase 6 adds
`GET /characters/{id}/download`. Phase 7 documents that `POST /download` always
returns a ZIP, including a one-character selection. Phase 26 adds
`GET /output-dialog` for the global output-directory picker, and Phase 27 adds
`POST /filenames` for the bulk rename. `dev` mode is
selected when the binary version is `dev`.

| ID | Method / Path | HX-Request | Response |
| --- | --- | --- | --- |
| API-01 | `GET /` | no | Characters page; `303` to `/campaign` when no campaign is loaded |
| API-02 | `POST /campaign` | no | Load path; `303` to `/`, or `400` loader with a campaign-identity or generic error |
| API-03 | `GET /browse?path=` | no | Server-side file browser page |
| API-04 | `GET /characters/{id}` | yes | `CharacterDetail` fragment |
| API-05 | `GET /characters/{id}` | no | Full Characters page with selected preview |
| API-06 | `POST /extract` | yes | `ExtractResult` fragment |
| API-07 | `POST /extract` | no | Full page with result panel |
| API-08 | `POST /download` | — | `application/zip` attachment |
| API-09 | `GET /static/{path...}` | — | Embedded CSS/JS/fonts/logo/favicon |
| API-10 | `GET /save-dialog?dir=&name=&id=` | yes | Save-dialog fragment for one character |
| API-11 | `GET /characters/{id}/download?name=` | — | `application/xml` attachment for one character |
| API-12 | any other path | — | 404 HTML page |
| API-13 | `GET /load` | no | Loader page prefilled for replacing the loaded campaign |
| API-14 | `GET /campaign` | no | Campaign page: loader when empty, path/count/switch when loaded |
| API-15 | `GET /output-dialog?dir=` | yes | Directory-only picker fragment for the global output directory |
| API-16 | `POST /filenames` | no | Full Characters page with the pattern applied to the selection |

Request/response details:

- `POST /campaign` accepts `application/x-www-form-urlencoded` field `path`.
  Values may be absolute or relative to the process working directory; resolve
  with `filepath.Abs` and display the resolved path. If a campaign is already
  loaded and `replace` is not `1`, return `409` and keep the current one. With
  `replace=1`, parse the new campaign first, then swap it under the server
  mutex; a parse failure returns `400` and leaves the current campaign in place.
  A file whose document element is not `<root>`, that has no
  `<charsheet>`/`<charsheets>` section, or that contains zero characters is
  rejected with its own `400` message and never installed; malformed XML and
  filesystem errors keep the generic “Could not load that campaign…” copy. The
  technical reason stays in the `Campaign load failed` warning log.
  `GET /browse` stays available while a campaign is loaded.
- `GET /campaign` renders the Campaign page: the loader when no campaign is
  loaded, otherwise the campaign path, character count, and **Load another…**
  action. `GET /` renders the Characters page and redirects (`303`) to
  `/campaign` when no campaign is loaded.
- `GET /load` renders the loader as a switch form: the current campaign path is
  prefilled, a warning explains that the selection and filename edits are
  discarded, the form carries a hidden `replace=1`, and the submit button reads
  “Replace campaign”. With no campaign loaded it renders the normal empty
  loader without `replace`.
- `GET /browse` accepts `path` (directory; defaults to the working directory).
  It lists the parent directory, child directories, and `*.xml` files. A file
  row is a `POST /campaign` form with the file path; while a campaign is loaded
  that form also carries `replace=1` and the back link returns to `/load`.
  Invalid or unreadable directories return `400` with an error.
- `POST /extract` accepts repeated `id` fields (selected characters), `all=1`
  (every character), or `only=<ID>` (the preview's “Extract this character”
  action; it wins over `id` and `all`), plus `out` (existing output directory;
  empty/omitted means the working directory), optional `file_<ID>` overrides,
  and optional `dir_<ID>` overrides.
- `POST /download` accepts the same `id`/`all`/`only` and `file_<ID>` fields but
  no `out` or `dir_<ID>`; it never writes files.
- Filename resolution: empty `file_<ID>` → `<campaign-stem>_<ID>_<Level>.xml`;
  otherwise normalize as described in §4.7. Directory resolution: empty
  `dir_<ID>` → `out`; empty `out` → the working directory.
- Validation order for extraction: resolve every destination directory, require
  existing writable directories, resolve every filename, apply auto-suffix,
  encode every character, then write. A failure in any validation step writes
  nothing. Encoding all documents before the first write also prevents a
  half-written batch on an encoder error.
- `POST /download` validates IDs and filenames before assembling the archive,
  buffers the archive so validation errors can still return HTML, then sends
  `<campaign-stem>-characters.zip` containing the final
  `<campaign-stem>_<ID>_<Level>.xml`-style entries, including any auto-suffix.
  The stem is the loaded campaign file's basename without its final extension,
  for example `campaigns/db.xml` → `db-characters.zip`; a path with no usable
  stem falls back to `characters.zip` for the archive and `character` for
  character filenames. A one-character selection is still a ZIP
  with one entry; the UI note documents macOS Safari's automatic extraction.
  The endpoint never writes files.
- `GET /save-dialog` accepts `dir` (starting directory; defaults to the working
  directory), `name` (current filename), and `id`. It returns a fragment with
  directory navigation and a filename field. It lists directories only, does not
  read or write the selected file, and only helps the client fill the form.
- `GET /output-dialog` accepts `dir` (starting directory; defaults to the
  working directory) and returns a directory-only picker fragment titled
  “Choose output directory” with the current path, parent/directory rows,
  **Use this directory**, and **Cancel**. It requires no loaded campaign, lists
  no files, and never writes; it only helps the client fill `#output-dir`.
  A missing, NUL, or non-directory path returns `400` with the error inside the
  dialog and a usable listing of the working directory; an unreadable directory
  returns a generic `500` that hides the path.
- `POST /filenames` accepts the live extraction form (`id`, `out`, `file_<ID>`,
  `dir_<ID>`) plus `preview` and `pattern`. It resolves the selection with
  `extract.Select`, expands `{name}`, `{id}`, `{level}`, and `{campaign}` for
  each selected character, appends `.xml`, validates every result with
  `character.NormalizeFilename`, and re-renders the full Characters page with
  the selection, per-row edits, directories, output directory, and preview
  preserved. It never extracts or writes. A blank pattern, unknown token, path
  separator, `.xml`, reserved name, or name over 255 bytes returns `400` naming
  the offending row and changes nothing; filtered-out selections count. Token
  values are trimmed and `/`, `\`, and control characters become `-`; an empty
  `{name}` falls back to the ID and an empty `{campaign}` to `character`.
- `GET /characters/{id}/download` accepts an optional `name` (validated with the
  §4.7 filename rules; empty uses `<campaign-stem>_<ID>_<Level>.xml`) and returns the
  same filtered document as the preview/CLI. It sets
  `Content-Type: application/xml; charset=utf-8`,
  `Content-Disposition: attachment; filename=…` (escaped with
  `mime.FormatMediaType`), `Cache-Control: no-store`, and `Content-Length`, and
  never writes to the output directory. Unknown IDs or a missing campaign return
  `404`; an invalid `name` returns `400` without an attachment.
- The preview's **Download XML** action is a plain `GET` link with the `download`
  attribute and no `hx-get`, so htmx never swaps HTML instead of downloading.
  The detail request forwards the row's current filename as `name` when it
  navigates via htmx; the server falls back to the default name if it is
  invalid.
- A successful no-JavaScript `POST /extract` renders the full Characters page again with
  the submitted selection, output directory, per-character filenames, and
  directories preserved, plus the result panel.
- Status codes:
  - `200` success; `303` after a successful campaign load or replacement.
  - `400` missing/invalid path, missing output directory, invalid filename
    (including a download `name`), invalid bulk-rename pattern, no rename
    selection, no extraction selection, malformed form, unknown ID, or
    an invalid/non-directory `dir` for `/save-dialog` and `/output-dialog`.
  - `401` missing/invalid token on non-loopback.
  - `403` cross-origin unsafe request (`Origin` mismatch, `Origin: null`
    without `Sec-Fetch-Site: same-origin`, or `Sec-Fetch-Site: cross-site`).
  - `404` unknown character, or detail route with no campaign loaded.
  - `405` wrong method.
  - `409` campaign already loaded and the request did not opt into `replace=1`.
  - `500` view rendering, extraction write, or output-dialog read failure.
- `GET` requests are side-effect free. Extraction and loading are `POST`; bulk
  rename is `POST` because it re-renders form state, but it never writes.
- Cache policy: HTML (full pages, fragments, errors) is `no-store`; only
  `/static/*` is cacheable. Do not add `immutable` without versioned URLs.
- ZIP responses set
  `Content-Disposition: attachment; filename=<campaign-stem>-characters.zip`
  (quoted, escaped, or RFC 2231-encoded by `mime.FormatMediaType` as needed) and
  `Cache-Control: no-store`; single-character XML downloads use
  `Content-Disposition: attachment` with the resolved filename and the same
  `no-store` policy.

### 4.7 Domain and Refactor Requirements

```go
// internal/character

// Parse streams characters from filename and calls visit once per character.
func Parse(filename string, visit func(*Character) error) error

// Encode writes the standalone document for one character.
func Encode(w io.Writer, c *Character) error

// CampaignStem returns the campaign path's basename without its final
// extension, or "" when no usable stem remains.
func CampaignStem(path string) string

// Filename returns the default <campaign-stem>_<ID>_<Level>.xml name; a blank
// stem falls back to "character".
func Filename(campaignBase string, c *Character) string

// NormalizeFilename validates an override, defaults empty input, and appends
// .xml when no extension was supplied.
func NormalizeFilename(raw, campaignBase string, c *Character) (string, error)

// FilenameFromPattern expands {campaign}, {id}, {level}, and {name}, appends
// .xml, and validates the result with NormalizeFilename.
func FilenameFromPattern(pattern, campaignBase string, c *Character) (string, error)

// WriteFile writes one character into dir under name.
func WriteFile(dir, name string, c *Character) error

// WriteToWorkingDir keeps the CLI behavior: CWD + default filename.
func WriteToWorkingDir(campaignBase string, c *Character) error

// internal/extract

func Select(campaign *character.Campaign, ids []string, all bool, only string) ([]*character.Character, error)
func BuildTargets(characters []*character.Character, campaignBase, out string, files, dirs map[string]string) ([]Target, error)
func BuildDownloadTargets(characters []*character.Character, campaignBase string, files map[string]string) ([]Target, error)
func Write(targets []Target) error
func Zip(targets []Target) ([]byte, error)
```

- CLI extraction parses with `character.Parse` and writes each character with
  `character.WriteToWorkingDir(base, c)`, where `base` is
  `character.CampaignStem(filename)`; `cli.Run` drives it (D-37).
- Extraction orchestration lives in `internal/extract`: `Select` resolves
  `id`/`all`/`only`, `BuildTargets` validates directories and filenames,
  `assignUniqueNames` applies deterministic suffixes, `Write` encodes then
  writes, and `Zip` assembles the download in memory.
- The server holds one optional `character.Campaign`:

  ```go
  type Campaign struct {
      Path       string
      Characters []Character
  }
  ```

  A `sync.RWMutex` (or atomic pointer) guards reads versus the one-time load.
  No reload or swap after a successful load.
- `Character` gains `Name string`, captured from a direct child `<name>`.
  Display name falls back to `ID` when empty.
- Name capture appends successive `xml.CharData` chunks until `</name>` so
  entity-split values (`Bob &amp; Sue`) are not truncated.
- Duplicate character IDs are a load error in server mode.
- `Encode` must produce bytes identical to the current golden file for
  `testdata/db.xml`.

**Filename rules**

- The default prefix is `character.CampaignStem(campaign.Path)`: the campaign
  path's basename without its final extension, preserving case and spaces
  (`tests/db.xml` → `db`, `campaigns/Curse of Strahd.xml` →
  `Curse of Strahd`, `my.campaign.xml` → `my.campaign`). A path whose stem is
  empty (for example `.xml`) makes `Filename` fall back to `character`.
- The CLI derives the prefix from its input filename and the server from
  `Campaign.Path`, so both modes produce the same default for the same file.
- Empty, missing, or whitespace-only `file_<ID>` → `character.Filename(campaignBase, c)`,
  where the default is `<campaign-stem>_<ID>_<Level>.xml`.
- Trim surrounding whitespace. Reject empty results after a non-empty override.
- Accept a base name only: reject `/`, `\`, NUL, `.`, `..`, and any value where
  `filepath.Base(raw) != raw`.
- Reject names starting with `.`, ending with `.` or a space, and Windows
  reserved device names (`CON`, `PRN`, `AUX`, `NUL`, `COM1–9`, `LPT1–9`).
- Enforce a 255-byte limit.
- If the name has no extension, append `.xml`. If it has an extension, it must
  be `.xml` case-insensitively; otherwise return a validation error.
- Preserve the user's case and basename; do not rewrite other characters.
- Bulk rename expands a constrained pattern instead of a literal name. Supported
  tokens are `{campaign}`, `{id}`, `{level}`, and `{name}`; `.xml` is appended
  automatically. The pattern is trimmed and rejected when blank, when it
  contains `/`, `\`, NUL, or `.xml`, or when it uses any other token. Token
  values are trimmed and `/`, `\`, and control characters become `-`; an empty
  `{name}` falls back to the ID, an empty `{level}` to `0`, and an empty
  `{campaign}` to `character`. The expanded name then goes through the same
  `NormalizeFilename` validation (reserved names, dots, 255-byte limit). No
  collision suffix is assigned at rename time; extraction and ZIP still
  auto-suffix.

**Collision rules**

- Resolve all destinations first, then apply auto-suffixes.
- Collisions are computed per destination directory using case-insensitive
  comparison (portable across macOS, Windows, and Linux).
- The first name is unchanged; later duplicates get `_1`, `_2`, … inserted
  before `.xml`. Example: `db_id-00001_4.xml` →
  `db_id-00001_4_1.xml`.
- Existing files on disk are **not** considered; extraction overwrites them,
  matching CLI behavior. Auto-suffix only prevents collisions within the same
  request.
- ZIP entries use the same final names and a single namespace (no directories),
  so the same suffix algorithm applies.
- Results show the final names, not the pre-suffix input.

**Directory rules**

- Empty `out` → process working directory. Empty `dir_<ID>` → `out`.
- Resolve with `filepath.Abs` + `filepath.Clean`; require an existing directory
  and a write probe (create/remove a temp file) before writing anything.
- Validate every destination directory before the first write.
- ZIP assembly uses `archive/zip` and the same `character.Encode` bytes; no
  filesystem read of prior outputs and no directory overrides.

### 4.8 Security and Operations

- Default bind is loopback. This is a single-user, local tool.
- **Token auth:** when the bind host is not loopback, generate 32 random bytes
  (`crypto/rand`), encode with base64url, and require it on every route
  including `/static/*`.
  - Print the authenticated URL once: `http://<host>:<port>/?token=<token>`.
  - A valid `token` query parameter sets an `HttpOnly`, `SameSite=Strict`,
    `Path=/` cookie named `fgce_token` and redirects (`303`) to the same path
    without the query, preserving any other query parameters. The redirect
    target is always a relative same-origin path; scheme and host from the
    request are never reused. `Secure` is intentionally not set because the
    server speaks plain HTTP; setting it would break non-loopback token auth.
  - A valid cookie authorizes the request. Compare tokens with
    `crypto/subtle.ConstantTimeCompare`.
  - Missing/invalid credentials return `401` with a minimal, self-contained
    HTML page. It sets `no-store` and the §4.8 security headers.
  - The token is per process and never logged again after startup.
- Loopback binds do not require a token.
- No authentication database, cookies, or persistence on loopback.
- Reject unsafe requests (`POST`, `PUT`, `PATCH`, `DELETE`) when `Origin` is
  present and does not match the request host/scheme; also reject
  `Sec-Fetch-Site: cross-site`. A literal `Origin: null` is accepted only when
  `Sec-Fetch-Site` is `same-origin`, which is how browsers label native form
  POSTs from a document with a restrictive referrer policy. A rejection returns
  `403` with an HTML error page. This blocks drive-by form posts.
- Server-side paths are user-controlled by design: the file browser and output
  field can read/write any path the process can access. Restrict operations to
  regular files/directories, resolve to absolute paths, reject NUL bytes, and
  show resolved paths in the UI.
- Output filenames are user-editable and must pass the §4.7 rules: base names
  only, no `/`, `\`, `..`, NUL, hidden names, or reserved device names. ZIP
  entries are final base names only. Character IDs never become path segments.
  File writes are scoped to the validated destination with `os.Root`, which
  rejects names and symlinks that escape it. New files are created with `0600`
  permissions on Unix.
- HTML is rendered with `templ`; expressions are escaped by default.
  `templ.Raw` is forbidden for character XML or user data.
- Set `X-Content-Type-Options: nosniff`, `Referrer-Policy: same-origin`, and:
  `Content-Security-Policy: default-src 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; connect-src 'self'; frame-ancestors 'none'`.
  `same-origin` keeps a real `Origin`/`Referer` on same-origin native form
  POSTs while still withholding them from cross-origin requests. `no-referrer`
  makes Chrome send `Origin: null` on those POSTs and broke the loader and ZIP
  download (see D-31).
- No inline `style` attributes or `<style>` blocks. Put rules in `/static/css/`;
  set `includeIndicatorCSS: false` through the htmx config meta tag and style
  `.htmx-indicator` in `app.css`.
- Serve htmx, CSS, fonts, and the logo from embedded assets only. No CDN or
  runtime network calls.
- `http.Server` timeouts: `ReadHeaderTimeout 5s`, `ReadTimeout 15s`,
  `WriteTimeout 30s`, `IdleTimeout 60s`.
- Diagnostics use one logger built at startup by `internal/logging` and
  injected through `server.Config.Logger` and the CLI extraction hook.
  Debug/Info records go to stdout; Warn/Error records go to stderr. No record
  is written to both streams, and the default level is Info.
- The logger keeps the human-readable format
  (`12:30PM INF <message> key=value`). Color is decided independently per
  stream: only interactive terminals get ANSI escapes, and `NO_COLOR` (any
  value), `CLICOLOR=0`, or `TERM=dumb` disables them. Redirected, piped, and CI
  output is plain; usage and `--version` output stay `fmt` lines on their
  current streams.
- Log startup URL (including the one-time token when required), campaign load
  (path, character count), extraction (count, output directory, filenames), and
  errors. Never log full character XML or the token again after startup.

Phase 5 implements the non-loopback token, cookie middleware,
Origin/`Sec-Fetch-Site` checks, CSP and security headers, and the htmx config
meta. Startup prints the authenticated URL only for non-loopback binds; loopback
remains token-free.

### 4.9 Design and Accessibility

The UI shall follow [DESIGN.md](DESIGN.md), especially §3 tokens, §6 page
chrome, §7 components, §8 motion, and §9 htmx 4 rules.

- Reuse `--fgce-*` tokens and `fgce-` classes; no new palette.
- 61px black header with gold rule, logo, minimal nav, and footer disclaimer.
- Binary uses the project logo and CSS gradients only; no raster Fantasy
  Grounds art. Panel fills are gradient variants of the blue/green/brown cards.
- The browser tab icon reuses the docs-site emblem: `web/static/favicon.svg` is
  a verbatim copy of `docs-site/public/favicon.svg` served from `/static/`, and
  `Layout` declares exactly one `<link rel="icon" type="image/svg+xml">` for it.
  The header `web/static/images/logo.svg` and the artwork stay unchanged; there
  is no ICO/PNG fallback, web manifest, or `theme-color` (D-61).
- FG panels (`24px 24px 6px 6px`), Poppins uppercase headings, Lato body.
- Each list row's filename field is monospace, full-width within the row, and
  prefilled with the default. A small secondary “Browse…” button sits beside it.
- The roster toolbar is JavaScript-only (`fgce-js-only`): the labeled
  **Filter characters** field, **Sort characters** select, **Select shown**,
  **Clear**, live count, and empty-filter row. It is omitted entirely for fewer
  than two characters, because there is nothing to filter or sort. Filtering
  changes only row visibility; sorting moves the existing row nodes; selection,
  filename, and directory fields are never reset. The count is a
  `role="status" aria-live="polite"` line, debounced by 150 ms so keystrokes do
  not spam screen readers, and it reads
  `<selected> selected · <shown> shown of <total>`. The sort select is a native
  control described by screen-reader text that says sorting changes display
  order only and reloading restores document order.
- The preview metadata keeps the `<dt>`/`<dd>` grid. Labels stay short and
  uppercase; the proficiency row reads `PROF` followed by an explicit-sign
  value (`+2`, `+0`, `-1`).
- The save dialog is a native `<dialog>` styled as an FG panel over a dim
  backdrop: title “Save <name>”, directory path, parent/directory rows, filename
  field, “Use this location”, and “Cancel”. It never writes; app.js only copies
  the chosen directory/name into the row's hidden and visible inputs.
- The global output directory has the same small secondary **Browse…** action,
  also hidden without JavaScript. Its picker reuses the dialog shell and the
  shared parent/directory rows but lists directories only: title “Choose output
  directory”, current path, parent/directory rows, **Use this directory**, and
  **Cancel**. Confirming fills `#output-dir`, closes the dialog, and returns
  focus to the field; it never submits the extraction form or writes files.
  Both dialogs are labelled by their title and focus the first navigable row
  (or the confirm action) after an htmx swap.
- **Bulk rename…** is a secondary JavaScript-only button in the extraction
  actions, disabled until at least one character is selected and absent without
  JavaScript. Its dialog reuses the FG panel shell: title “Rename selected
  characters”, a scope line with the selected count, a monospace **Filename
  pattern** field focused on open, a token legend, the automatic-`.xml` note,
  an example, a `aria-live="polite"` preview of the first three expansions, a
  `role="alert"` error line, **Cancel**, and **Apply** (disabled when nothing is
  selected or the preview is invalid). It lives outside the extraction form so
  Enter cannot submit `/extract`; Escape closes it and focus returns to the
  invoking button.
- Without JavaScript, Browse buttons are hidden (or inert) and the inline
  filename fields work with the global output directory.
- Result rows show the final filename after auto-suffixing, in monospace, with
  the resolved directory.
- htmx 4 attributes only: `hx-get`, `hx-post`, `hx-target`, `hx-swap`,
  `hx-disable`, `hx-indicator`, `hx-status`. Use `:inherited` deliberately.
- Detail links use `hx-target="#detail"` and `hx-swap="innerMorph"`; extraction
  uses `hx-target="#extract-result"` and `innerMorph`.
- Put htmx attributes on the extract submit buttons, not the form, so the ZIP
  button stays a normal browser submission. The form itself keeps
  `method="post" action="/extract"` for the no-JavaScript path.
- `hx-disable` disables submit controls during a request;
  `hx-indicator="#extract-progress"` reveals “Extracting…”.
- The “Download ZIP” button uses `formaction="/download"` and is not hijacked by
  htmx, so the browser handles the attachment. Its `aria-describedby` note names
  the actual archive (`Always saves <campaign-stem>-characters.zip.`) and
  mentions the macOS Safari “Open safe files after downloading” setting.
- No `hx-push-url` in the MVP; deep links work when typed.
- Every checkbox has a label containing the character name; every icon-only
  control has `aria-label`.
- `#detail` and `#extract-result` are `aria-live="polite"`; the bundled
  `app.js` focuses `[data-autofocus]` after `htmx:after:swap`. No inline
  JavaScript.
- Focus-visible is a 2px `--fgce-gold-bright` outline. Honor
  `prefers-reduced-motion`.
- Do not encode status by color alone; combine text, icon, and border.

Phase 3 uses normal full-page navigation for the loader and browser forms and
only enhances character links: each card is one link wrapping the name, level
badge, and ID, and carries `hx-get`, `hx-target="#detail"`, and
`hx-swap="innerMorph"`, while its real `href` still supports deep links and
no-JavaScript navigation. There is no `hx-push-url`; the active list row uses
`aria-current="true"`.

Phase 4 puts the extraction form around the list and toolbar.
“Extract selected” and “Extract all” carry `hx-post="/extract"`,
`hx-target="#extract-result"`, `hx-swap="innerMorph"`, `hx-disable="this"`, and
`hx-indicator="#extract-progress"`. “Extract this character” lives in the detail
panel, uses `form="extract-form"` with `name="only"`, and relies on htmx's
associated-form submission (and the native `form` attribute without JavaScript).
The **Download XML** action is a plain `GET` link with `download`, so it triggers
a file download rather than an htmx swap. The “Download ZIP” button is a normal
submit with `formaction="/download"` so htmx never hijacks the attachment. The
result panel is `aria-live="polite"`. `app.js` adds `fgce-js` to the document root so
JavaScript-only Browse controls are hidden without scripting, and it opens the
save dialog after an htmx swap.

### 4.10 View Layer (`templ`)

- Add `github.com/a-h/templ` and pin the generator with a Go 1.24+ tool
  directive. v0.3.1118 is the current pin; after changing it, regenerate and
  commit the views:

  ```bash
  go get github.com/a-h/templ@v0.3.1118
  go get -tool github.com/a-h/templ/cmd/templ@v0.3.1118
  go tool templ generate -include-version=false
  ```

- `.templ` sources live in `internal/views/`; generated `*_templ.go` files are
  committed so `go build ./...` works from a clean checkout.
- `task generate` runs `go tool templ generate -include-version=false`;
  `task generate-check` regenerates and fails if any `internal/views/*_templ.go`
  file is modified or untracked. `task build` and `task test` depend on `generate`.
  The PR workflow runs `generate-check` before tests and `go test -race ./...`
  after the normal suite.
- Phase 2 ships `Layout(PageData)`, a server skeleton with the FG header, panel,
  and footer. Phase 3 extends the same package with `Loader(LoaderData)`,
  `Browse(BrowseData)`, `CharacterList([]CharacterItem, selectedID string)`,
  `CharacterDetail(CharacterDetailData)`, and `ErrorPanel(string)`. Phase 4 adds
  `SaveDialog(SaveDialogData)` and `ExtractResult(ExtractResultData)`; Phase 26
  adds `OutputDialog(OutputDialogData)` and the shared `dialogDirectories`
  parent/child navigation; Phase 27 adds `BulkRenameDialog(BulkRenameData)`.
  List rows
  use a small view model (`CharacterItem`) so `internal/views` never imports parser
  types; it carries selection, filename, directory, and save-dialog fields.
- Fragment handlers render components directly
  (`templ.Handler(views.CharacterDetail(...))`); error fragments use
  `templ.WithStatus(http.StatusBadRequest)`. Full pages render `Layout` around
  the active component.
- Phase 3 vendors htmx 4.0.2 (`web/static/js/htmx.min.js`) with its 0BSD license
  (`HTMX-LICENSE.txt`) and serves it from `/static/`; there is no CDN or runtime
  network dependency. All view scripts load with `defer`, and `Layout` loads a
  single custom bundle (`/static/js/app.js`) after the vendor scripts. `Layout`
  sets
  `<meta name="htmx-config" content='{"includeIndicatorCSS": false}'>` so the
  indicator styles stay in `app.css`. Refresh the vendor copy with
  `task htmx-update-patch`, `task htmx-update-minor`, or
  `task htmx-update-major`; `HTMX_VERSION` is the canonical pin.
- `Layout`'s `<head>` carries exactly one `<link rel="icon"
  type="image/svg+xml" href="/static/favicon.svg">`, first among the links, so
  browsers stop falling back to a 404 `/favicon.ico`. The icon is a
  same-origin embedded asset under the existing `/static/*` cache policy and the
  CSP's `img-src 'self' data:` allowance, so no header, route, or embed change
  is needed (D-61).
- Use `templ.URL` for dynamic `href`/`action` values and let templ escape
  attributes. Never interpolate character fields into raw HTML.
- Display filtered XML as text inside `<pre><code>{ xml }</code>`; templ escapes
  it so tags are visible and inert. Wrap the block in a native `<details>`
  disclosure that is closed by default, and style the summary with the shared
  `.fgce-disclosure` rules in `app.css`.
- Syntax color uses vendored Prism core + markup (MIT, pinned in
  `web/static/js/PRISM_VERSION`) served from `/static`. Load it with
  `data-manual`; `app.js` highlights the XML lazily each time the
  disclosure opens. The theme lives in `web/static/css/prism.css` and uses the
  FG tokens. No CDN and no `templ.Raw`.
- `.templ` files stay presentation-only. Parsing, validation, path resolution,
  filename derivation, and filesystem writes stay in Go.
- Shared primitives are declared once in `buttons.templ`, `panels.templ`,
  `fields.templ`, `dialogs.templ`, and `characters.templ`, with typed Go props
  and helpers in `components.go`:
  - `Button`/`LinkButton` replace every button and button-styled anchor. Their
    props carry the variant, type, extra class, href, and a `templ.Attributes`
    escape hatch for `hx-*`, `data-*`, and `aria-*`; `buttonClass` falls back to
    the secondary variant for a zero value, and `LinkButton` passes dynamic URLs
    through `templ.URL`.
  - `Panel`/`ArticlePanel` render the section and detail-article shells and
    share an internal `panelContents` that emits the optional `PanelTitle` and
    the children, so children reach the body. `EmptyPanel` composes Panel,
    PanelTitle, and `Helper` for the empty preview.
  - `Helper`, `Subheading`, `Label`, `SrLabel`, `Input`, `HiddenInput`, and
    `Field` replace the repeated muted paragraphs, section headings, field
    labels, text inputs, hidden inputs, and field wrappers. `Input` always
    renders `autocomplete="off"` and `spellcheck="false"` and omits empty
    `name`/`value`/`placeholder` attributes.
  - `Dialog`, `CurrentDirectory`, `DirectoryList`, `DirectoryRow`, and
    `FileList` replace the dialog shells and directory/file navigation.
    `DirectoryList` renders plain links when `Target` is empty (browse page) and
    htmx swaps with a single `data-autofocus` row when it is set (dialogs).
  - `CharacterToolbar`, `CharacterRow`, `CharacterLink`, `CharacterCheckbox`,
    `FilenameField`, `AbilityCells`, `SkillList`, `StatusList`, `StatusItem`,
    `ExtractActions`, `DownloadNote`, and `FilterEmptyRow` replace the roster
    and preview markup, preserving every `data-*`, `hx-*`, and `aria-*` hook.
  - `NavLink`/`MainNav` render the desktop and mobile copies of the four header
    links and mark the active page with `aria-current="page"`.
- Props are typed where the value is a known enum or constant (`Label`,
  `Variant`, `Type`, `Disabled`, `Href`, `ID`, `Title`, `Value`, `ValueClass`,
  `Code`, `Active`, `Autofocus`, `Class`); one-off `hx-*`, `data-*`, `aria-*`,
  `name`, `value`, `form`, `title`, and `download` attributes go through
  `templ.Attributes`. `templ.Attributes.Items()` sorts keys, so attribute order
  is deterministic (alphabetic) rather than source order; `class` never lives
  in `Attrs`.
- The primitives are a markup refactor: every class name, `data-*` hook,
  `hx-*`/`aria-*` attribute, route, and visible string is preserved, and no CSS
  or JavaScript changes. The only inline shared-literal exception is the
  single-use sort `<select>` in `CharacterToolbar`. `web/static/css/app.css`
  and `web/src/js/` stay untouched (NFR-32, A-45, D-64).
- The custom UI JavaScript is written as ES modules under `web/src/js/`:
  `app.js` (boot + htmx request/swap/click glue), `roster.js` (filter, sort,
  selection), `bulk-rename.js`, `dialogs.js`, `dom.js`, `xml.js`, and the pure
  `filter.js`/`sort.js`/`filename.js`. esbuild bundles the entry into the
  committed, minified `web/static/js/app.js` with no sourcemap and no vendor
  code; `node --test` imports the ESM sources directly. `task js-build`
  regenerates the bundle and `task js-check` fails when it is stale or missing,
  so `task build`, `task build-all`, and release CI need no Node or esbuild.
  The bundle is limited to focus/announcement glue, the save-, output-, and
  bulk-rename dialog behavior, forwarding the row's current filename to
  preview/download requests, roster filter/sort/selection wiring, and lazy Prism
  highlighting; no business logic and no framework. `app.js` only toggles
  `hidden`, moves row nodes, reads/writes checkboxes, copies the selection into
  the dialog, updates the status line, and enables/disables the rename controls.
  There are no `window.FGCE*` helper globals.

## 5. Requirements

### 5.1 Functional

| ID | Requirement | Verification |
| --- | --- | --- |
| FR-01 | `--serve` shall start the UI; without it, CLI extraction shall be unchanged. | `TestParseArgs`, `TestRun` |
| FR-02 | `--version`/`-v` shall print the version and exit 0 before reading input. | `TestRunVersion`, `TestRunVersionWinsOverUsageError`, `TestVersionReportsInjectedVersion` (e2e) |
| FR-03 | `--serve` with a filename shall load and parse it before listening; read/parse/duplicate-ID failures exit 1. | `TestServeBadFileBeforeListen`, `TestLoadCampaignDuplicateID` |
| FR-04 | `--serve` without a filename shall start empty; `GET /campaign` shall render the loader and `GET /` shall redirect there. | `TestServeEmptyLoader`, `TestCampaignPageEmpty`, `TestRouterIndexEmpty` |
| FR-05 | `POST /campaign` shall load a server-side path, reject a load without `replace=1` when a campaign is loaded with `409`, replace the campaign when `replace=1`, and keep the server alive on parse errors. | `TestLoadCampaign`, `TestLoadCampaignRoute`, `TestLoadCampaignRouteInvalidPathKeepsServerAlive`, `TestLoadCampaignReplaceSwapsCampaign`, `TestLoadCampaignReplaceFailureKeepsCurrent` |
| FR-06 | `GET /browse` shall list parent, directories, and `*.xml` files and allow selecting one. | `TestBrowse` |
| FR-07 | `GET /` with a loaded campaign shall list characters in document order with name, class summary (or `Level <total>` fallback), and ID. | `TestIndexListsCharacters`, `TestIndexListsClassSummaries` |
| FR-08 | `GET /characters/{id}` shall return the filtered standalone XML or 404. | `TestCharacterDetail` |
| FR-09 | With `HX-Request: true`, routes shall return fragments; otherwise full pages. | `TestFragmentNegotiation` |
| FR-10 | `POST /extract` shall write only the selected IDs (or all) to the resolved directories using the resolved filenames. | `TestExtractSelected`, `TestExtractAll`, `TestExtractOnly` |
| FR-11 | `POST /extract` shall reject missing/unwritable `out` or `dir_<ID>` directories before writing. | `TestExtractBadOutDir`, `TestExtractInvalidFilenameWritesNothing` |
| FR-12 | Empty selection shall return 400 and write nothing. | `TestExtractNoSelection` |
| FR-13 | Unknown IDs shall fail the request before any file is written. | `TestExtractUnknownID` |
| FR-14 | The result fragment shall show each resolved directory and final filename. | `TestExtractSelected`, `TestExtractCollisions` |
| FR-15 | `POST /download` shall return a ZIP of the selected characters, including a one-character selection, without writing files. | `TestDownloadSingleCharacterZip`, `TestDownloadZip`, `TestDownloadZipCollisions` |
| FR-16 | Default port selection shall scan 8080–9090 and exit 1 when all are busy. | `TestListenScansRange`, `TestListenAllBusy`, `TestListenExplicitBusy` |
| FR-17 | Non-loopback binds shall require a token; a valid `?token=` sets a cookie and redirects, and startup logs the authenticated URL. | `TestTokenAuth`, `TestStartupAuth` |
| FR-18 | Loopback binds shall not require a token. | `TestLoopbackNoToken` |
| FR-19 | SIGINT/SIGTERM shall stop the server within 5 seconds. | `TestServeGracefulShutdown` |
| FR-20 | `GET` requests shall never create or modify files. | `TestGetIsReadOnly` |
| FR-21 | Empty filename overrides shall fall back to `<campaign-stem>_<ID>_<Level>.xml`, using the campaign file's basename. | `TestExtractDefaultFilename`, `TestNormalizeFilename`, `TestCampaignBasenameDefaults` |
| FR-22 | Filename overrides shall be validated per §4.7 and rejected with 400 before writing. | `TestNormalizeFilename`, `TestExtractInvalidFilenameWritesNothing` |
| FR-23 | Duplicate final names in the same directory shall get `_1`, `_2`, … suffixes. | `TestAssignUniqueNames`, `TestExtractCollisions` |
| FR-24 | `GET /save-dialog` shall return a directory/filename picker fragment for one character. | `TestSaveDialog` |
| FR-25 | ZIP entries shall use the edited filenames and the same auto-suffix results. | `TestDownloadZip`, `TestDownloadZipCollisions` |
| FR-26 | `--addr` without `--serve`, unknown flags, and extra filenames shall be usage errors (exit 2); `--help` shall print usage and exit 0. | `TestParseArgs`, `TestRunUsageError`, `TestRunHelp`, `TestCLIUsageErrors` (e2e) |
| FR-27 | `GET /campaign` shall render the FG shell with the absolute campaign path and character count when a campaign is loaded; `GET /` shall render the Characters page without campaign chrome. | `TestRouterIndexEmpty`, `TestCampaignPageEmpty`, `TestRouterIndexLoaded` |
| FR-28 | Server-rendered full pages shall show the build version at the top right of the header. | `TestServerShowsVersion`, `TestLayoutShowsVersion`, `TestServeWithCampaign` (e2e) |
| FR-29 | `GET /characters/{id}/download` shall return one character's filtered XML as an attachment without writing files; the preview shall offer a plain download link. | `TestCharacterDownload`, `TestCharacterDownloadCustomFilename`, `TestCharacterDownloadInvalidFilename`, `TestCharacterDownloadUnknownID`, `TestCharacterDownloadWithoutCampaign`, `TestDetailDownloadLink`, `TestDetailDownloadLinkUsesEditedFilename` |
| FR-30 | The preview shall label the proficiency bonus `PROF` and render it with an explicit sign (`+2`, `+0`, `-1`) without changing skill totals or XML output. | `TestCharacterDetailShowsSignedProfBonus`, `TestSignedBonus`, `TestCharacterDetail` |
| FR-31 | The parser shall capture every class name and per-class level in document order; the list badge and preview shall show the `Name Level` summary joined by ` / `, skipping incomplete entries and falling back to `Level <total>` when none are usable. | `TestParseCapturesClasses`, `TestClassSummary`, `TestCharacterListShowsClassSummary`, `TestCharacterListFallsBackToLevel`, `TestCharacterDetailShowsClassSummary`, `TestCharacterDetailFallsBackToLevel`, `TestIndexListsClassSummaries` |
| FR-32 | `POST /download` shall name the archive `<campaign-stem>-characters.zip` from the loaded campaign file's extension-stripped basename (fallback `characters.zip`), set the header with `mime.FormatMediaType`, and show the same name in the toolbar note for both startup and loader paths. | `TestCampaignStem`, `TestCampaignZipFilename`, `TestAttachmentDisposition`, `TestDownloadZip`, `TestDownloadSingleCharacterZip`, `TestDownloadZipNameFromCampaignFile`, `TestDownloadZipNameMatchesLoaderAndStartup`, `TestLibraryShowsCampaignZipFilename` |
| FR-33 | Default output filenames shall use the campaign file's basename as the prefix in CLI mode, the UI list, the save dialog, extraction, ZIP entries, and single-character downloads. | `TestCampaignStem`, `TestCharacterFilename`, `TestRunUsesCampaignBasename`, `TestCampaignBasenameDefaults` |
| FR-34 | The Characters page shall provide a JavaScript-only roster toolbar with a labeled **Filter characters** search field, a live `<selected> selected · <shown> shown of <total>` count, **Select shown**, and **Clear**; filtering shall match name, ID, or class summary case-insensitively, toggle only row visibility, preserve hidden rows' checkbox/filename/directory state, and show a **Clear filter** empty row when nothing matches. The toolbar and empty-filter row shall be omitted for fewer than two characters. **Extract all** shall keep its campaign-wide meaning and explain it in its `title`. | `TestCharacterListRendersFilterToolbar`, `TestCharacterListFilterIsProgressiveEnhancement`, `TestCharacterListHidesRosterToolsForFewerThanTwoRows`, `TestCharacterSearch`, `TestLibraryExplainsExtractAll`, `character-filter.test.mjs`, `task ui-smoke` |
| FR-35 | The preview shall list every parsed `<skilllist>` entry in document order as a signed total plus name, marking proficiency 1 and 2 with a visual marker and screen-reader text (“proficient”, “expertise”); the section is omitted when there are no skills, totals use the encoder's `skillTotal` formula, and the exported XML is unchanged. | `TestParseCapturesSkills`, `TestSkillsMatchGoldenTotals`, `TestCharacterDetailShowsSkills`, `TestCharacterDetailOmitsSkillsWhenMissing`, `TestDetailSkillTotalsMatchGolden`, `TestServeWithCampaign` (e2e) |
| FR-36 | The campaign page shall offer **Load another…**, and `GET /load` shall render the loader prefilled with the current path, a replacement warning, and a hidden `replace=1`; `GET /browse` shall remain usable while loaded and its file form shall carry `replace=1`. | `TestCampaignPageShowsPathCountAndSwitchAction`, `TestLoaderReplacingWarnsAndPreselectsCurrentCampaign`, `TestLoadRouteWhenEmpty`, `TestLoadRouteWhenLoaded`, `TestBrowseWorksWhenLoaded`, `TestTokenAuth`, `TestServeLoaderThenLoad` (e2e) |
| FR-37 | The header nav shall expose **Campaign** (`/campaign`) and **Characters** (`/`) with the active page marked; the campaign path, character count, and switch action shall live on the Campaign page, while the Characters page keeps only the list, extraction controls, and preview. | `TestLayoutShowsCampaignAndCharactersNav`, `TestCampaignPageShowsPathCountAndSwitchAction`, `TestLibraryOmitsCampaignChrome`, `TestRouterIndexLoaded`, `TestServeLoaderThenLoad` (e2e) |
| FR-38 | The Characters page shall provide a JavaScript-only **Sort characters** select (document order, name A–Z/Z–A, level high→low/low→high, class A–Z) that moves the existing rows without cloning them, applies stable name/ID/document-order tie-breakers, re-applies the active filter after sorting, and preserves selection, filename, and directory state. The control shall be hidden for fewer than two rows and absent without JavaScript. | `TestCharacterListRendersSortControl`, `TestCharacterListHidesSortForSingleRow`, `TestCharacterListRendersSortKeys`, `character-sort.test.mjs`, `task ui-smoke` |
| FR-39 | The Characters page shall offer a JavaScript-only **Browse…** action beside the global output directory. `GET /output-dialog?dir=` shall return a directory-only picker fragment titled “Choose output directory” with the current path, parent/directory rows, **Use this directory**, and **Cancel**; confirming shall fill `#output-dir` with the absolute path, close the dialog, and return focus without submitting or writing. A missing, NUL, or non-directory path shall return `400` with a usable working-directory listing, and an unreadable directory shall return a generic `500`. | `TestOutputDialog`, `TestOutputDialogInvalidDir`, `TestOutputDialogUnreadableDir`, `TestLibraryShowsOutputDirectoryBrowse`, `TestOutputDialogRendersDirectoryPicker`, `task ui-smoke` |
| FR-40 | The Characters page shall offer a JavaScript-only **Bulk rename…** dialog that applies a filename pattern to the selected characters. The pattern supports `{name}`, `{id}`, `{level}`, and `{campaign}`, appends `.xml`, previews the first three expansions, and disables **Apply** when nothing is selected or a preview is invalid. `POST /filenames` shall expand and validate every selected name, preserve selection, non-selected edits, directories, output directory, and the current preview, and never write or extract. Invalid patterns, unknown IDs, and an empty selection shall return `400` and change nothing. | `TestBulkRenameDialog`, `TestBulkRenameSelected`, `TestBulkRenameNoSelection`, `TestBulkRenameInvalid`, `TestBulkRenameSanitizesName`, `TestBulkRenameWritesNothing`, `TestFilenameFromPattern`, `character-filename.test.mjs`, `task ui-smoke` |
| FR-41 | `Layout` shall declare exactly one `<link rel="icon" type="image/svg+xml" href="/static/favicon.svg"/>` and the embedded `/static/*` tree shall serve `favicon.svg` — a verbatim copy of `docs-site/public/favicon.svg` — with an SVG content type and the standard asset cache policy. The header logo, CSP, routes, and golden XML shall be unchanged; there is no ICO/PNG fallback, web manifest, or `theme-color`. | `TestLayoutDeclaresFavicon`, `TestStaticServesFavicon`, `TestNoExternalAssets` |
| FR-42 | The loader, CLI, and `--serve` startup shall reject files that are not Fantasy Grounds campaign databases. The document element must be `<root>` (namespace ignored, case-sensitive), a `<charsheet>`/`<charsheets>` section must exist, and at least one character must parse. Wrong or missing document elements, empty files, and section-less exports return `ErrNotCampaign`; a section with no entries returns `ErrEmptyCampaign`; malformed XML keeps its decoder error. | `TestLoadCampaignRejectsNonCampaign`, `TestLoadCampaignRejectsCharacterExport`, `TestLoadCampaignRejectsEmptyCampaign`, `TestLoadCampaignMalformedIsNotNotCampaign`, `TestLoadCampaignRouteRejectsNonCampaign`, `TestLoadCampaignRouteRejectsEmptyCampaign`, `TestRunRejectsInvalidCampaign`, `TestCLIRejectsNonCampaignFile`, `TestServeRejectsNonCampaignBeforeListen` |

### 5.2 Non-Functional

| ID | Requirement | Verification |
| --- | --- | --- |
| NFR-01 | The runtime artifact shall remain a single binary with no external runtime services. `templ` and `golang.org/x/term` plus their transitive modules are the only accepted new Go dependencies. | `go list -deps` review |
| NFR-02 | htmx, CSS, fonts, and the logo shall be embedded with `go:embed`; no runtime network access. | `TestNoExternalAssets` |
| NFR-03 | htmx shall be pinned to a specific 4.x version with its license in `web/static/js/`. | `TestNoExternalAssets` + repo review |
| NFR-04 | Dynamic pages shall set the security headers and CSP in §4.8. | `TestSecurityHeaders` |
| NFR-05 | Cross-origin `POST` requests shall be rejected while same-origin native form posts (including `Origin: null` + `Sec-Fetch-Site: same-origin`) succeed. | `TestCSRFOrigin`, `TestSameOriginRequest`, `TestNativeFormPostOriginNull` |
| NFR-06 | List rendering shall not re-serialize character XML. | Code review |
| NFR-07 | The UI shall pass the accessibility checks in §4.9. | Manual checklist |
| NFR-08 | The UI shall match DESIGN.md at 360, 768, 1024, and 1440px. | Manual checklist |
| NFR-09 | `task generate-check`, `task test`, `go test -race ./...`, `task test-e2e`, `task build`, `task docs-build`, `task test-scripts`, and `task gosec` shall pass. | CI |
| NFR-10 | Committed `*_templ.go` files shall match their sources; CI fails on drift. | `task generate-check` |
| NFR-11 | The templ generator shall be pinned with a `tool` directive. | `go.mod` review |
| NFR-12 | View rendering shall rely on templ's escaping; `templ.Raw` is forbidden for character XML and user values. | Code review + test |
| NFR-13 | HTML shall be `no-store`; `/static/*` shall be `public, max-age=86400` (`no-cache` in dev). | `TestRouterStaticCache`, `TestRouterIndexEmpty` |
| NFR-14 | Tokens shall be generated with `crypto/rand` and compared in constant time. | `TestGenerateToken`, `TestTokensEqual` |
| NFR-15 | Server file access shall resolve absolute paths, reject NUL bytes, and require regular files/directories. | `TestPathValidation` |
| NFR-16 | Campaign state reads shall be safe under concurrent requests. | `go test -race` |
| NFR-17 | Filename resolution and auto-suffixing shall be deterministic in document order and case-insensitive per directory. | `TestAssignUniqueNames`, `TestExtractCollisions` |
| NFR-18 | Without JavaScript, users shall still edit filenames and extract to the global output directory. | `TestExtractFullPagePreservesForm` + manual |
| NFR-19 | The entry point shall live in `cmd/fg-char-extract` with no Go files at the module root; domain, extraction, auth, server, views, and CLI code shall live under `internal/` with no import cycles and no `pkg/`; fixtures shall live in `testdata/`. | `TestLayout` (`task test-e2e`), `go build ./...` |
| NFR-20 | Release builds shall inject and report the build version: `-X main.version=<tag>` shall change both `--version` output and the UI header, and the reported value shall be the short release version (`fg-char-extract-v0.3.0` displays as `v0.3.0`). | `TestNormalizeVersion`, `TestRunVersionStripsReleaseTag`, `TestVersionReportsInjectedVersion`, `TestServeWithCampaign` (e2e), release workflow check |
| NFR-21 | Diagnostics shall use one injected `logging.Logger`: Debug/Info records go to stdout, Warn/Error records go to stderr, no record is duplicated, level filtering applies, and color is enabled per stream only on interactive terminals unless `NO_COLOR`, `CLICOLOR=0`, or `TERM=dumb` disables it. Usage and `--version` output stays plain. | `TestLevelRouting`, `TestNoDuplicateRecords`, `TestLevelFiltering`, `TestColorIsIndependentPerStream`, `TestNonTerminalOutputIsPlain`, `TestColorAllowed`, `TestRun`, `TestRunExtractFailureExitsOne`, `TestServerDiagnosticsRouteByLevel` |
| NFR-22 | The security scan shall report zero gosec findings. Intentional user-path reads, the HTTP-only cookie, and same-origin redirects may be suppressed only with the rule ID and an inline justification; output writes and filename parsing shall not need suppressions. | `task gosec` |
| NFR-23 | The Quickstart shall embed four 1440×900 viewport screenshots of the local UI captured from `testdata/db.xml` (Characters, save dialog, Campaign, loader); the home FAQ shall reuse the library capture and Usage Examples shall reuse the campaign, save-dialog, and loader captures. The committed PNGs shall live under `docs-site/public/images/screenshots/`, contain no personal paths or header version, and stay under 300 KB each. `task docs-screenshots` shall regenerate them with Playwright or skip cleanly. | `task docs-screenshots`, `task test-scripts`, `task docs-build` |
| NFR-24 | The docs site shall version its pages with `starlight-versions` 0.10.2: the docs from `main` at `/` labelled **Latest** and archived snapshots under `/<slug>/`, a version dropdown in the custom header at 360–1440px styled like the nav dropdowns (the only version signal; no “Latest release” chip), and search scoped per version. Archived pages and `src/content/versions/*.json` are committed and frozen; a build shall not create or rewrite them, and archived pages shall not copy shared images. | `node --test docs-site/src/lib/version-url.test.ts`, `scripts/check-docs-versions.test.mjs`, `task docs-build` (`--build` guard + dist checks) |
| NFR-25 | Release artifacts shall be built with `-trimpath -buildvcs=false` and stripped with `-s -w`; local `task build` keeps DWARF so debuggers resolve symbols. The stripped release binary shall stay under 8 MiB, so a new dependency that drags in reflection or JSON machinery fails the suite instead of silently doubling the download. | `TestReleaseBinaryFitsBudget` (`task test-e2e`), `task build-all` |
| NFR-26 | Roster filtering shall be progressive enhancement: the toolbar, live count, and empty-filter row are `fgce-js-only`, no-JavaScript pages show no filter controls or stale counts, count changes are announced through a polite live region debounced by 150 ms, filter state is never persisted, and the toolbar shall be omitted for fewer than two characters. | `TestCharacterListFilterIsProgressiveEnhancement`, `TestCharacterListHidesRosterToolsForFewerThanTwoRows`, `task ui-smoke` |
| NFR-27 | Roster sorting shall be progressive enhancement: the sort select is `fgce-js-only`, its screen-reader description explains that display order is temporary, moving rows shall not clone or re-render them, hidden filtered rows keep their state, and sort state is never persisted or reflected in the URL. | `TestCharacterListRendersSortControl`, `character-sort.test.mjs`, `task ui-smoke` |
| NFR-28 | Bulk rename shall be progressive enhancement: the button and dialog are `fgce-js-only`, the pattern lives outside `#extract-form` so Enter never submits extraction, the preview is a polite live region, errors use `role="alert"`, Apply is disabled for an empty selection or invalid preview, and the dialog never persists the last pattern. The no-JavaScript path keeps per-row filename fields. | `TestBulkRenameDialog`, `TestLibraryShowsBulkRename`, `character-filename.test.mjs`, `task ui-smoke` |
| NFR-29 | The custom UI JavaScript shall ship as one committed, minified bundle at `/static/js/app.js`, built from ESM sources under `web/src/js/` by a pinned esbuild devDependency. `task js-check` and the Node suite shall fail when the bundle is stale or missing. Vendored htmx/Prism stay separate and unmodified, no sourcemap is served, there are no helper globals, and `task build`/`task build-all` shall not require Node or esbuild. | `TestLayoutAddsHTMXConfigWithoutInlineStyles`, `TestNoExternalAssets`, `build-js.test.mjs`, `task js-check`, `task test-scripts` |
| NFR-30 | `testdata/` shall keep a committed regression fixture from a modern Fantasy Grounds database (`release="11\|CoreRPG:8"`) with two top-level characters, its two LF goldens generated by the current encoder, and the supplied raw FG blocks under `testdata/reference/` (documented as reference data, never goldens). The unit test shall parse both characters in document order, assert IDs, display names, and levels, and compare `Encode` bytes with the goldens; the e2e test shall prove the compiled binary writes exactly the two default campaign-stem files with those bytes. `testdata/db.xml` and its golden stay byte-identical. | `TestTwoCharacterCampaignMatchesGoldens`, `TestCLIExtractTwoCharacters` |
| NFR-31 | The two-character fixture shall be checked against the supplied Fantasy Grounds exports under `testdata/reference/`, not only against its own goldens. The parity test shall normalize both sides (whitespace-only text and indentation ignored, `public`/`holder*` filtered elements and encoder-injected `skilllist` totals dropped, CR/CRLF collapsed to LF, wrapper metadata ignored) and require every reference node, attribute, and text value to appear in the extraction in document order. Extraction-only nodes shall be limited to an explicit allowlist keyed by normalized path with a reason per entry, and every allowlisted path must still exist, so the fixture cannot silently drop content or the allowlist rot into a blanket exemption. Goldens, output format, and `db.xml` stay byte-identical. | `TestTwoCharacterReferenceParity`, `TestReferenceParityDetectsDifferences`, `TestReferenceParityRejectsStaleAllowlist` |
| NFR-32 | Every repeated view primitive (button, link button, panel, helper paragraph, field, hidden input, dialog shell, directory row, status row, character row, nav link) shall be declared once in the shared `internal/views` components and adopted at every call site, with typed props plus a `templ.Attributes` escape hatch and no CSS, JavaScript, class, hook, route, or copy change. The generated `*_templ.go` files shall stay regenerable by `task generate`. | `TestButtonVariants`, `TestLinkButtonKeepsAttrsAndSanitizesHref`, `TestPanelRendersClassesTitleAndChildren`, `TestInputRendersDefaultsAndOmitsEmptyAttributes`, `TestStatusItemRendersCodeAndValueClass`, `TestAbilityCells`, `TestSkillList`, `TestDirectoryListRendersPlainLinksWithoutTarget`, `TestDirectoryListRendersHTMXLinksAndSingleAutofocus`, `TestCharacterRowPreservesRosterHooks`, `TestLayoutMarksActiveNavInBothCopies`, `task generate-check` |
| NFR-33 | Campaign identity shall be validated before any write or install: `LoadCampaign` applies its structural rules before returning, so the CLI writes nothing for a non-campaign or empty campaign (or duplicate IDs), the server never installs or replaces a campaign on rejection, and `--serve` fails before binding a listener. | `TestLoadCampaignRejectsNonCampaign`, `TestLoadCampaignRejectsEmptyCampaign`, `TestLoadCampaignDuplicateID`, `TestRunRejectsInvalidCampaign`, `TestRunRejectsDuplicateIDs`, `TestServeBadFileBeforeListen`, `TestServeRejectsNonCampaignBeforeListen` |

## 6. Acceptance Scenarios

**A-1 CLI regression**
Given a valid `db.xml`,
when I run `fg-char-extract testdata/db.xml`,
then `db_id-00001_4.xml` matches the golden file byte for byte.

**A-2 Serve with a file**
Given `testdata/db.xml`,
when I run `fg-char-extract --serve testdata/db.xml`,
then the process logs a URL, `GET /` returns 200, and the page lists `id-00001`
with its name and `Barbarian 4` class summary.

**A-3 Serve without a file**
Given no positional file,
when I run `fg-char-extract --serve`,
then the server starts, `GET /campaign` shows the loader with a path field and a
Browse action, and `GET /` redirects to `/campaign`.

**A-4 Browse and load**
Given the empty server,
when I browse to `testdata/`, select `db.xml`, and submit,
then I am redirected to the Characters page and the character list appears.

**A-5 Preview without losing selection**
Given the Characters page,
when I tick two characters and click a third character’s name,
then the preview swaps to that character and both checkboxes stay ticked.

**A-6 Extract selected to a directory**
Given two ticked characters, edited filenames, and an existing `out` directory,
when I press “Extract selected”,
then two files exist in `out` under the edited names and their bytes equal CLI
output.

**A-7 Invalid output directory**
Given an `out` path that does not exist,
when I press “Extract selected”,
then the result shows an error and no file is written.

**A-8 No selection**
Given no ticked characters,
when I press “Extract selected”,
then the result shows “Select at least one character” and writes nothing.

**A-9 Selection download (ZIP)**
Given two ticked characters with edited filenames,
when I press “Download ZIP”,
then the browser downloads `db-characters.zip` (the campaign file's stem)
containing both edited entries and no files are written.

**A-29 Single-selection download**
Given exactly one ticked character with an edited filename,
when I press “Download ZIP”,
then the browser downloads `db-characters.zip` containing that one `.xml` entry
with bytes equal to the CLI output, and no files are written to disk. The button
note names the same archive and documents that macOS Safari may auto-extract it.

**A-32 Campaign-named ZIP**
Given a campaign loaded from `campaigns/Curse of Strahd.xml`, at startup or
through the loader,
when I press “Download ZIP”,
then the `Content-Disposition` filename parses to
`Curse of Strahd-characters.zip` with `mime.ParseMediaType`, the toolbar note
shows the same name, and a path whose stripped basename is empty falls back to
`characters.zip`.

**A-30 Signed proficiency label**
Given a previewed character with proficiency bonus 2, -1, or 0,
when I open its preview,
then the metadata row reads `PROF +2`, `PROF -1`, or `PROF +0` respectively, the
long “Proficiency bonus” label no longer appears, and skill totals and the
extracted XML are unchanged.

**A-31 Class summary**
Given a character with classes `Barbarian 4` and `Wizard 3`, and another with no
`<classes>` block at total level 2,
when I view the Characters page and each preview,
then the first row and preview read `Class` / `Barbarian 4 / Wizard 3`, while the
second row and preview fall back to `Level 2`; long badges stay on one line and
expose their full text.

**A-10 Deep link**
Given a loaded campaign,
when I open `/characters/id-00001` directly,
then the full shell renders with that character’s preview visible.

**A-11 No JavaScript**
Given JavaScript is disabled,
when I load a campaign and submit an extraction,
then both work through normal form navigation.

**A-12 Bad startup file**
Given a missing or malformed file,
when I run `fg-char-extract --serve bad.xml`,
then the process exits 1 and leaves no listener.

**A-13 Bad UI load**
Given an empty server,
when I submit a malformed path,
then the loader shows an error and the server stays available.

**A-14 Token auth**
Given a non-loopback bind,
when I open the logged URL with `?token=...`,
then I receive an HttpOnly SameSite=Strict cookie and a clean (`303`) redirect;
without a token or with a tampered cookie I get `401`, including for `/static/*`.
Loopback binds work without a token.

**A-26 Cross-origin POST**
Given a loaded server,
when a browser submits a form from another origin or with
`Sec-Fetch-Site: cross-site` or a bare `Origin: null`,
then the request returns `403` and changes no state.
Native form POSTs that Chrome sends as `Origin: null` with
`Sec-Fetch-Site: same-origin` succeed (loader, extract, and ZIP download).

**A-28 Single-character download**
Given a previewed character with an edited filename,
when I press “Download XML”,
then the browser downloads that `.xml` name with bytes equal to the CLI output,
nothing is written to disk, an unknown ID returns `404`, and an invalid name
returns `400` without an attachment.

**A-27 Security headers**
Given any response,
then it carries the §4.8 CSP, `X-Content-Type-Options: nosniff`, and
`Referrer-Policy: same-origin`; HTML has no inline styles and the layout includes
the htmx config meta with `includeIndicatorCSS: false`.

**A-33 Diagnostics streams and color**
Given a CLI extraction or a served campaign,
when diagnostics are emitted,
then Debug/Info lines appear on stdout and Warn/Error lines on stderr, no line
is duplicated, redirected output has no ANSI escapes, and `NO_COLOR`,
`CLICOLOR=0`, or `TERM=dumb` disables color while `--version` and usage output
stay plain.

**A-34 Roster filter and bulk selection**
Given a loaded roster of 42 characters,
when I type `wizard` in **Filter characters**,
then only rows whose name, ID, or class summary contains it stay visible, the
status reads `0 selected · 12 shown of 42`, a ticked character that the filter
hides stays ticked and is still submitted by **Extract selected** or **Download
ZIP**, **Select shown** ticks the visible rows, **Clear** unticks every row,
and **Clear filter** restores the full list. With JavaScript disabled the
toolbar, live count, and empty-filter row are absent. A campaign with zero or
one character renders no roster toolbar at all.

**A-39 Roster sorting**
Given a loaded roster with characters in document order and one ticked
character,
when I choose **Name A–Z** in **Sort characters**,
then the rows move into name order without cloning, the ticked row stays ticked,
any active filter still hides the same non-matching rows, and **Document order**
restores the original sequence. The select is hidden for a one-character
roster, absent without JavaScript, and reloading the page restores document
order.

**A-40 Global output-directory picker**
Given the Characters page with the output directory set to an existing folder,
when I press **Browse…** beside the output field,
then a “Choose output directory” dialog opens at that folder with parent and
directory rows and no file rows; confirming **Use this directory** fills the
output field with the absolute path, closes the dialog, returns focus to the
field, and neither submits the extraction form nor writes files. An invalid,
NUL, or non-directory path shows the error inside the dialog with a usable
directory listing. Without JavaScript the Browse action is absent and the text
field works unchanged.

**A-41 Bulk filename pattern**
Given a loaded roster with Alice (`id-a`) and Bob (`id-b`) and only Alice ticked,
when I open **Bulk rename…**, type `{name}_{id}`, see `Alice_id-a.xml` in the
preview, and press **Apply**,
then Alice's filename field reads `Alice_id-a.xml`, Bob's edited filename,
directories, the output directory, the tick, and the open preview are unchanged,
no file is written or extracted, and the total still reads `1 character`.
An invalid pattern (unknown token, slash, `.xml`, blank, reserved name, or over
255 bytes) disables Apply, and posting it anyway returns `400` naming the row
without changing any field. Without JavaScript the button is absent.

**A-42 Branded tab icon**
Given the local UI running,
when I open `/` in a browser,
then the page `<head>` declares exactly one `<link rel="icon"
type="image/svg+xml">` pointing at `/static/favicon.svg`, that request returns
`200` with an SVG content type and the embedded d20 emblem, the tab shows the
branded icon instead of a blank/404 fallback, and the header logo and page
content are unchanged. The link uses no external host.

**A-43 Two-character modern campaign**
Given `testdata/db-2-chars.xml` from a `release="11|CoreRPG:8"` database with
Fistson (`id-00001`, level 4) and Healman (`id-00002`, level 4),
when I run `fg-char-extract testdata/db-2-chars.xml` in an empty directory,
then it exits 0, logs one `Character extracted successfully` record per
character naming `db-2-chars_id-00001_4.xml` and `db-2-chars_id-00002_4.xml`,
writes exactly those two files, each byte-identical to
`testdata/expected_character_fistson_4.xml` and
`testdata/expected_character_healman_4.xml`, and prints nothing to stderr.
Parsing the same fixture in process yields both characters in document order
with those IDs, names, and levels, and `testdata/db.xml`'s golden is unchanged.

**A-44 Reference-export parity**
Given the raw FG exports `testdata/reference/db-2-chars-fistson-raw.xml` and
`db-2-chars-healman-raw.xml`,
when I extract the matching `testdata/db-2-chars.xml` characters,
then every node, attribute, and text value of each export appears in the
extraction in document order after normalizing whitespace, line endings, the
filtered `public` tags, and the injected skill totals; the only extraction-only
nodes are those in the committed allowlist (the top-level `locked` flag and
Healman's second Shillelagh damage entry with its stored modifiers), each with a
reason, and an allowlisted path that disappears fails the suite. Dropping or
mutating any reference node fails the test.

**A-45 Shared view primitives**
Given any page rendered from a loaded campaign,
when the shared button, panel, helper, field, dialog, directory-row, status-row,
character-row, and nav-link components render,
then the markup keeps the pre-refactor classes, `data-*`/`hx-*`/`aria-*`
attributes, routes, and visible text, the JavaScript-only controls stay hidden
without JavaScript, and only attribute order and inter-element whitespace inside
flex/grid containers may differ.

**A-46 Reject a non-campaign file**
Given a loaded campaign or no campaign,
when I load an HTML file, a single-character Fantasy Grounds export, or an empty
campaign,
then `POST /campaign` returns `400` with “That file is not a Fantasy Grounds
campaign database…” or “That campaign database has no characters to extract…”,
the loader keeps the submitted path, the current campaign stays loaded (or none
is installed), and `fg-char-extract <file>` exits `1` with the reason on stderr
without writing files. `--serve <file>` fails before binding a listener.

**A-15 Port fallback**
Given 8080 is occupied,
when I start with the default address,
then the server binds 8081 and logs that URL.

**A-16 Cache policy**
Given a release build,
when I request `/static/css/app.css`,
then the response is `public, max-age=86400`;
when I request `/` or `/characters/id-00001`,
then the response is `no-store`.

**A-17 Generated views are current**
Given a clean checkout,
when CI runs `task generate-check`,
then no `*_templ.go` file is modified or missing.

**A-18 Escaped preview**
Given a character whose XML contains `&`, `<`, or `>`,
when I open its preview,
then the page shows literal XML text and creates no extra elements.

**A-19 Default filename**
Given a selected character whose filename field is left empty,
when I extract,
then the file is written as `<campaign-stem>_<ID>_<Level>.xml`; for a campaign
loaded from `testdata/db.xml` that is `db_<ID>_<Level>.xml`.

**A-20 Collision auto-suffix**
Given two selected characters with the same edited filename and directory,
when I extract,
then the files are written as `name.xml` and `name_1.xml`.

**A-21 Invalid filename**
Given a filename override containing `../`, a path separator, or a non-XML
extension,
when I extract,
then the result shows a validation error and writes nothing.

**A-22 Save dialog**
Given a character row,
when I open “Browse…”, navigate to a directory, edit the filename, and confirm,
then the row’s filename field and hidden directory field are updated without
submitting the form.

**A-23 ZIP collision names**
Given two selected characters with the same edited filename,
when I download the ZIP,
then the entries are `name.xml` and `name_1.xml`.

**A-24 Usage errors**
Given `--addr` without `--serve`,
when I run the binary,
then it prints usage to stderr and exits 2; `--help` prints usage and exits 0.

**A-25 Server skeleton**
Given `testdata/db.xml`,
when I run `fg-char-extract --serve testdata/db.xml`,
then the startup log shows the URL and absolute path, `GET /` renders the shell
with the character count, and SIGINT shuts down within 5 seconds.

**A-34 Docs versions**
Given the built docs site,
when I open `/fg-char-extract/` and choose v0.2 in the header selector,
then `/fg-char-extract/0.2/` renders the historical page with an “older version”
notice linking back to Canary, the footer and remaining header links stay under
`/0.2/`, the archived page carries only HTML (no image copies), and search and
navigation are scoped to the selected version.

**A-35 Docs build guard**
Given a clean checkout,
when I run `task docs-build`,
then the build passes the links validator, leaves
`src/content/docs`, `src/content/versions`, and `public/` unchanged, and the
rendered Latest and archived pages contain the version switcher, the archive
notice, and per-version search metadata.

**A-36 Preview skill totals**
Given a character with five `<skilllist>` entries,
when I open its preview,
then a **Skills** section after **Abilities** lists each entry in document order
as a signed total plus name (for the fixture: `+2 Perception`, `+5 Athletics`,
`+2 Intimidation`, `+2 Nature`, `+2 Survival`), proficiency 1 and 2 carry a
marker plus “proficient”/“expertise” screen-reader text, every rendered total
equals the matching `<total>` in `testdata/expected_character_id-00001_4.xml`,
a sheet with no skills omits the section, and the golden XML stays byte-identical.

**A-37 Switch campaigns**
Given a server with a loaded campaign,
when I press **Load another…**, see the current path prefilled with the
replacement warning, and submit a different `db.xml`,
then the campaign is replaced, the Characters page shows the new roster with the
selection reset, and a failed replacement re-renders the switch loader with the
error, the prefilled path, and `replace=1` while the current campaign stays
loaded. `GET /browse` works while loaded, its **Use this file** form carries
`replace=1`, and `POST /campaign` without that flag still returns `409`.
Non-loopback auth gates `/load`, `/browse`, and `POST /campaign` like every
other route.

**A-38 Campaign and Characters pages**
Given a loaded campaign,
when I use the header nav,
then **Campaign** opens `/campaign` with the absolute path, character count, and
**Load another…**, while **Characters** opens `/` with only the roster,
extraction controls, and preview — no campaign path or switch action. The active
nav link carries `aria-current="page"`, and with no campaign loaded `/`
redirects to `/campaign`.

## 7. Test Plan

| Layer | Tests |
| --- | --- |
| CLI | `TestParseArgs` table (defaults, `-s`/`--serve`, `--addr`, version precedence, help, usage errors); `TestRun` (golden CLI regression); `TestRunUsesCampaignBasename`; `TestRunVersion`; `TestRunVersionWinsOverUsageError`; `TestRunUsageError`; `TestRunHelp`; `TestRunServe` (config handed to the server, dev cache policy); `TestRunExtractUsesDefaultFilename` |
| Parser | Name capture (plain and entity-split), missing name fallback, skill capture with computed totals (`TestParseCapturesSkills`), existing golden fixture; `TestTwoCharacterCampaignMatchesGoldens` parses `db-2-chars.xml` in document order and asserts both IDs, display names, and levels (NFR-30); `TestTwoCharacterReferenceParity` proves 0 missing/0 changed nodes against the raw FG exports and fails on an unexplained extra or a stale allowlist (NFR-31, A-44) |
| Encoder | `Encode` bytes equal `testdata/expected_character_id-00001_4.xml`; the two `db-2-chars.xml` characters equal `expected_character_fistson_4.xml` and `expected_character_healman_4.xml` in document order, LF only (`TestTwoCharacterCampaignMatchesGoldens`); `WriteFile` and `WriteToWorkingDir` write the same bytes; ZIP entry bytes match; `TestSkillsMatchGoldenTotals` proves parsed totals equal the encoder's `<total>` values |
| Filenames | `TestCampaignStem` (extension stripping, spaces, multiple dots, empty stem); `TestCharacterFilename` (campaign prefix, level trimming/default); `TestNormalizeFilename` (defaults, extension normalization, invalid names, reserved names, 255-byte limit); `TestAssignUniqueNames` (case-insensitive collisions, `_1` suffixes, per-directory namespaces) |
| Views | Render `Layout`, `Loader`, `Campaign`, `Browse`, `CharacterDetail`, `CharacterList`, `ExtractResult`, `Library`, `SaveDialog`, and `OutputDialog` to a buffer; assert escaped XML/user data, active row, extraction fields, the signed `PROF` row (`TestSignedBonus`, `TestCharacterDetailShowsSignedProfBonus`), the Skills section with totals and proficiency markers (`TestCharacterDetailShowsSkills`, `TestCharacterDetailOmitsSkillsWhenMissing`), the switch loader (`TestLoaderShowsEmptyState`, `TestLoaderReplacingWarnsAndPreselectsCurrentCampaign`), the Campaign/Characters split and nav (`TestCampaignPageShowsPathCountAndSwitchAction`, `TestLibraryOmitsCampaignChrome`, `TestLayoutShowsCampaignAndCharactersNav`), the roster filter toolbar, search haystack, and no-JS hooks (`TestCharacterListRendersFilterToolbar`, `TestCharacterListFilterIsProgressiveEnhancement`, `TestCharacterListHidesRosterToolsForFewerThanTwoRows`, `TestCharacterSearch`, `TestLibraryExplainsExtractAll`), the roster sort control and sort keys (`TestCharacterListRendersSortControl`, `TestCharacterListHidesSortForSingleRow`, `TestCharacterListRendersSortKeys`), the output-directory picker rows and error state (`TestOutputDialogRendersDirectoryPicker`, `TestOutputDialogErrorKeepsNavigationUsable`), the bulk-rename dialog, token help, and toolbar button (`TestBulkRenameDialog`, `TestBulkRenameDialogEscapesPattern`, `TestBulkRenameDialogUsesPostedPattern`, `TestLibraryShowsBulkRename`), the Download XML `href`/`download`/`aria-label`, the campaign-named Download ZIP note (`TestLibraryShowsCampaignZipFilename`), htmx targets, the single custom script tag, the htmx config meta, the header version, the single SVG favicon link (`TestLayoutDeclaresFavicon`), and no inline styles; the shared primitives are covered directly by `TestButtonVariants`, `TestButtonRendersTypeDisabledAndAttrs`, `TestLinkButtonKeepsAttrsAndSanitizesHref`, `TestPanelRendersClassesTitleAndChildren`, `TestArticlePanelRendersArticleAndChildren`, `TestInputRendersDefaultsAndOmitsEmptyAttributes`, `TestLabelAndSrLabel`, `TestStatusItemRendersCodeAndValueClass`, `TestAbilityCells`, `TestSkillList`, `TestDirectoryListRendersPlainLinksWithoutTarget`, `TestDirectoryListRendersHTMXLinksAndSingleAutofocus`, `TestDialogRendersShellAndChildren`, `TestCharacterRowPreservesRosterHooks`, `TestNavLinkMarksActivePage`, and `TestLayoutMarksActiveNavInBothCopies` (NFR-32, A-45) |
| Loader | `TestServeEmptyLoader`, `TestCampaignPageEmpty`, `TestRouterIndexEmpty`, `TestRouterIndexLoaded`, `TestLoadRouteWhenEmpty`, `TestLoadRouteWhenLoaded`, `TestLoadCampaignRoute`, `TestLoadCampaignReplaceSwapsCampaign`, `TestLoadCampaignReplaceFailureKeepsCurrent`, `TestLoadCampaignRouteInvalidPathKeepsServerAlive`, `TestBrowse`, `TestBrowseWorksWhenLoaded`, `TestBrowseInvalidPath` |
| Handlers | `TestRouterIndexEmpty`, `TestRouterIndexLoaded`, `TestIndexListsCharacters`, `TestCharacterDetail`, `TestDetailSkillTotalsMatchGolden` (rendered totals equal the golden `<total>` values), `TestFragmentNegotiation`, static cache/missing, 404, 405 |
| Extraction | `TestExtractSelected`, `TestExtractDefaultFilename`, `TestCampaignBasenameDefaults`, `TestExtractPerCharacterDirs`, `TestExtractAll`, `TestExtractOnly`, `TestExtractNoSelection`, `TestExtractUnknownID`, `TestExtractBadOutDir`, `TestExtractInvalidFilenameWritesNothing`, `TestExtractCollisions`, `TestExtractFullPagePreservesForm`, `TestExtractWithoutCampaign` (`t.TempDir()` + `t.Chdir()`) |
| Download | `TestDownloadSingleCharacterZip` (one selection: ZIP headers, edited/default entry name, CLI bytes, no disk writes), `TestDownloadZip`, `TestDownloadZipNameFromCampaignFile` (naming table for plain, spaced, quoted, non-ASCII, extensionless, and empty-stem paths), `TestDownloadZipNameMatchesLoaderAndStartup`, `TestDownloadZipCollisions`, `TestDownloadZipEntryNamesAreSafe`, `TestCampaignZipFilename`, `TestAttachmentDisposition`, `TestDownloadInvalidFilename` (ZIP bytes, edited names, suffixes, plain entry names, RFC 2231-safe headers); `TestCharacterDownload`, `TestCharacterDownloadCustomFilename`, `TestCharacterDownloadInvalidFilename`, `TestCharacterDownloadUnknownID`, `TestCharacterDownloadWithoutCampaign`, `TestDetailDownloadLink`, `TestDetailDownloadLinkUsesEditedFilename` (single XML bytes, headers, filename validation, 404, plain GET link) |
| Save dialog | `TestSaveDialog`, `TestSaveDialogInvalidDir`, `TestSaveDialogUnknownID`, plus `TestLibraryExtractionForm` and `TestDetailExtractButton` for markup |
| Output dialog | `TestOutputDialog` (valid directory, parent/directory rows, no file rows, escaped paths, read-only), `TestOutputDialogInvalidDir` (missing, NUL, non-directory), `TestOutputDialogUnreadableDir` (generic 500), `TestLibraryShowsOutputDirectoryBrowse` (button, htmx attributes, JavaScript-only hook, empty dialog shell) |
| Bulk rename | `TestBulkRenameSelected` (new names, non-selected edits, selection, directories, output directory, preview), `TestBulkRenameNoSelection`, `TestBulkRenameInvalid` (unknown token, slash, backslash, `.xml`, blank, reserved, 255-byte overflow), `TestBulkRenameSanitizesName` (slash/backslash replacement, name fallback, campaign stem), `TestBulkRenameUnknownID`, `TestBulkRenameWritesNothing`; `TestFilenameFromPattern` covers the pure expansion, and `character-filename.test.mjs` mirrors it in JavaScript |
| Paths | Campaign path resolved to absolute; duplicate IDs rejected; `TestPathValidation` covers NUL paths for browse, save dialog, output dialog, and campaign loading |
| Auth | `TestGenerateToken`, `TestTokensEqual`, `TestAuthenticatedURL`, `TestStartupAuth`, `TestTokenAuth` (query token, cookie round-trip, static assets, `/load`, `/browse`, `/output-dialog`, and `POST /campaign` gating, 401, tampered cookie), `TestLoopbackNoToken` |
| Ports | `TestListenExplicit`, `TestListenScansRange` (injected range), `TestListenAllBusy`, `TestListenExplicitBusy` |
| Security | `TestCSRFOrigin`, `TestSameOriginRequest`, `TestNativeFormPostOriginNull`, `TestSecurityHeaders`, `TestNoInlineStyles`, `TestStaticServesFavicon` (SVG content type, cache policy, embedded emblem bytes), cache headers |
| Generated | `task generate-check` fails on stale/missing `*_templ.go`; CI runs it before tests |
| Server | `TestHTTPServerTimeouts`, `TestLoadCampaign`, `TestServeBadFileBeforeListen`, `TestServeGracefulShutdown`, `TestServerShowsVersion`, `-race` |
| Layout | `TestLayout`: entry point in `cmd/fg-char-extract`, no Go files at the module root, every library package under `internal/`, no `pkg/`, fixtures in `testdata/` |
| End to end (`//go:build e2e`) | `TestVersionReportsInjectedVersion` (release-style `-X main.version` build), `TestCLIExtract` (golden bytes from the compiled binary, explicit path and default `db.xml`), `TestCLIExtractTwoCharacters` (two-character modern fixture: exactly the two campaign-stem files, golden bytes, both success logs, empty stderr), `TestCLIUsageErrors`, `TestServeWithCampaign` (page, header version, startup log, SIGINT shutdown), `TestServeLoaderThenLoad` (loader at `/campaign`, `/` redirect, bad path keeps the server up, load from the UI, Campaign/Characters pages, switch campaign through `/load`, `409` without `replace=1`), `TestServeBadFileExitsBeforeListen`, `TestServeNonLoopbackRequiresToken`; run with `task test-e2e` |
| Browser (optional) | `task ui-smoke` (Lightpanda: app.js/htmx boot, accessibility labels, output-directory picker (confirm fills the field, focus returns, no `/extract` request), bulk rename (preview, apply, preserved selection, no extraction), save dialog, extraction, roster filter and live count, selection preserved while filtered, multi-row sort with selection/filter preserved; Chrome when installed: native loader and Download ZIP form POSTs), `task ui-visual` (Playwright screenshots at 360/768/1024/1440), and `task docs-screenshots` (Playwright Quickstart library/dialog/campaign/loader captures from `testdata/db.xml`); all skip cleanly when the tool is absent |
| Scripts | `task test-scripts` (`node --test`): `parseNumber`, `parseArgs`, `linkedIssue`, `selectPRForIssue`, `hasLabel`, and `parseNumberList`; the roster filter's `normalizeQuery`, `matchesSearch`, and `statusText` (`character-filter.test.mjs`); the roster sort's document/name/level/class comparators and tie-breakers (`character-sort.test.mjs`); the bulk filename pattern's `expandPattern`, `sanitizeToken`, and `previewPattern` (`character-filename.test.mjs`); the esbuild bundle's deterministic minified output plus the committed/missing/stale `checkBundle` cases (`build-js.test.mjs`); the docs screenshot plan plus committed 1440×900 PNG size checks; `check-docs-versions` helpers (`parsePorcelain`, `newChanges`, `versionedImageCopies`, `checkDistHtml`); `version-url` helpers (`normalizeBase`, `activeVersion`, `versionHref`, `archivedHref`); `docs-base-surface` helpers (`matchDocLinks`, `matchRelativeImports`, `matchCssBaseUrls`, `matchBaseUrlUsages`, `summarize`); `archive-release-docs` helpers (`parseReleaseTag`, `compareDocsVersions`, `addDocsVersion`, `branchName`); helpers stay pure so the tests never call `gh`, launch a browser, or build the site |
| Manual | Keyboard-only pass, screen-reader spot check, save, output, and bulk-rename dialogs, four viewport widths, no external requests |

Tests shall not depend on port 8080 being free. Tests that change directory must
not run in parallel. Port-scan tests should inject a small range or use
`net.Listen` fixtures rather than occupying 111 real ports.

Optional browser checks are local-only and never required by CI. `task ui-smoke`
uses Lightpanda's CDP endpoint and patches `Headers.prototype[Symbol.iterator]`
in the test page because htmx 4 iterates response headers; the patch is test
harness code, not production code. It also types into the roster filter, checks
the live count and empty-filter row, proves that a filtered-out selection
stays checked, and sorts a multi-character fixture while checking that the
selection and filter survive. It also applies a bulk filename pattern, checks
the preview and the renamed field, and proves the rename did not extract.
When Chrome or Chromium is installed,
`task ui-smoke` also drives a real browser to submit the loader and selection
download forms natively, covering the `Origin: null` regression from issue #30.
`task ui-visual` uses the Playwright CLI and writes review screenshots under
`dist/ui-screenshots/`. `task docs-screenshots` uses the Playwright module to
regenerate the committed Quickstart images in
`docs-site/public/images/screenshots/` from `testdata/db.xml`; its tests check
the plan and PNG dimensions without launching a browser. These optional tasks
skip with an instruction when their tool or browser binaries are unavailable
and never run in CI. Curl remains useful for HTTP status/header checks but
cannot verify the rendered DOM or browser referrer policy.

## 8. Out of Scope

- Automatic file watching or reload; holding multiple campaigns at once.
  Switching replaces the loaded campaign explicitly (D-55).
- Switching campaigns after a successful load (restart instead).
- Uploading `db.xml` contents from the browser; only server-side paths.
- Downloads other than the preview's single-character XML and the
  selected-character ZIP.
- Custom file extensions or arbitrary filename templates; output is always
  `.xml`, and bulk rename is limited to the `{campaign}`, `{id}`, `{level}`, and
  `{name}` tokens without paths, extensions, conditionals, or regexes.
- Creating missing output directories.
- Remembering the last output directory, per-character directories, or the last
  filename pattern; creating directories from the picker.
- Authentication database, multi-user sessions, TLS, or reverse-proxy setup.
- Editing character data or writing back to `db.xml`.
- Persisting checkbox selection, extraction history, or settings.
- ZIP formats other than the selected-character archive.
- Ruleset-aware skill enrichment or a configurable FG release string.
- History/back-button integration via `hx-push-url`.
- Auto-opening the browser.

## 9. Implementation Plan

Phases 1–7 record the work as it was done. Phase 8 moved that code into
`cmd/` and `internal/` packages, so file names and unexported identifiers
mentioned in earlier phases (for example `main.go`, `parse.go`, or
`encodeCharacter`) are historical; §3.3 and §4.7 describe the current layout.

### Phase 1 — Behavior-preserving refactor `[x]`
- [x] Add `Name` to `Character`; capture `<name>` with accumulated `CharData`.
- [x] Extract `parse(filename, visit)` and `encodeCharacter(w, c)`.
- [x] Add `characterFilename` and `writeCharacterFile`; keep `writeCharacter` as
  CWD + default filename.
- [x] Split the parser and writer into `parse.go` / `output.go`; keep `main.go`
  for the entry point and flags.
- [x] Make `run` call `parse(file, writeCharacter)`.
- [x] Keep `writeCharacter` filename/overwrite behavior unchanged.
- [x] `task test` passes; golden file unchanged.

### Phase 2 — Tooling and server skeleton `[x]`
- [x] Add `--serve`, `-s`, `--addr`, `--help`; preserve `-v`/`--version`.
- [x] Validate flags; exit 2 for usage errors.
- [x] Implement port selection: default scan 8080–9090, explicit exact, all-busy error.
- [x] Add `github.com/a-h/templ` v0.3.1020 and the `tool` directive; commit `go.mod`/`go.sum`.
- [x] Add `task generate` and `task generate-check`; wire `build`/`test`.
- [x] Add `server.go`, `Campaign` state, router, timeouts, graceful shutdown.
- [x] Add `web/static/` embed tree; serve with content types and cache headers.
- [x] Log startup URL and absolute input path.
- [x] Add CLI, listener, campaign, router, static-cache, and shutdown tests.

### Phase 3 — Loader, browse, and preview `[x]`
- [x] Implement `GET /`, `POST /campaign`, `GET /browse` with empty/loaded states.
- [x] Implement `GET /characters/{id}` with fragment negotiation.
- [x] Add `web/views/*.templ`: `Layout`, `Loader`, `Browse`, `CharacterList`, `CharacterDetail`, `ErrorPanel`; commit generated code.
- [x] Render fragments directly, full pages with `Layout`.
- [x] Add `tokens.css` + `app.css` from DESIGN.md; `app.js` focus helper.
- [x] Vendor pinned htmx 4.0.2 + 0BSD license; load with `defer`.
- [x] Minimal nav: Library, Documentation, GitHub; responsive `<details>` menu below 900px. (Superseded by the centered Campaign/Characters nav in Phase 23.)
- [x] List rows, metadata, `<pre>` XML, empty states, active row.

### Phase 4 — Selection, filenames, extraction, ZIP `[x]`
- [x] Add checkbox form, per-character filename fields, hidden `dir_<ID>` fields.
- [x] Add “Browse…” save dialog backed by `GET /save-dialog` and app.js field fill.
- [x] Add “Extract selected”, “Extract all”, “Download ZIP”.
- [x] Add global output-directory field defaulting to the working directory.
- [x] Implement filename normalization, validation, and `_1`/`_2` auto-suffix.
- [x] Implement `POST /extract` with per-character directories and same-bytes semantics.
- [x] Implement `POST /download` with `archive/zip` and final names; no disk writes.
- [x] Render result fragment with count, resolved directories, and final filenames.
- [x] Add `hx-disable`, `hx-indicator`, `innerMorph`, `aria-live`.
- [x] Add “Extract this character” on the detail panel.

### Phase 5 — Auth, hardening, tests, docs `[x]`
- [x] Implement non-loopback token generation, URL, cookie, and middleware.
- [x] Origin/`Sec-Fetch-Site` checks; security and cache headers; CSP; htmx
      config meta with indicator CSS disabled.
- [x] Add parser, encoder, view, loader, browse, extraction, ZIP, auth, port, and
      server tests.
- [x] Add CI `generate-check` and `go test -race ./...`.
- [x] Show the build version at the top right of the full-page header.
- [x] Run `gofmt`, `go vet ./...`, `task test`, `task build`, and `task ui-smoke`.
- [x] Keep native form POSTs working under the browser referrer policy:
      `Referrer-Policy: same-origin` plus `Origin: null` acceptance only with
      `Sec-Fetch-Site: same-origin` (issue #30).
- [x] Update `README.md`, `docs-site/src/content/docs/command-reference.mdx`,
      `quickstart.mdx`, and `usage-examples.mdx` with `--serve`; replace
      “zero dependencies” claims with “single binary, no external runtime”.
- [x] Run `task docs-build`; update `AGENTS.md` and `docs-site/AGENTS.md`.
- [x] Visual review at 360/768/1024/1440 via `task ui-visual`; inspect the
      screenshots under `dist/ui-screenshots/`.
- [ ] Screen-reader spot check and keyboard-only pass remain for the reviewer.

### Phase 6 — Per-character XML download `[x]`
- [x] Add `GET /characters/{id}/download` with a validated `name`, the filtered
      `encodeCharacter` bytes, attachment headers, and no disk writes.
- [x] Add “Download XML” to the preview as a plain GET link with `download`;
      forward the row's current filename through the detail request.
- [x] Add handler and view tests for headers, bytes, filename rules, 404, and
      the download link markup (FR-29, A-28).
- [x] Update `SPEC.md`, `DESIGN.md`, `AGENTS.md`, `docs-site/AGENTS.md`, and the
      user-facing docs pages.

### Phase 7 — Single-selection ZIP clarity `[x]`
- [x] Keep `POST /download` ZIP-only for every selection size, including one
      character, and keep the **Download ZIP** label (FR-15, A-29, issue #32).
- [x] Add an accessible toolbar note naming the archive (now
      `<campaign-stem>-characters.zip`, D-40) and mention the macOS Safari
      “Open safe files after downloading” setting.
- [x] Add `TestDownloadSingleCharacterZip` for ZIP headers, entry bytes,
      filenames, and no disk writes; update the form-markup test.
- [x] Update `SPEC.md`, `DESIGN.md`, `AGENTS.md`, `docs-site/AGENTS.md`, and the
      user-facing docs pages.

### Phase 8 — `cmd/` + `internal/` project layout `[x]`
- [x] Add `cmd/fg-char-extract/main.go`; keep `var version` in `package main` so
      `-X main.version` still applies.
- [x] Move CLI orchestration to `internal/cli`, the domain to
      `internal/character`, extraction to `internal/extract`, token/origin/
      headers to `internal/auth`, campaign state/handlers/listener to
      `internal/server`, and the templ views to `internal/views`.
- [x] Keep `web/static` at the module root and embed it from `web` (D-35).
- [x] Move fixtures to `testdata/`; update golden tests and the UI harness.
- [x] Split tests per package: `package x_test` at public boundaries, white-box
      only for unexported helpers; add `t.Parallel()` where safe.
- [x] Add `test/e2e` behind the `e2e` build tag plus `task test-e2e`, a PR
      workflow step, and a release-version check (D-36).
- [x] Update `Taskfile.yml`, workflows, `README.md`, `AGENTS.md`, `DESIGN.md`,
      `docs-site/AGENTS.md`, and the docs-site pages (no stale `main.go` or
      root-build instructions).

### Phase 9 — Signed `PROF` in the preview `[x]`
- [x] Replace the preview's “Proficiency bonus” row with `PROF` plus an
      explicit-sign value: `+2`, `+0`, `-1` (FR-30, A-30, issue #36).
- [x] Add `signedBonus` as a presentation helper; keep `<dt>`/`<dd>` and the
      existing grid and accessibility behavior.
- [x] Add `TestSignedBonus` and `TestCharacterDetailShowsSignedProfBonus`; update
      `TestCharacterDetailEscapesXML` and the server `TestCharacterDetail`.
- [x] Keep skill totals and `testdata/expected_character_id-00001_4.xml`
      byte-identical.

### Phase 10 — Class names and per-class levels `[x]`
- [x] Add `CharacterClass{Name, Level}` and `Classes []CharacterClass` to the
      parsed model; capture `<classes>/<id>/<name|level>` in document order,
      including entity-split names (FR-31).
- [x] Add `classSummary`, `classBadge`, and `classLabel` in the view layer;
      join usable classes with ` / ` and skip entries missing a name or level.
- [x] Show the class summary in the list badge and the preview's `Class` row;
      fall back to `Level <total>` when no class is usable.
- [x] Keep the badge on one line with ellipsis and a `title` carrying the full
      summary at every supported width.
- [x] Add parser, view, and server tests for single-class, multiclass,
      entity-split names, and the no-class fallback.
- [x] Keep the total `<level>`, filenames, skill totals, and
      `testdata/expected_character_id-00001_4.xml` byte-identical.
- [x] Update `SPEC.md`, `DESIGN.md`, and the docs-site web UI pages.

### Phase 11 — Campaign-named ZIP downloads `[x]`
- [x] Add `character.CampaignStem` (extension-stripped, case-preserving basename;
      empty when nothing usable remains) so #38 can share the same rule (FR-32).
- [x] Name the archive `<campaign-stem>-characters.zip` in `POST /download` and
      render the same name in the toolbar note through `LibraryData.ZipFilename`
      for both the startup and loader paths (FR-32, A-32).
- [x] Build `Content-Disposition` with `mime.FormatMediaType`, falling back to
      `characters.zip`; test spaces, quotes, backslashes, non-ASCII, and CRLF
      names with `mime.ParseMediaType`.
- [x] Add naming-table, header-safety, loader/startup parity, and view tests;
      keep ZIP entries, bytes, `Content-Type`, `Cache-Control`, and
      `Content-Length` unchanged.
- [x] Update `SPEC.md`, `DESIGN.md`, `AGENTS.md`, `docs-site/AGENTS.md`, and the
      user-facing docs pages.

### Phase 12 — Campaign basename default filenames `[x]`
- [x] Reuse `character.CampaignStem` and thread the stem through `Filename`,
      `NormalizeFilename`, `WriteToWorkingDir`, `BuildTargets`, and
      `BuildDownloadTargets` (FR-33, issue #38).
- [x] Use the prefix in CLI extraction, the UI list, preview/detail fallback,
      save dialog, extraction, ZIP entries, and single-character downloads;
      `Filename` falls back to `character` when the stem is empty.
- [x] Keep explicit `file_<ID>` overrides and the golden XML bytes unchanged.
- [x] Add domain, CLI, and server tests for basename derivation, spaces, dots,
      the empty-stem fallback, and every default-producing path.
- [x] Update `SPEC.md`, `AGENTS.md`, `README.md`, and the docs-site pages.

### Phase 13 — Post-review finish script `[x]`
- [x] Add `scripts/finish-issue.mjs`: resolve the PR from an issue (or accept
      `--pr`), squash-merge it, close the issue if GitHub did not, remove the
      `in-progress` label, drop the `blocked_by` edges this issue owned, delete
      the merged branch, and fast-forward `main` (D-42).
- [x] Keep `--dry-run`, `--keep-branch`, and idempotent reruns (already merged or
      already cleaned issues) so a long manual review does not force another
      agent session just to merge and clean up.
- [x] Add `node --test` coverage for the pure argument, PR-selection,
      label, and dependency-list helpers, `task test-scripts`, and a CI job that
      never calls `gh`.
- [x] Document the workflow in `AGENTS.md` and update `SPEC.md`.

### Phase 14 — Zerolog diagnostics `[x]` (superseded by D-51)
- [x] Add `github.com/rs/zerolog` and `golang.org/x/term`; build one logger in
      `internal/logging` around a level-routing writer (NFR-21, issue #40).
      D-51 later replaced zerolog with the self-contained logger.
- [x] Route Debug/Info to stdout and Warn/Error to stderr; keep the
      human-readable `ConsoleWriter` format and filter at Info by default.
- [x] Detect color per stream, honoring `NO_COLOR`, `CLICOLOR=0`, and
      `TERM=dumb`; keep redirected, piped, and CI output plain.
- [x] Inject the logger through `server.Config.Logger` and the CLI `Extract`
      hook; remove `log/slog` and leave usage/version output unchanged.
- [x] Add routing, duplication, filtering, color, per-stream, CLI failure, and
      server warning tests.
- [x] Update `SPEC.md`, `AGENTS.md`, and the command-reference docs.

### Phase 15 — Go 1.27.4 toolchain `[x]`
- [x] Raise `go.mod` and `devbox.json` to Go 1.27.4; regenerate the ignored
      `devbox.lock` locally (issue #48).
- [x] Update `AGENTS.md`, `README.md`, `SPEC.md`, and the docs-site version
      references, and reword the templ-pin rationale so the pin is deliberate
      rather than blocked by the toolchain.
- [x] The toolchain bump alone leaves dependencies, generated views, workflows,
      and application behavior unchanged; CI keeps reading the version from
      `go.mod`.
- [x] Verify with `task generate-check`, `task test`, `go test -race ./...`,
      `task test-e2e`, `task test-scripts`, `task docs-build`, and
      `task build-all`.

### Phase 16 — Dependency refresh and stable e2e shutdown `[x]`
- [x] Upgrade `templ` to v0.3.1118, `golang.org/x/term` to v0.48.0, and their
      transitive modules; regenerate every committed view (#48, #50).
- [x] Add `gosec@latest` to `devbox.json` for the optional dev environment.
- [x] Drain the e2e readiness response before closing it, so `Server.Shutdown`
      does not wait on an unread connection during SIGINT tests.
- [x] Verify with the full suite, repeated e2e shutdown runs, and
      `task build-all`.

### Phase 17 — Quickstart UI screenshots `[x]`
- [x] Add `scripts/docs-screenshots.mjs`: start the app with
      `testdata/db.xml` and without a fixture, wait for `html.fgce-js`, preview
      the first character, tick its row, open the save dialog, and capture
      1440×900 viewport PNGs (NFR-23, issue #51).
- [x] Write the library, save-dialog, campaign, and loader captures straight to
      `docs-site/public/images/screenshots/`; hide the header version, show the
      fixture path as `testdata/db.xml`, and hide the dialog's absolute
      current-directory line so no local paths leak.
- [x] Add `task docs-screenshots` (build dependency, Playwright, clean skip when
      the module or browser binaries are absent) and keep it out of CI.
- [x] Embed the four images in **Optional Local Web UI** with alt text,
      captions, `width`/`height`, `loading="lazy"`, the `/fg-char-extract/`
      base path, and the `.fgce-doc-shot` framing class in
      `@layer starlight.core`.
- [x] Reuse the library capture in the home FAQ inside a default-open
      `<details>` item (`.fgce-faq-shot`) with the same alt text, dimensions,
      lazy loading, and the `#optional-local-web-ui` Quickstart link.
- [x] Reuse the campaign, save-dialog, and loader captures in **Usage Examples →
      Local Web UI** with the same framing, alt text, and lazy loading.
- [x] Add `scripts/docs-screenshots.test.mjs` for the plan, output directory,
      and committed PNG signature/dimensions/size; run it from
      `task test-scripts`.
- [x] Update `SPEC.md`, `AGENTS.md`, and `docs-site/AGENTS.md`; verify with
      `task docs-screenshots`, `task docs-build`, `task test-scripts`, and the
      desktop/mobile `task docs-dev` review.

### Phase 18 — Versioned docs with a v0.2 archive `[x]`
- [x] Add `starlight-versions@0.10.2` (pinned) to `docs-site/package.json` and
      the lock file; configure the `versions` collection and register the plugin
      with `current: { label: 'Canary' }`, `versions: [{ slug: '0.2',
      label: 'v0.2', redirect: 'root' }]`, and `exclude: ['404.mdx']` (NFR-24,
      issue #54).
- [x] Commit the one-page v0.2 archive
      (`src/content/docs/0.2/index.mdx` reconstructed from the
      `fg-char-extract-v0.2.0` README with an explicit `slug: 0.2`) plus
      `src/content/versions/0.2.json`; do not archive the current docs or create
      `0.3`.
- [x] Add `src/lib/version-url.ts` (`normalizeBase`, `activeVersion`,
      `versionPrefix`, `versionHref`, `archivedHref`) so the header, footer,
      cards, and home sections stay inside the selected version; filter the
      header nav to the pages the version ships.
- [x] Render the version switcher in the custom header as a nav dropdown
      (`docs-versions.json` + `version-url.ts`, not the plugin's native
      `<select>`) that lists `Latest` plus every archive; keep it visible from
      360px to 1440px and verify all four widths. No “Latest release” chip.
- [x] Add `src/components/DocFigure.astro` and migrate every documentation
      screenshot (including the Command Reference capture) so archives contain
      HTML only and no versioned image copies.
- [x] Add `scripts/check-docs-versions.mjs` with pure helpers:
      `--build` snapshots the version dirs, builds, and fails on new generated
      files, then checks the rendered selector, release link/notice, per-version
      search metadata, and image copies; wire it into `task docs-build` and the
      PR docs job.
- [x] Add `version-url.test.ts` and `check-docs-versions.test.mjs` to
      `task test-scripts`; document versioning, the release checklist, and the
      shared-image rule in `docs-site/AGENTS.md`.

### Phase 19 — Latest-release-default docs spike `[x]`
- [x] Measure the hardcoded base-path surface with
      `scripts/docs-base-surface.mjs` and colocated `node --test` coverage:
      22 current-doc links, 27 relative component imports, 22 base-aware
      component references, 9 CSS asset URLs, and 1 Astro base constant
      (issue #55).
- [x] Compare options A–D with repo-specific trade-offs, including the
      `docsLoader` fixed `src/content/docs` root, the plugin's one-way archive
      transform, and the open upstream starlight-versions#54.
- [x] Prototype a throwaway dual build and a single staged build locally; both
      serve a stable root and Canary under `/canary/` with zero broken internal
      links. The single staged build also gets native selector, notice,
      version-scoped search, one Pagefind index, and one 5.0 MB artifact.
- [x] Record the recommendation (single staged build, “A′”), required changes,
      effort, risks, SEO/sitemap/404 handling, and rollback in
      `docs-site/LATEST-RELEASE-DEFAULT.md`.
- [x] Leave production routing, the Pages workflow, and the archive content
      unchanged; the follow-up implementation issue is still required
      (D-49).

### Phase 20 — Automated release docs PR `[x]`
- [x] Make `docs-site/src/lib/docs-versions.json` the single source of truth
      for archived versions; `astro.config.mjs` and `version-url.ts` both read
      it, and the Canary sidebar archive list is generated from it (D-50).
- [x] Add `scripts/archive-release-docs.mjs`: derive the minor slug/label from
      a release tag, insert it newest-first, build the docs from the tag in a
      temporary worktree, and copy the generated archive and version config
      into the current checkout. Prereleases and malformed tags are rejected.
- [x] Add `release-docs` to `release-please.yml`: after a release is created,
      generate the archive, run the release/version tests, push a
      `docs/release-<slug>` branch, and open a PR. The job does not deploy;
      merging the PR triggers the normal Pages workflow and adds the archive to
      the version switcher. Patch releases reuse the existing minor archive.
- [x] Add pure-helper tests for tag parsing, numeric version ordering,
      idempotent insertion, and branch naming; include them in
      `task test-scripts` and the PR scripts job.
- [x] Extend `check-docs-versions` so every archive is verified through the
      selector option, while only the newest archive requires the “Latest
      release” href; the Canary home is a splash page without the sidebar.
- [x] Document the optional `RELEASE_DOCS_TOKEN` for triggering PR checks on
      the bot branch; without it the release job still builds the docs and
      runs the helper tests.

### Phase 21 — Preview skill totals `[x]`
- [x] Parse every `<skilllist>/<id>` entry into `Character.Skills`
      (`name`, `stat`, `prof`) in document order and compute `Total` at the
      character end tag so a later `<profbonus>` or `<abilities>` still counts.
- [x] Share one `skillTotal(abilityBonus, prof, profBonus)` helper between
      `Encode` and the parser, so the preview and exported XML cannot drift.
- [x] Add the **Skills** preview section after **Abilities**: signed total plus
      name, decorative marker with screen-reader “proficient”/“expertise”, and
      no section when the sheet has no skills.
- [x] Cover parse, view, server/golden parity, the unchanged golden bytes, and
      the served **Skills** heading in `task test-e2e` (FR-35, A-36, D-54).

### Phase 22 — Campaign switching `[x]`
- [x] Add `GET /load`: the loader prefilled with the current campaign path, the
      replacement warning, a hidden `replace=1`, and a **Replace campaign**
      button; render the normal empty loader when nothing is loaded.
- [x] Accept `replace=1` in `POST /campaign`: parse first, then swap under the
      mutex; keep `409` when the flag is absent and keep the current campaign on
      parse failure, preserving the flag and path on the error retry.
- [x] Add the library **Load another…** action, stop redirecting `GET /browse`
      while loaded, and carry `replace=1` from its file form (FR-05, FR-36,
      API-13, A-37, D-55).
- [x] Cover both `POST /campaign` modes, `/load`, browse-while-loaded, auth
      gating, and the e2e load → switch journey.

### Phase 23 — Campaign and Characters pages `[x]`
- [x] Split the loaded UI into two header-nav pages: **Campaign** at
      `/campaign` (path, character count, **Load another…**) and **Characters**
      at `/` (list, extraction toolbar, preview). The active link carries
      `aria-current="page"`.
- [x] Remove the campaign path and switch action from the Characters list
      heading, leaving only “Characters” and the count; this also removes the
      button/form spacing bug between “Load another…” and “Output directory”.
- [x] Redirect `GET /` (`303`) to `/campaign` when no campaign is loaded, and
      render the loader on the Campaign page; full pages keep the Campaign nav
      active for loader/browse/switch and the Characters nav for the roster.
- [x] Cover the Campaign page, Characters page, nav, empty redirect, auth
      gating, and the e2e Campaign/Characters journey (FR-04, FR-27, FR-36,
      FR-37, API-01, API-14, A-38, D-56).

### Phase 24 — Roster filter and bulk selection `[x]`
- [x] Add the JavaScript-only roster toolbar above the list: labeled
      **Filter characters** field, polite live count, **Select shown**, and
      **Clear**.
- [x] Hide non-matching rows through `hidden`, keeping checkbox, filename, and
      directory state untouched; add the inline empty-filter row with
      **Clear filter**, and explain **Extract all** in its `title`.
- [x] Move the pure search and status rules into
      `web/src/js/filter.js`, cover them with `node --test` and
      `task test-scripts`, and extend `task ui-smoke` with filter, count, and
      selection checks (FR-34, NFR-26, A-34, D-53).
- [x] Omit the entire toolbar and empty-filter row for rosters with fewer than
      two characters, so one-character campaigns show no dead filter controls.

### Phase 25 — Roster sorting `[x]`
- [x] Add the JavaScript-only **Sort characters** select to the roster toolbar:
      document order, name A–Z/Z–A, level high→low/low→high, and class A–Z.
- [x] Render name/ID/level/class sort keys on each row; move the existing nodes
      without cloning, reapply the active filter, and keep selection, filename,
      and directory state.
- [x] Put the pure comparators and stable tie-breakers in
      `web/src/js/sort.js`, cover them with `node --test` and
      `task test-scripts`, and extend `task ui-smoke` with a multi-row sort
      journey (FR-38, NFR-27, A-39, D-57).

### Phase 26 — Global output-directory picker `[x]`
- [x] Add a JavaScript-only **Browse…** action beside the global output
      directory and the `<dialog id="output-dialog">` shell
      (`TestLibraryShowsOutputDirectoryBrowse`).
- [x] Add `GET /output-dialog?dir=` returning a directory-only picker with
      shared parent/directory rows, **Use this directory**, and **Cancel**
      (`TestOutputDialog`, `TestOutputDialogRendersDirectoryPicker`).
- [x] Return `400` with a usable working-directory listing for missing, NUL, or
      non-directory paths and a generic `500` for read failures
      (`TestOutputDialogInvalidDir`, `TestOutputDialogUnreadableDir`).
- [x] Wire `app.js` to open the dialog after the swap, copy the confirmed
      directory into `#output-dir`, and return focus without submitting;
      extend `task ui-smoke` to prove no `/extract` request happens (FR-39,
      API-15, A-40, D-58).

### Phase 27 — Bulk filename patterns `[x]`
- [x] Add `FilenameFromPattern` with `{campaign}`, `{id}`, `{level}`, and
      `{name}` expansion, token sanitizing, `.xml` appending, and
      `NormalizeFilename` validation (`TestFilenameFromPattern`).
- [x] Add the JavaScript-only **Bulk rename…** dialog with the pattern field,
      token legend, live preview, `role="alert"` error, and Apply state, plus
      the pure `filename.js` mirror (`TestBulkRenameDialog`,
      `character-filename.test.mjs`).
- [x] Add `POST /filenames` that reuses `extract.Select` and
      `applyExtractForm` to re-render the library with selection, edits,
      directories, output directory, and preview preserved (`TestBulkRenameSelected`,
      `TestBulkRenameSanitizesName`, `TestBulkRenameWritesNothing`).
- [x] Reject empty selections, unknown IDs, and invalid patterns with `400` and
      no partial changes (`TestBulkRenameNoSelection`, `TestBulkRenameInvalid`,
      `TestBulkRenameUnknownID`).
- [x] Extend `task ui-smoke` to preview, apply, and verify a pattern without
      extracting (FR-40, NFR-28, API-16, A-41, D-59).

### Phase 28 — One bundled custom script `[x]`
- [x] Convert the custom JS to ESM modules under `web/src/js/` and remove the
      `window.FGCECharacter*` globals, splitting the entry into roster,
      bulk-rename, dialog, DOM, XML, and pure filter/sort/filename modules.
- [x] Pin `esbuild`, add `scripts/build-js.mjs`, and commit the minified
      `web/static/js/app.js`; add `task js-build` and `task js-check`
      (`build-js.test.mjs`).
- [x] Load one custom script in `Layout`, assert it in the view/static tests,
      and assert the old helper paths are no longer served
      (`TestLayoutAddsHTMXConfigWithoutInlineStyles`, `TestNoExternalAssets`).
- [x] Point the Node helper tests at the ESM sources and add the missing JS
      suites to CI, which now installs the root lockfile and runs `task
      js-check` plus `task test-scripts` (NFR-29, D-60).

### Phase 29 — Branded favicon `[x]`
- [x] Copy `docs-site/public/favicon.svg` verbatim to `web/static/favicon.svg`
      and serve it from the existing embedded `/static/*` handler
      (`TestStaticServesFavicon` asserts the SVG content type, the asset cache
      policy, the embedded `<title>`, and byte-identity with the docs copy).
- [x] Declare exactly one `<link rel="icon" type="image/svg+xml"
      href="/static/favicon.svg"/>` in `Layout`'s head and keep the header logo
      untouched (`TestLayoutDeclaresFavicon`, `TestNoExternalAssets`).
- [x] Record the asset and no-fallback scope in SPEC §4.9/§4.10 and DESIGN.md
      (FR-41, A-42, D-61).

### Phase 30 — Two-character modern fixture `[x]`
- [x] Commit the supplied `release="11|CoreRPG:8"` database as
      `testdata/db-2-chars.xml` (Fistson `id-00001`, Healman `id-00002`, both
      level 4) and move the raw single-character blocks to
      `testdata/reference/` with a README marking them reference-only; allow the
      nested XML in `.gitignore`.
- [x] Generate the LF goldens with the current encoder and commit them as
      `expected_character_fistson_4.xml` and `expected_character_healman_4.xml`;
      keep `db.xml` and `expected_character_id-00001_4.xml` byte-identical
      (`TestTwoCharacterCampaignMatchesGoldens`).
- [x] Add the compiled-binary journey proving exactly two default campaign-stem
      files with golden bytes, both success logs, and empty stderr
      (`TestCLIExtractTwoCharacters`, NFR-30, A-43, D-62).

### Phase 31 — Reference-export parity `[x]`
- [x] Normalize the encoded extraction and the raw FG exports identically
      (whitespace, `public`/`holder*`, injected skill totals, CR/LF, wrapper) and
      compare them as ordered path/attribute/text nodes
      (`TestTwoCharacterReferenceParity`).
- [x] Allowlist the 19 extraction-only nodes with a reason each and fail on a
      stale entry (`TestReferenceParityRejectsStaleAllowlist`, D-63).
- [x] Prove the oracle is not vacuous with missing node, changed text, changed
      attribute, reordered pair, and unexplained extra cases
      (`TestReferenceParityDetectsDifferences`, NFR-31, A-44).

### Phase 32 — Shared view primitives `[x]`
- [x] Declare `Button`/`LinkButton`, `Panel`/`ArticlePanel`, `PanelTitle`,
      `Subheading`, `Helper`, `EmptyPanel`, `Label`, `SrLabel`, `Input`,
      `HiddenInput`, `Field`, `Dialog`, `CurrentDirectory`, `DirectoryList`,
      `DirectoryRow`, `FileList`, `CharacterToolbar`, `CharacterRow`,
      `CharacterLink`, `CharacterCheckbox`, `FilenameField`, `AbilityCells`,
      `SkillList`, `StatusList`, `StatusItem`, `ExtractActions`,
      `DownloadNote`, `FilterEmptyRow`, `NavLink`, and `MainNav` in
      `buttons.templ`, `panels.templ`, `fields.templ`, `dialogs.templ`,
      `characters.templ`, and `components.go` (NFR-32, D-64).
- [x] Adopt every primitive at its call sites and keep the page roots, classes,
      `data-*`/`hx-*`/`aria-*` attributes, routes, and visible strings
      unchanged; the single-use sort `<select>` stays inline (A-45).
- [x] Add the component tests for button variants/attrs, link-button URL
      sanitization, input defaults, field/label, panel/article children,
      helper/subheading, status code/class, ability grid, skill list, directory
      links plain vs htmx, dialog shell, character-row hooks, and active nav
      (`components_test.go`, NFR-32).
- [x] Prove markup parity against `main` after normalizing attribute order and
      inter-element whitespace, then run `task generate-check`, `task js-check`,
      `task test`, `go test -race ./...`, `task test-e2e`, `task test-scripts`,
      `task gosec`, and the release budget (D-64).

### Phase 33 — Campaign identity validation `[x]`
- [x] Extract the token loop into an unexported `parseDocument` returning a
      `documentInfo` (root name, section seen, visited count); keep `Parse`
      permissive and behavior-identical (`TestLoadCampaignAcceptsMinimalCampaign`,
      `TestLoadCampaignAcceptsNamespacedRoot`, existing parse/golden suites).
- [x] Add `ErrNotCampaign` and `ErrEmptyCampaign` sentinels and validate the
      four structural rules in `LoadCampaign` before it returns; keep malformed
      XML and visitor/duplicate-ID errors distinct
      (`TestLoadCampaignRejectsNonCampaign`,
      `TestLoadCampaignRejectsCharacterExport`,
      `TestLoadCampaignRejectsEmptyCampaign`,
      `TestLoadCampaignMalformedIsNotNotCampaign`, FR-42, D-65).
- [x] Map the sentinels to dedicated loader 400 copy while preserving the
      submitted path and the current campaign; log the technical reason
      (`TestLoadCampaignRouteRejectsNonCampaign`,
      `TestLoadCampaignRouteRejectsEmptyCampaign`,
      `TestLoadCampaignReplaceRejectsInvalidKeepsCurrent`).
- [x] Validate in the CLI before writing and in `--serve` before listening, so
      invalid files exit 1 with no output files, including duplicate IDs
      (`TestRunRejectsInvalidCampaign`, `TestRunRejectsDuplicateIDs`,
      `TestServeRejectsNonCampaignBeforeListen`,
      `TestCLIRejectsNonCampaignFile`, NFR-33, A-46).
- [x] Document the CLI behavior, loader copy, and `POST /campaign` cases in
      §3.1, §4.5, and §4.6; update the command reference and `AGENTS.md`; verify
      valid fixtures, goldens, and rendered HTML stay byte-identical.

## 10. Definition of Done

- [x] All FR/NFR rows have passing automated verification; the remaining manual
  accessibility review is listed below.
- [x] `task generate-check` passes; no stale `*_templ.go` files.
- [x] `task js-check` passes; `web/static/js/app.js` is current and the sources
  have no helper globals.
- [x] `task test` passes, including the unchanged golden test and `-race`.
- [x] `task build` produces a single binary that serves the UI with no external
  files.
- [x] Only `github.com/a-h/templ` and `golang.org/x/term` are direct
  dependencies; the `tool` directive pins the generator.
- [x] `go vet ./...` and `gofmt -l .` are clean.
- [x] `task docs-build` passes with the new command documented.
- [x] `task test-scripts` passes; `finish-issue.mjs --help` and `--dry-run` were
  smoke-checked against a real repository.
- [x] `task ui-smoke` passes for app.js/htmx boot, accessibility labels, the save
  dialog, extraction, and the real-Chrome native form POSTs.
- [x] `task ui-visual` produced and we inspected the 360/768/1024/1440
  screenshots.
- [x] The Quickstart embeds four reproducible local-UI screenshots generated by
      `task docs-screenshots`; the committed PNGs are 1440×900, under 300 KB,
      and free of local paths and build versions (NFR-23).
- [x] Server-rendered full pages show the build version at the top right of the header.
- [x] Every full page declares one same-origin SVG favicon served from the
      embedded `/static/*` tree, so no browser tab falls back to a 404
      `/favicon.ico` (FR-41, A-42, D-61).
- [x] A committed modern-release fixture covers two characters end to end:
      parsed metadata, LF goldens generated by the encoder, and the exact
      campaign-stem files from the compiled binary, while `db.xml`'s golden
      stays byte-identical (NFR-30, A-43, D-62).
- [x] The two-character extraction is validated against the supplied FG exports
      with a non-vacuous, non-rotting allowlist, so a dropped node or changed
      value cannot hide behind a regenerated golden (NFR-31, A-44, D-63).
- [x] Every repeated view primitive is declared once and adopted at its call
      sites, with typed props and a `templ.Attributes` escape hatch, so a
      class, `data-*`, `hx-*`, or `aria-*` change touches one component
      (NFR-32, A-45, D-64).
- [x] The loader, CLI, and `--serve` startup reject files that are not Fantasy
      Grounds campaign databases, so wrong files and empty campaigns fail with
      distinct errors before any write or install (FR-42, NFR-33, A-46, D-65).
- [x] The preview downloads one character's filtered XML without writing files.
- [x] The preview lists computed skill totals from the shared `skillTotal`
      formula, marks proficiency without relying on color, and omits the section
      when a sheet has no skills (FR-35, D-54).
- [x] A loaded campaign can be replaced through **Load another…**/`GET /load`
      with `replace=1`; a request without the flag still gets `409` and a failed
      replacement keeps the current campaign (FR-05, FR-36, D-55).
- [x] Campaign metadata lives on `/campaign` and the roster lives on `/`; the
      header nav marks the active page and an empty `/` redirects to
      `/campaign` (FR-37, A-38, D-56).
- [x] Default output filenames use the campaign file's basename as the prefix in
      CLI and server modes, including ZIP entries and single downloads (FR-33).
- [x] Diagnostics use the internal logger through an injected `logging.Logger`:
      Info on stdout, Warn/Error on stderr, plain piped output, and
      terminal-only color (NFR-21, D-51).
- [x] `go.mod`, `devbox.json`, and every documented prerequisite declare Go
      1.27.4, and `go mod tidy` leaves the dependency set unchanged.
- [x] `templ` v0.3.1118 and `golang.org/x/term` v0.48.0 are committed with
      regenerated views, and repeated e2e shutdown runs stay green.
- [x] “Download ZIP” always returns an archive named after the loaded campaign
      file, including a one-character selection; the Safari caveat is documented
      and tested.
- [ ] Manual screen-reader spot check and keyboard-only pass remain for the
  reviewer.
- [x] The docs site serves the Latest docs at `/` and a frozen v0.2 archive at
      `/0.2/`, with the version switcher, version-scoped search, and no versioned
      image copies (NFR-24, A-34, A-35).
- [x] `SPEC.md` status markers, `AGENTS.md`, and `DESIGN.md` are consistent.
- [x] The entry point lives in `cmd/fg-char-extract`, library code under
      `internal/`, fixtures in `testdata/`, and `test/e2e` exercises the
      compiled binary (NFR-19, NFR-20).

## 11. Decision Log

| # | Decision | Resolution |
| --- | --- | --- |
| D-01 | Post-extraction behavior | UI chooses which characters to write, with editable filenames and per-character directories; result shows final paths |
| D-02 | ZIP download | Optional, user-triggered `POST /download`; uses edited filenames; never automatic |
| D-03 | Live reload | None; one campaign loaded at a time. Switching replaces it explicitly through `GET /load` and `replace=1` (D-55); no automatic reload |
| D-04 | Default port | Scan `127.0.0.1:8080–9090`; all busy → exit with `--addr` guidance |
| D-05 | Explicit `--addr` | Bind exactly; fail if busy; port `0` allowed |
| D-06 | Preview | Metadata (name, class/level, ID, prof bonus, ability modifiers, current/needed XP) + raw filtered XML in a closed-by-default disclosure |
| D-07 | Server nav | Minimal: Campaign, Characters, Documentation, GitHub, using the docs-home nav-link chrome and `aria-current` (D-56) |
| D-08 | Input selection | CLI path; if omitted, UI path field + in-app server file browser; no upload |
| D-09 | Output directory | Global field defaults to CWD; optional per-character override via save dialog; must already exist |
| D-10 | Non-loopback auth | Required token; URL query sets HttpOnly SameSite cookie and redirects |
| D-11 | Binary artwork | Project logo + CSS gradients only; no raster Fantasy Grounds art |
| D-12 | Browser launch | No auto-open; print the URL |
| D-13 | View engine | `templ` with generated code committed and CI drift check |
| D-14 | Static caching | `/static/*` = `public, max-age=86400`; HTML = `no-store` |
| D-15 | Output filenames | Per-character editable field prefilled with `<campaign-stem>_<ID>_<Level>.xml` (the campaign file stem), plus an in-app save dialog |
| D-16 | Filename scope | Edited names apply to disk writes and ZIP entries |
| D-17 | Name collisions | Auto-suffix `_1`, `_2`, … before `.xml` within the request |
| D-18 | templ pin | v0.3.1118, pinned with a `tool` directive and committed generated views; change the version and regenerate the views together |
| D-19 | Dev cache mode | `version == "dev"` selects `Cache-Control: no-cache` for `/static/*`; release builds use `public, max-age=86400` |
| D-20 | Phase 2 non-loopback binds | Superseded by D-27; non-loopback binds now generate a token before serving |
| D-21 | htmx pin | Vendored htmx 4.0.2 as `web/static/js/htmx.min.js` with the 0BSD license; `web/static/js/HTMX_VERSION` is canonical and Task targets update patch/minor/major versions |
| D-22 | Phase 3 route scope | Loader/browse forms use native full-page navigation; character links use htmx `#detail`/`innerMorph` only, leaving checkbox state outside the swap target |
| D-23 | Detail extraction | “Extract this character” submits the main form with `only=<ID>`; `only` wins over checked IDs and `all`, so the detail panel can reuse the row’s edited filename and directory without duplicating inputs |
| D-24 | Save dialog transport | Browse uses `hx-get` into `<dialog id="save-dialog">`; `app.js` adds the current filename/directory to the request and opens the dialog after the swap. Confirming only copies values into `file_<ID>`/`dir_<ID>` and never submits or writes |
| D-25 | No-JavaScript gate | Browse controls use `fgce-js-only`; `app.js` adds `fgce-js` to `<html>`, so they are hidden without scripting while inline filename fields and “Extract selected/all” use normal form navigation |
| D-26 | Extraction write order | Validate every directory, filename, and collision, then encode every document, then write. Validation failures create no files, and encoder failures cannot leave a half-written batch |
| D-27 | Non-loopback auth | Generate 32 random bytes (`crypto/rand`) as base64url; log one `?token=` URL; a valid query token sets the `fgce_token` HttpOnly/SameSite=Strict/Path=/ cookie and `303` redirects to the clean URL; cookies and query tokens are compared with `subtle.ConstantTimeCompare`; all routes, including `/static/*`, return a self-contained `401` page without credentials |
| D-28 | Cross-origin protection | Reject unsafe methods when `Origin` is present and its host/scheme does not match the request, or when `Sec-Fetch-Site: cross-site`; accept `Origin: null` only with `Sec-Fetch-Site: same-origin`; respond `403` |
| D-29 | Phase 5 headers | Every response sets the §4.8 CSP, `nosniff`, and `same-origin`; `Layout` carries the htmx config meta with `includeIndicatorCSS: false` so no inline styles are needed |
| D-30 | Version display | Server full pages show `Version <main.version>` at the top right of the header; the value defaults to `dev` and uses the same build injection as the CLI. The displayed value is normalized to the short release version in D-52 |
| D-31 | Native form referrer policy | `Referrer-Policy: same-origin` instead of `no-referrer`: Chrome serializes `Origin: null` on native form POSTs from a `no-referrer` document, which broke loader load and ZIP download (#30). Defense in depth accepts `null` only with `Sec-Fetch-Site: same-origin`. `task ui-smoke` verifies native POSTs in real Chrome when available |
| D-32 | Single-character download | The preview uses a plain `GET /characters/{id}/download?name=…` link with `download` and no `hx-get`. `name` is validated with the extraction rules and empty input uses `<campaign-stem>_<ID>_<Level>.xml`; the preview falls back to the default if the suggested name is invalid, while the endpoint returns `400`. The body is the same `encodeCharacter` document as the CLI/preview, so the action never writes to disk. `app.js` forwards the row's current filename to the detail request (#31) |
| D-33 | One-character selection download | Keep `POST /download` ZIP-only for every selection size and keep the “Download ZIP” label. macOS Safari's “Open safe files” auto-extracts one-entry ZIPs and can discard the archive, so the toolbar adds an accessible note that names the actual archive and points to the Safari setting (#32; the name became campaign-based in D-40). A one-character test covers the ZIP headers and entry bytes. |
| D-34 | Project layout | Adopt `cmd/` + `internal/` grouped by domain (`character`, `extract`, `auth`, `server`, `views`, `cli`), fixtures in `testdata/`, tests beside their sources. No `pkg/`: nothing is imported by external modules. The move is behavior-preserving; only identifiers that cross a package boundary are exported, and package-local helpers stay unexported. Tests use `package x_test` at public boundaries and white-box only for genuinely unexported helpers (issue #39) |
| D-35 | Static asset embedding | Keep `web/static` at the module root and embed it from a `web` package (`web.Static()`): `go:embed` patterns are package-relative and cannot reach a parent directory, so the tree is either co-located with its consumer or kept at the root behind a tiny package. Root placement matches the target layout and keeps the htmx updater and DESIGN/SPEC paths stable |
| D-36 | End-to-end suite and version check | `test/e2e` builds the binary with `-ldflags "-X main.version=<v>"` and covers CLI extraction, `--version`, `--serve` boot, the loader POST, and the non-loopback token URL, plus a layout guard. It is gated behind `//go:build e2e` so `go test ./...` stays fast, runs as `task test-e2e` in the PR workflow, and the release workflow asserts the built Linux binary reports the short release version (`vX.Y.Z`) rather than the full tag |
| D-37 | CLI and server wiring | `cli.New(version)` returns a `*CLI` whose `Run` reports exit codes and dispatches to injectable `Serve`/`Extract` functions, so orchestration is testable without binding ports or signals; signals are only handled in `--serve` mode. `server.New(Config)` takes the dev flag, build version, and logger, `server.Serve(ctx, Config)` owns listener selection and shutdown. The logger is injected through `Config.Logger` (D-43); the filesystem stays on the `os` defaults |
| D-38 | Preview proficiency label | Shorten the metadata label to `PROF` and always show the sign via `signedBonus`/`%+d`, including `+0` for zero, so every value reads consistently. This is presentation-only: parsing and skill totals still use the raw integer, and the extracted XML is unchanged (#36) |
| D-39 | Class display | Parse every `<classes>` entry into `CharacterClass{Name, Level}` in document order and keep the character-level `<level>` as the total used by filenames. The list badge and preview join usable entries as `<name> <level>` with ` / `; entries missing either value are skipped, and no usable entries fall back to the previous `Level <total>` text to avoid blank badges. Badges stay single-line with ellipsis and expose the full summary through `title`. Parsing and extracted XML are otherwise unchanged (#37) |
| D-40 | Campaign-named ZIP | Name the selection archive after the loaded campaign file's extension-stripped basename (`db.xml` → `db-characters.zip`, `Curse of Strahd.xml` → `Curse of Strahd-characters.zip`), keeping case and inner dots. A blank stem (`.xml`) falls back to `characters.zip`; names are not truncated, since real campaign paths are short and browsers handle the browser-side length. `character.CampaignStem` owns the rule so #38 can reuse it, and `POST /download` builds the header with `mime.FormatMediaType` (RFC 2231) instead of interpolation, preventing header injection. `LibraryData.ZipFilename` renders the same name in the toolbar note, so the header and note cannot drift (#41) |
| D-41 | Default filename prefix | Reuse `character.CampaignStem` for the default output filename prefix, keeping case, spaces, and inner dots. `Filename` falls back to `character` when the stem is empty (`.xml`), while the archive falls back to `characters.zip`. The stem is passed explicitly as a string instead of being stored on `Character`, and CLI and server derive it the same way (issue #38). The constrained bulk-rename pattern exception is D-59 |
| D-42 | Post-review finish script | `scripts/finish-issue.mjs` performs the §5.2 cleanup outside an agent session, so a long manual review cannot expire the session cache just to merge. It resolves the PR from the issue's closing references (open first, then newest merged) so reruns are idempotent, requires a clean tree, refuses a `main` head or non-`main` base, and only switches branches when the merged head is currently checked out. Squash merging stays a `gh pr merge --squash` call; the script then closes the issue if GitHub did not, removes `in-progress` only when present, deletes the branch unless `--keep-branch`, and removes each `blocked_by` edge with verification. `--dry-run` prints the same plan using read-only calls. Pure helpers are covered by `node --test` (`task test-scripts`); the script never calls `gh` from tests |
| D-43 | Diagnostic logging | `internal/logging` builds one `zerolog` logger around a `splitWriter`: Debug/Info records go to stdout and Warn/Error records to stderr. `MultiLevelWriter` duplicates every record, so it is not used. `ConsoleWriter` keeps the human-readable `time.Kitchen` format and the default level is Info. Color is resolved per stream: an explicit option wins for tests, otherwise color requires a terminal and is disabled by `NO_COLOR` (any value), `CLICOLOR=0`, or `TERM=dumb`; non-TTY output stays plain instead of JSON so piped output remains readable. No new CLI flags are added; the environment variables are the color controls. The logger is injected through `server.Config.Logger` and the CLI `Extract` hook, avoiding process-global state. Usage and `--version` output stay `fmt` lines on their existing streams, and `character.WriteFile` is logging-free so the domain stays independent of the logger (#40). **Superseded by D-51**: the level contract is unchanged, but the logger no longer uses zerolog |
| D-44 | Go toolchain baseline | Go 1.27.4 is the declared and provisioned toolchain (`go.mod` plus `devbox.json`); workflows keep reading `go-version-file: go.mod`. Raising the baseline is toolchain-only by itself: generated views, workflows, and behavior stay unchanged. The dependency refresh enabled by the new baseline is recorded in D-45 (#48) |
| D-45 | Dependency refresh | `templ` moves to v0.3.1118, `golang.org/x/term` to v0.48.0, and their transitive modules to the versions resolved by `go mod tidy`; `gosec@latest` is added to `devbox.json`. Views are regenerated with the new generator, and the e2e readiness request drains its body before closing so `Shutdown` does not wait on an unread connection. Application behavior and the level-to-stream contract are unchanged (#48, #50) |
| D-46 | Security scan hardening | gosec v2.30.0 (built with the repo Go toolchain) replaces the stale Go 1.26 devbox binary as the canonical scan. Character writes go through `os.Root` with `0600` files, integer parsing checks its errors, and the token redirect is rebuilt as a relative same-origin path. Intentional user-path reads (campaign, browse), the HTTP-only auth cookie, and the redirect helper carry inline `#nosec` justifications; `task gosec` enforces rule IDs and reasons and gates CI |
| D-47 | Documentation UI screenshots | Capture four 1440×900 viewport PNGs with `scripts/docs-screenshots.mjs` (Playwright, `testdata/db.xml`, `html.fgce-js` ready marker): the Characters page with the first character previewed and selected, the save dialog over the dimmed Characters page, the loaded Campaign page, and the empty Campaign page loader. Writes go straight to `docs-site/public/images/screenshots/` so refreshes are a reviewable docs diff. The script removes the header version and the dialog's absolute current-directory line because CSP forbids inline style injection; the screenshot keeps a directory list built from a scratch `dist/` tree instead. The Campaign capture rewrites the resolved path to `testdata/db.xml` so no checkout path leaks. `quickstart.mdx` embeds the images with alt text, captions, dimensions, `loading="lazy"`, and the base-path URL, framed by `.fgce-doc-shot` in `@layer starlight.core`; the home FAQ reuses the library capture inside a default-open `<details>` item with `.fgce-faq-shot` and links to `quickstart/#optional-local-web-ui`, and Usage Examples reuses the campaign, loader, and save-dialog captures. `task docs-screenshots` is local-only and skips when Playwright or its browsers are missing; `scripts/docs-screenshots.test.mjs` keeps the plan and committed PNGs under check (#51) |
| D-48 | Docs versioning | Use `starlight-versions` 0.10.2 with Canary at `/` and released snapshots under `/<slug>/`; the latest archived release is one switcher click away because the plugin cannot mark an archive as the default (upstream HiDeoo/starlight-versions#54). Only `0.2` exists now and it is a one-page historical reconstruction from the `fg-char-extract-v0.2.0` README, not a copy of the current docs; `v0.3` is archived at release time. The custom header draws the switcher as a nav dropdown from `docs-versions.json` instead of the plugin's `VersionSelect` (a native `<select>` whose popup the browser paints, so it cannot take the header chrome); it labels the current docs `Latest`, and that switcher is the only version signal, with no “Latest release” chip. Because the plugin rewrites Markdown links but not component props, `src/lib/version-url.ts` resolves header, footer, card, and home links against the selected version, and the nav lists only the pages the version ships. Documentation screenshots render through `DocFigure.astro` so archived builds keep images shared. `scripts/check-docs-versions.mjs` guards the result: `task docs-build` snapshots the version dirs, builds, fails on new generated files, and verifies the switcher (`data-fgce-version-menu` links), archive notice, per-version search metadata, and absence of image copies (#54) |
| D-49 | Latest-release-default docs | Spike #55 recommends a **single staged build** (“A′”): stage the newest archived release as the docs root and the current docs as the `canary` version, then build once at `/fg-char-extract`. This keeps one Pages artifact, one Pagefind index, and the plugin's native selector/notice/version-scoped search while serving stable at `/` and Canary at `/canary/`. The measured rewrite surface is 22 current-doc links and 27 relative imports plus the inverse transform for the stable archive; the 22 `BASE_URL` component references and 9 shared CSS image URLs need no change. `version-url.ts` must recognize `canary` while keeping `LATEST_RELEASE_VERSION` as the newest non-Canary release. The prototype produced 23 HTML files, 0 broken internal links, correct canonical URLs, and a 5.0 MB artifact. A dual build also works but doubles the artifact, build time, and selector logic. Upstream starlight-versions#54 only addresses “latest” banners, not archive-at-root routing, so it is insufficient alone. Production stays on D-48 until the follow-up implementation lands; see `docs-site/LATEST-RELEASE-DEFAULT.md` (#55) |
| D-50 | Automated release docs PR | `docs-site/src/lib/docs-versions.json` is the single archive list (newest first) for `astro.config.mjs`, `DOCS_VERSIONS`, and the sidebar archive group. After release-please creates a release, `release-please.yml` runs `scripts/archive-release-docs.mjs --tag <tag>`: it maps `fg-char-extract-v0.3.0` to `0.3` / `v0.3`, inserts the entry, builds the docs from the tag in a temporary worktree so `starlight-versions` generates `src/content/docs/<slug>/` and `src/content/versions/<slug>.json`, and copies them into the checkout. The job pushes `docs/release-<slug>` and opens a PR; it does not deploy. Merging the PR triggers the normal Pages workflow, which updates the archive and the version switcher. Patch releases (`v0.3.1`) reuse `0.3` and produce no docs PR. The optional `RELEASE_DOCS_TOKEN` lets the bot branch trigger PR checks; with only `GITHUB_TOKEN`, GitHub suppresses those events, so the release job runs the archive build (links validator) and the release/version helper tests itself. Prereleases and malformed tags fail the job instead of creating a wrong archive (#55) |
| D-51 | Smaller, reproducible release binary | Replace `github.com/rs/zerolog` with a self-contained `internal/logging` console writer. It keeps the documented contract — `time.Kitchen` timestamp, `DBG`/`INF`/`WRN`/`ERR` markers, alphabetized `key=value` fields with `error` first, per-stream color, level routing, and the injected `logging.Logger` — and the same `Str`/`Strs`/`Int`/`Err`/`Msg` call shape. The saving comes from zerolog's package-level `InterfaceMarshalFunc = json.Marshal` initializer, which linked Go's reflection-based JSON encoder even though no record ever passed an interface value (verified: 267 KB of `encoding/json` in a one-line program). Removing it drops ~253 KB of JSON code plus zerolog/slog, and the stripped binary fell from 8.02 MB to 7.32 MB. Parse the ignored-tag rule (`^(public|holder.*)$`) with `strings.HasPrefix` instead of a regexp; `html/template` (imported by templ) keeps `regexp` linked either way, so this is a readability change, not a size one. Release builds add `-trimpath -buildvcs=false` and `-s -w` (11.8 MB → 7.3 MB, −38%), while `task build` keeps DWARF; `TestReleaseBinaryFitsBudget` enforces the 8 MiB ceiling. Runtime memory is unchanged (~9 MB RSS); the 32 MB `crypto/internal/fips140/drbg` region is demand-paged BSS and stays while `net/http` and `crypto/rand` are used |
| D-52 | Short version display | `internal/cli` normalizes the injected version before printing or rendering it: a release tag such as `fg-char-extract-v0.3.0` becomes `v0.3.0` by stripping the component prefix up to `-v<digit>`, while `dev`, already-short `vX.Y.Z`, prerelease suffixes (`v0.4.0-rc.1`), and plain `0.3.0` pass through unchanged. The same value feeds `--version` and `server.Config.Version`, so the header matches the CLI and the dev cache policy still keys off `dev`. The release workflow asserts the stripped value (`${tag_name#fg-char-extract-}`) instead of the full tag. The tag itself is unchanged, so release-please, the docs archive mapping, and the artifact names stay as they are (D-30, D-36) |
| D-53 | Roster filter and bulk selection | The Characters page filters client-side: each row carries a server-rendered, lowercased `data-search` haystack (display name + ID + class summary), and `app.js` toggles only the row's `hidden` attribute, so checkbox, filename, and directory inputs keep their state and hidden selections still submit. The toolbar, live `role="status"` count, and empty-filter row are `fgce-js-only`, and the whole toolbar plus empty-filter row are omitted for fewer than two characters, so the no-JavaScript roster and its counts are unchanged. Input is debounced by 150 ms before the polite live region updates; **Select shown** ticks only visible rows, **Clear** unticks every row, and **Clear filter** empties the query. The pure `normalizeQuery`/`matchesSearch`/`statusText` rules live in `web/src/js/filter.js` and are unit-tested with `node --test`, while `task ui-smoke` checks the DOM behavior when a browser is available. There is no server search, saved filter, or persistence; sorting is client-side only (D-57) (#72) |
| D-54 | One skill-total formula | `character.skillTotal(abilityBonus, prof, profBonus)` is the only implementation of the 5e total. The parser computes `CharacterSkill.Total` at the character end tag (so `<profbonus>`/`<abilities>` order does not matter) and `Encode` uses the same helper when injecting `<total>`; the preview projects `Character.Skills` instead of re-deriving anything. Proficiency 1/2 render a decorative marker plus screen-reader text (“proficient”, “expertise”) so the level is never color-only, and the section is omitted when the sheet has no skills. The feature is presentation-only: token order, whitespace, and golden XML are unchanged (#73) |
| D-55 | Explicit campaign replacement | Keep one campaign in memory, but allow a controlled swap. The library's **Load another…** action opens `GET /load`, which reuses the loader with the current path prefilled, a warning that selection and filename edits are discarded, a hidden `replace=1`, and a “Replace campaign” button. `POST /campaign` parses the new campaign first and only then swaps it under the existing mutex, so a bad path returns `400` and leaves the current campaign in place; without `replace=1` the documented `409` still protects a loaded campaign from a stale tab. `GET /browse` no longer redirects and its file form carries `replace=1`, so the switch loader can browse to the replacement; the error page returns to `/load` and preserves the flag on retry. Token auth and same-origin checks are unchanged because they run before routing (#74) |
| D-56 | Campaign and Characters pages | The loaded UI splits along the header nav: **Campaign** (`/campaign`) owns campaign metadata — absolute path, character count, and **Load another…** — while **Characters** (`/`) owns the roster, extraction toolbar, and preview. `GET /` redirects `303` to `/campaign` when nothing is loaded, so there is one canonical loader; `GET /load` remains the switch form. Full pages use a three-zone header — brand left, nav centered, version top right — and mark the active nav link with `aria-current="page"`; the links reuse the docs-home chrome (15px padded uppercase items, 13px below 1440px, gold hover/active; below 900px the hamburger panel), while loader/browse/switch pages keep **Campaign** active and the roster and character deep links keep **Characters** active. Campaign metadata is no longer repeated in the list heading, which also removes the old “Load another…”-to-“Output directory” spacing defect. The split is presentational and route-level: campaign state, extraction, downloads, and `replace=1` behavior are unchanged (#74) |
| D-57 | Client-side roster sorting | Each list row carries `data-sort-name`, `data-sort-id`, `data-sort-level`, and `data-sort-class` rendered from the same values as the visible name, ID, level, and badge. The JavaScript-only select sorts a copy of the row descriptors and moves the existing `<li>` nodes into a `DocumentFragment` before the empty-filter row, so checkbox, filename, and directory inputs are never cloned or re-rendered. Name and class comparisons are case-insensitive; levels parse as integers with empty/missing values treated as `0`; every non-document mode falls back to display name, then ID, then original document order, and `document` restores that original index order. After a move, the active filter is re-applied so hidden rows stay hidden. The pure comparators live in `web/src/js/sort.js` and are Node-tested; `app.js` owns only the DOM wiring. The select is hidden for fewer than two rows, hidden without JavaScript, and never persisted or reflected in the URL (#78) |
| D-58 | Global output-directory picker | The typed output path stays authoritative, and a JavaScript-only **Browse…** button beside it opens `GET /output-dialog?dir=`, a directory-only fragment rendered into `<dialog id="output-dialog">`. It reuses the shared `listDirectories` helper and `dialogDirectories` view with the save dialog but lists no files and needs no loaded campaign. `app.js` appends the current `#output-dir` value to the request, opens the dialog after the htmx swap, and focuses the first navigable row; **Use this directory** closes the dialog, copies the absolute path into `#output-dir`, and focuses the field without submitting or writing. A missing, NUL, or non-directory path returns `400` with the error inside the dialog and a working-directory listing; a read failure returns a bare `500` that does not echo the path. The route is GET-only and inherits token, same-origin, security-header, `404`, and `405` behavior. Creating directories, remembering the last path, and choosing files stay out of scope (#79) |
| D-59 | Bulk filename patterns | Renaming uses a constrained token pattern instead of arbitrary templates, narrowing the blanket template exclusion in §8/D-41 for this one bulk action. The JavaScript-only dialog lives outside `#extract-form` so Enter cannot submit extraction, mirrors the live selection, `file_*`, `dir_*`, `out`, and `preview` into hidden inputs, and previews the first three expansions with the pure `web/src/js/filename.js`. `POST /filenames` resolves the selection with `extract.Select`, expands `{campaign}`, `{id}`, `{level}`, and `{name}` through `character.FilenameFromPattern`, sanitizes token values (`/`, `\`, control → `-`), appends `.xml`, and reuses `NormalizeFilename` for reserved names, dots, and the 255-byte limit; then it re-renders the library with the posted form state and preview and never writes or extracts. Unknown tokens, separators, `.xml`, blank patterns, reserved names, oversized names, unknown IDs, and an empty selection return `400` naming the row. Collision suffixes stay an extraction/ZIP concern, and the server remains authoritative while the JavaScript mirror is Node-tested (#80) |
| D-60 | ESM sources with one committed esbuild bundle | The custom UI is authored as ES modules under `web/src/js/` (`app.js` entry plus roster, bulk-rename, dialogs, dom, xml, and the pure filter/sort/filename helpers) and bundled by a pinned `esbuild` devDependency into the committed, minified `web/static/js/app.js` (IIFE, `es2020`, no sourcemap, no vendor code). The root `package.json`/`package-lock.json` become tracked project files (refreshed with npm 11.19.1), replacing the old stray-npm-file ignore. This replaces four `defer` scripts and the `window.FGCECharacter*` globals with one request and explicit imports. `task js-build` regenerates the bundle; `task js-check` and `build-js.test.mjs` fail on drift or a missing file, mirroring the templ `generate-check` pattern. The bundle is committed so `task build`, `task build-all`, and the release workflow stay Node-free, and the scripts CI job installs the root lockfile, runs `task js-check`, and runs the full `task test-scripts` matrix instead of a stale hardcoded list. `node --test` imports the ESM sources directly, so the filter, sort, and filename rules remain unit-tested (#81) |
| D-61 | Branded favicon | The binary ships the docs-site emblem as `web/static/favicon.svg`, a byte-for-byte copy of `docs-site/public/favicon.svg` that needs no embed change because `//go:embed static` already covers the tree. `Layout` declares exactly one `<link rel="icon" type="image/svg+xml" href="/static/favicon.svg"/>`, so browsers stop requesting a 404 `/favicon.ico`; serving it through the existing `/static/*` handler inherits the release/dev cache policy, Go's `image/svg+xml` content type for `.svg`, and the CSP's `img-src 'self' data:` without header changes. There is deliberately no root `/favicon.ico` route, ICO/PNG or apple-touch variant, web manifest, `theme-color`, or dark/light icon: one declared SVG covers current browsers, and the header logo plus the docs-site artwork stay exactly as they are. `TestLayoutDeclaresFavicon` pins the single link, `TestStaticServesFavicon` pins the content type, cache policy, emblem title, and byte-identity with the docs copy, and `TestNoExternalAssets` keeps the asset same-origin (#82) |
| D-62 | Two-character modern golden fixture | `testdata/db-2-chars.xml` is the committed source from a modern FG database (`release="11\|CoreRPG:8"`, CRLF, ~186 KB) with two top-level characters, Fistson (`id-00001`) and Healman (`id-00002`), both level 4. The supplied single-character blocks are raw FG exports, not extractor output — they keep the campaign wrapper, CRLF, and native whitespace — so they live under `testdata/reference/` behind their own `.gitignore` negation with a README that documents them as reference-only (D-63 later reads them as a parity oracle, never as goldens). The real goldens (`expected_character_fistson_4.xml`, `expected_character_healman_4.xml`) were produced by running the current binary on the renamed fixture and are compared byte for byte; the extractor, filter rules, and encoder are unchanged, and `db.xml` plus `expected_character_id-00001_4.xml` stay byte-identical. `TestTwoCharacterCampaignMatchesGoldens` proves document order, IDs, display names, levels, LF-only goldens, and encoder parity, while `TestCLIExtractTwoCharacters` proves the compiled binary writes exactly `db-2-chars_id-00001_4.xml` and `db-2-chars_id-00002_4.xml`, logs both extractions, and leaves stderr empty (#83) |
| D-63 | Reference-export parity | The goldens are produced by the extractor, so `TestTwoCharacterReferenceParity` adds an independent oracle: it parses the supplied FG exports from `testdata/reference/` and compares them with the encoded extraction as ordered `(path, attributes, text)` nodes. Both sides are normalized the same way: whitespace-only text/indentation ignored, `public`/`holder*` dropped, the encoder's `skilllist/id-*/total` elements dropped (with the dropped count asserted equal to the parsed skill count, so the rule cannot hide a missing total), CR/CRLF collapsed to LF, and the `<root>` wrapper ignored. The measured result is 0 missing and 0 changed nodes; the extraction-only nodes are an explicit allowlist with a reason each (`/locked[1]` for both characters, and Healman's `powers/id-00005` second damage action plus its stored `atkmod`/`atkprof`/damage modifiers), all of which exist in `db-2-chars.xml` but not in the export. The allowlist is also checked for stale entries, and the oracle is proven non-vacuous by mutation tests (missing node, changed text, changed attribute, reordered pair, unexplained extra). This corrects #86's count of 29 allowlisted nodes: normalization removes the 10 injected skill totals, so 19 source-only nodes remain. No production code, output format, or golden changes (#86) |
| D-64 | Shared view primitives | Repeated markup in `internal/views` is declared once as exported PascalCase templ components in `buttons.templ`, `panels.templ`, `fields.templ`, `dialogs.templ`, and `characters.templ`, with typed Go props and helpers in `components.go` and a `templ.Attributes` escape hatch for one-off attributes. `Button` covers the primary/secondary/green variants, submit/button/omitted type, `disabled`, an extra `fgce-js-only` class, and htmx/data/aria attributes. `templ.Attributes` sorts keys, so rendered attribute order is deterministic but alphabetic, and `class` never goes in `Attrs`. `Panel`/`ArticlePanel` share `panelContents`, so children reach the body and `PanelTitle` supplies the dialog heading. `Input` always emits `autocomplete="off" spellcheck="false"` and omits empty name/value/placeholder; `StatusItem` wraps `Code` in `<code>` and applies `ValueClass` only when set; `DirectoryList` renders plain links on the browse page and htmx links with a single autofocus row in dialogs. The refactor keeps every class, hook, route, and string and leaves `app.css` and `web/src/js` untouched, so only attribute order and whitespace between flex/grid items may differ. A rendered-page comparison against `main`, normalized for attribute order and inter-element whitespace, proved identical markup, and the 24 buttons, 14 helpers, 7 inputs, 5 panels, 3 dialog shells, directory rows, status rows, character rows, and nav links are all adopted. Generated `*_templ.go` files stay committed and are regenerated with `task generate` (#89) |
| D-65 | Campaign identity rules | A Fantasy Grounds campaign database is defined structurally: well-formed XML, a document element named `<root>` (namespace ignored via `Name.Local`, case-sensitive, so `<ROOT>` is rejected), a `<charsheet>` or `<charsheets>` section, and at least one parsed character under the existing skip rules. `LoadCampaign` owns the policy and returns `ErrNotCampaign` for a missing or wrong document element, an empty file, or a missing section, and `ErrEmptyCampaign` for a section with no entries; both are wrapped with the concrete reason so `errors.Is` works and logs keep the detail. `Parse` stays the permissive streaming primitive: the token loop moved to an unexported `parseDocument` that also reports a `documentInfo` (root name, section seen, visited count), so other callers and parser tests keep their contract. Visitor errors such as duplicate IDs are returned before structural validation, and malformed XML keeps its decoder error instead of being misclassified. The loader maps the sentinels to dedicated 400 copy, the CLI loads and validates the whole campaign before its first write (also rejecting duplicate IDs) and exits 1, and `--serve` validates before binding. No extraction, encoding, filename, golden, or rendered-HTML change (#90) |

No open questions remain. New questions should be added here with a proposed
default before implementation changes.

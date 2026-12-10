# AGENTS.md

## Project
Go CLI + local web UI (`github.com/sdelrio/fg-char-extract`, Go 1.27.4) that reads a Fantasy Grounds `db.xml` and writes one `<campaign>_<ID>_<Level>.xml` per entry under `<charsheet>`/`<charsheets>`.
- Skips tags matching `^(public|holder.*)$`.
- `character.LoadCampaign` rejects XML that is not a Fantasy Grounds campaign (document element `<root>`, a `<charsheet>`/`<charsheets>` section, at least one parsed character) with `ErrNotCampaign`/`ErrEmptyCampaign`; the loader maps them to dedicated 400 copy, and the CLI and `--serve` validate before writing or listening.
- Injects `skilllist` `<total>` = ability bonus + `prof` × `profbonus` through the shared `skillTotal` helper, which also feeds the preview's Skills section.
- Wraps output in `<root version="3.1" release="7|CoreRPG:3"><character>…`.
- `--serve` starts the local UI: `GET /campaign` (loader/campaign info), `GET /` (characters), `POST /campaign`, `GET /load` (switch campaign), `GET /browse`, `GET /characters/{id}`, `GET /characters/{id}/download`, `GET /save-dialog`, `GET /output-dialog`, `POST /filenames` (bulk rename), `POST /extract`, and `POST /download`. The header nav switches between Campaign and Characters using the docs-home link chrome. Non-loopback binds require a startup token; loopback stays token-free. The ZIP download is named `<campaign-stem>-characters.zip` (for example `db-characters.zip`) from the loaded campaign file's basename. A loaded campaign is replaced only with `replace=1` from `/load`; requests without it keep the `409` contract.
- The Characters page has a JavaScript-only roster toolbar: a **Filter characters** search field (name, ID, or class), a **Sort characters** select (document order, name, level, class), a polite live count, **Select shown**, and **Clear**. Filtering only toggles row visibility, sorting only moves the existing rows, and neither resets hidden selections or form state; the empty-filter row offers **Clear filter**. The whole toolbar and empty-filter row are omitted when the campaign has fewer than two characters.
- **Bulk rename…** is a JavaScript-only dialog in the extraction actions (disabled until a row is selected) that expands a `{campaign}`, `{id}`, `{level}`, `{name}` pattern for the selection, previews the first three names, and posts the live form state to `POST /filenames`. The server validates every name with `character.FilenameFromPattern`/`NormalizeFilename` and re-renders the library with selection, edits, directories, output directory, and preview preserved; it never writes or extracts.

## Layout
```
cmd/fg-char-extract/main.go # main + var version (release builds inject it with -X main.version)
internal/cli/               # CLI, Run/parseArgs/usage, exit codes, serve/extract dispatch
internal/character/         # Character, CharacterSkill/skillTotal, Parse/parseDocument/documentInfo, skipElement, Campaign/LoadCampaign/ByID, ErrNotCampaign/ErrEmptyCampaign, Encode, CampaignStem, Filename, NormalizeFilename, WriteFile, WriteToWorkingDir
internal/extract/           # Target, Select, ResolveDir, BuildTargets/BuildDownloadTargets, collision suffixes, Write, Zip, Paths
internal/auth/              # GenerateToken, Authorize, SameOriginRequest, SetSecurityHeaders, RenderUnauthorized
internal/logging/           # New/NewWithOptions, self-contained console Logger, per-stream TTY/NO_COLOR color
internal/server/            # Config, New, Serve, campaign state/replacement, router, handlers (loader, switch, campaign page, browse, preview, extract, download, save dialog, output dialog, bulk rename), static handler, port scan, shutdown
internal/views/             # templ sources + committed *_templ.go: page roots (Layout, Loader, Campaign, Browse,
                            # Library, CharacterList, CharacterDetail, ExtractResult, ErrorPanel) plus shared primitives
                            # in buttons/panels/fields/dialogs/characters .templ with typed props in components.go
web/                        # embed.go (web.Static()) + embedded static tree: tokens.css, app.css, prism.css, bundled app.js, htmx 4.0.2 + version/license, Prism core/markup + version/license, logo, favicon.svg
web/src/js/                 # ESM sources bundled into web/static/js/app.js: app entry, roster, bulk-rename, dialogs, dom, xml, pure filter/sort/filename
package.json, package-lock.json # tracked root npm project: pinned esbuild + @playwright/test
scripts/                    # finish-issue.mjs post-merge cleanup, update-htmx.mjs, archive-release-docs.mjs, build-js.mjs, character-filter/sort/filename + build-js tests, optional ui-smoke/ui-visual browser harnesses
test/e2e/                   # compiled-binary journeys behind the e2e build tag
testdata/                   # db.xml + db-2-chars.xml inputs, expected_character_*.xml goldens, reference/ raw FG blocks (parity oracle, never goldens)
docs-site/                  # Astro 7 + Starlight docs -> GitHub Pages; versioned Canary + archives
                            # (src/lib/docs-versions.json, src/lib/version-url.ts, src/content/versions/) — see docs-site/AGENTS.md
docs-site/LATEST-RELEASE-DEFAULT.md # #55 spike decision record (recommendation only)
.github/workflows/          # PR lint/test/docs, release-please, pages, action-pin check
Taskfile.yml                # canonical task runner
```
Tests live next to the code they cover:
```
internal/character/*_test.go # parse + name capture, encoder golden, filename rules and bulk patterns, file writes, campaign load
internal/extract/*_test.go   # collision suffixes (white-box), directory resolution
internal/auth/*_test.go      # token, authorize, same-origin, security headers, 401 page
internal/logging/*_test.go   # level routing, filtering, duplication, color env and per-stream behavior
internal/server/*_test.go    # router, loader/browse/detail, extraction, ZIP + single-XML download, save/output dialogs, bulk rename, auth wiring; server_internal_test.go is the white-box suite (listener, timeouts, shutdown, startup auth)
internal/views/*_test.go     # rendered components
internal/cli/*_test.go       # parseArgs (white-box), Run exit codes, CLI golden regression
test/e2e/e2e_test.go         # layout guard, version injection, CLI golden, --serve boot, loader POST, token URL
```

## Commands
```
task generate      # regenerate internal/views/*_templ.go (templ v0.3.1118)
task generate-check # fail if generated views are stale or missing
task htmx-update-patch # update vendored htmx to latest patch in the current minor
task htmx-update-minor # update vendored htmx to latest minor in the current major
task htmx-update-major # update vendored htmx to latest major in the current major
task htmx-update-to HTMX_VERSION=x.y.z # pin an exact htmx version
task js-build      # bundle web/src/js into web/static/js/app.js (esbuild)
task js-check      # fail if the committed JavaScript bundle is stale
task build         # generate + dist/fg-char-extract (version via -X main.version; keeps DWARF)
task build-all     # clean + release builds for darwin/amd64, darwin/arm64, windows/amd64, linux/amd64 (stripped, -trimpath)
task test          # generate + go test -v ./...
task test-e2e      # build the binary and run test/e2e (go test -tags e2e ./test/e2e/...)
task ui-smoke      # optional Lightpanda DOM/JS smoke + real-Chrome form POSTs (skips if absent)
task ui-visual     # optional Playwright screenshots at 360/768/1024/1440 (skips if absent)
task docs-screenshots # regenerate the committed Quickstart UI screenshots (Playwright; skips if absent)
task run           # go run ./cmd/fg-char-extract ./testdata/db.xml
task clean         # remove dist/ and generated XML files (db_*.xml, character_*.xml)
task docs-dev      # docs server at :4321/fg-char-extract/
task docs-build    # docs build + link validation + versioned-output guard
task docs-base-surface # report hardcoded docs base-path surface (#55)
task release-docs TAG=fg-char-extract-vX.Y.Z # generate the docs archive for a release tag
task test-scripts  # Node tests for scripts/ and the docs-site link helpers
task gosec         # gosec v2.30.0 via the repo Go toolchain (0 issues required)
```
Use `devbox shell` when Go 1.27.4, Node 24, or Task is missing. `devbox.json` pins Node 24 from `nixpkgs-unstable` (24.22.3 / npm 11.19.1) to match the CI runners, because the stable nixpkgs build ships an older npm that can corrupt `docs-site/package-lock.json`. Run `gofmt` before committing. Node ≥22.23.4 for docs. `templ` is pinned at v0.3.1118; after upgrading it, run `task generate` and commit the regenerated views.

## Testing
Golden-file pattern: encode a character and compare byte-for-byte with `testdata/expected_<output>.xml`; fixtures are addressed relative to the package directory (for example `../../testdata/db.xml`), and CLI tests run in `t.TempDir()` via `t.Chdir()` so nothing is written into the repository.
After an intentional output change: regenerate, inspect, copy to `testdata/expected_...`, rerun `task test`. Add a test for every behavior change.
Two-character coverage uses `testdata/db-2-chars.xml` with the LF goldens `expected_character_fistson_4.xml` and `expected_character_healman_4.xml`; regenerate them by running the binary and copying its output, never by hand-editing. The raw FG blocks in `testdata/reference/` are reference data only, never goldens: `TestTwoCharacterReferenceParity` reads them and compares normalized nodes, with a reasoned allowlist for the nodes only the campaign DB stores.
Tests for a package's public surface use `package <name>_test`; white-box tests (`package <name>`) are only for genuinely unexported helpers. Tests that change the working directory must not call `t.Parallel()`.
Server tests use `httptest` plus injected listeners/port ranges; never assume 8080 is free. After editing a `.templ` file, run `task generate` and commit the regenerated `*_templ.go`; `task generate-check` fails on drift.
After editing `web/src/js/`, run `task js-build` and commit the regenerated `web/static/js/app.js`; `task js-check` and `build-js.test.mjs` fail on drift. Never edit the bundle directly.
Extraction tests use `t.TempDir()`/`t.Chdir()` and check exact bytes, final collision names, ZIP entries, the one-selection ZIP response, single-XML download, and that validation failures write nothing.
`task test-e2e` builds the binary with `-X main.version` and exercises it end to end; the suite is tag-gated so `task test` stays fast, and CI runs both.
`task test-scripts` runs `node --test` on the maintenance scripts, the JavaScript helper and bundle tests, the release docs helpers, and the docs-site link helpers; those tests cover pure helpers and the esbuild bundle only (no `gh`, no browser, no network) and must run under Node 24 so the `.ts` spec is type-stripped natively.
`task gosec` pins gosec v2.30.0 and builds it with the repo's Go toolchain; it must report 0 issues. Every suppression must name its rule and justify it with a `--` reason.
After a manual review, finish a PR-mode issue with `node scripts/finish-issue.mjs <issue>` (or `--pr <number>`). It squash-merges the reviewed PR, closes the issue if needed, removes the `in-progress` label, drops the `blocked_by` edges this issue owned, and syncs `main`; `--dry-run` prints the plan. It needs a clean working tree and refuses `main` as the PR head.
Optional browser checks: `task ui-smoke` uses Lightpanda (CDP) to verify app.js/htmx boot, accessibility labels, the output-directory picker (confirm fills the field, focus returns, no `/extract` request), bulk rename (preview, apply, preserved selection, no extraction), the save dialog, and an extraction write; it skips when `lightpanda` is absent. Lightpanda needs a test-harness `Headers.prototype[Symbol.iterator]` polyfill for htmx 4. When Chrome or Chromium is installed, the same task also drives a real browser through CDP to submit the loader and `Download ZIP` forms natively; that check skips when no Chrome is found. `task ui-visual` uses the Playwright CLI for screenshots at the DESIGN.md widths, writes them to `dist/ui-screenshots/`, and skips when Playwright or its browsers are absent. `task docs-screenshots` uses Playwright to regenerate the committed Quickstart images in `docs-site/public/images/screenshots/` from `testdata/db.xml`; it skips the same way and never runs in CI. Curl remains for HTTP/header checks; neither browser task replaces the Go suite.

## Conventions
- Idiomatic stdlib Go, tabs, ~80–100 cols. Wrap errors with `%w`; log with an
  injected `logging.Logger` (Info/Debug → stdout, Warn/Error → stderr); exit 1
  on failure.
- Use `xml.CopyToken` (decoder buffers are reused); manually escape `&`, `<`, `>` in char data; normalize `\r` → `\n`.
- Preserve XML structure, whitespace and indentation — golden files depend on it.
- Keep library code under `internal/`, grouped by domain; there is no `pkg/`. Export only what another package needs, and keep unexported helpers unexported.
- Custom browser JavaScript lives in `web/src/js/` as ES modules; only the generated, minified `web/static/js/app.js` is served. Add behavior to a cohesive module and import it from the entry instead of adding a new `<script>` or a `window.FGCE*` global.
- Pin `esbuild` exactly in the root `package.json`; run `task js-build` and commit the bundle after source changes. The bundle is generated output like `*_templ.go`, so release builds stay Node-free. The root `package.json`/`package-lock.json` are tracked; refresh them with npm 11.19.1 (the devbox/CI version) so esbuild and Playwright stay reproducible.
- Conventional Commits (`feat|fix|docs|style|refactor|perf|test|build|ci|chore|revert|deps(scope): …`); PR titles are linted too.
- Merge commits are disabled for this repository. Merge PRs with a squash merge (`gh pr merge --squash`); never use a merge commit.
- Pin GitHub Actions to a full 40-char SHA with `# vX.Y.Z`; dependency PRs run `.github/scripts/check-action-pins.sh`.
- Docs: flat pages in `docs-site/src/content/docs/`, register in `astro.config.mjs` sidebar, prefix internal links with `/fg-char-extract/`. Component links resolve through `src/lib/version-url.ts` so archives stay inside their version; archived snapshots live in `src/content/docs/<slug>/` with `src/content/versions/<slug>.json` and are frozen. Use `DocFigure` for screenshots, never a raw `<img>`.

### Security scanning and file I/O
- Run `task gosec` before finishing. Do not rely on a bare `gosec` from devbox: it is built with Go 1.26 and cannot read Go 1.27 export data, so it skips taint/SSA checks. Running `gosec ./..` scans the parent directory and proves nothing.
- `#nosec` is allowed only for verified false positives or intentional behavior. Put the rule and reason on the same line, for example `// #nosec G304 -- campaign path is user-supplied`. `task gosec` enforces both with `-nosec-require-rules -nosec-require-justification`.
- Do not "fix" intentional user-path reads (campaign loading, browse) by confining them to the working directory; annotate them and keep the boundary checks (NUL rejection, regular file/directory checks).
- Never pass a request-derived `dir`/`name` to `os.Create` or `os.WriteFile`. Validate names with `character.NormalizeFilename` and write through `os.OpenRoot(dir)` (`root.Create`, `root.WriteFile`, `root.OpenFile`). `os.Root` also rejects symlinks that escape the destination.
- New files are created with `0o600`. Do not relax this without a documented decision.
- The auth cookie is `HttpOnly` + `SameSite=Strict` but intentionally not `Secure` because the server is HTTP-only. Token redirects must stay relative, same-origin URLs with no scheme or host.

## Current focus
- Phase 5 (token auth, CSRF/origin checks, security headers, CI, docs) is implemented; keep the docs and spec in sync.
- Phase 8 (`cmd/` + `internal/` layout, `testdata/` fixtures, `test/e2e`) is implemented; keep SPEC §9, the layout map above, and the docs-site command examples consistent with it.
- Recently rebuilt the docs site with Fantasy Grounds-themed home sections, branding and art; keep it building and visually consistent.
- Docs are versioned (SPEC D-48): the docs from `main` are labelled Latest and served at `/`, the frozen one-page v0.2 archive sits at `/0.2/`, and a header version dropdown (styled like the nav dropdowns) is the only version signal — there is no “Latest release” chip. `task docs-build` fails if a build rewrites the archived sources. Archive v0.3 only at release time. Spike #55 recommended serving the latest release at `/` with Canary at `/canary/` via a single staged build (SPEC D-49, `docs-site/LATEST-RELEASE-DEFAULT.md`); production stays on D-48 until the follow-up implementation. After a release-please release, `.github/workflows/release-please.yml` opens a docs PR generated from the release tag; merging that PR adds the archive to the switcher (SPEC D-50). Set the optional `RELEASE_DOCS_TOKEN` secret so the bot PR triggers the normal PR checks.
- List badges and previews show each class with its level (`Barbarian 4 / Wizard 3`) and fall back to `Level <total>` when a character has no `<classes>` data (SPEC D-39).
- Goal: polish docs and character-extraction accuracy, then ship through release-please (latest tag `fg-char-extract-v0.2.0`).
- Before finishing: `task generate-check`, `task js-check`, `task test`, `go test -race ./...`, `task test-e2e`, `task test-scripts`, `task gosec`, and `task docs-build` must pass; keep cross-platform builds green.

## License
MIT

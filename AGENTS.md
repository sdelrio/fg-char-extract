# AGENTS.md

## Project
Go CLI + local web UI (`github.com/sdelrio/fg-char-extract`, Go 1.25.7) that reads a Fantasy Grounds `db.xml` and writes one `character_<ID>_<Level>.xml` per entry under `<charsheet>`/`<charsheets>`.
- Skips tags matching `^(public|holder.*)$`.
- Injects `skilllist` `<total>` = ability bonus + `prof` × `profbonus`.
- Wraps output in `<root version="3.1" release="7|CoreRPG:3"><character>…`.
- `--serve` starts the local UI: `GET /` loader/library, `POST /campaign`, `GET /browse`, `GET /characters/{id}`, `GET /characters/{id}/download`, `GET /save-dialog`, `POST /extract`, and `POST /download`. Non-loopback binds require a startup token; loopback stays token-free.

## Layout
```
main.go              # main/mainRun/run, flag parsing, usage, version
parse.go             # Character, parse, skipElement, name capture
output.go            # encodeCharacter, characterFilename, normalizeFilename, writeCharacterFile, writeCharacter
extract.go           # selection, dir/filename validation, collisions, writes, single-XML + XML-or-ZIP selection downloads, extract/download/save-dialog handlers
auth.go              # token generation/auth cookie, Origin checks, CSP/security headers, 401 page
server.go            # Campaign state, loader/browse/preview handlers, router, static tree, port scan, shutdown
web/views/           # templ sources + committed *_templ.go (Layout, Loader, Browse, list/detail, save dialog, result, errors)
web/static/          # embedded tokens.css, app.css, app.js, htmx 4.0.2 + version/license, logo
scripts/             # update-htmx.mjs plus optional ui-smoke/ui-visual browser harnesses
main_test.go         # TestRun, golden-file comparison
main_flags_test.go   # parseArgs, exit codes, version/help/usage
parse_test.go        # parse, name-capture, and visit-error tests
output_test.go       # encodeCharacter, filename, and file-write tests
extract_test.go      # filename rules, collisions, extraction, ZIP, one-selection XML download, single-XML download, save dialog, form markup
server_test.go       # listeners, campaign loading, router, static cache, shutdown
server_phase3_test.go # loader, campaign route, browse, list, detail, fragment negotiation
auth_test.go         # token auth, CSRF/Origin, security headers, path validation
tests/               # db.xml input + expected_character_*.xml golden files
docs-site/           # Astro 7 + Starlight docs -> GitHub Pages (see docs-site/AGENTS.md)
.github/workflows/   # PR lint/test/docs, release-please, pages, action-pin check
Taskfile.yml         # canonical task runner
```

## Commands
```
task generate      # regenerate web/views/*_templ.go (templ v0.3.1020)
task generate-check # fail if generated views are stale or missing
task htmx-update-patch # update vendored htmx to latest patch in the current minor
task htmx-update-minor # update vendored htmx to latest minor in the current major
task htmx-update-major # update vendored htmx to the latest published major
task htmx-update-to HTMX_VERSION=x.y.z # pin an exact htmx version
task build         # generate + dist/fg-char-extract (version via -X main.version)
task build-all     # clean + darwin/amd64, darwin/arm64, windows/amd64, linux/amd64
task test          # generate + go test -v ./...
go test -race ./... # race detector for server/auth state (also run in CI)
task ui-smoke      # optional Lightpanda DOM/JS smoke + real-Chrome form POSTs (skips if absent)
task ui-visual     # optional Playwright screenshots at 360/768/1024/1440 (skips if absent)
task run           # go run . ./tests/db.xml
task clean         # remove dist/ and character_*.xml
task docs-dev      # docs server at :4321/fg-char-extract/
task docs-build    # docs build + internal-link validation
```
Use `devbox shell` when Go 1.25.7 or Task is missing. Run `gofmt` before committing. Node ≥22.23.4 for docs. Do not upgrade templ past v0.3.1020 without raising the Go toolchain (v0.3.1070+ requires Go 1.26).

## Testing
Golden-file pattern: run extraction, then compare byte-for-byte with `tests/expected_<output>.xml`; clean up with `defer os.Remove`.
After an intentional output change: regenerate, inspect, copy to `tests/expected_...`, rerun `task test`. Add a test for every behavior change.
Server tests use `httptest` plus injected listeners/port ranges; never assume 8080 is free. After editing a `.templ` file, run `task generate` and commit the regenerated `*_templ.go`; `task generate-check` fails on drift.
Extraction tests use `t.TempDir()`/`t.Chdir()` and check exact bytes, final collision names, ZIP entries, the one-selection XML response, and that validation failures write nothing.
Optional browser checks: `task ui-smoke` uses Lightpanda (CDP) to verify app.js/htmx boot, accessibility labels, the save dialog, and an extraction write; it skips when `lightpanda` is absent. Lightpanda needs a test-harness `Headers.prototype[Symbol.iterator]` polyfill for htmx 4. When Chrome or Chromium is installed, the same task also drives a real browser through CDP to submit the loader and `Download selection` forms natively; that check skips when no Chrome is found. `task ui-visual` uses the Playwright CLI for screenshots at the DESIGN.md widths, writes them to `dist/ui-screenshots/`, and skips when Playwright or its browsers are absent. Curl remains for HTTP/header checks; neither browser task replaces the Go suite.

## Conventions
- Idiomatic stdlib Go, tabs, ~80–100 cols. Wrap errors with `%w`; log with `slog`; exit 1 on failure.
- Use `xml.CopyToken` (decoder buffers are reused); manually escape `&`, `<`, `>` in char data; normalize `\r` → `\n`.
- Preserve XML structure, whitespace and indentation — golden files depend on it.
- Conventional Commits (`feat|fix|docs|style|refactor|perf|test|build|ci|chore|revert|deps(scope): …`); PR titles are linted too.
- Merge commits are disabled for this repository. Merge PRs with a squash merge (`gh pr merge --squash`); never use a merge commit.
- Pin GitHub Actions to a full 40-char SHA with `# vX.Y.Z`; dependency PRs run `.github/scripts/check-action-pins.sh`.
- Docs: flat pages in `docs-site/src/content/docs/`, register in `astro.config.mjs` sidebar, prefix internal links with `/fg-char-extract/`.

## Current focus
- Phase 5 (token auth, CSRF/origin checks, security headers, CI, docs) is implemented; keep the docs and spec in sync.
- Recently rebuilt the docs site with Fantasy Grounds-themed home sections, branding and art; keep it building and visually consistent.
- Goal: polish docs and character-extraction accuracy, then ship through release-please (latest tag `fg-char-extract-v0.2.0`).
- Before finishing: `task generate-check`, `task test`, `go test -race ./...`, and `task docs-build` must pass; keep cross-platform builds green.

## License
MIT

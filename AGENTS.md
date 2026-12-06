# AGENTS.md

## Project
Go CLI (`github.com/sdelrio/fg-char-extract`, Go 1.25.7, stdlib only) that reads a Fantasy Grounds `db.xml` and writes one `character_<ID>_<Level>.xml` per entry under `<charsheet>`/`<charsheets>`.
- Skips tags matching `^(public|holder.*)$`.
- Injects `skilllist` `<total>` = ability bonus + `prof` × `profbonus`.
- Wraps output in `<root version="3.1" release="7|CoreRPG:3"><character>…`.

## Layout
```
main.go              # main/run, flags, version
parse.go             # Character, parse, skipElement, name capture
output.go            # encodeCharacter, characterFilename, writeCharacterFile, writeCharacter
main_test.go         # TestRun, golden-file comparison
parse_test.go        # parse, name-capture, and visit-error tests
output_test.go       # encodeCharacter, filename, and file-write tests
tests/               # db.xml input + expected_character_*.xml golden files
docs-site/           # Astro 7 + Starlight docs -> GitHub Pages (see docs-site/AGENTS.md)
.github/workflows/   # PR lint/test/docs, release-please, pages, action-pin check
Taskfile.yml         # canonical task runner
```

## Commands
```
task build       # dist/fg-char-extract (version via -X main.version)
task build-all   # clean + darwin/amd64, darwin/arm64, windows/amd64, linux/amd64
task test        # go test -v ./...
task run         # go run main.go ./tests/db.xml
task clean       # remove dist/ and character_*.xml
task docs-dev    # docs server at :4321/fg-char-extract/
task docs-build  # docs build + internal-link validation
```
Use `devbox shell` when Go 1.25.7 or Task is missing. Run `gofmt` before committing. Node ≥22.23.4 for docs.

## Testing
Golden-file pattern: run extraction, then compare byte-for-byte with `tests/expected_<output>.xml`; clean up with `defer os.Remove`.
After an intentional output change: regenerate, inspect, copy to `tests/expected_...`, rerun `task test`. Add a test for every behavior change.

## Conventions
- Idiomatic stdlib Go, tabs, ~80–100 cols. Wrap errors with `%w`; log with `slog`; exit 1 on failure.
- Use `xml.CopyToken` (decoder buffers are reused); manually escape `&`, `<`, `>` in char data; normalize `\r` → `\n`.
- Preserve XML structure, whitespace and indentation — golden files depend on it.
- Conventional Commits (`feat|fix|docs|style|refactor|perf|test|build|ci|chore|revert|deps(scope): …`); PR titles are linted too.
- Pin GitHub Actions to a full 40-char SHA with `# vX.Y.Z`; dependency PRs run `.github/scripts/check-action-pins.sh`.
- Docs: flat pages in `docs-site/src/content/docs/`, register in `astro.config.mjs` sidebar, prefix internal links with `/fg-char-extract/`.

## Current focus
- Recently rebuilt the docs site with Fantasy Grounds-themed home sections, branding and art; keep it building and visually consistent.
- Goal: polish docs and character-extraction accuracy, then ship through release-please (latest tag `fg-char-extract-v0.2.0`).
- Before finishing: `task test` and `task docs-build` must pass; keep cross-platform builds green.

## License
MIT

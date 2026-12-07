# Fantasy Grounds Character Extractor

[![CI](https://github.com/sdelrio/fg-char-extract/actions/workflows/pull-request.yml/badge.svg)](https://github.com/sdelrio/fg-char-extract/actions/workflows/pull-request.yml)
[![Release](https://img.shields.io/github/v/release/sdelrio/fg-char-extract?label=release)](https://github.com/sdelrio/fg-char-extract/releases/latest)
[![License](https://img.shields.io/github/license/sdelrio/fg-char-extract)](LICENSE)

Extract every character sheet from a Fantasy Grounds `db.xml` into standalone XML files — from the command line or a local web UI. One binary, no runtime dependencies.

📚 **Documentation:** <https://sdelrio.github.io/fg-char-extract/>

## Quick start

Download a prebuilt binary for Linux, macOS, or Windows from [Releases](https://github.com/sdelrio/fg-char-extract/releases/latest), or build from source (Go 1.27.4+):

```bash
go build -o fg-char-extract ./cmd/fg-char-extract
```

Point the tool at a campaign file (omit the path to read `./db.xml`):

```bash
./fg-char-extract "/path/to/campaign/db.xml"
```

Every `<charsheet>` entry becomes `<campaign>_<ID>_<Level>.xml` in the working directory, for example `db_id-00001_5.xml`. `<public>` and `<holder*>` metadata is dropped, and each `skilllist` total is recomputed from the ability bonus and proficiency.

## Web UI

```bash
./fg-char-extract --serve "/path/to/campaign/db.xml"
```

![Library view with a character preview](docs-site/public/images/screenshots/quickstart-library.png)

Browse the campaign, preview sheets with syntax highlighting, edit output filenames, extract to disk, or download the selection as a ZIP. The UI binds the first free port in `127.0.0.1:8080–9090`. Binding a non-loopback address prints a one-time authenticated URL, and every route requires that token.

## Development

```bash
task test       # unit and golden-file tests
task build      # local binary with DWARF symbols
task build-all  # stripped release binaries for Linux, macOS, and Windows
```

The entry point is `cmd/fg-char-extract`; domain and HTTP code live under `internal/`; fixtures are in `testdata/`. `templ` views are generated and committed, so a fresh checkout builds without extra tooling. The `task` commands come from [Task](https://taskfile.dev/); `go build` and `go test` work without it.

## License

MIT

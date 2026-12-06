# Fantasy Grounds Character Extractor

A Go tool to extract character sheets from a Fantasy Grounds `db.xml` file into individual XML files.

📚 **Documentation:** <https://sdelrio.github.io/fg-char-extract/>

## Description

This tool reads a `db.xml` file (typically found in Fantasy Grounds campaign folders), parses the `<charsheet>` section, and extracts each character into its own file named `<campaign>_<ID>_<Level>.xml`, where `<campaign>` is the input file's basename (usually `db`).

It filters out sensitive or unnecessary tags like `<public>` and `<holder>` information during extraction.

## Setup & Usage

1.  **Build the tool:**
    ```bash
    go build -o fg-char-extract ./cmd/fg-char-extract
    ```
    Go 1.27.4+ is required. Generated `templ` views are committed, so a fresh
    checkout builds without extra tooling.

2.  **Run extraction:**
    Place your `db.xml` file in the same directory as the executable (or run from the directory containing `db.xml`).
    ```bash
    ./fg-char-extract
    ```

3.  **Output:**
    The tool will generate XML files in the current directory, for example:
    - `db_id-00001_5.xml`
    - `db_id-00002_3.xml`

## Development

- **Language:** Go 1.27.4+
- **Runtime:** single binary with no external runtime services; `templ` generates the embedded web views at build time
- **Layout:** the entry point is `cmd/fg-char-extract`; library code lives under `internal/`; test fixtures live in `testdata/`
- **Web UI:** `./fg-char-extract --serve testdata/db.xml` starts the local UI on the first free port in `127.0.0.1:8080–9090`. Load or browse a campaign, preview sheets, download one sheet as XML, choose characters, edit filenames, extract to disk, and download the selection as a ZIP (even for one character).
- **Non-loopback access:** binding an address such as `--addr 0.0.0.0:8080` prints one authenticated URL; open it to set the session cookie. Without the token every route, including static assets, returns `401`.

## License

MIT

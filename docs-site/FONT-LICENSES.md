# Font Licenses

The documentation site uses two web fonts, both loaded from the Google Fonts API
(`docs-site/astro.config.mjs`). Both are free for commercial use under the
[SIL Open Font License 1.1](https://openfontlicense.org/).

## Poppins

- **Used for:** headings, the header/footer wordmark, and other display text
  (`--fg-font-heading`).
- **Weights loaded:** 400, 700, 900 plus 400/700 italic.
- **Designer:** Jonny Pinhorn / Indian Type Foundry.
- **License:** SIL Open Font License 1.1 (OFL-1.1).
- **License text:** <https://github.com/google/fonts/blob/main/ofl/poppins/OFL.txt>
- **Notes:** Free for personal and commercial use, embedding, modification, and
  redistribution. "Poppins" is a Reserved Font Name, so modified versions may
  not be distributed under that name.

## Lato

- **Used for:** body copy, navigation, and documentation text
  (`--fg-font-body`, which is also mapped to Starlight's `--sl-font`).
- **Weights loaded:** 300, 400, 700, 900 plus 400/700 italic.
- **Designer:** Łukasz Dziedzic.
- **License:** SIL Open Font License 1.1 (OFL-1.1).
- **License text:** <https://github.com/google/fonts/blob/main/ofl/lato/OFL.txt>
- **Notes:** Free for personal and commercial use, embedding, modification, and
  redistribution. "Lato" is a Reserved Font Name.

## Monospace

Code blocks use the operating-system monospace stack
(`SFMono-Regular`, Menlo, Monaco, Consolas, monospace) via `--sl-font-mono`.
These fonts are not bundled with the site, so no license obligations apply.

## Redistribution

When serving the fonts through the Google Fonts API or a package such as
`@fontsource`, the font license is handled by the provider. If the font files are
ever self-hosted or committed to this repository, include the corresponding
`OFL.txt` next to the font files.

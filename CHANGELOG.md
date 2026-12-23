# Changelog

## [1.1.0](https://github.com/sdelrio/fg-char-extract/compare/fg-char-extract-v1.0.0...fg-char-extract-v1.1.0) (2026-12-23)


### Features

* **loader:** reject XML files that are not Fantasy Grounds campaigns ([#90](https://github.com/sdelrio/fg-char-extract/issues/90)) ([#92](https://github.com/sdelrio/fg-char-extract/issues/92)) ([7de1613](https://github.com/sdelrio/fg-char-extract/commit/7de16132e9a1e00aa459318d6951f4d6bb1196a1))


### Dependencies

* **gomod:** bump golang.org/x/term from 0.48.0 to 0.49.0 ([#96](https://github.com/sdelrio/fg-char-extract/issues/96)) ([92b701a](https://github.com/sdelrio/fg-char-extract/commit/92b701a3672fd111c3f202253c8fe03041162e92))

## [1.0.0](https://github.com/sdelrio/fg-char-extract/compare/fg-char-extract-v0.3.0...fg-char-extract-v1.0.0) (2026-12-07)


### ⚠ BREAKING CHANGES

* the next release is the first stable major (1.0.0). This empty commit only steers release-please; it changes no code or docs.

### Features

* **preview:** show computed skill totals on the character sheet ([#73](https://github.com/sdelrio/fg-char-extract/issues/73)) ([#76](https://github.com/sdelrio/fg-char-extract/issues/76)) ([ee4e514](https://github.com/sdelrio/fg-char-extract/commit/ee4e514676660a24019a07e6adc8cf3aae708065))
* **server:** switch campaigns without restarting the server ([#74](https://github.com/sdelrio/fg-char-extract/issues/74)) ([#77](https://github.com/sdelrio/fg-char-extract/issues/77)) ([1c2f8ce](https://github.com/sdelrio/fg-char-extract/commit/1c2f8cea814a3c1a1067dd98a390cc3a68f03dd3))
* **ui:** add roster filter and bulk selection ([#72](https://github.com/sdelrio/fg-char-extract/issues/72)) ([d6eba67](https://github.com/sdelrio/fg-char-extract/commit/d6eba6734c76700fb9607b630ead7c4136c7a73a))
* **ui:** apply filename patterns to selected characters ([#80](https://github.com/sdelrio/fg-char-extract/issues/80)) ([b11c81a](https://github.com/sdelrio/fg-char-extract/commit/b11c81a148790418b445deed9bc3ed3d3b7fd5f2))
* **ui:** pick the global output directory ([#79](https://github.com/sdelrio/fg-char-extract/issues/79)) ([77ca179](https://github.com/sdelrio/fg-char-extract/commit/77ca1791119a4ee6e9fc2ba84130a7362b925ce7))
* **ui:** ship the branded favicon ([#82](https://github.com/sdelrio/fg-char-extract/issues/82)) ([#84](https://github.com/sdelrio/fg-char-extract/issues/84)) ([668b697](https://github.com/sdelrio/fg-char-extract/commit/668b69727336e69b4ab8a24a1376cc42263650d4))
* **ui:** sort the character roster ([#78](https://github.com/sdelrio/fg-char-extract/issues/78)) ([b5ea6a4](https://github.com/sdelrio/fg-char-extract/commit/b5ea6a46e63dac60a8a87ed7d9bfacc232abc7ba))


### Bug Fixes

* **cli:** show the short release version ([#71](https://github.com/sdelrio/fg-char-extract/issues/71)) ([4d11840](https://github.com/sdelrio/fg-char-extract/commit/4d11840ddb22cb6368ce99f036f79d5d281ef25a))
* **ui:** hide roster toolbar for single-character campaigns ([#78](https://github.com/sdelrio/fg-char-extract/issues/78)) ([b8769f1](https://github.com/sdelrio/fg-char-extract/commit/b8769f1662b566e655bd535f2d6cb1e8731e4cec))
* **ui:** hide sort control for single-character rosters ([#78](https://github.com/sdelrio/fg-char-extract/issues/78)) ([8148eab](https://github.com/sdelrio/fg-char-extract/commit/8148eabc37ca50fb0f5977a3e14727f7c96777d2))


### Build System

* **release:** include build commits in release notes ([#68](https://github.com/sdelrio/fg-char-extract/issues/68)) ([644e261](https://github.com/sdelrio/fg-char-extract/commit/644e261cfa7b1ef142b7fb1e1c12a77c3e856a56))
* **release:** shrink the release binary by 38% ([#67](https://github.com/sdelrio/fg-char-extract/issues/67)) ([c23695b](https://github.com/sdelrio/fg-char-extract/commit/c23695bdb0edd307c3321dc00496c890a995a650))
* **ui:** bundle custom JavaScript with esbuild ([#81](https://github.com/sdelrio/fg-char-extract/issues/81)) ([ffaae9a](https://github.com/sdelrio/fg-char-extract/commit/ffaae9a47965ea27b12e27cd22f437c2bcac031f))


### Miscellaneous Chores

* prepare the 1.0.0 release ([ed946bf](https://github.com/sdelrio/fg-char-extract/commit/ed946bfcfbbad2c3a7c5a5973ed861254ed4df16))

## [0.3.0](https://github.com/sdelrio/fg-char-extract/compare/fg-char-extract-v0.2.0...fg-char-extract-v0.3.0) (2026-12-07)


### Features

* **character:** use campaign basename for default filenames ([#38](https://github.com/sdelrio/fg-char-extract/issues/38)) ([#44](https://github.com/sdelrio/fg-char-extract/issues/44)) ([a5a09b5](https://github.com/sdelrio/fg-char-extract/commit/a5a09b5fdcadf8ea5fe6ca34f8e2e4bc80470570))
* **docs:** add Astro Starlight documentation site ([#10](https://github.com/sdelrio/fg-char-extract/issues/10)) ([7f843d6](https://github.com/sdelrio/fg-char-extract/commit/7f843d60764c7690ff7b3390f63ae94dc4119102))
* **docs:** rebuild home page with Fantasy Grounds-style sections ([#19](https://github.com/sdelrio/fg-char-extract/issues/19)) ([5b278f1](https://github.com/sdelrio/fg-char-extract/commit/5b278f189b0bfd7005b4ce4816a5f5cd91040c3a))
* **download:** name ZIP after the campaign file ([#41](https://github.com/sdelrio/fg-char-extract/issues/41)) ([#46](https://github.com/sdelrio/fg-char-extract/issues/46)) ([0795423](https://github.com/sdelrio/fg-char-extract/commit/07954230678bd2b8b2a4c79ad31b4abb8168d5c7))
* **release:** automate release docs archive PR ([#65](https://github.com/sdelrio/fg-char-extract/issues/65)) ([7ac4817](https://github.com/sdelrio/fg-char-extract/commit/7ac48173f063eb385153d09fc340ef43f7960ca5))
* **server:** add --serve skeleton, port fallback, and templ tooling ([#21](https://github.com/sdelrio/fg-char-extract/issues/21)) ([bb45376](https://github.com/sdelrio/fg-char-extract/commit/bb4537677542df32d993dbfeb341d749b2bd749f))
* **server:** add --serve skeleton, port fallback, and templ tooling ([#21](https://github.com/sdelrio/fg-char-extract/issues/21)) ([2a248ae](https://github.com/sdelrio/fg-char-extract/commit/2a248ae3c453f559e094e695812a62dd01501eb2))
* **server:** add campaign loader, browse, and preview ([#22](https://github.com/sdelrio/fg-char-extract/issues/22)) ([#27](https://github.com/sdelrio/fg-char-extract/issues/27)) ([f85d4d9](https://github.com/sdelrio/fg-char-extract/commit/f85d4d91ba58ab6268388fcda1e60e371390bfc2))
* **server:** add editable filenames, extraction, and ZIP download ([#23](https://github.com/sdelrio/fg-char-extract/issues/23)) ([#28](https://github.com/sdelrio/fg-char-extract/issues/28)) ([76df013](https://github.com/sdelrio/fg-char-extract/commit/76df013505db9c00199a3f7b64ccb3ee25c5a6af))
* **server:** add single-character XML download ([#31](https://github.com/sdelrio/fg-char-extract/issues/31)) ([#34](https://github.com/sdelrio/fg-char-extract/issues/34)) ([c0a0abf](https://github.com/sdelrio/fg-char-extract/commit/c0a0abf330f5ffda9c37d0e29bd5668ddb96e425))
* **server:** add token auth and security hardening ([#24](https://github.com/sdelrio/fg-char-extract/issues/24)) ([#29](https://github.com/sdelrio/fg-char-extract/issues/29)) ([b4af0e3](https://github.com/sdelrio/fg-char-extract/commit/b4af0e32fb277043ef15be7838db0cb6c3b34f8e))
* **ui:** enrich character preview and add XML highlighting ([5430a83](https://github.com/sdelrio/fg-char-extract/commit/5430a839a9a9ac313eebbb4fded4ef5a50c4c851))
* **views:** show class and per-class levels ([#37](https://github.com/sdelrio/fg-char-extract/issues/37)) ([#45](https://github.com/sdelrio/fg-char-extract/issues/45)) ([437bc69](https://github.com/sdelrio/fg-char-extract/commit/437bc69fd606decbb8dd76cced7cd60e03e54879))
* **views:** show signed PROF bonus in the preview ([#36](https://github.com/sdelrio/fg-char-extract/issues/36)) ([#43](https://github.com/sdelrio/fg-char-extract/issues/43)) ([9a33689](https://github.com/sdelrio/fg-char-extract/commit/9a3368921311ca955a077f6d6d11f86d4c7b2349))


### Bug Fixes

* **auth:** keep native form POSTs same-origin ([#30](https://github.com/sdelrio/fg-char-extract/issues/30)) ([#33](https://github.com/sdelrio/fg-char-extract/issues/33)) ([beda38a](https://github.com/sdelrio/fg-char-extract/commit/beda38a5080d3e9654eda1023321c1c3cf4d6614))
* **ci:** ignore dependabot commits in commitlint ([2216e50](https://github.com/sdelrio/fg-char-extract/commit/2216e5063f94ab5f4aa2f93c9be5c9d8cab0fdcb))
* **download:** keep ZIP for one-character selection ([#32](https://github.com/sdelrio/fg-char-extract/issues/32)) ([#35](https://github.com/sdelrio/fg-char-extract/issues/35)) ([c9e660b](https://github.com/sdelrio/fg-char-extract/commit/c9e660bd14277c2bf73c01935e95a69e98d7d907))
* **security:** clear gosec findings ([#52](https://github.com/sdelrio/fg-char-extract/issues/52)) ([8b7c993](https://github.com/sdelrio/fg-char-extract/commit/8b7c99370054b4c54d7f2a63372f59c563141e66))

## [0.2.0](https://github.com/sdelrio/fg-char-extract/compare/fg-char-extract-v0.1.1...fg-char-extract-v0.2.0) (2026-03-09)


### Features

* add version support for CLI and build process ([276c9e7](https://github.com/sdelrio/fg-char-extract/commit/276c9e7eb97203132577631e5af4797efc3f57f4))
* **ci:** add GitHub Actions workflow summaries ([d568012](https://github.com/sdelrio/fg-char-extract/commit/d568012a84890e6dfd7443258b1179b0085b1f37))
* **ci:** add release-please status summary to workflow ([8ae16b7](https://github.com/sdelrio/fg-char-extract/commit/8ae16b7059e094d89b69195c6911630ea5370999))

## [0.1.1](https://github.com/sdelrio/fg-char-extract/compare/fg-char-extract-v0.1.0...fg-char-extract-v0.1.1) (2026-03-08)


### Bug Fixes

* **ci:** update release-please-action to googleapis namespace ([69742bf](https://github.com/sdelrio/fg-char-extract/commit/69742bf53135dc55bac7a3d8bdf647a25ff15ccf))
* move initial-version into packages config for release-please ([ebd04b1](https://github.com/sdelrio/fg-char-extract/commit/ebd04b128050b81bfc806b24c3c786a5aa620745))

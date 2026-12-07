---
description: Research 1–3 new features and refine them into GitHub issue specs
---

Find 1–3 new features to implement in this repository, preferably in the UI.
Arguments: `$ARGUMENTS` (optional focus, for example `ui only` or `onboarding`).

This command produces **issue specs only**. Do not edit product code, and do not
create issues until the user approves the proposals.

## 1. Understand the product first

Read, without editing:

- `SPEC.md`: purpose, FR/NFR rows, acceptance scenarios, phases, and decision log.
- `AGENTS.md` and `DESIGN.md`: layout, commands, accessibility, and design rules.
- `internal/views/*.templ`, `internal/server/*.go`, `web/static/js/app.js`, and
  `web/static/css/app.css` to see what the UI already does.
- `docs-site/src/content/docs/` for documented behavior.
- `gh issue list --state open --limit 100` plus recent closed issues, so the
  proposal does not duplicate work.

Note the next free requirement IDs before proposing:

```bash
grep -o "FR-[0-9]*" SPEC.md | sort -t- -k2 -n | tail -1
grep -o "NFR-[0-9]*" SPEC.md | sort -t- -k2 -n | tail -1
grep -o "API-[0-9]*" SPEC.md | sort -t- -k2 -n | tail -1
grep -o "D-[0-9]*" SPEC.md | sort -t- -k2 -n | tail -1
```

## 2. Ask before proposing

Use the `question` tool and do not guess. Ask until you are about 95% sure:

1. **Primary user**: GM managing a roster / player exporting one sheet / both.
2. **Scope**: UI only / UI plus small server or domain changes / anything.
3. **Effort ceiling** per feature: small / small–medium / medium or larger.
4. **Issue format**: full SDD-style spec / lightweight brief / one deep plus two
   brief.

If `$ARGUMENTS` already answers one of these, skip that question and state which
answer you used.

## 3. Propose 1–3 features

For each feature, write a copy-paste-ready GitHub issue with:

- **Title**: Conventional Commit style, for example `feat(ui): …`.
- **Problem**: the user pain and the current behavior.
- **Proposed behavior**: numbered and concrete, including empty and error states,
  keyboard and screen-reader behavior, and progressive enhancement.
- **Acceptance criteria**: checkboxes that map to automated tests where possible.
- **Technical notes**: the files, routes, and data structures likely to change.
- **SPEC updates**: the next FR/NFR/API/D IDs to add or amend.
- **Out of scope** and **estimate and risk**.

Order the proposals by value per unit of effort. Prefer UI work when it fits.

Constraints:

- No new production dependencies; the app stays one binary.
- Do not break the no-JavaScript path.
- Keep `testdata/expected_character_id-00001_4.xml` byte-identical unless the
  feature explicitly changes output.
- Spec-first: every proposal names the specification change it needs.

## 4. Stop for review

Show the specs and wait. Do not create issues or touch files until the user picks
the ones to keep.

When approved, create them with the repository conventions:

```bash
gh issue create --title "<title>" --body-file <file> --label enhancement
```

Report the issue numbers and URLs, plus the requirement IDs each one reserves.
Never start implementing the features in the same run.

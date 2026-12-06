---
description: Implement the next unblocked GitHub issue (or the one passed), optionally opening a PR
---

Implement a GitHub issue in this repository. Arguments: `$ARGUMENTS`.

Supported forms:

```text
/implement-issue                 # next unblocked issue, push to current branch
/implement-issue 20              # explicit issue, push to current branch
/implement-issue --pr            # next unblocked issue, open a PR
/implement-issue 20 --pr         # explicit issue, open a PR
/implement-issue --pr 20         # same
/implement-issue https://github.com/sdelrio/fg-char-extract/issues/20 --pr
```

Set `PR_MODE=true` when `$ARGUMENTS` contains `--pr`; remove that token before
parsing the issue. Treat the remaining text as an issue number (`20`, `#20`) or
a GitHub issue URL.

## 1. Resolve the issue

- Determine the repo and keep it in `repo` for the commands below:
  ```bash
  repo="$(gh repo view --json nameWithOwner -q .nameWithOwner)"
  ```
- Confirm the working tree is clean with `git status --porcelain`. If it is not,
  stop and report the files; do not stash or discard user work.
- If the remaining argument contains an issue number or URL, use that issue. Set
  `N` to its number and run
  `gh issue view "$N" --json number,title,body,labels,state`.
- If the issue is closed, stop and report it.
- If an explicit issue still has open blockers, say so and continue only because
  the user explicitly selected it.
- If no issue number was supplied:
  - List open issues not labeled `in-progress`:
    ```bash
    gh issue list --state open --limit 100 \
      --json number,title,labels \
      --jq '.[] | select([.labels[].name] | index("in-progress") | not) | .number' \
      | sort -n
    ```
  - For each candidate in ascending order, check for open blockers:
    ```bash
    gh api "repos/$repo/issues/$n/dependencies/blocked_by" \
      --jq '[.[] | select(.state == "open")] | length'
    ```
  - Pick the first issue whose count is `0`. Set `N` to that number.
  - If none is eligible, stop and report that every open issue is blocked or in
    progress. Do not guess.
- Read the issue body, `SPEC.md`, `DESIGN.md`, `AGENTS.md`, and any files the
  issue references. Show the chosen issue, whether `PR_MODE` is on, and a short
  implementation plan before editing.

## 2. Mark the issue in progress

```bash
gh label create "in-progress" --color "fbca04" \
  --description "Implementation in progress" 2>/dev/null || true
gh issue edit "$N" --add-label "in-progress"
```

Do not remove dependency edges yet.

## 3. Implement with TDD

Treat `SPEC.md` as the source of truth. Update it in the same change:

- check off the phase tasks in §9;
- update requirements, acceptance scenarios, tests, and the decision log when
  behavior or an implementation choice changes;
- keep `DESIGN.md`, `AGENTS.md`, and `docs-site/AGENTS.md` consistent.

Do not close the issue unless `SPEC.md` changed. If `PR_MODE=true`, create a
branch named `issue-<N>-<short-slug>` before editing; otherwise work on the
current branch when it is clean. If `main` is protected, set `PR_MODE=true` and
create that branch before editing.

### 3.1 Write the test first

For every requirement or acceptance scenario in the issue, add or update the
test **before** writing production code:

| Area | Test style |
| --- | --- |
| Parser / encoder | Table-driven Go tests + golden file |
| Filenames / collisions | Table-driven Go tests |
| HTTP handlers / auth / ports | `httptest`, middleware tests, injected small port range |
| templ views | Render component to a buffer; assert escaped output and key markup |
| Extraction / ZIP | `t.TempDir()` + `t.Chdir()`; assert bytes, names, no partial writes |

- Run the new test(s) and confirm they fail for the expected reason. Record the
  command and a short failure summary as the red step. A compile failure caused
  by a deliberately missing new API counts as red; note that explicitly.
- If a change genuinely cannot be tested (docs, config, static CSS), state why
  and use the closest check (`task docs-build`, rendered-markup test, or the
  manual checklist). Do not silently skip testing.
- Map each new test to its requirement ID or acceptance scenario where possible.

### 3.2 Then write the code

- Implement the minimum production code needed to make the red tests pass.
- Run the targeted tests until green, then refactor without changing behavior.
- No new production behavior without a corresponding test.
- Keep `testdata/expected_character_id-00001_4.xml` byte-identical unless the issue
  explicitly changes output.

### 3.3 Full verification

Run the checks that exist in this repo:

```bash
gofmt -l .
go vet ./...
task test
task build
```

`gofmt -l .` must print nothing. If defined, also run `task generate-check`,
`go test -race ./...`, and `task docs-build`. Never use `--no-verify`,
force-push, or skip hooks.

If a check fails or the scope is incomplete, leave the issue open and
`in-progress`, then report exactly what remains. Do not commit a broken state.

## 4. Commit and push

- Confirm `SPEC.md` is in the staged diff. If not, stop and update it first.
- Confirm every new behavior has a test and the suite is green. The final commit
  may contain tests and code together, but never push a red state. If splitting
  commits, do not leave a pushed commit whose tests fail.
- Use Conventional Commits and reference the issue, for example:
  `feat(server): add --serve skeleton (#21)`.
- Commit the change.

### If `PR_MODE=true`

```bash
branch="$(git branch --show-current)"
test "$branch" != "main"   # never push a PR branch as main
git push -u origin "$branch"
gh pr create --base main --head "$branch" \
  --title "$(git log -1 --format=%s)" \
  --body "Closes #$N

Implements the scope in #$N.

- SPEC.md updated
- Tests added/updated and passing
- Checks: <list the commands and results>"
```

Leave the issue open with `in-progress`; do not remove dependency edges. The PR
body's `Closes #N` closes the issue when the PR merges, and dependency cleanup
is deferred until then (§5.2).

### If `PR_MODE=false`

- Push the current branch.
- If the push is rejected because the branch is protected, move the commit to a
  feature branch, push it, and open a PR exactly as above:
  ```bash
  git switch -c "issue-$N-<short-slug>"
  branch="$(git branch --show-current)"
  git push -u origin "$branch"
  ```
  Then create the PR with the same `gh pr create` command, leave the issue open
  and `in-progress`, and skip §5.1 until merge.
- If the push succeeds, continue to §5.1.

## 5. Close and clean up dependencies

### 5.1 Direct-push mode

Run this only when `PR_MODE=false`, the direct push succeeded, and all checks
pass.

```bash
# Remove the blocked_by edge from every issue this one blocks.
blocker_id="$(gh api "repos/$repo/issues/$N" --jq .id)"
for blocked in $(gh api "repos/$repo/issues/$N/dependencies/blocking" --jq '.[].number'); do
  gh api --method DELETE \
    "repos/$repo/issues/$blocked/dependencies/blocked_by/$blocker_id"
done

gh issue edit "$N" --remove-label "in-progress"
gh issue close "$N" --reason completed \
  --comment "Implemented in <commit-or-PR>. SPEC.md updated."
```

Verify the cleanup:

```bash
gh api "repos/$repo/issues/$N/dependencies/blocking" --jq '.[].number'
# Every dependent issue should now report no open blocker from this issue.
```

### 5.2 After a `--pr` merge

Do not run this before the PR is merged. Once merged, GitHub closes the issue
through `Closes #N`; then remove the dependency edges and the label:

```bash
blocker_id="$(gh api "repos/$repo/issues/$N" --jq .id)"
for blocked in $(gh api "repos/$repo/issues/$N/dependencies/blocking" --jq '.[].number'); do
  gh api --method DELETE \
    "repos/$repo/issues/$blocked/dependencies/blocked_by/$blocker_id"
done

gh issue edit "$N" --remove-label "in-progress"
```

If the PR is still open, leave the issue and dependencies untouched.

## 6. Report

Return:
- issue number and title
- mode: direct push or PR
- commit hash and/or PR URL
- tests added/updated, plus the red command/failure and green result
- checks run and their result
- SPEC.md sections updated
- issue state: closed, or open waiting for PR merge
- dependent issues whose `blocked_by` edge was removed (direct mode only)
- anything intentionally left out of scope

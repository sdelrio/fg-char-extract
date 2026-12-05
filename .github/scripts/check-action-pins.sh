#!/usr/bin/env bash
#
# Fails when a GitHub Actions reference is not pinned to a full commit SHA with
# the release version in a comment on the same line, for example:
#
#   uses: actions/checkout@d23441a48e516b6c34aea4fa41551a30e30af803 # v6.1.0
#
# Local actions (./path) and Docker actions (docker://...) are ignored.
set -euo pipefail

sha_regex='^[0-9a-fA-F]{40}$'
comment_regex='^# v?[0-9]+([.][0-9]+)*([-+][0-9A-Za-z.-]+)?$'
failed=0

while IFS= read -r file; do
  line_no=0
  while IFS= read -r line || [[ -n "$line" ]]; do
    line_no=$((line_no + 1))

    if [[ ! "$line" =~ ^[[:space:]]*(-[[:space:]]+)?uses:[[:space:]]*(.*)$ ]]; then
      continue
    fi

    rest="${BASH_REMATCH[2]}"
    ref="${rest%%[[:space:]]*}"
    comment="${rest#"$ref"}"
    # Trim leading and trailing whitespace from the comment.
    comment="${comment#"${comment%%[![:space:]]*}"}"
    comment="${comment%"${comment##*[![:space:]]}"}"

    case "$ref" in
      ./* | docker://*)
        continue
        ;;
    esac

    target="${ref%@*}"
    version="${ref##*@}"

    if [[ "$ref" != *"@"* || ! "$version" =~ $sha_regex ]]; then
      echo "::error file=$file,line=$line_no::'$target' must be pinned to a full 40-character commit SHA"
      failed=1
      continue
    fi

    if [[ ! "$comment" =~ $comment_regex ]]; then
      echo "::error file=$file,line=$line_no::'$target' must include its version in a same-line comment, e.g. '# v1.2.3'"
      failed=1
    fi
  done < "$file"
done < <(find .github -type f \( -name '*.yml' -o -name '*.yaml' \) | sort)

if [[ "$failed" -ne 0 ]]; then
  echo "Pin GitHub Actions to a full commit SHA and keep the version in a comment on the same line."
  exit 1
fi

echo "All GitHub Actions references are pinned to a commit SHA with a version comment."

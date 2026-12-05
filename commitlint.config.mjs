const dependabot = /dependabot\[bot\]/;

export default {
  extends: ["@commitlint/config-conventional"],
  rules: {
    "type-enum": [
      2,
      "always",
      [
        "build",
        "chore",
        "ci",
        "docs",
        "feat",
        "fix",
        "perf",
        "refactor",
        "revert",
        "style",
        "test",
        "deps",
      ],
    ],
  },
  // Dependabot commits contain auto-generated bodies with long, unwrappable
  // URLs and release notes. Skip them; their PR titles are still validated by
  // the lint-pr-title job.
  ignores: [(message) => dependabot.test(message)],
};

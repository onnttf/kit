# AGENTS.md

## Before editing

- Check each target path for local instructions. In the same directory,
  `AGENTS.override.md` takes precedence over `AGENTS.md`.
- Review `git status --short`, `git diff` and `git diff --cached`. Inspect
  untracked files and preserve unrelated work.
- Find the affected [packages and checks](README.md#packages). Read the
  implementation, tests and callers. Identify which public behavior should
  change and which guarantees must hold.

## Repository workflow

Work from the module root. Follow every applicable row.

| Change | Read first |
| --- | --- |
| Public behavior or dependencies | [Library design](CONTRIBUTING.md#library-design) and [downstream compatibility](CONTRIBUTING.md#downstream-compatibility) |
| Go implementation or tests | [Go style](CONTRIBUTING.md#go-style) and [errors](CONTRIBUTING.md#errors) |
| Documentation or instructions | [Documentation ownership](CONTRIBUTING.md#documentation) |

Write code and documentation in English. Preserve Chinese localization,
input handling and test data. Keep licenses and required directives intact.

## Before finishing

- Run the [applicable checks](CONTRIBUTING.md#verification). Use isolated
  resources and synthetic credentials. Keep tests off live delivery endpoints.
- Review the [final diff and new files](CONTRIBUTING.md#final-review).
  Rerun affected checks after fixes.
- Report behavior and compatibility changes, results and any gaps with reasons.

# Contributing

Use the Go version specified in [go.mod](go.mod) or newer.
Run checks from the repository root.

## Library design

Keep each package focused on its public contract. Validate and transform
data only as that contract requires. Preserve caller-provided content and
underlying errors. Leave logging, redaction, retries and alerts to callers.

Use downstream code to check compatibility. Before adding an option, type
or abstraction, identify the concrete problem it solves within the package.

Prefer the standard library. Keep dependencies explicit and changes local
to the package that owns the behavior. Set defaults at public entry points.

## Go style

Use the Go standard library as a reference for naming and control flow.
Choose short names in small scopes and name longer-lived values by their
role. Follow established capitalization for initialisms and keep receiver
names consistent within a type. Use early returns. Name intermediate
values when they clarify construction, ownership or cleanup. Return a
call's results directly when no further handling is needed. Extract helpers
when they clarify responsibilities or remove meaningful duplication.

## Errors

Preserve error identity for callers and include enough context to diagnose
a failure.

- Prefix diagnostics with the package and operation or error category.
  Add relevant details as `key=value` and quote free-form string values.
- Preserve useful causes with `%w`. Use `errors.Is` for error identity and
  `errors.AsType` for typed details. Treat error text as diagnostic output, not
  a machine-readable format or a metric label.
- Avoid repeating data already supplied by the underlying error.

## Documentation

Keep one authoritative description of each rule. Link to it from other pages.

| Reader's question | Update |
| --- | --- |
| Which package should I use and how do I check it? | [Package index](README.md#packages) |
| What does a caller observe? | The package's README, examples and tests |
| Which design rules and checks apply across packages? | This guide |
| How should an agent navigate this repository? | [AGENTS.md](AGENTS.md) |

When a contract changes, update its examples and tests together. Describe
any compatibility impact and what callers can safely repeat after failure.
Keep package-specific details with the package. Link new packages and
their checks from the index.

## Verification

Combine the applicable rows. For documentation-only edits, start with
[documentation checks](#documentation-checks).

| Change | Checks |
| --- | --- |
| Go code, tests or dependencies | [Go checks](#go-changes) |
| Observable behavior | [Behavior checks](#behavior-changes) and [downstream compatibility](#downstream-compatibility) |
| Markdown | [Documentation checks](#documentation-checks) |
| Agent guidance | [Documentation checks](#documentation-checks) and [instruction checks](#agent-instructions) |

### Behavior changes

Reproduce bugs with a failing regression test before fixing them. Exercise
the public API using real implementations and isolated resources. Do not
use mocks. Follow the [package checks](README.md#packages) for success,
failure and recovery. Check returned values, error identity and any partial
effects before retrying. Verify the final state and absence of duplicate
effects. Clean up resources created by the test.

### Go changes

Test the affected package first, then run the full suite.
Expect no paths from `gofmt`.

```sh
gofmt -l .
go vet ./...
go test -count=1 ./...
go test -race -count=1 ./...
golangci-lint run
```

### Downstream compatibility

When a change can affect existing callers, verify it against an affected
consumer where available. Report local checkout checks separately from
published version resolution.

### Documentation checks

Verify relative links, heading anchors and references to moved content.
Check commands and examples against the current code. Use isolated
fixtures for examples with side effects.

```sh
markdownlint-cli2 '**/*.md' '!vendor/**' '!node_modules/**'
```

### Agent instructions

Check the root and each affected directory. Inspect local overrides and
confirm that the intended instructions load. With Codex and jq installed,
run this from the module root and again from each target directory.
The check prints `true` when the root guide appears exactly once.

```sh
guide="$(git rev-parse --show-toplevel)/AGENTS.md"
codex debug prompt-input | jq -es --rawfile guide "$guide" '
  ($guide | rtrimstr("\n")) as $text |
  length == 1 and ($text | length > 0) and
  ([.. | strings | indices($text) | length] | add == 1)'
```

Trace a representative change through the instructions. Check that it
leads to the owning package, the relevant rules and the required checks.

### Final review

Review staged and unstaged changes. Inspect untracked files separately
because diff checks skip them.

```sh
git status --short
git diff --check
git diff --cached --check
git ls-files --others --exclude-standard
```

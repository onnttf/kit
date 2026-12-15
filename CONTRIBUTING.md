# Contributing

Use the Go version specified in [go.mod](go.mod) or newer.
Run checks from the repository root.

## Library design

Keep each package focused on its public contract. Validate and transform
data only as that contract requires. Preserve caller-provided content and
underlying errors. Leave logging, redaction, retries and alerts to callers.

Use downstream code to check compatibility. Before adding an option, type
or abstraction, identify the concrete problem it solves within the package.

## Verification

For behavior changes, test the public API with real implementations and
isolated resources. Check the error, what changed before it occurred, and
whether a retry is safe. Where applicable, verify the final state and absence
of duplicate effects. Reproduce bugs with a regression test before fixing them.

Start with the affected package and its tests. For package-specific checks,
follow the [package index](README.md#packages).

### Go changes

Run the following checks. Expect no paths from `gofmt`.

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

Verify links, anchors, commands and examples.
When agent instructions change, check which instructions load from the
repository root and from the affected directories.

```sh
markdownlint-cli2 '**/*.md' '!vendor/**' '!node_modules/**'
```

Review the final diff and any new files. Rerun affected checks after fixes.

```sh
git status --short
git diff --check
git diff --cached --check
```

## Go style

Use the Go standard library as a reference for naming and control flow.
Choose short names in small scopes and name longer-lived values by their
role. Follow established capitalization for initialisms and keep receiver
names consistent within a type. Keep control flow direct and extract helpers
only when they clarify responsibilities or remove meaningful duplication.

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

Keep one authoritative description for each rule and link to it from other
pages. Place guidance according to what would make it change:

- Use the root [README](README.md) to introduce the module and index packages.
- Keep repository-wide instructions in [AGENTS.md](AGENTS.md) and shared
  contribution and verification procedures here.
- Keep caller-visible behavior, examples and package-specific checks with
  the package that owns them.

# AGENTS.md

- Check for local instructions along each target path. Review staged,
  unstaged and untracked files. Preserve unrelated work.
- Read the affected package, its tests and callers. Preserve public behavior
  outside the requested change and explain any compatibility impact.
- Apply the [library design principles](CONTRIBUTING.md#library-design)
  when designing, implementing and reviewing changes.
- Prefer the standard library. Keep dependencies explicit and changes local
  to the package that owns the behavior.
- Write code and documentation in English. Preserve Chinese localization,
  input support and test data.
- Follow the [documentation ownership guide](CONTRIBUTING.md#documentation)
  when adding or moving guidance.
- Follow the [verification guide](CONTRIBUTING.md#verification). Report
  what changed, which checks passed or failed and any gaps with reasons.

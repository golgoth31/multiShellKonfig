# Conventions

`AGENTS.md` holds the general guidelines. The repo differs from it on these points; follow the repo:

- Tests sit next to the code (`*_test.go`, same package), not under `tests/`.
- Tests use the standard `testing` package, not testify.
- Logging uses zerolog, not `charmbracelet/log`.

Other conventions:

- New commands use `RunE` and return errors; the root `PersistentPreRun` silences usage for them, so commands must not define their own `PersistentPreRun`.
- Commands only select and print; kubeconfig logic goes to `pkg/konfig`, the wrapper protocol to `cmd/result.go`.
- Errors users can act on are exported sentinels wrapped with the user or cluster, field and path, and name the flag to pass.
- Command tests use `setupHome` and `runCommand` (`cmd/testing_test.go`) to isolate package globals and `HOME`.
- Wrapper tests run real Bash and Zsh; a missing shell is skipped locally but fails when `CI` is set.
- Code, comments and README in English; design docs in French.

# Conventions

`AGENTS.md` holds the general guidelines. The repo differs from it on these points; follow the repo:

- Tests sit next to the code (`*_test.go`, same package), not under `tests/`.
- Tests use the standard `testing` package, not testify.
- Logging uses zerolog, not `charmbracelet/log`.

Other conventions:

- New commands use `RunE`, return errors, and set `cmd.SilenceUsage = true` once arguments are valid.
- Errors users can act on are exported sentinels wrapped with the user or cluster, field and path, and name the flag to pass.
- Command tests use `setupHome` and `runCommand` (`cmd/testing_test.go`) to isolate package globals and `HOME`.
- Wrapper tests run real Bash and Zsh; a missing shell is skipped locally but fails when `CI` is set.
- Code, comments and README in English; design docs in French.

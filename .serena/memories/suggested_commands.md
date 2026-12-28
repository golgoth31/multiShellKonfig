# Suggested commands

- Build: `go build -o <dir>/msk-bin .` (the wrapper expects the name `msk-bin` in `PATH`).
- Test: `go test -race ./...`; `make test` runs without the race detector.
- Vet and format: `go vet ./...`, `gofmt -l .`.
- Lint: `golangci-lint run`; it fails to typecheck if it was built with an older Go than the installed one.
- Manual run without touching the real `~/.kube`: `HOME=<tmp> KUBECONFIG=<tmp>/config msk-bin ns <name> --no-id`.

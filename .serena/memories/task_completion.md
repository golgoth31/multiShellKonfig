# Task completion

1. `gofmt -l .` prints nothing.
2. `go vet ./...`
3. `go test -race ./...` with both bash and zsh installed.
4. `golangci-lint run`, if the installed build supports the Go version.
5. Update `README.md` when a flag, a default or a security rule changes.
6. Changes to file, credential or wrapper handling need a test that fails without the protection.

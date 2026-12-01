# Contributing to `go-env`

Thank you for your interest in contributing to `go-env`!

## Guiding Principles

- **Zero external dependencies**: Keep `go.mod` strictly standard-library only.
- **`v1.x` compatibility**: Keep exported types, methods, and tag syntax backwards-compatible across `v1.x` releases (modulo bug fixes and Go toolchain support; `v1.2.0` targets Go 1.26+).
- **Clarity & craftsmanship**: Prefer concise, idiomatic Go with strong test coverage and clear error messages.

## Development Setup

This project uses [`mise`](https://mise.jdx.dev/) to manage the Go toolchain and `golangci-lint`:

```bash
mise trust
mise install
```

## Common Tasks

```bash
mise run check     # fmt-check, vet, lint, test (-race + coverage), examples
mise run test      # run tests with -race and coverage
mise run lint      # run golangci-lint
mise run fmt       # format Go files with gofmt -s
mise run bench     # run benchmarks
mise run fuzz      # run fuzz tests
mise run cover     # inspect per-function test coverage
```

## Pull Request Checklist

1. Run `mise run check` and ensure all checks pass with zero warnings.
2. Add or update table-driven tests (prefer `Parser.WithMap` for parallel tests or `t.Setenv` for OS env tests; avoid `os.Clearenv`).
3. Keep public API doc comments (`go doc`) and `README.md` up to date.
4. For notable changes, add an entry in `CHANGELOG.md`.

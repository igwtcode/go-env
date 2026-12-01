# `go-env`

[![CI](https://github.com/igwtcode/go-env/actions/workflows/build.yaml/badge.svg)](https://github.com/igwtcode/go-env/actions/workflows/build.yaml)
[![Go Reference](https://pkg.go.dev/badge/github.com/igwtcode/go-env.svg)](https://pkg.go.dev/github.com/igwtcode/go-env)
[![Go Report Card](https://goreportcard.com/badge/github.com/igwtcode/go-env)](https://goreportcard.com/report/github.com/igwtcode/go-env)
[![Go Version](https://img.shields.io/github/go-mod/go-version/igwtcode/go-env)](./go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](./LICENSE)

A fast, zero-dependency, reflection-cached Go environment variable parser with pluggable validators, built-in AWS validators, schema doc generation, and secret redaction.

## Features

- **Zero external dependencies**: Pure Go standard library only.
- **Fast & low-allocation**: Caches reflection plans and pre-parsed bounds per struct type (`~149 ns/op`, `1 alloc/op` for simple configs).
- **Rich Go types**: Primitives (`string`, `int*`, `uint*`, `float*`, `bool`), slices, pointers (`*T`, `*SubStruct`), `time.Duration`, `net/url.URL`, and any `encoding.TextUnmarshaler` (`time.Time`, `net/netip.Addr`, custom enums, etc.).
- **Nested & embedded structs**: Supports `prefix=...` composition and explicit `env:"-"` skipping.
- **Aggregated structured errors**: Collects *all* misconfigured fields in one pass via `errors.Join` and typed `*env.FieldError` (compatible with `errors.Is` / `errors.As`).
- **Pluggable & built-in AWS validators**: Register custom validators via `WithValidator`, plus built-in validators for AWS regions, account IDs, IAM role ARNs, and S3 bucket names.
- **Schema docs & secret safety**: Auto-generate plain-text (`Usage`) or Markdown (`UsageMarkdown`) env var documentation from struct tags, and safely log configs with `Dump` (fields tagged `secret` are redacted in `Dump`, `Describe`, `Usage`, and errors).
- **Easy parallel testing**: Inject maps or custom lookup functions via `WithMap` / `WithLookupFunc` without mutating `os.Environ`.

## Installation

```bash
go get github.com/igwtcode/go-env
```

Requires Go 1.26+.

## Quick Start

```go
package main

import (
	"fmt"
	"log"
	"time"

	"github.com/igwtcode/go-env"
)

type Config struct {
	Host    string        `env:"name=HOST,default=localhost,desc=HTTP bind host"`
	Port    int           `env:"name=PORT,min=1,max=65535,default=8080,desc=HTTP port"`
	Timeout time.Duration `env:"name=TIMEOUT,min=100ms,max=1m,default=30s,desc=Request timeout"`
	Hosts   []string      `env:"name=HOSTS,default=localhost|127.0.0.1,desc=Allowed hosts"`
	APIKey  string        `env:"name=API_KEY,required,secret,desc=Upstream API token"`
}

func main() {
	cfg, err := env.Parse[Config]()
	if err != nil {
		log.Fatalf("invalid configuration:\n%v", err)
	}

	// Safely log loaded configuration with secrets masked as [REDACTED]
	dump, _ := env.Dump(&cfg)
	fmt.Print(dump)
}
```

You can also configure a reusable `*env.Parser` (including custom separators for structs whose tags use those separators):

```go
type CustomConfig struct {
	Hosts []string `env:"name=HOSTS,TARGETS;default=localhost,127.0.0.1"`
	Token string   `env:"name=TOKEN;required;secret"`
}

parser := env.NewParser().
	WithNamePrefix("MYAPP_").
	WithTagOptionSeparator(";").
	WithSliceValueSeparator(",")

cfg, err := env.ParseWith[CustomConfig](parser)
// Always pass the same parser to Dump/Usage when using custom separators or prefixes:
dump, _ := parser.Dump(&cfg)
```

> [!WARNING]
> `TagOptionSeparator` and `SliceValueSeparator` must be non-empty and must not be equal (calling `WithTagOptionSeparator` or `WithSliceValueSeparator` with invalid values will panic).

## Supported Types

| Category | Supported Go Types |
| --- | --- |
| Strings & Booleans | `string`, `bool` |
| Integers | `int`, `int8`, `int16`, `int32`, `int64`, `uint`, `uint8`, `uint16`, `uint32`, `uint64` (exact bit-width overflow checking) |
| Floats | `float32`, `float64` |
| Standard Library | `time.Duration`, `net/url.URL`, `*net/url.URL` |
| Custom Text Types | Any type implementing `encoding.TextUnmarshaler` (e.g., `time.Time`, `net/netip.Addr`, `log/slog.Level`, custom enums) |
| Containers & Nesting | Slices (`[]T`), pointers (`*T`), nested/embedded structs, pointer-to-struct (`*SubConfig`) |

## Tag Options

| Option | Example | Description |
| --- | --- | --- |
| `name` | `name=AWS_DEFAULT_REGION\|AWS_REGION` | Candidate env var names separated by slice separator. Falls back to struct field name, `UPPER`, and `lower`. |
| `default` | `default=8080` | Fallback value when no candidate env var is set or non-empty. |
| `required` | `required` | Returns `env.ErrRequired` if no value is resolved after trimming and defaults. |
| `notrim` | `notrim` | Disables default `strings.TrimSpace` on values and slice elements. |
| `lower` / `upper` | `lower` | Normalizes value casing (`upper` takes precedence if both are specified). |
| `min` / `max` | `min=100ms,max=30s` | Inclusive bounds for integers (exact `int64`/`uint64` precision), floats, and `time.Duration`. |
| `prefix` | `prefix=DB_` | Prepends a prefix to env var names inside a nested struct field. |
| `secret` | `secret` | Masks field values as `[REDACTED]` in `Dump`, `Describe`, `Usage`, and error messages. |
| `desc` | `desc=HTTP listen port` | Human-readable description shown in `Usage` and `UsageMarkdown`. |
| `-` | `env:"-"` | Skips the field (including nested structs). |

## Validators

### Built-in AWS Validators

| Tag | Validates |
| --- | --- |
| `v_aws_region` | AWS region syntax (e.g., `us-east-1`, `us-gov-west-1`, `eusc-de-east-1`) |
| `v_aws_account_id` | 12-digit AWS account IDs |
| `v_aws_role_arn` | IAM Role ARNs across AWS partitions (`aws`, `aws-cn`, `aws-us-gov`, `aws-eusc`, etc.), including optional IAM paths |
| `v_aws_bucket_name` | Standard S3 general-purpose bucket syntax (3–63 chars, lowercase/digits/`.`/`-`, no leading/trailing `.`/`-`, no `..`, not IPv4) |

Validators also run on every element of slice fields (e.g., `[]string` with `v_aws_bucket_name`). Only one `v_aws_*` option may be specified per field, and validators are skipped on optional empty fields.

### Custom Validators

Register any custom validator via `WithValidator`:

```go
parser := env.NewParser().WithValidator("https_only", func(v string) error {
	if !strings.HasPrefix(v, "https://") {
		return fmt.Errorf("must start with https://")
	}
	return nil
})

type Config struct {
	Endpoint string `env:"name=ENDPOINT,https_only,required"`
}
```

## Error Handling

`Unmarshal` / `Parse` evaluates every field and returns all failures joined via `errors.Join`. Inspect errors with `errors.Is` and `errors.As`:

```go
cfg, err := env.Parse[Config]()
if err != nil {
	if errors.Is(err, env.ErrRequired) {
		// one or more required variables are missing
	}
	var fe *env.FieldError
	if errors.As(err, &fe) {
		fmt.Printf("field=%s env=%v cause=%v\n", fe.Field, fe.EnvNames, fe.Err)
	}
}
```

Sentinel errors: `ErrInvalidTarget`, `ErrRequired`, `ErrInvalidTag`, `ErrUnsupportedType`, `ErrOutOfRange`, `ErrValidation`.

## Schema Documentation & Secret Redaction

Generate aligned plain-text or Markdown documentation directly from your config struct:

```go
md, err := env.UsageMarkdown[Config]()
plain, err := env.Usage[Config]()
infos, err := env.Describe[Config]()
```

Log loaded configs safely at startup without leaking credentials:

```go
out, err := env.Dump(&cfg)
// Host (HOST) = localhost
// APIKey (API_KEY) = [REDACTED]
```

## Parallel Testing with `WithMap` / `WithLookupFunc`

Avoid mutating global process environment variables in tests:

```go
p := env.NewParser().WithMap(map[string]string{
	"PORT":    "9090",
	"API_KEY": "test-key",
})
cfg, err := env.ParseWith[Config](p)
```

See a complete runnable demo in [`_examples/01/main.go`](./_examples/01/main.go).

## Benchmarks

Measured on Apple M5 Pro (`darwin/arm64`, Go 1.27.4) via `go test -bench=. -benchmem -run=^$ ./...`:

```text
BenchmarkUnmarshalSimple-18      7626189    137.6 ns/op     48 B/op     1 allocs/op
BenchmarkUnmarshalComplex-18      798160   1448   ns/op   1010 B/op    25 allocs/op
BenchmarkUnmarshalOS-18          7424889    164.0 ns/op     48 B/op     1 allocs/op
BenchmarkUnmarshalCold-18         717093   1635   ns/op   3816 B/op    66 allocs/op
BenchmarkUnmarshalParallel-18   48008161     25.31 ns/op    48 B/op     1 allocs/op
```

## Development

This repository uses [`mise`](https://mise.jdx.dev/) to pin the Go toolchain (`1.27.4`), `golangci-lint` (`2.15.0`), and development tasks:

```bash
mise install
mise run check   # fmt-check, vet, lint, test (-race + coverage), examples
mise run bench   # run benchmarks
mise run fuzz    # run fuzz smoke tests
```

## Contributing & Changelog

See [CONTRIBUTING.md](./CONTRIBUTING.md) for development guidelines, [CHANGELOG.md](./CHANGELOG.md) for release history, and [SECURITY.md](./SECURITY.md) for vulnerability reporting.

## Related Projects

- [caarlos0/env](https://github.com/caarlos0/env)
- [Netflix/go-env](https://github.com/Netflix/go-env)
- [qiangxue/go-env](https://github.com/qiangxue/go-env)
- [deanishe/go-env](https://github.com/deanishe/go-env)

## License

This project is licensed under the [MIT License](./LICENSE).

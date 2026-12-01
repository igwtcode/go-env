# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [1.2.0] - 2026-12-01

### Added

- Package-level generic helpers: `Parse[T]`, `MustParse[T]`, `ParseWith[T]`, `MustParseWith[T]`, and `Unmarshal`.
- Support for `time.Duration` (accepting both duration strings like `30s` and `v1.1.2`-compatible integer nanoseconds, plus `min`/`max` bounds), `net/url.URL` / `*url.URL`, `encoding.TextUnmarshaler` (`time.Time`, `net.IP`, `net/netip.Addr`, `log/slog.Level`, custom enums), pointer scalars (`*T`), and pointer-to-struct (`*SubConfig`).
- Nested struct `prefix=...` composition and explicit `env:"-"` field skipping.
- Pluggable custom validators via `Parser.WithValidator`, snapshot-safe map injection via `Parser.WithMap`, custom lookup injection via `Parser.WithLookupFunc`, and `Parser.Clone`.
- Structured, aggregated errors via `errors.Join`, `*FieldError`, and sentinel errors (`ErrInvalidTarget`, `ErrRequired`, `ErrInvalidTag`, `ErrUnsupportedType`, `ErrOutOfRange`, `ErrValidation`).
- Schema documentation generators (`Describe`, `Usage`, `UsageMarkdown`) with `desc=...` tag option and safe Markdown/tabwriter cell escaping.
- `secret` tag option (including recursive propagation from nested structs) with automatic `[REDACTED]` masking in `Dump`, `Describe`, `Usage`, `UsageMarkdown`, and error messages, plus control-character escaping in `Dump`.
- `mise.toml` toolchain/task configuration, `golangci-lint` v2 config, benchmarks, native Go fuzz tests with invariant checks, and runnable `pkg.go.dev` examples.

### Changed

- Upgraded minimum Go version in `go.mod` to Go 1.26 (with Go 1.27.4 pinned in `mise.toml`).
- Kept `Parser` comparable via an internal extension pointer.
- Removed internal `internal/topt` package in favor of unexported constants in package `env`.
- Rewrote GitHub Actions CI to use `actions/checkout@v6` and `jdx/mise-action@v5` with lint, multi-Go test matrix (`-race`), example verification, release-tag triggers, and fuzz smoke jobs.
- Replaced repetitive test boilerplate with concise, parallel-safe table-driven tests (`t.Setenv` / `WithMap`).

### Performance

- Replaced per-field `map[string]string` tag parsing with a typed `tagSpec`, pre-parsed exact `math/big.Rat` bounds, a global plan cache for default separators, and parser-scoped caching for custom separators.

### Fixed

- Fixed `min`/`max` validation silently being ignored for all `uint*` types, eliminated precision loss on `int64`/`uint64` and `float32` endpoint bounds, rejected `NaN` on bounded floats, and validated `min <= max` at schema time.
- Fixed `Unmarshal` panicking on `nil`, non-pointer, typed nil pointer, or non-struct targets, and added cycle detection for recursive struct pointers across `Unmarshal`, `Describe`, `Usage`, and `Dump`.
- Fixed silent numeric truncation on narrow integer/float types (`int8`/`int16`/`int32`, `uint8`/`uint16`/`uint32`, `float32`) by parsing with exact `t.Bits()`.
- Fixed optional unset numeric, boolean, and custom fields failing with parse errors while still clearing stale values when reloading into an existing struct.
- Fixed slice parsing edge cases: required delimiter-only slices now return `ErrRequired`, case conversion runs per element after splitting, validators run on every element, and element errors include the failing index.
- Fixed whitespace-only primary env aliases hiding populated fallbacks.
- Fixed `TextUnmarshaler` decoding to avoid mutating destination fields on error and to enforce numeric `min`/`max` bounds on numeric-kind text decoders (such as `slog.Level`).
- Fixed `v_aws_region` (supporting 2–4 letter prefixes such as `eusc-de-east-1`), `v_aws_role_arn` (supporting digits, IAM paths with printable ASCII characters, and additional partitions such as `aws-cn`, `aws-us-gov`, and `aws-eusc`), and `v_aws_bucket_name` (aligning with standard S3 bucket syntax).
- Fixed type classification for named slices implementing `TextUnmarshaler` (such as `net.IP`) and untagged nested structs embedding `time.Time`.

## [1.1.2] - 2024-09-29

### Changed

- Split and expanded unit tests; updated README badges and example version.

## [1.1.1] - 2024-09-28

### Fixed

- Fixed AWS validator behavior for optional empty fields and updated example documentation.

## [1.1.0] - 2024-09-28

### Added

- Built-in AWS validation tag options: `v_aws_region`, `v_aws_account_id`, `v_aws_role_arn`, and `v_aws_bucket_name`.

## [1.0.0] - 2024-09-27

### Added

- Initial release of `go-env` with configurable `Parser`, basic primitive/slice unmarshaling, defaults, `required`, `lower`/`upper`, `notrim`, `min`/`max`, nested structs, and prefixes.

[1.2.0]: https://github.com/igwtcode/go-env/compare/v1.1.2...v1.2.0
[1.1.2]: https://github.com/igwtcode/go-env/compare/v1.1.1...v1.1.2
[1.1.1]: https://github.com/igwtcode/go-env/compare/v1.1.0...v1.1.1
[1.1.0]: https://github.com/igwtcode/go-env/compare/v1.0.0...v1.1.0
[1.0.0]: https://github.com/igwtcode/go-env/releases/tag/v1.0.0

// Package env provides a lightweight, zero-dependency environment variable parser
// for populating Go structs from environment variables.
//
// It supports primitive Go types, slices, pointers, nested and embedded structs
// (with optional prefixes), [time.Duration], [net/url.URL], and any type
// implementing [encoding.TextUnmarshaler] (such as [time.Time] and [net/netip.Addr]).
//
// Basic usage:
//
//	type Config struct {
//		Host    string        `env:"name=HOST,default=localhost"`
//		Port    int           `env:"name=PORT,min=1,max=65535,default=8080"`
//		Timeout time.Duration `env:"name=TIMEOUT,default=30s"`
//		APIKey  string        `env:"name=API_KEY,required,secret"`
//	}
//
//	cfg, err := env.Parse[Config]()
//	if err != nil {
//		log.Fatal(err)
//	}
//
// # Tag Options
//
// Struct fields are configured using the `env` tag with comma-separated options
// (configurable via [Parser.WithTagOptionSeparator]):
//
//   - name=VAR1|VAR2: candidate environment variable names checked in order,
//     falling back to the struct field name, its uppercase, and its lowercase forms.
//   - default=VAL: fallback value when no candidate variable is set or non-empty.
//   - required: returns [ErrRequired] if no value is resolved after trimming and defaults.
//   - notrim: disables default leading/trailing whitespace trimming.
//   - lower / upper: normalizes values to lowercase or uppercase (upper takes precedence).
//   - min=N / max=N: inclusive range bounds for integers, floats, and [time.Duration].
//   - prefix=PRE_: prepends a prefix to environment variable names in a nested struct.
//   - secret: redacts the field value in [Parser.Dump], [Parser.Describe], and error messages.
//   - desc=TEXT: human-readable description used by [Parser.Usage] and [Parser.UsageMarkdown].
//   - -: explicitly skips the field (including nested structs).
//   - v_aws_region, v_aws_account_id, v_aws_role_arn, v_aws_bucket_name: built-in AWS validators.
//   - Custom validators registered via [Parser.WithValidator].
package env

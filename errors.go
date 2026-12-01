package env

import (
	"errors"
	"fmt"
	"strings"
)

// Sentinel errors returned (wrapped in FieldError where applicable) by the parser.
var (
	// ErrInvalidTarget indicates that the target passed to Unmarshal, Describe,
	// or Dump is nil, not a valid struct or struct pointer for that operation,
	// or that the Parser receiver is nil.
	ErrInvalidTarget = errors.New("env: invalid target")

	// ErrRequired indicates that a required environment variable is missing or empty.
	ErrRequired = errors.New("env: required environment variable is not set")

	// ErrInvalidTag indicates a malformed struct tag, unsupported tag option,
	// invalid min/max syntax or ordering, or conflicting validator options.
	ErrInvalidTag = errors.New("env: invalid struct tag")

	// ErrUnsupportedType indicates that a tagged struct field has an unsupported
	// or recursive Go type.
	ErrUnsupportedType = errors.New("env: unsupported field type")

	// ErrOutOfRange indicates that a numeric or duration value violates min or max bounds.
	ErrOutOfRange = errors.New("env: value out of range")

	// ErrValidation indicates that a built-in or custom validator rejected a value.
	ErrValidation = errors.New("env: validation failed")
)

// FieldError describes an error encountered while parsing, validating, or
// inspecting a specific struct field.
type FieldError struct {
	// Field is the dot-separated Go field path (e.g., "Port" or "DB.Host").
	Field string
	// EnvNames lists the candidate environment variable names consulted for the field.
	EnvNames []string
	// Err is the underlying cause.
	Err error
}

// Error implements the error interface.
func (e *FieldError) Error() string {
	if len(e.EnvNames) > 0 {
		return fmt.Sprintf("env: field %q (%s): %v", e.Field, strings.Join(e.EnvNames, ", "), e.Err)
	}
	return fmt.Sprintf("env: field %q: %v", e.Field, e.Err)
}

// Unwrap returns the underlying error so errors.Is and errors.As work transparently.
func (e *FieldError) Unwrap() error {
	return e.Err
}

package env

import (
	"encoding"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
)

const (
	// DefaultTagOptionSeparator is the default delimiter separating options inside an `env` struct tag.
	DefaultTagOptionSeparator = ","
	// DefaultSliceValueSeparator is the default delimiter separating values in slice variables and multi-name tags.
	DefaultSliceValueSeparator = "|"
)

// LookupFunc looks up an environment variable by name, matching the signature of [os.LookupEnv].
type LookupFunc func(key string) (string, bool)

// parserExt holds optional extended parser configuration behind a pointer so Parser
// remains comparable as a Go value type.
type parserExt struct {
	lookup     LookupFunc
	validators map[string]ValidatorFunc
	customPlan sync.Map // map[customPlanKey]*structPlan
}

// Parser is a configurable environment variable parser.
//
// Once configured, a Parser is safe for concurrent use by multiple goroutines when
// unmarshaling into distinct destination structs, provided no configuration methods
// (With*) or direct field mutations occur concurrently and any custom LookupFunc or
// ValidatorFunc callbacks are themselves concurrency-safe. Use [Parser.Clone] to
// derive independent parser variants rather than copying a Parser by value.
type Parser struct {
	// TagOptionSeparator is the separator for options inside the `env` tag (default: ",").
	TagOptionSeparator string
	// SliceValueSeparator is the separator for values in slices and `name` fallbacks (default: "|").
	SliceValueSeparator string
	// NamePrefix is prepended to every environment variable name during lookup.
	NamePrefix string

	ext *parserExt
}

var defaultParser = NewParser()

// NewParser creates a new Parser with default configuration.
func NewParser() *Parser {
	return &Parser{
		TagOptionSeparator:  DefaultTagOptionSeparator,
		SliceValueSeparator: DefaultSliceValueSeparator,
	}
}

func (p *Parser) ensureExt() *parserExt {
	if p.ext == nil {
		p.ext = &parserExt{}
	}
	return p.ext
}

// Clone returns an independent copy of the Parser (with a copied custom validator
// registry and fresh custom-separator plan cache), allowing callers to derive
// specialized parsers without mutating the original.
func (p *Parser) Clone() *Parser {
	if p == nil {
		return NewParser()
	}
	cp := &Parser{
		TagOptionSeparator:  p.tagSep(),
		SliceValueSeparator: p.sliceSep(),
		NamePrefix:          p.NamePrefix,
	}
	if p.ext != nil {
		ext := &parserExt{lookup: p.ext.lookup}
		if len(p.ext.validators) > 0 {
			ext.validators = make(map[string]ValidatorFunc, len(p.ext.validators))
			maps.Copy(ext.validators, p.ext.validators)
		}
		cp.ext = ext
	}
	return cp
}

// WithTagOptionSeparator configures the separator for tag options (default: ",").
// It panics if separator is empty or equal to SliceValueSeparator.
func (p *Parser) WithTagOptionSeparator(separator string) *Parser {
	if separator == "" {
		panic("env: tag option separator must not be empty")
	}
	if separator == p.sliceSep() {
		panic("tag option separator and slice value separator must not be the same")
	}
	p.TagOptionSeparator = separator
	return p
}

// WithSliceValueSeparator configures the separator for slice values (default: "|").
// It panics if separator is empty or equal to TagOptionSeparator.
func (p *Parser) WithSliceValueSeparator(separator string) *Parser {
	if separator == "" {
		panic("env: slice value separator must not be empty")
	}
	if separator == p.tagSep() {
		panic("slice value separator and tag option separator must not be the same")
	}
	p.SliceValueSeparator = separator
	return p
}

// WithNamePrefix configures the prefix prepended to all environment variable names.
func (p *Parser) WithNamePrefix(prefix string) *Parser {
	p.NamePrefix = prefix
	return p
}

// WithLookupFunc configures a custom environment lookup function (default: [os.LookupEnv]).
// Passing nil resets the parser to [os.LookupEnv].
func (p *Parser) WithLookupFunc(fn LookupFunc) *Parser {
	if fn == nil {
		if p.ext != nil {
			p.ext.lookup = nil
		}
		return p
	}
	p.ensureExt().lookup = fn
	return p
}

// WithMap configures the parser to read environment variables from a snapshot copy
// of the provided map instead of the process environment. Mutating values after
// calling WithMap does not affect subsequent parses, making it safe for parallel tests.
func (p *Parser) WithMap(values map[string]string) *Parser {
	snap := maps.Clone(values)
	return p.WithLookupFunc(func(key string) (string, bool) {
		v, ok := snap[key]
		return v, ok
	})
}

// WithValidator registers a custom named validator that can be referenced in `env` struct tags.
// Validator names are normalized to lowercase. Registering a built-in AWS validator name
// overrides it; registering an empty name, nil function, reserved option keyword, or name
// containing "=", TagOptionSeparator, or SliceValueSeparator panics.
func (p *Parser) WithValidator(name string, fn ValidatorFunc) *Parser {
	normalized := strings.TrimSpace(strings.ToLower(name))
	if normalized == "" {
		panic("env: validator name must not be empty")
	}
	if fn == nil {
		panic("env: validator function must not be nil")
	}
	if isReservedOption(normalized) {
		panic(fmt.Sprintf("env: validator name %q conflicts with a built-in tag option", normalized))
	}
	if strings.Contains(normalized, "=") ||
		strings.Contains(normalized, p.tagSep()) ||
		strings.Contains(normalized, p.sliceSep()) {
		panic(fmt.Sprintf("env: validator name %q contains disallowed delimiter characters", normalized))
	}
	ext := p.ensureExt()
	if ext.validators == nil {
		ext.validators = make(map[string]ValidatorFunc)
	}
	ext.validators[normalized] = fn
	return p
}

func (p *Parser) tagSep() string {
	if p.TagOptionSeparator == "" {
		return DefaultTagOptionSeparator
	}
	return p.TagOptionSeparator
}

func (p *Parser) sliceSep() string {
	if p.SliceValueSeparator == "" {
		return DefaultSliceValueSeparator
	}
	return p.SliceValueSeparator
}

func (p *Parser) lookupFn() LookupFunc {
	if p.ext != nil && p.ext.lookup != nil {
		return p.ext.lookup
	}
	return os.LookupEnv
}

func (p *Parser) validator(name string) (ValidatorFunc, bool) {
	if p.ext != nil && p.ext.validators != nil {
		if fn, ok := p.ext.validators[name]; ok {
			return fn, true
		}
	}
	fn, ok := defaultValidators[name]
	return fn, ok
}

func (p *Parser) validateConfig() (tagSep, sliceSep string, err error) {
	if p == nil {
		return "", "", fmt.Errorf("%w: parser must not be nil", ErrInvalidTarget)
	}
	tagSep = p.tagSep()
	sliceSep = p.sliceSep()
	if tagSep == sliceSep {
		return "", "", fmt.Errorf("%w: tag option separator and slice value separator must not be the same", ErrInvalidTag)
	}
	return tagSep, sliceSep, nil
}

// Unmarshal reads environment variables using the default parser and populates target.
// Target must be a non-nil pointer to a struct.
func Unmarshal(target any) error {
	return defaultParser.Unmarshal(target)
}

// Parse allocates a value of struct type T, populates it from environment variables
// using the default parser, and returns the result. T must be a struct type (not a
// pointer). When err is non-nil, the returned value may contain partial assignments
// for fields that succeeded.
func Parse[T any]() (T, error) {
	var cfg T
	err := defaultParser.Unmarshal(&cfg)
	return cfg, err
}

// MustParse is like [Parse] but panics if unmarshaling returns an error.
func MustParse[T any]() T {
	cfg, err := Parse[T]()
	if err != nil {
		panic(err)
	}
	return cfg
}

// ParseWith allocates a value of struct type T, populates it using parser p, and
// returns the result. T must be a struct type (not a pointer). When err is non-nil,
// the returned value may contain partial assignments for fields that succeeded.
func ParseWith[T any](p *Parser) (T, error) {
	var cfg T
	err := p.Unmarshal(&cfg)
	return cfg, err
}

// MustParseWith is like [ParseWith] but panics if unmarshaling returns an error.
func MustParseWith[T any](p *Parser) T {
	cfg, err := ParseWith[T](p)
	if err != nil {
		panic(err)
	}
	return cfg
}

// Unmarshal reads environment variables and populates the exported tagged fields of target.
// Target must be a non-nil pointer to a struct. Unset optional tagged fields are reset to
// their zero value (or an empty slice) so reloading into an existing struct clears removed
// environment variables; untagged fields are left untouched. All field errors are collected
// and returned together via [errors.Join].
func (p *Parser) Unmarshal(target any) error {
	tagSep, sliceSep, err := p.validateConfig()
	if err != nil {
		return err
	}

	if target == nil {
		return fmt.Errorf("%w: must be a non-nil pointer to a struct", ErrInvalidTarget)
	}
	rv := reflect.ValueOf(target)
	if rv.Kind() != reflect.Pointer || rv.IsNil() || rv.Elem().Kind() != reflect.Struct {
		return fmt.Errorf("%w: must be a non-nil pointer to a struct", ErrInvalidTarget)
	}

	var errs []error
	root := rv.Elem()
	p.unmarshalStruct(root, p.NamePrefix, "", tagSep, sliceSep, p.lookupFn(), false, []reflect.Type{root.Type()}, &errs)
	return errors.Join(errs...)
}

func (p *Parser) unmarshalStruct(
	v reflect.Value,
	prefix string,
	fieldPath string,
	tagSep string,
	sliceSep string,
	lookup LookupFunc,
	parentSecret bool,
	seenTypes []reflect.Type,
	errs *[]error,
) bool {
	plan := p.structPlanFor(v.Type(), tagSep, sliceSep)
	populated := false

	for i := range plan.fields {
		fp := &plan.fields[i]
		fv := v.Field(fp.index)
		if !fv.CanSet() {
			continue
		}

		path := joinFieldPath(fieldPath, fp.name)
		isSecret := parentSecret || fp.tag.secret

		switch fp.kind {
		case kindNestedStruct:
			if fp.planErr != nil {
				*errs = append(*errs, &FieldError{Field: path, Err: sanitizePlanErr(fp.planErr, isSecret)})
				continue
			}
			elemType := fv.Type()
			if slices.Contains(seenTypes, elemType) {
				*errs = append(*errs, &FieldError{
					Field: path,
					Err:   fmt.Errorf("%w: recursive struct type %s", ErrUnsupportedType, safeTypeName(elemType)),
				})
				continue
			}
			if p.unmarshalStruct(fv, prefix+fp.tag.prefix, path, tagSep, sliceSep, lookup, isSecret, append(seenTypes, elemType), errs) {
				populated = true
			}
			continue

		case kindNestedStructPtr:
			if fp.planErr != nil {
				*errs = append(*errs, &FieldError{Field: path, Err: sanitizePlanErr(fp.planErr, isSecret)})
				continue
			}
			elemType := fv.Type().Elem()
			if slices.Contains(seenTypes, elemType) {
				*errs = append(*errs, &FieldError{
					Field: path,
					Err:   fmt.Errorf("%w: recursive struct type %s", ErrUnsupportedType, safeTypeName(elemType)),
				})
				continue
			}
			if fv.IsNil() {
				elem := reflect.New(elemType)
				if p.unmarshalStruct(elem.Elem(), prefix+fp.tag.prefix, path, tagSep, sliceSep, lookup, isSecret, append(seenTypes, elemType), errs) {
					fv.Set(elem)
					populated = true
				}
			} else if p.unmarshalStruct(fv.Elem(), prefix+fp.tag.prefix, path, tagSep, sliceSep, lookup, isSecret, append(seenTypes, elemType), errs) {
				populated = true
			}
			continue
		}

		if fp.planErr != nil {
			*errs = append(*errs, &FieldError{
				Field:    path,
				EnvNames: prefixedNames(prefix, fp.baseEnvNames),
				Err:      sanitizePlanErr(fp.planErr, isSecret),
			})
			continue
		}

		if err := p.checkValidatorsExist(fp.tag.validators, isSecret); err != nil {
			*errs = append(*errs, &FieldError{
				Field:    path,
				EnvNames: prefixedNames(prefix, fp.baseEnvNames),
				Err:      err,
			})
			continue
		}

		envVal := lookupEnvValue(lookup, prefix, fp.baseEnvNames, fp.tag.noTrim)

		if envVal == "" && fp.tag.hasDefault {
			envVal = fp.tag.defaultVal
		}

		if fp.tag.required && envVal == "" {
			*errs = append(*errs, &FieldError{
				Field:    path,
				EnvNames: prefixedNames(prefix, fp.baseEnvNames),
				Err:      ErrRequired,
			})
			continue
		}

		// Reset optional unset/empty fields so reloads clear removed environment variables.
		if envVal == "" {
			if fp.kind == kindSlice {
				fv.Set(reflect.MakeSlice(fv.Type(), 0, 0))
			} else {
				fv.SetZero()
			}
			continue
		}

		if fp.kind == kindSlice {
			if err := p.setSliceField(fv, envVal, fp, sliceSep, isSecret); err != nil {
				*errs = append(*errs, &FieldError{
					Field:    path,
					EnvNames: prefixedNames(prefix, fp.baseEnvNames),
					Err:      err,
				})
				continue
			}
			populated = true
			continue
		}

		if fp.tag.lower {
			envVal = strings.ToLower(envVal)
		}
		if fp.tag.upper {
			envVal = strings.ToUpper(envVal)
		}

		if err := p.runValidators(envVal, fp.tag.validators, isSecret); err != nil {
			*errs = append(*errs, &FieldError{
				Field:    path,
				EnvNames: prefixedNames(prefix, fp.baseEnvNames),
				Err:      err,
			})
			continue
		}

		if err := setLeafValue(fv, envVal, fp, isSecret); err != nil {
			*errs = append(*errs, &FieldError{
				Field:    path,
				EnvNames: prefixedNames(prefix, fp.baseEnvNames),
				Err:      err,
			})
			continue
		}
		populated = true
	}

	return populated
}

func joinFieldPath(parent, name string) string {
	if parent == "" {
		return name
	}
	return parent + "." + name
}

func prefixedNames(prefix string, names []string) []string {
	if prefix == "" {
		out := make([]string, len(names))
		copy(out, names)
		return out
	}
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = prefix + n
	}
	return out
}

func lookupEnvValue(lookup LookupFunc, prefix string, baseNames []string, noTrim bool) string {
	for _, name := range baseNames {
		key := name
		if prefix != "" {
			key = prefix + name
		}
		val, ok := lookup(key)
		if !ok || val == "" {
			continue
		}
		if !noTrim {
			val = strings.TrimSpace(val)
			if val == "" {
				continue
			}
		}
		return val
	}
	return ""
}

func (p *Parser) checkValidatorsExist(names []string, secret bool) error {
	for _, name := range names {
		if _, ok := p.validator(name); !ok {
			if secret {
				return fmt.Errorf("%w: unknown tag option or validator (redacted)", ErrInvalidTag)
			}
			return fmt.Errorf("%w: unknown tag option or validator %q", ErrInvalidTag, name)
		}
	}
	return nil
}

func (p *Parser) runValidators(val string, names []string, secret bool) error {
	for _, name := range names {
		fn, ok := p.validator(name)
		if !ok {
			if secret {
				return fmt.Errorf("%w: unknown validator (redacted)", ErrInvalidTag)
			}
			return fmt.Errorf("%w: unknown validator %q", ErrInvalidTag, name)
		}
		if err := fn(val); err != nil {
			if secret {
				return fmt.Errorf("%w: validator %q failed (value redacted)", ErrValidation, name)
			}
			if errors.Is(err, ErrValidation) {
				return err
			}
			return fmt.Errorf("%w: %w", ErrValidation, err)
		}
	}
	return nil
}

func (p *Parser) setSliceField(fv reflect.Value, envVal string, fp *fieldPlan, sliceSep string, secret bool) error {
	rawParts := strings.Split(envVal, sliceSep)
	items := rawParts[:0]
	for _, item := range rawParts {
		if !fp.tag.noTrim {
			item = strings.TrimSpace(item)
			if item == "" {
				continue
			}
		}
		if fp.tag.lower {
			item = strings.ToLower(item)
		}
		if fp.tag.upper {
			item = strings.ToUpper(item)
		}
		items = append(items, item)
	}

	if len(items) == 0 {
		if fp.tag.required {
			return ErrRequired
		}
		fv.Set(reflect.MakeSlice(fv.Type(), 0, 0))
		return nil
	}

	slice := reflect.MakeSlice(fv.Type(), len(items), len(items))
	for i, item := range items {
		if err := p.runValidators(item, fp.tag.validators, secret); err != nil {
			return fmt.Errorf("element %d: %w", i, err)
		}
		if err := setLeafValue(slice.Index(i), item, fp, secret); err != nil {
			return fmt.Errorf("element %d: %w", i, err)
		}
	}

	fv.Set(slice)
	return nil
}

func setLeafValue(dst reflect.Value, val string, fp *fieldPlan, secret bool) error {
	if dst.Kind() == reflect.Pointer {
		ptr := reflect.New(dst.Type().Elem())
		if err := setDirectValue(ptr.Elem(), val, fp, secret); err != nil {
			return err
		}
		dst.Set(ptr)
		return nil
	}
	return setDirectValue(dst, val, fp, secret)
}

func setDirectValue(dst reflect.Value, val string, fp *fieldPlan, secret bool) error {
	t := dst.Type()

	// 1. time.Duration (must precede reflect.Int64).
	if t == durationType {
		d, err := parseDurationValue(val)
		if err != nil {
			return redactParseErr(t, err, secret)
		}
		if err := fp.bounds.checkDuration(d); err != nil {
			return redactRangeErr(err, secret)
		}
		dst.SetInt(int64(d))
		return nil
	}

	// 2. url.URL (does not implement encoding.TextUnmarshaler).
	if t == urlType {
		u, err := url.Parse(val)
		if err != nil {
			return redactParseErr(t, err, secret)
		}
		dst.Set(reflect.ValueOf(*u))
		return nil
	}

	// 3. encoding.TextUnmarshaler (time.Time, net.IP, netip.Addr, slog.Level, custom enums).
	// Decode into a temporary instance so errors never partially mutate dst, and enforce
	// numeric bounds when the underlying kind is numeric (e.g., slog.Level).
	if isTextUnmarshaler(t) {
		tmp := reflect.New(t)
		if tu, ok := tmp.Interface().(encoding.TextUnmarshaler); ok {
			if err := tu.UnmarshalText([]byte(val)); err != nil {
				return redactParseErr(t, err, secret)
			}
			decoded := tmp.Elem()
			if err := checkDecodedBounds(decoded, &fp.bounds); err != nil {
				return redactRangeErr(err, secret)
			}
			dst.Set(decoded)
			return nil
		}
	}

	// 4. Built-in primitive kinds.
	switch dst.Kind() {
	case reflect.String:
		dst.SetString(val)
		return nil

	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		iv, err := strconv.ParseInt(val, 10, t.Bits())
		if err != nil {
			return redactParseErr(t, err, secret)
		}
		if err := fp.bounds.checkInt(iv); err != nil {
			return redactRangeErr(err, secret)
		}
		dst.SetInt(iv)
		return nil

	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		uv, err := strconv.ParseUint(val, 10, t.Bits())
		if err != nil {
			return redactParseErr(t, err, secret)
		}
		if err := fp.bounds.checkUint(uv); err != nil {
			return redactRangeErr(err, secret)
		}
		dst.SetUint(uv)
		return nil

	case reflect.Float32, reflect.Float64:
		fv, err := strconv.ParseFloat(val, t.Bits())
		if err != nil {
			return redactParseErr(t, err, secret)
		}
		if err := fp.bounds.checkFloat(fv); err != nil {
			return redactRangeErr(err, secret)
		}
		dst.SetFloat(fv)
		return nil

	case reflect.Bool:
		bv, err := strconv.ParseBool(val)
		if err != nil {
			return redactParseErr(t, err, secret)
		}
		dst.SetBool(bv)
		return nil

	default:
		return fmt.Errorf("%w: %s", ErrUnsupportedType, safeTypeName(t))
	}
}

func checkDecodedBounds(v reflect.Value, bounds *numericBounds) error {
	switch bounds.kind {
	case boundInt:
		return bounds.checkInt(v.Int())
	case boundUint:
		return bounds.checkUint(v.Uint())
	case boundFloat:
		return bounds.checkFloat(v.Float())
	default:
		return nil
	}
}

func redactParseErr(t reflect.Type, err error, secret bool) error {
	if secret {
		return fmt.Errorf("invalid %s value (value redacted)", safeTypeName(t))
	}
	return err
}

func redactRangeErr(err error, secret bool) error {
	if secret {
		return fmt.Errorf("%w (value redacted)", ErrOutOfRange)
	}
	return err
}

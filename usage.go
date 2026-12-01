package env

import (
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"text/tabwriter"
)

// RedactedValue is the placeholder rendered for secret fields in Describe, Usage, and Dump output.
const RedactedValue = "[REDACTED]"

// FieldInfo describes the environment variable configuration of a single struct field.
type FieldInfo struct {
	// Field is the dot-separated path to the struct field (e.g., "DB.Port").
	Field string
	// Type is the Go type string of the field (e.g., "int", "time.Duration", "[]string").
	Type string
	// EnvNames lists all candidate environment variable names in lookup order (including prefixes).
	EnvNames []string
	// DisplayNames lists the primary environment variable names for human-readable documentation.
	DisplayNames []string
	// Required indicates whether the field is required.
	Required bool
	// Default is the configured default value, or RedactedValue if Secret is true and a default is set.
	Default string
	// Min is the configured minimum bound, if any.
	Min string
	// Max is the configured maximum bound, if any.
	Max string
	// Validators lists validator names configured on the field.
	Validators []string
	// Secret indicates whether the field (or an enclosing struct) is marked as sensitive.
	Secret bool
	// Desc is the human-readable field description from the `desc` tag option.
	Desc string
}

// Describe inspects struct type T (or *T) using the default parser and returns metadata
// for all env-tagged fields.
func Describe[T any]() ([]FieldInfo, error) {
	var zero T
	return defaultParser.Describe(zero)
}

// DescribeWith inspects struct type T (or *T) using parser p and returns metadata
// for all env-tagged fields.
func DescribeWith[T any](p *Parser) ([]FieldInfo, error) {
	var zero T
	return p.Describe(zero)
}

// Usage formats a human-readable plain-text table of environment variables for type T
// using the default parser.
func Usage[T any]() (string, error) {
	var zero T
	return defaultParser.Usage(zero)
}

// UsageMarkdown formats a GitHub-Flavored Markdown table of environment variables for type T
// using the default parser.
func UsageMarkdown[T any]() (string, error) {
	var zero T
	return defaultParser.UsageMarkdown(zero)
}

// Dump formats the env-tagged fields of target using the default parser, redacting any
// fields marked `secret` (or enclosed in a `secret` struct).
func Dump(target any) (string, error) {
	return defaultParser.Dump(target)
}

// Describe inspects target (a struct value, pointer to struct, or typed nil pointer to struct)
// and returns metadata for every env-tagged field. It validates the schema and returns an error
// if any field tag, validator, or type is invalid or recursive.
func (p *Parser) Describe(target any) ([]FieldInfo, error) {
	tagSep, sliceSep, err := p.validateConfig()
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, fmt.Errorf("%w: must be a struct or pointer to a struct", ErrInvalidTarget)
	}
	t := reflect.TypeOf(target)
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return nil, fmt.Errorf("%w: must be a struct or pointer to a struct", ErrInvalidTarget)
	}

	var infos []FieldInfo
	var errs []error
	p.describeStruct(t, p.NamePrefix, "", tagSep, sliceSep, false, []reflect.Type{t}, &infos, &errs)
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return infos, nil
}

func (p *Parser) describeStruct(
	t reflect.Type,
	prefix string,
	fieldPath string,
	tagSep string,
	sliceSep string,
	parentSecret bool,
	seenTypes []reflect.Type,
	infos *[]FieldInfo,
	errs *[]error,
) {
	plan := p.structPlanFor(t, tagSep, sliceSep)
	for i := range plan.fields {
		fp := &plan.fields[i]
		path := joinFieldPath(fieldPath, fp.name)
		isSecret := parentSecret || fp.tag.secret

		switch fp.kind {
		case kindNestedStruct:
			if fp.planErr != nil {
				*errs = append(*errs, &FieldError{Field: path, Err: sanitizePlanErr(fp.planErr, isSecret)})
				continue
			}
			elemType := fp.fieldType
			if slices.Contains(seenTypes, elemType) {
				*errs = append(*errs, &FieldError{
					Field: path,
					Err:   fmt.Errorf("%w: recursive struct type %s", ErrUnsupportedType, safeTypeName(elemType)),
				})
				continue
			}
			p.describeStruct(elemType, prefix+fp.tag.prefix, path, tagSep, sliceSep, isSecret, append(seenTypes, elemType), infos, errs)
			continue

		case kindNestedStructPtr:
			if fp.planErr != nil {
				*errs = append(*errs, &FieldError{Field: path, Err: sanitizePlanErr(fp.planErr, isSecret)})
				continue
			}
			elemType := fp.fieldType.Elem()
			if slices.Contains(seenTypes, elemType) {
				*errs = append(*errs, &FieldError{
					Field: path,
					Err:   fmt.Errorf("%w: recursive struct type %s", ErrUnsupportedType, safeTypeName(elemType)),
				})
				continue
			}
			p.describeStruct(elemType, prefix+fp.tag.prefix, path, tagSep, sliceSep, isSecret, append(seenTypes, elemType), infos, errs)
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

		def := fp.tag.defaultVal
		if isSecret && def != "" {
			def = RedactedValue
		}

		var validators []string
		if len(fp.tag.validators) > 0 {
			validators = make([]string, len(fp.tag.validators))
			copy(validators, fp.tag.validators)
		}

		*infos = append(*infos, FieldInfo{
			Field:        path,
			Type:         safeTypeName(fp.fieldType),
			EnvNames:     prefixedNames(prefix, fp.baseEnvNames),
			DisplayNames: prefixedNames(prefix, fp.displayNames),
			Required:     fp.tag.required,
			Default:      def,
			Min:          fp.tag.minStr,
			Max:          fp.tag.maxStr,
			Validators:   validators,
			Secret:       isSecret,
			Desc:         fp.tag.desc,
		})
	}
}

// Usage formats a plain-text aligned table documenting all env-tagged fields of target.
func (p *Parser) Usage(target any) (string, error) {
	infos, err := p.Describe(target)
	if err != nil {
		return "", err
	}

	var b strings.Builder
	tw := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "ENV VAR\tTYPE\tREQUIRED\tDEFAULT\tCONSTRAINTS\tDESCRIPTION")
	for i := range infos {
		info := &infos[i]
		req := "no"
		if info.Required {
			req = "yes"
		}
		_, _ = fmt.Fprintf(
			tw,
			"%s\t%s\t%s\t%s\t%s\t%s\n",
			normalizeTableCell(strings.Join(info.DisplayNames, ", ")),
			normalizeTableCell(info.Type),
			req,
			normalizeTableCell(info.Default),
			normalizeTableCell(formatConstraints(info)),
			normalizeTableCell(info.Desc),
		)
	}
	_ = tw.Flush()
	return b.String(), nil
}

// UsageMarkdown formats a GitHub-Flavored Markdown table documenting all env-tagged fields of target.
func (p *Parser) UsageMarkdown(target any) (string, error) {
	infos, err := p.Describe(target)
	if err != nil {
		return "", err
	}

	var b strings.Builder
	b.WriteString("| Env Var | Type | Required | Default | Constraints | Description |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- |\n")

	for i := range infos {
		info := &infos[i]
		envCell := formatMarkdownNames(info.DisplayNames)
		typeCell := formatMarkdownCode(info.Type)
		reqCell := "no"
		if info.Required {
			reqCell = "yes"
		}
		defCell := ""
		if info.Default != "" {
			defCell = formatMarkdownCode(info.Default)
		}
		constraintsCell := escapeMarkdownCell(formatConstraints(info))
		descCell := escapeMarkdownCell(info.Desc)

		_, _ = fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s |\n",
			envCell, typeCell, reqCell, defCell, constraintsCell, descCell)
	}

	return b.String(), nil
}

// Dump formats all env-tagged fields of target (a struct or non-nil pointer to a struct)
// as human-readable lines suitable for startup logging, automatically masking fields
// tagged with `secret` (or enclosed in a `secret` struct) as [RedactedValue] and escaping
// control characters to prevent log injection.
func (p *Parser) Dump(target any) (string, error) {
	tagSep, sliceSep, err := p.validateConfig()
	if err != nil {
		return "", err
	}
	if target == nil {
		return "", fmt.Errorf("%w: must be a struct or non-nil pointer to a struct", ErrInvalidTarget)
	}
	rv := reflect.ValueOf(target)
	var seenPtrs []uintptr
	if rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return "", fmt.Errorf("%w: must be a struct or non-nil pointer to a struct", ErrInvalidTarget)
		}
		seenPtrs = append(seenPtrs, rv.Pointer())
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Struct {
		return "", fmt.Errorf("%w: must be a struct or non-nil pointer to a struct", ErrInvalidTarget)
	}

	var b strings.Builder
	var errs []error
	p.dumpStruct(&b, rv, p.NamePrefix, "", tagSep, sliceSep, false, seenPtrs, &errs)
	if len(errs) > 0 {
		return "", errors.Join(errs...)
	}
	return b.String(), nil
}

func (p *Parser) dumpStruct(
	b *strings.Builder,
	v reflect.Value,
	prefix string,
	fieldPath string,
	tagSep string,
	sliceSep string,
	parentSecret bool,
	seenPtrs []uintptr,
	errs *[]error,
) {
	plan := p.structPlanFor(v.Type(), tagSep, sliceSep)
	for i := range plan.fields {
		fp := &plan.fields[i]
		fv := v.Field(fp.index)
		path := joinFieldPath(fieldPath, fp.name)
		isSecret := parentSecret || fp.tag.secret

		switch fp.kind {
		case kindNestedStruct:
			if fp.planErr != nil {
				*errs = append(*errs, &FieldError{Field: path, Err: sanitizePlanErr(fp.planErr, isSecret)})
				continue
			}
			p.dumpStruct(b, fv, prefix+fp.tag.prefix, path, tagSep, sliceSep, isSecret, seenPtrs, errs)
			continue

		case kindNestedStructPtr:
			if fp.planErr != nil {
				*errs = append(*errs, &FieldError{Field: path, Err: sanitizePlanErr(fp.planErr, isSecret)})
				continue
			}
			if fv.IsNil() {
				_, _ = fmt.Fprintf(b, "%s = <nil>\n", path)
				continue
			}
			ptr := fv.Pointer()
			if slices.Contains(seenPtrs, ptr) {
				*errs = append(*errs, &FieldError{
					Field: path,
					Err:   fmt.Errorf("%w: cyclic struct pointer %s", ErrUnsupportedType, safeTypeName(fv.Type())),
				})
				continue
			}
			p.dumpStruct(b, fv.Elem(), prefix+fp.tag.prefix, path, tagSep, sliceSep, isSecret, append(seenPtrs, ptr), errs)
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

		displayEnv := strings.Join(prefixedNames(prefix, fp.displayNames), "|")
		valStr := formatFieldValue(fv, fp.kind == kindSlice, isSecret)
		_, _ = fmt.Fprintf(b, "%s (%s) = %s\n", path, displayEnv, valStr)
	}
}

func formatFieldValue(v reflect.Value, isSlice, secret bool) string {
	if secret {
		return formatSecretValue(v, isSlice)
	}
	if isSlice {
		n := v.Len()
		parts := make([]string, n)
		for i := range n {
			parts[i] = formatLeafValue(v.Index(i))
		}
		return "[" + strings.Join(parts, " ") + "]"
	}
	return formatLeafValue(v)
}

// formatSecretValue applies constant-mask redaction for scalar secrets (never revealing
// false vs true or 0 vs non-zero) while preserving presence semantics for nil pointers,
// empty strings, and empty slices.
func formatSecretValue(v reflect.Value, isSlice bool) string {
	if isSlice {
		if v.Len() == 0 {
			return "<unset>"
		}
		return RedactedValue
	}
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			return "<nil>"
		}
		return RedactedValue
	case reflect.String:
		if v.Len() == 0 {
			return "<unset>"
		}
		return RedactedValue
	default:
		return RedactedValue
	}
}

func formatLeafValue(v reflect.Value) string {
	if v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return "<nil>"
		}
		v = v.Elem()
	}
	if v.Type() == urlType {
		if u, ok := v.Interface().(url.URL); ok {
			return escapeLogValue(u.String())
		}
	}
	return escapeLogValue(fmt.Sprint(v.Interface()))
}

func escapeLogValue(s string) string {
	needsEscape := false
	for i := range len(s) {
		if s[i] < 0x20 || s[i] == 0x7f {
			needsEscape = true
			break
		}
	}
	if !needsEscape {
		return s
	}
	var b strings.Builder
	b.Grow(len(s) + 4)
	for i := range len(s) {
		c := s[i]
		switch c {
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if c < 0x20 || c == 0x7f {
				_, _ = fmt.Fprintf(&b, `\x%02x`, c)
			} else {
				b.WriteByte(c)
			}
		}
	}
	return b.String()
}

func formatConstraints(info *FieldInfo) string {
	var parts []string
	if info.Min != "" {
		parts = append(parts, "min="+info.Min)
	}
	if info.Max != "" {
		parts = append(parts, "max="+info.Max)
	}
	if info.Secret {
		parts = append(parts, "secret")
	}
	parts = append(parts, info.Validators...)
	return strings.Join(parts, ", ")
}

func normalizeTableCell(s string) string {
	if !strings.ContainsAny(s, "\r\n\t") {
		return s
	}
	r := strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ", "\t", " ")
	return r.Replace(s)
}

func escapeMarkdownCell(s string) string {
	s = normalizeTableCell(s)
	return strings.ReplaceAll(s, "|", `\|`)
}

func formatMarkdownCode(s string) string {
	s = escapeMarkdownCell(s)
	// Use a backtick fence longer than any consecutive backtick run inside s.
	maxRun := 0
	curRun := 0
	for i := range len(s) {
		if s[i] == '`' {
			curRun++
			if curRun > maxRun {
				maxRun = curRun
			}
		} else {
			curRun = 0
		}
	}
	fence := strings.Repeat("`", maxRun+1)
	if strings.HasPrefix(s, "`") || strings.HasSuffix(s, "`") {
		return fence + " " + s + " " + fence
	}
	return fence + s + fence
}

func formatMarkdownNames(names []string) string {
	formatted := make([]string, len(names))
	for i, n := range names {
		formatted[i] = formatMarkdownCode(n)
	}
	return strings.Join(formatted, ", ")
}

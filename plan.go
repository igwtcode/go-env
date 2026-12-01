package env

import (
	"encoding"
	"errors"
	"fmt"
	"math"
	"math/big"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	optName     = "name"
	optRequired = "required"
	optDefault  = "default"
	optNoTrim   = "notrim"
	optLower    = "lower"
	optUpper    = "upper"
	optMin      = "min"
	optMax      = "max"
	optPrefix   = "prefix"
	optSecret   = "secret"
	optDesc     = "desc"
	optSkip     = "-"
)

var (
	durationType        = reflect.TypeFor[time.Duration]()
	urlType             = reflect.TypeFor[url.URL]()
	textUnmarshalerType = reflect.TypeFor[encoding.TextUnmarshaler]()
)

func isReservedOption(name string) bool {
	switch name {
	case optName, optRequired, optDefault, optNoTrim, optLower, optUpper,
		optMin, optMax, optPrefix, optSecret, optDesc, optSkip:
		return true
	default:
		return false
	}
}

type fieldKind uint8

const (
	kindLeaf fieldKind = iota
	kindSlice
	kindNestedStruct
	kindNestedStructPtr
)

type tagSpec struct {
	skip        bool
	hasName     bool
	names       []string
	hasPrefix   bool
	prefix      string
	hasDefault  bool
	defaultVal  string
	required    bool
	noTrim      bool
	lower       bool
	upper       bool
	secret      bool
	desc        string
	hasMin      bool
	minStr      string
	hasMax      bool
	maxStr      string
	validators  []string
	awsValCount int
	invalidOpt  string
}

type boundKind uint8

const (
	boundNone boundKind = iota
	boundInt
	boundUint
	boundFloat
	boundDuration
)

type boundValue struct {
	set        bool
	alwaysTrue bool // bound is outside destination domain on the permissive side
	impossible bool // bound is outside destination domain on the restrictive side
	raw        string
	i64        int64
	u64        uint64
	f64        float64
	dur        time.Duration
}

type numericBounds struct {
	kind boundKind
	min  boundValue
	max  boundValue
}

func (b *numericBounds) checkInt(v int64) error {
	if b.min.set && !b.min.alwaysTrue {
		if b.min.impossible || v < b.min.i64 {
			return fmt.Errorf("%w: value %d is less than minimum %s", ErrOutOfRange, v, b.min.raw)
		}
	}
	if b.max.set && !b.max.alwaysTrue {
		if b.max.impossible || v > b.max.i64 {
			return fmt.Errorf("%w: value %d is greater than maximum %s", ErrOutOfRange, v, b.max.raw)
		}
	}
	return nil
}

func (b *numericBounds) checkUint(v uint64) error {
	if b.min.set && !b.min.alwaysTrue {
		if b.min.impossible || v < b.min.u64 {
			return fmt.Errorf("%w: value %d is less than minimum %s", ErrOutOfRange, v, b.min.raw)
		}
	}
	if b.max.set && !b.max.alwaysTrue {
		if b.max.impossible || v > b.max.u64 {
			return fmt.Errorf("%w: value %d is greater than maximum %s", ErrOutOfRange, v, b.max.raw)
		}
	}
	return nil
}

func (b *numericBounds) checkFloat(v float64) error {
	if (b.min.set || b.max.set) && math.IsNaN(v) {
		return fmt.Errorf("%w: NaN is not allowed when min/max bounds are set", ErrOutOfRange)
	}
	if b.min.set && v < b.min.f64 {
		return fmt.Errorf("%w: value %g is less than minimum %s", ErrOutOfRange, v, b.min.raw)
	}
	if b.max.set && v > b.max.f64 {
		return fmt.Errorf("%w: value %g is greater than maximum %s", ErrOutOfRange, v, b.max.raw)
	}
	return nil
}

func (b *numericBounds) checkDuration(v time.Duration) error {
	if b.min.set && v < b.min.dur {
		return fmt.Errorf("%w: duration %s is less than minimum %s", ErrOutOfRange, v, b.min.raw)
	}
	if b.max.set && v > b.max.dur {
		return fmt.Errorf("%w: duration %s is greater than maximum %s", ErrOutOfRange, v, b.max.raw)
	}
	return nil
}

type fieldPlan struct {
	index        int
	name         string
	fieldType    reflect.Type
	kind         fieldKind
	hasTag       bool
	tag          tagSpec
	baseEnvNames []string // unprefixed, deduplicated lookup names
	displayNames []string // unprefixed primary display names for Usage/Dump
	bounds       numericBounds
	planErr      error
}

type structPlan struct {
	fields []fieldPlan
}

type customPlanKey struct {
	typ      reflect.Type
	tagSep   string
	sliceSep string
}

// defaultStructPlanCache caches plans only for the default separator pair so dynamic
// custom separators never cause unbounded process-global cache growth.
var defaultStructPlanCache sync.Map // map[reflect.Type]*structPlan

func (p *Parser) structPlanFor(t reflect.Type, tagSep, sliceSep string) *structPlan {
	if tagSep == DefaultTagOptionSeparator && sliceSep == DefaultSliceValueSeparator {
		if cached, ok := defaultStructPlanCache.Load(t); ok {
			if plan, ok := cached.(*structPlan); ok {
				return plan
			}
		}
		plan := buildStructPlan(t, tagSep, sliceSep)
		actual, loaded := defaultStructPlanCache.LoadOrStore(t, plan)
		if loaded {
			if existing, ok := actual.(*structPlan); ok {
				return existing
			}
		}
		return plan
	}

	// Scope custom-separator plan caching to the parser's own lifetime when ext exists.
	if p != nil && p.ext != nil {
		key := customPlanKey{typ: t, tagSep: tagSep, sliceSep: sliceSep}
		if cached, ok := p.ext.customPlan.Load(key); ok {
			if plan, ok := cached.(*structPlan); ok {
				return plan
			}
		}
		plan := buildStructPlan(t, tagSep, sliceSep)
		actual, loaded := p.ext.customPlan.LoadOrStore(key, plan)
		if loaded {
			if existing, ok := actual.(*structPlan); ok {
				return existing
			}
		}
		return plan
	}

	return buildStructPlan(t, tagSep, sliceSep)
}

// safeTypeName returns a human-readable type name without exposing struct tags
// inside anonymous struct definitions.
func safeTypeName(t reflect.Type) string {
	if t == nil {
		return "<nil>"
	}
	if t.Name() != "" {
		return t.String()
	}
	switch t.Kind() {
	case reflect.Pointer:
		return "*" + safeTypeName(t.Elem())
	case reflect.Slice:
		return "[]" + safeTypeName(t.Elem())
	case reflect.Array:
		return fmt.Sprintf("[%d]%s", t.Len(), safeTypeName(t.Elem()))
	case reflect.Map:
		return "map[" + safeTypeName(t.Key()) + "]" + safeTypeName(t.Elem())
	case reflect.Struct:
		return "struct{...}"
	default:
		return t.Kind().String()
	}
}

func isTextUnmarshaler(t reflect.Type) bool {
	return t.Implements(textUnmarshalerType) || reflect.PointerTo(t).Implements(textUnmarshalerType)
}

func isSpecialLeafType(t reflect.Type) bool {
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t == durationType || t == urlType || isTextUnmarshaler(t)
}

func isSupportedLeafType(t reflect.Type) bool {
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == durationType || t == urlType || isTextUnmarshaler(t) {
		return true
	}
	switch t.Kind() {
	case reflect.String,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64,
		reflect.Bool:
		return true
	default:
		return false
	}
}

// hasNestedEnvFields reports whether struct type t contains any exported env-tagged
// fields or nested config structs (guarding against cycles).
func hasNestedEnvFields(t reflect.Type, seen []reflect.Type) bool {
	if slices.Contains(seen, t) {
		return false
	}
	seen = append(seen, t)
	for i := range t.NumField() {
		sf := t.Field(i)
		if !sf.IsExported() {
			continue
		}
		if tagVal, ok := sf.Tag.Lookup("env"); ok {
			if strings.TrimSpace(tagVal) != optSkip {
				return true
			}
			continue
		}
		ft := sf.Type
		if ft.Kind() == reflect.Pointer {
			ft = ft.Elem()
		}
		if ft.Kind() == reflect.Struct && !isSpecialLeafType(ft) && hasNestedEnvFields(ft, seen) {
			return true
		}
	}
	return false
}

func classifyField(t reflect.Type, hasTag bool, tag *tagSpec) fieldKind {
	// Named slice types implementing encoding.TextUnmarshaler (e.g., net.IP) decode as leaves.
	if t.Kind() == reflect.Slice {
		if isSpecialLeafType(t) {
			return kindLeaf
		}
		return kindSlice
	}

	if t.Kind() == reflect.Struct {
		if !isSpecialLeafType(t) {
			return kindNestedStruct
		}
		// A struct implementing TextUnmarshaler (e.g., time.Time, or a config embedding time.Time):
		// if tagged without `prefix`, decode as leaf; otherwise traverse if it has nested env fields.
		if hasTag && !tag.hasPrefix {
			return kindLeaf
		}
		if hasNestedEnvFields(t, nil) {
			return kindNestedStruct
		}
		return kindLeaf
	}

	if t.Kind() == reflect.Pointer && t.Elem().Kind() == reflect.Struct {
		elem := t.Elem()
		if !isSpecialLeafType(elem) {
			return kindNestedStructPtr
		}
		if hasTag && !tag.hasPrefix {
			return kindLeaf
		}
		if hasNestedEnvFields(elem, nil) {
			return kindNestedStructPtr
		}
		return kindLeaf
	}

	return kindLeaf
}

func buildStructPlan(t reflect.Type, tagSep, sliceSep string) *structPlan {
	n := t.NumField()
	fields := make([]fieldPlan, 0, n)

	for i := range n {
		sf := t.Field(i)
		if !sf.IsExported() {
			continue
		}

		tagVal, hasTag := sf.Tag.Lookup("env")
		var spec tagSpec
		if hasTag {
			spec = parseTag(tagVal, tagSep, sliceSep)
		}

		kind := classifyField(sf.Type, hasTag, &spec)

		// Skip untagged leaf/slice fields completely.
		if !hasTag && kind != kindNestedStruct && kind != kindNestedStructPtr {
			continue
		}

		// Skip explicitly ignored fields (`env:"-"`), unless the tag is malformed.
		if spec.skip && spec.invalidOpt == "" {
			continue
		}

		fp := fieldPlan{
			index:     i,
			name:      sf.Name,
			fieldType: sf.Type,
			kind:      kind,
			hasTag:    hasTag,
			tag:       spec,
		}

		if kind == kindLeaf || kind == kindSlice {
			fp.baseEnvNames = computeBaseEnvNames(sf.Name, fp.tag.names)
			if len(fp.tag.names) > 0 {
				fp.displayNames = fp.tag.names
			} else {
				fp.displayNames = []string{strings.ToUpper(sf.Name)}
			}
			fp.planErr = validateLeafPlan(&fp)
		} else {
			fp.planErr = validateNestedPlan(&fp)
		}

		fields = append(fields, fp)
	}

	return &structPlan{fields: fields}
}

func computeBaseEnvNames(fieldName string, tagNames []string) []string {
	envNames := make([]string, 0, len(tagNames)+3)
	appendUnique := func(s string) {
		if s != "" && !slices.Contains(envNames, s) {
			envNames = append(envNames, s)
		}
	}
	for _, n := range tagNames {
		appendUnique(n)
	}
	appendUnique(fieldName)
	appendUnique(strings.ToUpper(fieldName))
	appendUnique(strings.ToLower(fieldName))
	return envNames
}

func validateNestedPlan(fp *fieldPlan) error {
	if fp.tag.invalidOpt != "" {
		return fmt.Errorf("%w: unrecognized option %q", ErrInvalidTag, fp.tag.invalidOpt)
	}
	if fp.tag.hasName || fp.tag.hasDefault || fp.tag.required || fp.tag.noTrim ||
		fp.tag.lower || fp.tag.upper || fp.tag.hasMin || fp.tag.hasMax || len(fp.tag.validators) > 0 {
		return fmt.Errorf("%w: nested struct field %q only supports prefix, secret, desc, or -", ErrInvalidTag, fp.name)
	}
	return nil
}

func validateLeafPlan(fp *fieldPlan) error {
	if fp.tag.invalidOpt != "" {
		return fmt.Errorf("%w: unrecognized option %q", ErrInvalidTag, fp.tag.invalidOpt)
	}
	if fp.tag.hasPrefix {
		return fmt.Errorf("%w: prefix is only supported on nested struct fields", ErrInvalidTag)
	}
	if fp.tag.awsValCount > 1 {
		return fmt.Errorf("%w: multiple v_aws validation options provided for field %q (only one is allowed)", ErrInvalidTag, fp.name)
	}

	elemType := fp.fieldType
	if fp.kind == kindSlice {
		elemType = fp.fieldType.Elem()
	}
	if !isSupportedLeafType(elemType) {
		return fmt.Errorf("%w: %s", ErrUnsupportedType, safeTypeName(fp.fieldType))
	}

	if fp.tag.hasMin || fp.tag.hasMax {
		bounds, err := parseBounds(fp.fieldType, &fp.tag)
		if err != nil {
			return err
		}
		fp.bounds = bounds
	}
	return nil
}

func sanitizePlanErr(err error, secret bool) error {
	if err == nil || !secret {
		return err
	}
	if errors.Is(err, ErrInvalidTag) {
		return fmt.Errorf("%w: invalid tag option (redacted)", ErrInvalidTag)
	}
	return err
}

func parseTag(tag, tagSep, sliceSep string) tagSpec {
	var spec tagSpec
	if tag == "" {
		return spec
	}

	processPart := func(part string) {
		if strings.TrimSpace(part) == "" {
			return
		}
		key, val, hasVal := strings.Cut(part, "=")
		key = strings.TrimSpace(strings.ToLower(key))
		if key == "" {
			return
		}

		switch key {
		case optSkip:
			if hasVal {
				spec.invalidOpt = part
				return
			}
			spec.skip = true
		case optName:
			if !hasVal {
				spec.invalidOpt = part
				return
			}
			spec.hasName = true
			if val != "" {
				if sliceSep == "" {
					spec.names = append(spec.names, val)
				} else {
					for name := range strings.SplitSeq(val, sliceSep) {
						if name != "" {
							spec.names = append(spec.names, name)
						}
					}
				}
			}
		case optDefault:
			if !hasVal {
				spec.invalidOpt = part
				return
			}
			if val != "" {
				spec.hasDefault = true
				spec.defaultVal = val
			} else {
				spec.hasDefault = false
				spec.defaultVal = ""
			}
		case optRequired:
			if hasVal {
				spec.invalidOpt = part
				return
			}
			spec.required = true
		case optNoTrim:
			if hasVal {
				spec.invalidOpt = part
				return
			}
			spec.noTrim = true
		case optLower:
			if hasVal {
				spec.invalidOpt = part
				return
			}
			spec.lower = true
		case optUpper:
			if hasVal {
				spec.invalidOpt = part
				return
			}
			spec.upper = true
		case optSecret:
			// Always mark secret=true even if malformed (e.g., secret=true) so redaction is never bypassed.
			spec.secret = true
			if hasVal {
				spec.invalidOpt = part
			}
		case optPrefix:
			if !hasVal {
				spec.invalidOpt = part
				return
			}
			spec.hasPrefix = true
			spec.prefix = val
		case optDesc:
			if !hasVal {
				spec.invalidOpt = part
				return
			}
			spec.desc = val
		case optMin:
			if !hasVal || val == "" {
				spec.invalidOpt = part
				return
			}
			spec.hasMin = true
			spec.minStr = val
		case optMax:
			if !hasVal || val == "" {
				spec.invalidOpt = part
				return
			}
			spec.hasMax = true
			spec.maxStr = val
		default:
			if hasVal {
				spec.invalidOpt = part
				return
			}
			if !slices.Contains(spec.validators, key) {
				spec.validators = append(spec.validators, key)
				if isAWSValidator(key) {
					spec.awsValCount++
				}
			}
		}
	}

	if tagSep == "" {
		processPart(tag)
		return spec
	}
	for part := range strings.SplitSeq(tag, tagSep) {
		processPart(part)
	}
	return spec
}

func unwrapBaseType(t reflect.Type) reflect.Type {
	if t.Kind() == reflect.Slice && !isSpecialLeafType(t) {
		t = t.Elem()
	}
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t
}

func parseBounds(fieldType reflect.Type, tag *tagSpec) (numericBounds, error) {
	base := unwrapBaseType(fieldType)
	var b numericBounds

	switch {
	case base == durationType:
		b.kind = boundDuration
		if tag.hasMin {
			d, err := parseDurationValue(tag.minStr)
			if err != nil {
				return b, fmt.Errorf("%w: invalid min duration %q", ErrInvalidTag, tag.minStr)
			}
			b.min = boundValue{set: true, raw: tag.minStr, dur: d}
		}
		if tag.hasMax {
			d, err := parseDurationValue(tag.maxStr)
			if err != nil {
				return b, fmt.Errorf("%w: invalid max duration %q", ErrInvalidTag, tag.maxStr)
			}
			b.max = boundValue{set: true, raw: tag.maxStr, dur: d}
		}
		if b.min.set && b.max.set && b.min.dur > b.max.dur {
			return b, fmt.Errorf("%w: min %q is greater than max %q", ErrInvalidTag, tag.minStr, tag.maxStr)
		}
		return b, nil

	case isSignedInt(base.Kind()):
		b.kind = boundInt
		var minRat, maxRat *big.Rat
		if tag.hasMin {
			r, err := parseRationalBound(tag.minStr)
			if err != nil {
				return b, fmt.Errorf("%w: invalid min value %q", ErrInvalidTag, tag.minStr)
			}
			minRat = r
			b.min = intMinBound(r, tag.minStr)
		}
		if tag.hasMax {
			r, err := parseRationalBound(tag.maxStr)
			if err != nil {
				return b, fmt.Errorf("%w: invalid max value %q", ErrInvalidTag, tag.maxStr)
			}
			maxRat = r
			b.max = intMaxBound(r, tag.maxStr)
		}
		if minRat != nil && maxRat != nil && minRat.Cmp(maxRat) > 0 {
			return b, fmt.Errorf("%w: min %q is greater than max %q", ErrInvalidTag, tag.minStr, tag.maxStr)
		}
		return b, nil

	case isUnsignedInt(base.Kind()):
		b.kind = boundUint
		var minRat, maxRat *big.Rat
		if tag.hasMin {
			r, err := parseRationalBound(tag.minStr)
			if err != nil {
				return b, fmt.Errorf("%w: invalid min value %q", ErrInvalidTag, tag.minStr)
			}
			minRat = r
			b.min = uintMinBound(r, tag.minStr)
		}
		if tag.hasMax {
			r, err := parseRationalBound(tag.maxStr)
			if err != nil {
				return b, fmt.Errorf("%w: invalid max value %q", ErrInvalidTag, tag.maxStr)
			}
			maxRat = r
			b.max = uintMaxBound(r, tag.maxStr)
		}
		if minRat != nil && maxRat != nil && minRat.Cmp(maxRat) > 0 {
			return b, fmt.Errorf("%w: min %q is greater than max %q", ErrInvalidTag, tag.minStr, tag.maxStr)
		}
		return b, nil

	case base.Kind() == reflect.Float32 || base.Kind() == reflect.Float64:
		b.kind = boundFloat
		bits := base.Bits()
		if tag.hasMin {
			f, err := parseFloatBound(tag.minStr, bits)
			if err != nil {
				return b, fmt.Errorf("%w: invalid min value %q", ErrInvalidTag, tag.minStr)
			}
			b.min = boundValue{set: true, raw: tag.minStr, f64: f}
		}
		if tag.hasMax {
			f, err := parseFloatBound(tag.maxStr, bits)
			if err != nil {
				return b, fmt.Errorf("%w: invalid max value %q", ErrInvalidTag, tag.maxStr)
			}
			b.max = boundValue{set: true, raw: tag.maxStr, f64: f}
		}
		if b.min.set && b.max.set && b.min.f64 > b.max.f64 {
			return b, fmt.Errorf("%w: min %q is greater than max %q", ErrInvalidTag, tag.minStr, tag.maxStr)
		}
		return b, nil

	default:
		return b, fmt.Errorf("%w: min/max not supported for type %s", ErrInvalidTag, safeTypeName(base))
	}
}

func isSignedInt(k reflect.Kind) bool {
	switch k {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return true
	default:
		return false
	}
}

func isUnsignedInt(k reflect.Kind) bool {
	switch k {
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return true
	default:
		return false
	}
}

// parseDurationValue accepts Go duration strings (e.g. "5s", "100ms") as well as
// decimal integer nanosecond counts for v1.1.2 compatibility.
func parseDurationValue(s string) (time.Duration, error) {
	if d, err := time.ParseDuration(s); err == nil {
		return d, nil
	}
	ns, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, err
	}
	return time.Duration(ns), nil
}

func parseRationalBound(s string) (*big.Rat, error) {
	if s == "" || strings.ContainsRune(s, '/') {
		return nil, fmt.Errorf("invalid numeric bound %q", s)
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return nil, fmt.Errorf("invalid numeric bound %q", s)
	}
	return r, nil
}

func ratCeil(r *big.Rat) *big.Int {
	q, rem := new(big.Int).QuoRem(r.Num(), r.Denom(), new(big.Int))
	if rem.Sign() > 0 {
		q.Add(q, big.NewInt(1))
	}
	return q
}

func ratFloor(r *big.Rat) *big.Int {
	q, rem := new(big.Int).QuoRem(r.Num(), r.Denom(), new(big.Int))
	if rem.Sign() < 0 {
		q.Sub(q, big.NewInt(1))
	}
	return q
}

func intMinBound(r *big.Rat, raw string) boundValue {
	c := ratCeil(r)
	if !c.IsInt64() {
		if c.Sign() > 0 {
			return boundValue{set: true, impossible: true, raw: raw}
		}
		return boundValue{set: true, alwaysTrue: true, raw: raw}
	}
	return boundValue{set: true, raw: raw, i64: c.Int64()}
}

func intMaxBound(r *big.Rat, raw string) boundValue {
	fl := ratFloor(r)
	if !fl.IsInt64() {
		if fl.Sign() < 0 {
			return boundValue{set: true, impossible: true, raw: raw}
		}
		return boundValue{set: true, alwaysTrue: true, raw: raw}
	}
	return boundValue{set: true, raw: raw, i64: fl.Int64()}
}

func uintMinBound(r *big.Rat, raw string) boundValue {
	c := ratCeil(r)
	if c.Sign() <= 0 {
		return boundValue{set: true, alwaysTrue: true, raw: raw}
	}
	if !c.IsUint64() {
		return boundValue{set: true, impossible: true, raw: raw}
	}
	return boundValue{set: true, raw: raw, u64: c.Uint64()}
}

func uintMaxBound(r *big.Rat, raw string) boundValue {
	fl := ratFloor(r)
	if fl.Sign() < 0 {
		return boundValue{set: true, impossible: true, raw: raw}
	}
	if !fl.IsUint64() {
		return boundValue{set: true, alwaysTrue: true, raw: raw}
	}
	return boundValue{set: true, raw: raw, u64: fl.Uint64()}
}

func parseFloatBound(s string, bits int) (float64, error) {
	f, err := strconv.ParseFloat(s, bits)
	if err != nil {
		return 0, err
	}
	if math.IsNaN(f) {
		return 0, fmt.Errorf("NaN is not a valid bound")
	}
	return f, nil
}

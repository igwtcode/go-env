package env_test

import (
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/igwtcode/go-env"
)

// Compile-time v1.1.2 compatibility check: Parser must remain comparable.
var _ map[env.Parser]struct{}

type logLevel int

const (
	levelDebug logLevel = iota + 1
	levelInfo
	levelWarn
	levelError
)

func (l *logLevel) UnmarshalText(text []byte) error {
	switch strings.ToLower(string(text)) {
	case "debug":
		*l = levelDebug
	case "info":
		*l = levelInfo
	case "warn":
		*l = levelWarn
	case "error":
		*l = levelError
	default:
		return fmt.Errorf("unknown log level %q", string(text))
	}
	return nil
}

func TestScalarTypesAndOptions(t *testing.T) {
	t.Parallel()

	type Config struct {
		Str       string  `env:"name=STR"`
		Trimmed   string  `env:"name=TRIMMED"`
		NoTrim    string  `env:"name=NOTRIM,notrim"`
		Lower     string  `env:"name=LOWER,lower"`
		Upper     string  `env:"name=UPPER,upper"`
		BothCase  string  `env:"name=BOTH_CASE,lower,upper"`
		EmptyTag  string  `env:""`
		Fallback  string  `env:"name=PRIMARY|SECONDARY"`
		Defaulted string  `env:"name=DEF,default=a=b"`
		I         int     `env:"name=I"`
		I8        int8    `env:"name=I8"`
		I16       int16   `env:"name=I16"`
		I32       int32   `env:"name=I32"`
		I64       int64   `env:"name=I64"`
		U         uint    `env:"name=U"`
		U8        uint8   `env:"name=U8"`
		U16       uint16  `env:"name=U16"`
		U32       uint32  `env:"name=U32"`
		U64       uint64  `env:"name=U64"`
		F32       float32 `env:"name=F32"`
		F64       float64 `env:"name=F64"`
		BTrue     bool    `env:"name=BTRUE"`
		BZero     bool    `env:"name=BZERO"`
		Untagged  string
		Skipped   string `env:"-"`
		private   string `env:"name=PRIVATE"`
	}

	m := map[string]string{
		"STR":       "hello world",
		"TRIMMED":   "  padded  ",
		"NOTRIM":    "  keep  ",
		"LOWER":     "HeLLo",
		"UPPER":     "HeLLo",
		"BOTH_CASE": "MiXeD",
		"emptytag":  "matched-lowercase",
		"PRIMARY":   "",
		"SECONDARY": "second",
		"I":         "-42",
		"I8":        "-128",
		"I16":       "32767",
		"I32":       "-2147483648",
		"I64":       "9223372036854775807",
		"U":         "42",
		"U8":        "255",
		"U16":       "65535",
		"U32":       "4294967295",
		"U64":       "18446744073709551615",
		"F32":       "1.5",
		"F64":       "-3.14159",
		"BTRUE":     "1",
		"BZERO":     "0",
		"SKIPPED":   "should-ignore",
		"PRIVATE":   "should-ignore",
	}

	cfg, err := env.ParseWith[Config](env.NewParser().WithMap(m))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.Str != "hello world" || cfg.Trimmed != "padded" || cfg.NoTrim != "  keep  " {
		t.Errorf("string/trim mismatch: %+v", cfg)
	}
	if cfg.Lower != "hello" || cfg.Upper != "HELLO" || cfg.BothCase != "MIXED" {
		t.Errorf("case normalization mismatch: %+v", cfg)
	}
	if cfg.EmptyTag != "matched-lowercase" || cfg.Fallback != "second" || cfg.Defaulted != "a=b" {
		t.Errorf("lookup/default mismatch: %+v", cfg)
	}
	if cfg.I != -42 || cfg.I8 != -128 || cfg.I16 != 32767 || cfg.I32 != -2147483648 || cfg.I64 != math.MaxInt64 {
		t.Errorf("signed int mismatch: %+v", cfg)
	}
	if cfg.U != 42 || cfg.U8 != 255 || cfg.U16 != 65535 || cfg.U32 != math.MaxUint32 || cfg.U64 != math.MaxUint64 {
		t.Errorf("unsigned int mismatch: %+v", cfg)
	}
	if cfg.F32 != 1.5 || cfg.F64 != -3.14159 || !cfg.BTrue || cfg.BZero {
		t.Errorf("float/bool mismatch: %+v", cfg)
	}
	if cfg.Untagged != "" || cfg.Skipped != "" || cfg.private != "" {
		t.Errorf("untagged/skipped/private fields should stay empty: %+v", cfg)
	}
}

func TestNumericBitWidthOverflow(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		run  func() error
	}{
		{
			name: "int8 overflow",
			run: func() error {
				type C struct {
					V int8 `env:"name=V"`
				}
				_, err := env.ParseWith[C](env.NewParser().WithMap(map[string]string{"V": "128"}))
				return err
			},
		},
		{
			name: "uint8 overflow",
			run: func() error {
				type C struct {
					V uint8 `env:"name=V"`
				}
				_, err := env.ParseWith[C](env.NewParser().WithMap(map[string]string{"V": "256"}))
				return err
			},
		},
		{
			name: "int16 overflow",
			run: func() error {
				type C struct {
					V int16 `env:"name=V"`
				}
				_, err := env.ParseWith[C](env.NewParser().WithMap(map[string]string{"V": "40000"}))
				return err
			},
		},
		{
			name: "uint16 negative",
			run: func() error {
				type C struct {
					V uint16 `env:"name=V"`
				}
				_, err := env.ParseWith[C](env.NewParser().WithMap(map[string]string{"V": "-1"}))
				return err
			},
		},
		{
			name: "float32 overflow",
			run: func() error {
				type C struct {
					V float32 `env:"name=V"`
				}
				_, err := env.ParseWith[C](env.NewParser().WithMap(map[string]string{"V": "1e40"}))
				return err
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if err := tc.run(); err == nil {
				t.Fatalf("expected overflow error for %s, got nil", tc.name)
			}
		})
	}
}

func TestMinMaxBounds(t *testing.T) {
	t.Parallel()

	t.Run("int exact int64 precision", func(t *testing.T) {
		t.Parallel()
		type C struct {
			V int64 `env:"name=V,min=9007199254740993,max=9007199254740995"`
		}
		// 9007199254740992 == 2^53; 9007199254740993 would lose precision if cast to float64.
		if _, err := env.ParseWith[C](env.NewParser().WithMap(map[string]string{"V": "9007199254740992"})); !errors.Is(err, env.ErrOutOfRange) {
			t.Fatalf("expected ErrOutOfRange below int64 min, got %v", err)
		}
		cfg, err := env.ParseWith[C](env.NewParser().WithMap(map[string]string{"V": "9007199254740993"}))
		if err != nil || cfg.V != 9007199254740993 {
			t.Fatalf("expected 9007199254740993, got %d (err=%v)", cfg.V, err)
		}
		if _, err := env.ParseWith[C](env.NewParser().WithMap(map[string]string{"V": "9007199254740996"})); !errors.Is(err, env.ErrOutOfRange) {
			t.Fatalf("expected ErrOutOfRange above int64 max, got %v", err)
		}
	})

	t.Run("uint min and max enforced", func(t *testing.T) {
		t.Parallel()
		type C struct {
			Port uint `env:"name=PORT,min=1024,max=65535"`
		}
		if _, err := env.ParseWith[C](env.NewParser().WithMap(map[string]string{"PORT": "80"})); !errors.Is(err, env.ErrOutOfRange) {
			t.Fatalf("expected ErrOutOfRange below uint min, got %v", err)
		}
		if _, err := env.ParseWith[C](env.NewParser().WithMap(map[string]string{"PORT": "70000"})); !errors.Is(err, env.ErrOutOfRange) {
			t.Fatalf("expected ErrOutOfRange above uint max, got %v", err)
		}
		cfg, err := env.ParseWith[C](env.NewParser().WithMap(map[string]string{"PORT": "8080"}))
		if err != nil || cfg.Port != 8080 {
			t.Fatalf("expected 8080, got %d (err=%v)", cfg.Port, err)
		}
	})

	t.Run("uint64 exact high precision", func(t *testing.T) {
		t.Parallel()
		type C struct {
			V uint64 `env:"name=V,min=18446744073709551614,max=18446744073709551615"`
		}
		if _, err := env.ParseWith[C](env.NewParser().WithMap(map[string]string{"V": "18446744073709551613"})); !errors.Is(err, env.ErrOutOfRange) {
			t.Fatalf("expected ErrOutOfRange, got %v", err)
		}
		cfg, err := env.ParseWith[C](env.NewParser().WithMap(map[string]string{"V": "18446744073709551615"}))
		if err != nil || cfg.V != math.MaxUint64 {
			t.Fatalf("expected MaxUint64, got %d (err=%v)", cfg.V, err)
		}
	})

	t.Run("float and duration bounds", func(t *testing.T) {
		t.Parallel()
		type C struct {
			Rate    float64       `env:"name=RATE,min=0.5,max=2.5"`
			Timeout time.Duration `env:"name=TIMEOUT,min=100ms,max=5s"`
			Ports   []int         `env:"name=PORTS,min=1000,max=2000"`
		}
		cfg, err := env.ParseWith[C](env.NewParser().WithMap(map[string]string{
			"RATE":    "1.5",
			"TIMEOUT": "2s",
			"PORTS":   "1000|1500|2000",
		}))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.Rate != 1.5 || cfg.Timeout != 2*time.Second || !slices.Equal(cfg.Ports, []int{1000, 1500, 2000}) {
			t.Fatalf("unexpected values: %+v", cfg)
		}

		_, err = env.ParseWith[C](env.NewParser().WithMap(map[string]string{
			"RATE":    "3.0",
			"TIMEOUT": "50ms",
			"PORTS":   "1500|9999",
		}))
		if !errors.Is(err, env.ErrOutOfRange) {
			t.Fatalf("expected ErrOutOfRange, got %v", err)
		}
	})

	t.Run("invalid bound tags and edge bounds", func(t *testing.T) {
		t.Parallel()
		type BadMin struct {
			Port int `env:"name=PORT,min=abc"`
		}
		if _, err := env.ParseWith[BadMin](env.NewParser().WithMap(map[string]string{"PORT": "80"})); !errors.Is(err, env.ErrInvalidTag) {
			t.Fatalf("expected ErrInvalidTag for bad min, got %v", err)
		}
		type BadFloatNaN struct {
			Rate float64 `env:"name=RATE,min=NaN"`
		}
		if _, err := env.ParseWith[BadFloatNaN](env.NewParser().WithMap(map[string]string{"RATE": "1.0"})); !errors.Is(err, env.ErrInvalidTag) {
			t.Fatalf("expected ErrInvalidTag for NaN bound, got %v", err)
		}
		type BadDurBound struct {
			D time.Duration `env:"name=D,max=nope"`
		}
		if _, err := env.ParseWith[BadDurBound](env.NewParser().WithMap(map[string]string{"D": "1s"})); !errors.Is(err, env.ErrInvalidTag) {
			t.Fatalf("expected ErrInvalidTag for bad duration bound, got %v", err)
		}
		type MinOnString struct {
			Name string `env:"name=NAME,min=1"`
		}
		if _, err := env.ParseWith[MinOnString](env.NewParser().WithMap(map[string]string{"NAME": "x"})); !errors.Is(err, env.ErrInvalidTag) {
			t.Fatalf("expected ErrInvalidTag for min on string, got %v", err)
		}
		type FloatBoundOnInt struct {
			V int `env:"name=V,min=1.5,max=3.5"`
		}
		if _, err := env.ParseWith[FloatBoundOnInt](env.NewParser().WithMap(map[string]string{"V": "1"})); !errors.Is(err, env.ErrOutOfRange) {
			t.Fatalf("expected ErrOutOfRange for int below float min, got %v", err)
		}
		if _, err := env.ParseWith[FloatBoundOnInt](env.NewParser().WithMap(map[string]string{"V": "4"})); !errors.Is(err, env.ErrOutOfRange) {
			t.Fatalf("expected ErrOutOfRange for int above float max, got %v", err)
		}
		type NegativeBoundOnUint struct {
			A uint `env:"name=A,min=-5"`
			B uint `env:"name=B,max=-0.5"`
		}
		_, err := env.ParseWith[NegativeBoundOnUint](env.NewParser().WithMap(map[string]string{"A": "0", "B": "0"}))
		if !errors.Is(err, env.ErrOutOfRange) {
			t.Fatalf("expected ErrOutOfRange for uint with negative max, got %v", err)
		}
		if !strings.Contains(err.Error(), "-0.5") {
			t.Errorf("expected error to quote original bound -0.5, got %v", err)
		}

		// Exact rational bound precision above 2^53.
		type RatBoundInt struct {
			V int64 `env:"name=V,min=9007199254740993.0"`
		}
		if _, err := env.ParseWith[RatBoundInt](env.NewParser().WithMap(map[string]string{"V": "9007199254740992"})); !errors.Is(err, env.ErrOutOfRange) {
			t.Fatalf("expected ErrOutOfRange below 9007199254740993.0, got %v", err)
		}
		if cfg, err := env.ParseWith[RatBoundInt](env.NewParser().WithMap(map[string]string{"V": "9007199254740993"})); err != nil || cfg.V != 9007199254740993 {
			t.Fatalf("expected 9007199254740993 to pass, got %d (err=%v)", cfg.V, err)
		}

		// Contradictory min > max rejected as ErrInvalidTag.
		type Contradictory struct {
			V int `env:"name=V,min=10,max=5"`
		}
		if _, err := env.ParseWith[Contradictory](env.NewParser().WithMap(map[string]string{"V": "7"})); !errors.Is(err, env.ErrInvalidTag) {
			t.Fatalf("expected ErrInvalidTag for min > max, got %v", err)
		}

		// NaN rejected when float bounds are set (scalar & slice).
		type BoundedFloat struct {
			F  float64   `env:"name=F,min=0,max=10"`
			FS []float64 `env:"name=FS,min=0,max=10"`
		}
		if _, err := env.ParseWith[BoundedFloat](env.NewParser().WithMap(map[string]string{"F": "NaN", "FS": "1|NaN"})); !errors.Is(err, env.ErrOutOfRange) {
			t.Fatalf("expected ErrOutOfRange for NaN on bounded float, got %v", err)
		}

		// float32 inclusive endpoint equality (0.1 rounds differently in 32 vs 64 bit).
		type Float32Exact struct {
			V float32 `env:"name=V,min=0.1,max=0.1"`
		}
		if cfg, err := env.ParseWith[Float32Exact](env.NewParser().WithMap(map[string]string{"V": "0.1"})); err != nil || cfg.V != float32(0.1) {
			t.Fatalf("expected float32 0.1 to satisfy min=0.1,max=0.1, got %v (err=%v)", cfg.V, err)
		}
	})
}

func TestOptionalUnsetFields(t *testing.T) {
	t.Parallel()

	type Config struct {
		Host     string         `env:"name=HOST"`
		Port     int            `env:"name=PORT"`
		Retries  uint           `env:"name=RETRIES"`
		Rate     float64        `env:"name=RATE"`
		Debug    bool           `env:"name=DEBUG"`
		Timeout  time.Duration  `env:"name=TIMEOUT"`
		Endpoint url.URL        `env:"name=ENDPOINT"`
		Started  time.Time      `env:"name=STARTED"`
		Hosts    []string       `env:"name=HOSTS"`
		OptPort  *int           `env:"name=OPT_PORT"`
		OptStr   *string        `env:"name=OPT_STR"`
		OptDur   *time.Duration `env:"name=OPT_DUR"`
	}

	cfg, err := env.ParseWith[Config](env.NewParser().WithMap(map[string]string{}))
	if err != nil {
		t.Fatalf("expected optional unset fields to succeed, got %v", err)
	}
	if cfg.Host != "" || cfg.Port != 0 || cfg.Retries != 0 || cfg.Rate != 0 || cfg.Debug || cfg.Timeout != 0 {
		t.Errorf("expected zero values for unset scalars, got %+v", cfg)
	}
	if cfg.Hosts == nil || len(cfg.Hosts) != 0 {
		t.Errorf("expected non-nil empty slice for unset slice field, got %#v", cfg.Hosts)
	}
	if cfg.OptPort != nil || cfg.OptStr != nil || cfg.OptDur != nil {
		t.Errorf("expected nil pointers for unset optional pointer fields, got %+v", cfg)
	}
}

func TestEmptyValueFallsBackToDefault(t *testing.T) {
	t.Parallel()

	type Config struct {
		Port int     `env:"name=PORT,default=8080"`
		Rate float64 `env:"name=RATE,default=3.14"`
	}

	cfg, err := env.ParseWith[Config](env.NewParser().WithMap(map[string]string{
		"PORT": "",
		"RATE": "   ",
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Port != 8080 || cfg.Rate != 3.14 {
		t.Fatalf("expected defaults 8080 and 3.14, got %+v", cfg)
	}
}

func TestStandardAndCustomTypes(t *testing.T) {
	t.Parallel()

	type Config struct {
		Timeout   time.Duration   `env:"name=TIMEOUT,default=15s"`
		Endpoint  url.URL         `env:"name=ENDPOINT,required"`
		EndpointP *url.URL        `env:"name=ENDPOINT_PTR"`
		CreatedAt time.Time       `env:"name=CREATED_AT"`
		BindAddr  netip.Addr      `env:"name=BIND_ADDR"`
		Level     logLevel        `env:"name=LOG_LEVEL,default=warn"`
		OptPort   *int            `env:"name=OPT_PORT"`
		OptBool   *bool           `env:"name=OPT_BOOL,default=true"`
		Durations []time.Duration `env:"name=DURATIONS"`
		URLs      []*url.URL      `env:"name=URLS"`
	}

	m := map[string]string{
		"ENDPOINT":     "https://api.example.com/v1?x=1",
		"ENDPOINT_PTR": "https://cdn.example.com",
		"CREATED_AT":   "2026-12-01T10:00:00Z",
		"BIND_ADDR":    "127.0.0.1",
		"OPT_PORT":     "9090",
		"DURATIONS":    "100ms|2s|1m",
		"URLS":         "https://a.test|https://b.test",
	}

	cfg, err := env.ParseWith[Config](env.NewParser().WithMap(m))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.Timeout != 15*time.Second {
		t.Errorf("Timeout = %v, want 15s", cfg.Timeout)
	}
	if cfg.Endpoint.String() != "https://api.example.com/v1?x=1" {
		t.Errorf("Endpoint = %q", cfg.Endpoint.String())
	}
	if cfg.EndpointP == nil || cfg.EndpointP.Host != "cdn.example.com" {
		t.Errorf("EndpointP = %v", cfg.EndpointP)
	}
	wantTime := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	if !cfg.CreatedAt.Equal(wantTime) {
		t.Errorf("CreatedAt = %v, want %v", cfg.CreatedAt, wantTime)
	}
	if cfg.BindAddr != netip.MustParseAddr("127.0.0.1") {
		t.Errorf("BindAddr = %v", cfg.BindAddr)
	}
	if cfg.Level != levelWarn {
		t.Errorf("Level = %v, want levelWarn", cfg.Level)
	}
	if cfg.OptPort == nil || *cfg.OptPort != 9090 {
		t.Errorf("OptPort = %v", cfg.OptPort)
	}
	if cfg.OptBool == nil || !*cfg.OptBool {
		t.Errorf("OptBool = %v", cfg.OptBool)
	}
	if !slices.Equal(cfg.Durations, []time.Duration{100 * time.Millisecond, 2 * time.Second, time.Minute}) {
		t.Errorf("Durations = %v", cfg.Durations)
	}
	if len(cfg.URLs) != 2 || cfg.URLs[0].Host != "a.test" || cfg.URLs[1].Host != "b.test" {
		t.Errorf("URLs = %v", cfg.URLs)
	}
}

func TestSlicesAndSeparators(t *testing.T) {
	t.Parallel()

	type Config struct {
		Hosts  []string `env:"name=HOST_LIST,TARGETS#lower"`
		NoTrim []string `env:"name=RAW#notrim"`
		Empty  []string `env:"name=EMPTY"`
	}

	p := env.NewParser().
		WithTagOptionSeparator("#").
		WithSliceValueSeparator(",").
		WithNamePrefix("APP_").
		WithMap(map[string]string{
			"APP_TARGETS": " Example1.com , , EXAMPLE2.com , ",
			"APP_RAW":     " a , b ",
			"APP_EMPTY":   " , , ",
		})

	cfg, err := env.ParseWith[Config](p)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !slices.Equal(cfg.Hosts, []string{"example1.com", "example2.com"}) {
		t.Errorf("Hosts = %#v", cfg.Hosts)
	}
	if !slices.Equal(cfg.NoTrim, []string{" a ", " b "}) {
		t.Errorf("NoTrim = %#v", cfg.NoTrim)
	}
	if cfg.Empty == nil || len(cfg.Empty) != 0 {
		t.Errorf("Empty = %#v, want non-nil empty slice", cfg.Empty)
	}
}

func TestNestedEmbeddedAndPointerStructs(t *testing.T) {
	t.Parallel()

	type Base struct {
		Env string `env:"name=ENV,default=dev"`
	}
	type DBConfig struct {
		Host string `env:"name=HOST,required"`
		Port int    `env:"name=PORT,default=5432"`
	}
	type TLSConfig struct {
		CertFile string `env:"name=CERT"`
		KeyFile  string `env:"name=KEY"`
	}
	type SkippedConfig struct {
		MustNotFail string `env:"name=MISSING,required"`
	}
	type Config struct {
		Base
		DB      DBConfig      `env:"prefix=DB_"`
		TLS     *TLSConfig    `env:"prefix=TLS_"`
		OptTLS  *TLSConfig    `env:"prefix=OPT_TLS_"`
		Skipped SkippedConfig `env:"-"`
	}

	p := env.NewParser().
		WithNamePrefix("SVC_").
		WithMap(map[string]string{
			"SVC_DB_HOST":  "pg.internal",
			"SVC_TLS_CERT": "/etc/tls/cert.pem",
		})

	cfg, err := env.ParseWith[Config](p)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Env != "dev" || cfg.DB.Host != "pg.internal" || cfg.DB.Port != 5432 {
		t.Errorf("nested config mismatch: %+v", cfg)
	}
	if cfg.TLS == nil || cfg.TLS.CertFile != "/etc/tls/cert.pem" || cfg.TLS.KeyFile != "" {
		t.Errorf("expected populated TLS pointer struct, got %+v", cfg.TLS)
	}
	if cfg.OptTLS != nil {
		t.Errorf("expected unpopulated pointer struct OptTLS to stay nil, got %+v", cfg.OptTLS)
	}

	// Pre-allocated pointer struct: untagged fields preserved, unset tagged fields cleared on reload.
	type TLSWithNote struct {
		CertFile string `env:"name=CERT"`
		KeyFile  string `env:"name=KEY"`
		Note     string
	}
	type ReloadCfg struct {
		TLS *TLSWithNote `env:"prefix=TLS_"`
	}
	pre := ReloadCfg{TLS: &TLSWithNote{KeyFile: "/old/key.pem", Note: "keep-me"}}
	if err := env.NewParser().WithMap(map[string]string{
		"TLS_CERT": "/new/cert.pem",
	}).Unmarshal(&pre); err != nil {
		t.Fatalf("pre-allocated pointer struct unmarshal failed: %v", err)
	}
	if pre.TLS.CertFile != "/new/cert.pem" || pre.TLS.KeyFile != "" || pre.TLS.Note != "keep-me" {
		t.Errorf("pre-allocated reload mismatch: %+v", pre.TLS)
	}
}

func TestRecursiveStructDetectionAndSiblingReuse(t *testing.T) {
	t.Parallel()

	type SelfRef struct {
		Name string   `env:"name=NAME"`
		Next *SelfRef `env:"prefix=NEXT_"`
	}
	if _, err := env.ParseWith[SelfRef](env.NewParser().WithMap(map[string]string{})); !errors.Is(err, env.ErrUnsupportedType) {
		t.Fatalf("expected ErrUnsupportedType for self-recursive struct, got %v", err)
	}

	type B struct {
		A any // placeholder below
	}
	_ = B{}

	type MutA struct {
		Next *struct {
			Back *MutA
		}
	}
	if _, err := env.ParseWith[MutA](env.NewParser().WithMap(map[string]string{})); !errors.Is(err, env.ErrUnsupportedType) {
		t.Fatalf("expected ErrUnsupportedType for mutually recursive struct, got %v", err)
	}

	// Sibling fields sharing the same struct type must succeed.
	type Endpoint struct {
		Host string `env:"name=HOST"`
	}
	type Pair struct {
		Primary *Endpoint `env:"prefix=PRIMARY_"`
		Replica *Endpoint `env:"prefix=REPLICA_"`
	}
	pair, err := env.ParseWith[Pair](env.NewParser().WithMap(map[string]string{
		"PRIMARY_HOST": "p.internal",
		"REPLICA_HOST": "r.internal",
	}))
	if err != nil {
		t.Fatalf("sibling struct pointers should succeed, got %v", err)
	}
	if pair.Primary == nil || pair.Primary.Host != "p.internal" || pair.Replica == nil || pair.Replica.Host != "r.internal" {
		t.Errorf("sibling pair mismatch: %+v", pair)
	}
}

func TestTwoPassReloadClearsRemovedValues(t *testing.T) {
	t.Parallel()

	type Config struct {
		Token   string   `env:"name=TOKEN"`
		Port    int      `env:"name=PORT"`
		OptFlag *bool    `env:"name=OPT_FLAG"`
		Hosts   []string `env:"name=HOSTS"`
		Local   string   // untagged: must survive reload
	}

	cfg := Config{Local: "preserved"}
	err := env.NewParser().WithMap(map[string]string{
		"TOKEN":    "secret-1",
		"PORT":     "8080",
		"OPT_FLAG": "true",
		"HOSTS":    "a|b",
	}).Unmarshal(&cfg)
	if err != nil {
		t.Fatalf("first load failed: %v", err)
	}
	if cfg.Token != "secret-1" || cfg.Port != 8080 || cfg.OptFlag == nil || !*cfg.OptFlag || len(cfg.Hosts) != 2 {
		t.Fatalf("unexpected first load: %+v", cfg)
	}

	// Second load with empty env must clear all tagged fields and keep untagged Local.
	if err := env.NewParser().WithMap(map[string]string{}).Unmarshal(&cfg); err != nil {
		t.Fatalf("second load failed: %v", err)
	}
	if cfg.Token != "" || cfg.Port != 0 || cfg.OptFlag != nil || cfg.Hosts == nil || len(cfg.Hosts) != 0 || cfg.Local != "preserved" {
		t.Fatalf("reload did not clear removed values properly: %+v", cfg)
	}
}

type failingMutator string

func (f *failingMutator) UnmarshalText(text []byte) error {
	*f = "corrupted-partial-write"
	return fmt.Errorf("rejected %q", string(text))
}

func TestAdvancedEdgeCases(t *testing.T) {
	t.Parallel()

	t.Run("duration nanoseconds v1.1.2 compatibility", func(t *testing.T) {
		t.Parallel()
		type C struct {
			D  time.Duration   `env:"name=D"`
			DF time.Duration   `env:"name=DF,default=2500000000"`
			DP *time.Duration  `env:"name=DP"`
			DS []time.Duration `env:"name=DS"`
		}
		cfg, err := env.ParseWith[C](env.NewParser().WithMap(map[string]string{
			"D":  "5000000000",
			"DP": "1000000000",
			"DS": "500ms|2000000000",
		}))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.D != 5*time.Second || cfg.DF != 2500*time.Millisecond || cfg.DP == nil || *cfg.DP != time.Second ||
			!slices.Equal(cfg.DS, []time.Duration{500 * time.Millisecond, 2 * time.Second}) {
			t.Fatalf("duration mismatch: %+v", cfg)
		}
	})

	t.Run("net.IP and embedded time.Time struct traversal", func(t *testing.T) {
		t.Parallel()
		type EmbeddedWithTime struct {
			time.Time
			Host string `env:"name=HOST,default=ok"`
		}
		type C struct {
			IP    net.IP `env:"name=IP"`
			Inner EmbeddedWithTime
		}
		cfg, err := env.ParseWith[C](env.NewParser().WithMap(map[string]string{
			"IP": "192.0.2.10",
		}))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !cfg.IP.Equal(net.ParseIP("192.0.2.10")) || cfg.Inner.Host != "ok" {
			t.Fatalf("unexpected result: ip=%v host=%q", cfg.IP, cfg.Inner.Host)
		}
	})

	t.Run("TextUnmarshaler bounds and non-mutation on failure", func(t *testing.T) {
		t.Parallel()
		type C struct {
			Level slog.Level     `env:"name=LEVEL,min=0"`
			Mut   failingMutator `env:"name=MUT"`
		}
		cfg := C{Level: slog.LevelInfo, Mut: "original"}
		err := env.NewParser().WithMap(map[string]string{
			"LEVEL": "DEBUG", // decodes to -4, violates min=0
			"MUT":   "bad",
		}).Unmarshal(&cfg)
		if !errors.Is(err, env.ErrOutOfRange) {
			t.Fatalf("expected ErrOutOfRange for slog.Level DEBUG < 0, got %v", err)
		}
		if cfg.Level != slog.LevelInfo || cfg.Mut != "original" {
			t.Fatalf("failed TextUnmarshaler mutated live destination: %+v", cfg)
		}
	})

	t.Run("required delimiter-only slice, alphabetic slice sep with upper, whitespace alias fallback", func(t *testing.T) {
		t.Parallel()
		type ReqSlice struct {
			Items []string `env:"name=ITEMS,required"`
		}
		if _, err := env.ParseWith[ReqSlice](env.NewParser().WithMap(map[string]string{"ITEMS": " | | "})); !errors.Is(err, env.ErrRequired) {
			t.Fatalf("expected ErrRequired for delimiter-only slice, got %v", err)
		}

		type AlphaSep struct {
			Items []string `env:"name=ITEMS,upper"`
		}
		cfg, err := env.ParseWith[AlphaSep](env.NewParser().WithSliceValueSeparator("x").WithMap(map[string]string{
			"ITEMS": "axbxc",
		}))
		if err != nil || !slices.Equal(cfg.Items, []string{"A", "B", "C"}) {
			t.Fatalf("alphabetic slice separator with upper failed: %+v (err=%v)", cfg, err)
		}

		type AliasFallback struct {
			Val string `env:"name=PRIMARY|SECONDARY"`
		}
		af, err := env.ParseWith[AliasFallback](env.NewParser().WithMap(map[string]string{
			"PRIMARY":   "   ",
			"SECONDARY": "fallback-ok",
		}))
		if err != nil || af.Val != "fallback-ok" {
			t.Fatalf("whitespace-only primary alias should fall through: %+v (err=%v)", af, err)
		}

		// Slice element errors include element index.
		type IntSlice struct {
			Nums []int `env:"name=NUMS"`
		}
		_, err = env.ParseWith[IntSlice](env.NewParser().WithMap(map[string]string{"NUMS": "10|bad|30"}))
		if err == nil || !strings.Contains(err.Error(), "element 1") {
			t.Fatalf("expected element 1 in slice error, got %v", err)
		}
	})

	t.Run("WithMap snapshot isolation and WithLookupFunc nil reset", func(t *testing.T) {
		t.Parallel()
		src := map[string]string{"HOST": "v1"}
		p := env.NewParser().WithMap(src)
		src["HOST"] = "mutated-after-WithMap"

		type C struct {
			Host string `env:"name=HOST"`
		}
		cfg, err := env.ParseWith[C](p)
		if err != nil || cfg.Host != "v1" {
			t.Fatalf("WithMap should snapshot input map, got %q (err=%v)", cfg.Host, err)
		}

		// WithLookupFunc(nil) resets cleanly without panicking.
		p.WithLookupFunc(nil)
		if _, err := env.ParseWith[C](p); err != nil {
			t.Fatalf("ParseWith after WithLookupFunc(nil) failed: %v", err)
		}
	})

	t.Run("out-of-domain rational bounds and custom separator cache reuse", func(t *testing.T) {
		t.Parallel()
		type ExtremeInt struct {
			A int64  `env:"name=A,min=1e30"`
			B int64  `env:"name=B,max=-1e30"`
			C int64  `env:"name=C,min=-1e30,max=1e30"`
			D uint64 `env:"name=D,min=1e30"`
			E uint64 `env:"name=E,max=1e30"`
		}
		_, err := env.ParseWith[ExtremeInt](env.NewParser().WithMap(map[string]string{
			"A": "1",
			"B": "1",
			"C": "42",
			"D": "1",
			"E": "42",
		}))
		if !errors.Is(err, env.ErrOutOfRange) {
			t.Fatalf("expected ErrOutOfRange for impossible bounds, got %v", err)
		}

		// Custom separator parser caches plan across repeated Unmarshal calls.
		type CustomSep struct {
			Host string `env:"name=HOST;default=ok"`
		}
		cp := env.NewParser().WithTagOptionSeparator(";").WithMap(map[string]string{})
		for range 2 {
			c, err := env.ParseWith[CustomSep](cp)
			if err != nil || c.Host != "ok" {
				t.Fatalf("custom separator reuse failed: %+v (%v)", c, err)
			}
		}
	})
}

func TestUnsupportedTypeAndMalformedTags(t *testing.T) {
	t.Parallel()

	type Unsupported struct {
		Ch chan int `env:"name=CH"`
	}
	// Unsupported type is rejected immediately even when unset.
	if _, err := env.ParseWith[Unsupported](env.NewParser().WithMap(map[string]string{})); !errors.Is(err, env.ErrUnsupportedType) {
		t.Fatalf("expected ErrUnsupportedType even when unset, got %v", err)
	}

	malformedCases := []struct {
		name string
		run  func() error
	}{
		{"required with value", func() error {
			type C struct {
				V string `env:"required=true"`
			}
			_, err := env.ParseWith[C](env.NewParser().WithMap(map[string]string{}))
			return err
		}},
		{"name without value", func() error {
			type C struct {
				V string `env:"name"`
			}
			_, err := env.ParseWith[C](env.NewParser().WithMap(map[string]string{}))
			return err
		}},
		{"unknown key=val", func() error {
			type C struct {
				V string `env:"foo=bar"`
			}
			_, err := env.ParseWith[C](env.NewParser().WithMap(map[string]string{}))
			return err
		}},
		{"empty min", func() error {
			type C struct {
				V int `env:"min="`
			}
			_, err := env.ParseWith[C](env.NewParser().WithMap(map[string]string{}))
			return err
		}},
		{"prefix on leaf", func() error {
			type C struct {
				V string `env:"prefix=P_"`
			}
			_, err := env.ParseWith[C](env.NewParser().WithMap(map[string]string{}))
			return err
		}},
		{"required on nested struct", func() error {
			type Sub struct {
				X string `env:"name=X"`
			}
			type C struct {
				Sub Sub `env:"required"`
			}
			_, err := env.ParseWith[C](env.NewParser().WithMap(map[string]string{}))
			return err
		}},
	}

	for _, tc := range malformedCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if err := tc.run(); !errors.Is(err, env.ErrInvalidTag) {
				t.Fatalf("expected ErrInvalidTag for %s, got %v", tc.name, err)
			}
		})
	}
}

func TestErrorAggregationAndInspection(t *testing.T) {
	t.Parallel()

	type DB struct {
		Host string `env:"name=HOST,required"`
	}
	type Config struct {
		DB      DB     `env:"prefix=DB_"`
		Port    int    `env:"name=PORT,min=1,max=65535"`
		Unknown string `env:"name=U,not_a_real_option"`
	}

	_, err := env.ParseWith[Config](env.NewParser().WithMap(map[string]string{
		"PORT": "99999",
	}))
	if err == nil {
		t.Fatal("expected aggregated error, got nil")
	}

	if !errors.Is(err, env.ErrRequired) {
		t.Errorf("expected errors.Is(err, ErrRequired), got %v", err)
	}
	if !errors.Is(err, env.ErrOutOfRange) {
		t.Errorf("expected errors.Is(err, ErrOutOfRange), got %v", err)
	}
	if !errors.Is(err, env.ErrInvalidTag) {
		t.Errorf("expected errors.Is(err, ErrInvalidTag), got %v", err)
	}

	var fe *env.FieldError
	if !errors.As(err, &fe) {
		t.Fatalf("expected errors.As(err, *FieldError), got %v", err)
	}
	if fe.Field != "DB.Host" {
		t.Errorf("first FieldError.Field = %q, want DB.Host", fe.Field)
	}
	if !strings.Contains(err.Error(), "DB_HOST") || !strings.Contains(err.Error(), "Port") {
		t.Errorf("expected error string to reference both failing fields, got:\n%v", err)
	}
}

func TestInvalidTargetsAndZeroValueParser(t *testing.T) {
	t.Parallel()

	type Config struct {
		Host string `env:"name=HOST,default=localhost"`
	}

	var nilCfg *Config
	notAStruct := 42

	for _, target := range []any{nil, Config{}, nilCfg, &notAStruct} {
		if err := env.Unmarshal(target); !errors.Is(err, env.ErrInvalidTarget) {
			t.Errorf("Unmarshal(%T) = %v, want ErrInvalidTarget", target, err)
		}
	}

	var nilParser *env.Parser
	var cfg Config
	if err := nilParser.Unmarshal(&cfg); !errors.Is(err, env.ErrInvalidTarget) {
		t.Errorf("nilParser.Unmarshal = %v, want ErrInvalidTarget", err)
	}

	badSep := &env.Parser{TagOptionSeparator: ",", SliceValueSeparator: ","}
	if err := badSep.Unmarshal(&cfg); !errors.Is(err, env.ErrInvalidTag) {
		t.Errorf("equal separator parser = %v, want ErrInvalidTag", err)
	}

	// Zero-value &Parser{} should use defaults cleanly.
	zeroParser := &env.Parser{NamePrefix: "Z_"}
	zeroParser.WithMap(map[string]string{"Z_HOST": "zero.local"})
	if err := zeroParser.Unmarshal(&cfg); err != nil || cfg.Host != "zero.local" {
		t.Errorf("zero-value parser failed: cfg=%+v err=%v", cfg, err)
	}
}

func TestBuilderPanicsAndClone(t *testing.T) {
	t.Parallel()

	assertPanics := func(name string, fn func()) {
		t.Helper()
		defer func() {
			if recover() == nil {
				t.Errorf("%s: expected panic, got none", name)
			}
		}()
		fn()
	}

	assertPanics("same tag sep", func() { env.NewParser().WithTagOptionSeparator("|") })
	assertPanics("empty tag sep", func() { env.NewParser().WithTagOptionSeparator("") })
	assertPanics("same slice sep", func() { env.NewParser().WithSliceValueSeparator(",") })
	assertPanics("empty slice sep", func() { env.NewParser().WithSliceValueSeparator("") })

	base := env.NewParser().WithNamePrefix("BASE_").WithMap(map[string]string{
		"BASE_HOST":  "base.local",
		"CLONE_HOST": "clone.local",
	})
	cloned := base.Clone().WithNamePrefix("CLONE_")

	type C struct {
		Host string `env:"name=HOST"`
	}
	c1, err1 := env.ParseWith[C](base)
	c2, err2 := env.ParseWith[C](cloned)
	if err1 != nil || err2 != nil || c1.Host != "base.local" || c2.Host != "clone.local" {
		t.Fatalf("Clone isolation failed: c1=%+v (%v), c2=%+v (%v)", c1, err1, c2, err2)
	}
}

func TestPackageLevelHelpersWithOS(t *testing.T) {
	type Config struct {
		Host string `env:"name=GO_ENV_TEST_HOST,required"`
		Port int    `env:"name=GO_ENV_TEST_PORT,default=8080"`
	}

	t.Setenv("GO_ENV_TEST_HOST", "os.example.com")
	t.Setenv("GO_ENV_TEST_PORT", "9000")

	cfg, err := env.Parse[Config]()
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if cfg.Host != "os.example.com" || cfg.Port != 9000 {
		t.Fatalf("unexpected cfg: %+v", cfg)
	}

	mustCfg := env.MustParse[Config]()
	if mustCfg != cfg {
		t.Fatalf("MustParse = %+v, want %+v", mustCfg, cfg)
	}

	var uCfg Config
	if err := env.Unmarshal(&uCfg); err != nil || uCfg != cfg {
		t.Fatalf("Unmarshal = %+v (err=%v), want %+v", uCfg, err, cfg)
	}

	// MustParseWith panics on error.
	defer func() {
		if recover() == nil {
			t.Fatal("expected MustParseWith to panic on missing required var")
		}
	}()
	env.MustParseWith[Config](env.NewParser().WithMap(map[string]string{}))
}

func TestConcurrentUnmarshalSafety(t *testing.T) {
	t.Parallel()

	type Config struct {
		Host    string        `env:"name=HOST,default=localhost"`
		Port    int           `env:"name=PORT,min=1,max=65535"`
		Timeout time.Duration `env:"name=TIMEOUT,default=5s"`
		Hosts   []string      `env:"name=HOSTS"`
	}

	p := env.NewParser().WithMap(map[string]string{
		"PORT":  "8080",
		"HOSTS": "a|b|c",
	})

	var wg sync.WaitGroup
	for range 32 {
		wg.Go(func() {
			for range 100 {
				cfg, err := env.ParseWith[Config](p)
				if err != nil || cfg.Port != 8080 || len(cfg.Hosts) != 3 {
					t.Errorf("concurrent parse failed: cfg=%+v err=%v", cfg, err)
					return
				}
			}
		})
	}
	wg.Wait()
}

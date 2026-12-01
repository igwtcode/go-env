package env_test

import (
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/igwtcode/go-env"
)

type sampleUsageConfig struct {
	Host    string        `env:"name=HOST,default=localhost,desc=Bind host"`
	Port    int           `env:"name=PORT,min=1,max=65535,default=8080,desc=Listen port"`
	Region  string        `env:"name=AWS_DEFAULT_REGION|AWS_REGION,v_aws_region,required,desc=Target AWS region"`
	Timeout time.Duration `env:"name=TIMEOUT,min=100ms,max=30s,default=5s,desc=Request timeout"`
	APIKey  string        `env:"name=API_KEY,required,secret,default=default-secret,desc=Upstream API key"`
	OptKey  *string       `env:"name=OPT_KEY,secret,desc=Optional secondary key"`
	URL     *url.URL      `env:"name=BASE_URL"`
	DB      struct {
		Host string `env:"name=HOST,default=127.0.0.1,desc=Database host"`
	} `env:"prefix=DB_"`
	Skipped string `env:"-"`
}

func TestDescribeAndUsage(t *testing.T) {
	t.Parallel()

	// Describe accepts value, pointer, or typed nil pointer.
	var nilPtr *sampleUsageConfig
	for _, target := range []any{sampleUsageConfig{}, &sampleUsageConfig{}, nilPtr} {
		infos, err := env.NewParser().WithNamePrefix("APP_").Describe(target)
		if err != nil {
			t.Fatalf("Describe(%T) failed: %v", target, err)
		}
		if len(infos) != 8 {
			t.Fatalf("expected 8 described fields, got %d", len(infos))
		}
		if infos[4].Field != "APIKey" || infos[4].Default != env.RedactedValue || !infos[4].Secret {
			t.Errorf("secret default should be redacted in Describe: %+v", infos[4])
		}
		if infos[7].Field != "DB.Host" || infos[7].DisplayNames[0] != "APP_DB_HOST" {
			t.Errorf("nested prefix mismatch in Describe: %+v", infos[7])
		}
	}

	// Generic Describe and DescribeWith helpers.
	if genericInfos, err := env.Describe[sampleUsageConfig](); err != nil || len(genericInfos) != 8 {
		t.Fatalf("Describe[T] failed: len=%d err=%v", len(genericInfos), err)
	}
	if withInfos, err := env.DescribeWith[sampleUsageConfig](env.NewParser().WithNamePrefix("X_")); err != nil || withInfos[0].DisplayNames[0] != "X_HOST" {
		t.Fatalf("DescribeWith[T] failed: infos=%+v err=%v", withInfos, err)
	}

	if _, err := env.NewParser().Describe(123); !errors.Is(err, env.ErrInvalidTarget) {
		t.Errorf("Describe(int) = %v, want ErrInvalidTarget", err)
	}

	plain, err := env.Usage[sampleUsageConfig]()
	if err != nil {
		t.Fatalf("Usage failed: %v", err)
	}
	for _, want := range []string{"ENV VAR", "AWS_DEFAULT_REGION, AWS_REGION", "min=1, max=65535", env.RedactedValue, "DB_HOST"} {
		if !strings.Contains(plain, want) {
			t.Errorf("plain usage missing %q:\n%s", want, plain)
		}
	}
	if strings.Contains(plain, "default-secret") {
		t.Errorf("plain usage leaked secret default:\n%s", plain)
	}

	md, err := env.UsageMarkdown[sampleUsageConfig]()
	if err != nil {
		t.Fatalf("UsageMarkdown failed: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(md), "\n")
	if len(lines) != 10 { // header + separator + 8 rows
		t.Fatalf("expected 10 markdown lines, got %d:\n%s", len(lines), md)
	}
	for i, line := range lines {
		// Ensure no unescaped pipes break column alignment (7 pipes for 6 columns).
		unescaped := strings.ReplaceAll(line, `\|`, "")
		if strings.Count(unescaped, "|") != 7 {
			t.Errorf("markdown line %d has broken columns: %s", i, line)
		}
	}
	if strings.Contains(md, "default-secret") {
		t.Errorf("markdown usage leaked secret default:\n%s", md)
	}
}

func TestDumpRedactsSecrets(t *testing.T) {
	t.Parallel()

	p := env.NewParser().WithMap(map[string]string{
		"AWS_REGION": "us-east-1",
		"API_KEY":    "sk-live-super-secret-token",
		"BASE_URL":   "https://example.com/api",
	})

	cfg, err := env.ParseWith[sampleUsageConfig](p)
	if err != nil {
		t.Fatalf("ParseWith failed: %v", err)
	}

	out, err := p.Dump(&cfg)
	if err != nil {
		t.Fatalf("Dump failed: %v", err)
	}

	if strings.Contains(out, "sk-live-super-secret-token") {
		t.Fatalf("Dump leaked secret value:\n%s", out)
	}
	for _, want := range []string{
		"Host (HOST) = localhost",
		"Region (AWS_DEFAULT_REGION|AWS_REGION) = us-east-1",
		"APIKey (API_KEY) = [REDACTED]",
		"OptKey (OPT_KEY) = <nil>",
		"URL (BASE_URL) = https://example.com/api",
		"DB.Host (DB_HOST) = 127.0.0.1",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("Dump missing %q:\n%s", want, out)
		}
	}

	var nilPtr *sampleUsageConfig
	if _, err := env.Dump(nilPtr); !errors.Is(err, env.ErrInvalidTarget) {
		t.Errorf("Dump(nilPtr) = %v, want ErrInvalidTarget", err)
	}

	// Pointer nested struct (nil and populated) + secret slice/int redaction.
	type Sub struct {
		Token string `env:"name=TOKEN,secret"`
	}
	type DumpExtra struct {
		NilSub *Sub     `env:"prefix=NIL_"`
		SetSub *Sub     `env:"prefix=SET_"`
		Keys   []string `env:"name=KEYS,secret"`
		PIN    int      `env:"name=PIN,secret"`
	}
	extra := DumpExtra{
		SetSub: &Sub{Token: "abc"},
		Keys:   []string{"k1"},
		PIN:    1234,
	}
	extraOut, err := env.Dump(extra)
	if err != nil {
		t.Fatalf("Dump(extra) failed: %v", err)
	}
	if strings.Contains(extraOut, "abc") || strings.Contains(extraOut, "k1") || strings.Contains(extraOut, "1234") {
		t.Fatalf("Dump leaked secret values:\n%s", extraOut)
	}
	for _, want := range []string{"NilSub = <nil>", "SetSub.Token (SET_TOKEN) = [REDACTED]", "Keys (KEYS) = [REDACTED]", "PIN (PIN) = [REDACTED]"} {
		if !strings.Contains(extraOut, want) {
			t.Errorf("Dump(extra) missing %q:\n%s", want, extraOut)
		}
	}
}

func TestSecretValuesNeverLeakInErrors(t *testing.T) {
	t.Parallel()

	type SecretConfig struct {
		PIN       int    `env:"name=PIN,min=1000,max=9999,secret"`
		AccountID string `env:"name=ACCT,v_aws_account_id,secret"`
	}

	// Parse failure + validator failure on secret fields.
	_, err := env.ParseWith[SecretConfig](env.NewParser().WithMap(map[string]string{
		"PIN":  "my-super-secret-pin",
		"ACCT": "my-super-secret-acct",
	}))
	if err == nil {
		t.Fatal("expected errors, got nil")
	}
	if strings.Contains(err.Error(), "my-super-secret-pin") || strings.Contains(err.Error(), "my-super-secret-acct") {
		t.Fatalf("error leaked secret raw value: %v", err)
	}
	if !errors.Is(err, env.ErrValidation) {
		t.Errorf("expected ErrValidation to remain unwrappable, got %v", err)
	}

	// Range failure on secret field.
	_, err = env.ParseWith[SecretConfig](env.NewParser().WithMap(map[string]string{
		"PIN": "424242",
	}))
	if !errors.Is(err, env.ErrOutOfRange) {
		t.Fatalf("expected ErrOutOfRange, got %v", err)
	}
	if strings.Contains(err.Error(), "424242") {
		t.Fatalf("range error leaked secret numeric value: %v", err)
	}
}

func TestSecretPropagationAndRedactionSecurity(t *testing.T) {
	t.Parallel()

	type Creds struct {
		Password string `env:"name=PASSWORD,default=def-pass"`
		PIN      int    `env:"name=PIN,min=1000,max=9999"`
		Enabled  bool   `env:"name=ENABLED"`
		ZeroPtr  *int   `env:"name=ZERO_PTR"`
	}
	type Parent struct {
		ValCreds Creds  `env:"prefix=VAL_,secret"`
		PtrCreds *Creds `env:"prefix=PTR_,secret"`
	}

	// Describe / Usage / UsageMarkdown must redact inherited secret defaults.
	infos, err := env.Describe[Parent]()
	if err != nil {
		t.Fatalf("Describe[Parent] failed: %v", err)
	}
	for _, info := range infos {
		if !info.Secret {
			t.Errorf("field %s should inherit Secret=true", info.Field)
		}
		if strings.Contains(info.Default, "def-pass") {
			t.Errorf("field %s leaked default password", info.Field)
		}
	}

	// Unmarshal errors on children of secret parent must redact values.
	_, err = env.ParseWith[Parent](env.NewParser().WithMap(map[string]string{
		"VAL_PIN": "leaked-val-pin",
		"PTR_PIN": "leaked-ptr-pin",
	}))
	if err == nil {
		t.Fatal("expected parse error for invalid secret child PINs")
	}
	if strings.Contains(err.Error(), "leaked-val-pin") || strings.Contains(err.Error(), "leaked-ptr-pin") {
		t.Fatalf("inherited secret child error leaked raw value: %v", err)
	}

	// Dump must mask secret bool(false) and secret *int(0) as [REDACTED], never revealing values.
	zero := 0
	cfg := Parent{
		ValCreds: Creds{Password: "p1", PIN: 0, Enabled: false, ZeroPtr: &zero},
		PtrCreds: &Creds{Password: "p2", PIN: 1234, Enabled: true},
	}
	out, err := env.Dump(&cfg)
	if err != nil {
		t.Fatalf("Dump failed: %v", err)
	}
	for _, forbidden := range []string{"p1", "p2", "1234", "false", "true"} {
		if strings.Contains(out, forbidden) {
			t.Errorf("Dump leaked %q:\n%s", forbidden, out)
		}
	}
	if !strings.Contains(out, "ValCreds.Enabled (VAL_ENABLED) = [REDACTED]") ||
		!strings.Contains(out, "ValCreds.ZeroPtr (VAL_ZERO_PTR) = [REDACTED]") {
		t.Errorf("expected constant-mask redaction for secret bool and non-nil zero pointer:\n%s", out)
	}

	// Malformed secret tag must error in Describe and Dump instead of printing plaintext.
	type MalformedSecret struct {
		Token string `env:"name=TOKEN,secret=true"`
	}
	if _, err := env.Describe[MalformedSecret](); !errors.Is(err, env.ErrInvalidTag) {
		t.Fatalf("expected ErrInvalidTag in Describe for malformed secret tag, got %v", err)
	}
	if _, err := env.Dump(MalformedSecret{Token: "topsecret"}); !errors.Is(err, env.ErrInvalidTag) {
		t.Fatalf("expected ErrInvalidTag in Dump for malformed secret tag, got %v", err)
	}

	// Anonymous struct slice must never leak embedded struct tags via type name.
	type AnonSlice struct {
		Items []struct {
			Key string `env:"default=super-secret-tag-value"`
		} `env:"name=ITEMS,secret"`
	}
	_, err = env.Describe[AnonSlice]()
	if !errors.Is(err, env.ErrUnsupportedType) {
		t.Fatalf("expected ErrUnsupportedType for anonymous struct slice, got %v", err)
	}
	if strings.Contains(err.Error(), "super-secret-tag-value") {
		t.Fatalf("error leaked anonymous struct tag: %v", err)
	}
}

func TestCycleAndEscapingInUsageAndDump(t *testing.T) {
	t.Parallel()

	type Node struct {
		Name string `env:"name=NAME"`
		Next *Node  `env:"prefix=NEXT_"`
	}
	if _, err := env.Describe[Node](); !errors.Is(err, env.ErrUnsupportedType) {
		t.Fatalf("Describe on recursive type = %v, want ErrUnsupportedType", err)
	}
	n := &Node{Name: "root"}
	n.Next = n
	if _, err := env.Dump(n); !errors.Is(err, env.ErrUnsupportedType) {
		t.Fatalf("Dump on cyclic pointer = %v, want ErrUnsupportedType", err)
	}

	// Control characters escaped in Dump (log injection protection) + non-secret slice Dump.
	type LogCfg struct {
		Msg   string   `env:"name=MSG"`
		Items []string `env:"name=ITEMS"`
	}
	dumpOut, err := env.Dump(LogCfg{
		Msg:   "line1\nFakeField (X) = injected\r\tend",
		Items: []string{"a", "b\nc"},
	})
	if err != nil {
		t.Fatalf("Dump failed: %v", err)
	}
	if strings.Count(strings.TrimSpace(dumpOut), "\n") != 1 {
		t.Fatalf("Dump allowed unescaped newline log injection:\n%s", dumpOut)
	}
	if !strings.Contains(dumpOut, `\nFakeField`) || !strings.Contains(dumpOut, `\r\tend`) || !strings.Contains(dumpOut, `Items (ITEMS) = [a b\nc]`) {
		t.Errorf("expected escaped control characters and slice formatting in Dump:\n%s", dumpOut)
	}

	// Usage and UsageMarkdown safely handle backticks, pipes, newlines, and tabs.
	type TrickyTable struct {
		Val string "env:\"name=VAL,default=a`b|c,desc=line1\\nline2\\tcol\""
	}
	plain, err := env.Usage[TrickyTable]()
	if err != nil {
		t.Fatalf("Usage failed: %v", err)
	}
	if len(strings.Split(strings.TrimSpace(plain), "\n")) != 2 {
		t.Errorf("plain Usage should stay on 2 rows (header + 1 field):\n%s", plain)
	}
	md, err := env.UsageMarkdown[TrickyTable]()
	if err != nil {
		t.Fatalf("UsageMarkdown failed: %v", err)
	}
	mdLines := strings.Split(strings.TrimSpace(md), "\n")
	if len(mdLines) != 3 {
		t.Fatalf("UsageMarkdown should stay on 3 lines:\n%s", md)
	}
	if !strings.Contains(mdLines[2], "``a`b\\|c``") {
		t.Errorf("expected content-aware backtick fence and escaped pipe, got: %s", mdLines[2])
	}
}

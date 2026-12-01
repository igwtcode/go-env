package env

import (
	"math"
	"net/url"
	"strings"
	"testing"
	"time"
)

func FuzzParseTag(f *testing.F) {
	f.Add("name=PORT,min=1,max=65535,default=8080,required", ",", "|")
	f.Add("name=A|B,v_aws_region,lower,upper,notrim,secret,desc=foo=bar", ",", "|")
	f.Add("", ",", "|")
	f.Add("-", ",", "|")
	f.Add("===", ",", "|")
	f.Add("name=a,b#required#min=0", "#", ",")
	f.Add("default=val", "", "")

	f.Fuzz(func(_ *testing.T, tag, tagSep, sliceSep string) {
		_ = parseTag(tag, tagSep, sliceSep)
	})
}

func FuzzUnmarshal(f *testing.F) {
	f.Add("localhost", "8080", "10", "3.14", "true", "5s", "a|b|c", "us-east-1", "https://example.com", "secret-token")
	f.Add("", "", "-1", "NaN", "maybe", "not-a-dur", "|||", "bad", "://bad", "secret-bad-pin")
	f.Add("  spaced  ", "999999999999999999999", "0", "1e400", "0", "-5ms", "1|2|3", "eu-west-1", "", "12345678")

	type Config struct {
		Host     string        `env:"name=HOST,default=localhost"`
		Port     int16         `env:"name=PORT,min=1,max=32000"`
		Retries  uint8         `env:"name=RETRIES,min=0,max=100"`
		Rate     float32       `env:"name=RATE,min=0,max=10"`
		Debug    bool          `env:"name=DEBUG"`
		Timeout  time.Duration `env:"name=TIMEOUT,min=1ms,max=1h"`
		Items    []string      `env:"name=ITEMS"`
		Region   string        `env:"name=REGION,v_aws_region"`
		Endpoint *url.URL      `env:"name=ENDPOINT"`
		SecretID int           `env:"name=SECRET_ID,min=1,max=9999,secret"`
	}

	f.Fuzz(func(t *testing.T, host, port, retries, rate, debug, timeout, items, region, endpoint, secretID string) {
		secretVal := ""
		if strings.TrimSpace(secretID) != "" {
			secretVal = "CANARY_SECRET_" + secretID
		}
		p := NewParser().WithMap(map[string]string{
			"HOST":      host,
			"PORT":      port,
			"RETRIES":   retries,
			"RATE":      rate,
			"DEBUG":     debug,
			"TIMEOUT":   timeout,
			"ITEMS":     items,
			"REGION":    region,
			"ENDPOINT":  endpoint,
			"SECRET_ID": secretVal,
		})
		var cfg Config
		err := p.Unmarshal(&cfg)
		if err != nil {
			if secretVal != "" && strings.Contains(err.Error(), "CANARY_SECRET_") {
				t.Fatalf("error leaked secret %q: %v", secretVal, err)
			}
			return
		}

		// Semantic invariants whenever Unmarshal succeeds:
		if strings.TrimSpace(port) != "" && (cfg.Port < 1 || cfg.Port > 32000) {
			t.Fatalf("Port out of bounds: %d", cfg.Port)
		}
		if strings.TrimSpace(retries) != "" && cfg.Retries > 100 {
			t.Fatalf("Retries out of bounds: %d", cfg.Retries)
		}
		if strings.TrimSpace(rate) != "" && (math.IsNaN(float64(cfg.Rate)) || cfg.Rate < 0 || cfg.Rate > 10) {
			t.Fatalf("Rate out of bounds or NaN: %v", cfg.Rate)
		}
		if strings.TrimSpace(timeout) != "" && (cfg.Timeout < time.Millisecond || cfg.Timeout > time.Hour) {
			t.Fatalf("Timeout out of bounds: %v", cfg.Timeout)
		}
	})
}

package env_test

import (
	"net/url"
	"testing"
	"time"

	"github.com/igwtcode/go-env"
)

type benchSimpleConfig struct {
	Host    string `env:"name=HOST,default=localhost"`
	Port    int    `env:"name=PORT,min=1,max=65535,default=8080"`
	Debug   bool   `env:"name=DEBUG,default=false"`
	Workers uint   `env:"name=WORKERS,min=1,max=64,default=4"`
}

type benchComplexConfig struct {
	Region    string        `env:"name=AWS_DEFAULT_REGION|AWS_REGION,v_aws_region,required"`
	AccountID string        `env:"name=AWS_ACCOUNT_ID,v_aws_account_id,required"`
	RoleARN   string        `env:"name=AWS_ROLE_ARN,v_aws_role_arn"`
	Bucket    string        `env:"name=AWS_BUCKET,v_aws_bucket_name"`
	LogLevel  string        `env:"name=LOG_LEVEL,lower,default=info"`
	Hosts     []string      `env:"name=HOSTS,default=localhost|127.0.0.1"`
	Timeout   time.Duration `env:"name=TIMEOUT,min=100ms,max=1m,default=10s"`
	Endpoint  *url.URL      `env:"name=ENDPOINT"`
	APIKey    string        `env:"name=API_KEY,required,secret"`
	DB        struct {
		Host string `env:"name=HOST,default=127.0.0.1"`
		Port int    `env:"name=PORT,min=1,max=65535,default=5432"`
	} `env:"prefix=DB_"`
}

func BenchmarkUnmarshalSimple(b *testing.B) {
	p := env.NewParser().WithMap(map[string]string{
		"HOST":    "api.internal",
		"PORT":    "9090",
		"DEBUG":   "true",
		"WORKERS": "8",
	})

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		var cfg benchSimpleConfig
		if err := p.Unmarshal(&cfg); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkUnmarshalComplex(b *testing.B) {
	p := env.NewParser().WithNamePrefix("APP_").WithMap(map[string]string{
		"APP_AWS_REGION":     "us-west-2",
		"APP_AWS_ACCOUNT_ID": "123456789012",
		"APP_AWS_ROLE_ARN":   "arn:aws:iam::123456789012:role/service-role/worker-1",
		"APP_AWS_BUCKET":     "prod-data-bucket",
		"APP_LOG_LEVEL":      "DEBUG",
		"APP_HOSTS":          "node1|node2|node3",
		"APP_TIMEOUT":        "15s",
		"APP_ENDPOINT":       "https://api.example.com/v2",
		"APP_API_KEY":        "super-secret-key",
		"APP_DB_HOST":        "postgres.internal",
		"APP_DB_PORT":        "5432",
	})

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		var cfg benchComplexConfig
		if err := p.Unmarshal(&cfg); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkUnmarshalOS(b *testing.B) {
	b.Setenv("HOST", "api.internal")
	b.Setenv("PORT", "9090")
	b.Setenv("DEBUG", "true")
	b.Setenv("WORKERS", "8")

	p := env.NewParser()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		var cfg benchSimpleConfig
		if err := p.Unmarshal(&cfg); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkUnmarshalCold(b *testing.B) {
	// Custom separators without reusing Parser measure cold plan construction + unmarshaling.
	type coldConfig struct {
		Host    string `env:"name=HOST;default=localhost"`
		Port    int    `env:"name=PORT;min=1;max=65535;default=8080"`
		Debug   bool   `env:"name=DEBUG;default=false"`
		Workers uint   `env:"name=WORKERS;min=1;max=64;default=4"`
	}
	values := map[string]string{
		"HOST":    "api.internal",
		"PORT":    "9090",
		"DEBUG":   "true",
		"WORKERS": "8",
	}

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		p := env.NewParser().WithTagOptionSeparator(";").WithMap(values)
		var cfg coldConfig
		if err := p.Unmarshal(&cfg); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkUnmarshalParallel(b *testing.B) {
	p := env.NewParser().WithMap(map[string]string{
		"HOST":    "api.internal",
		"PORT":    "9090",
		"DEBUG":   "true",
		"WORKERS": "8",
	})

	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			var cfg benchSimpleConfig
			if err := p.Unmarshal(&cfg); err != nil {
				b.Fatal(err)
			}
		}
	})
}

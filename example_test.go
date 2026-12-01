package env_test

import (
	"fmt"
	"strings"
	"time"

	"github.com/igwtcode/go-env"
)

func ExampleParseWith() {
	type Config struct {
		Host    string        `env:"name=HOST,default=localhost"`
		Port    int           `env:"name=PORT,min=1,max=65535,default=8080"`
		Timeout time.Duration `env:"name=TIMEOUT,default=30s"`
		Hosts   []string      `env:"name=HOSTS,default=a|b"`
	}

	p := env.NewParser().WithMap(map[string]string{
		"PORT":  "9090",
		"HOSTS": "node1|node2",
	})

	cfg, err := env.ParseWith[Config](p)
	if err != nil {
		panic(err)
	}
	fmt.Printf("%s:%d timeout=%s hosts=%v\n", cfg.Host, cfg.Port, cfg.Timeout, cfg.Hosts)
	// Output:
	// localhost:9090 timeout=30s hosts=[node1 node2]
}

func ExampleParser_WithValidator() {
	type Config struct {
		Endpoint string `env:"name=ENDPOINT,https_url,required"`
	}

	p := env.NewParser().
		WithValidator("https_url", func(v string) error {
			if !strings.HasPrefix(v, "https://") {
				return fmt.Errorf("endpoint must use https")
			}
			return nil
		}).
		WithMap(map[string]string{
			"ENDPOINT": "https://api.example.com",
		})

	cfg, err := env.ParseWith[Config](p)
	if err != nil {
		panic(err)
	}
	fmt.Println(cfg.Endpoint)
	// Output:
	// https://api.example.com
}

func ExampleUsageMarkdown() {
	type Config struct {
		Port   int    `env:"name=PORT,min=1,max=65535,default=8080,desc=HTTP port"`
		APIKey string `env:"name=API_KEY,required,secret,desc=Service token"`
	}

	md, err := env.UsageMarkdown[Config]()
	if err != nil {
		panic(err)
	}
	fmt.Print(md)
	// Output:
	// | Env Var | Type | Required | Default | Constraints | Description |
	// | --- | --- | --- | --- | --- | --- |
	// | `PORT` | `int` | no | `8080` | min=1, max=65535 | HTTP port |
	// | `API_KEY` | `string` | yes |  | secret | Service token |
}

func ExampleDump() {
	type Config struct {
		Host   string `env:"name=HOST,default=localhost"`
		APIKey string `env:"name=API_KEY,secret"`
	}

	p := env.NewParser().WithMap(map[string]string{
		"API_KEY": "sk-secret-123",
	})
	cfg, err := env.ParseWith[Config](p)
	if err != nil {
		panic(err)
	}

	out, err := env.Dump(cfg)
	if err != nil {
		panic(err)
	}
	fmt.Print(out)
	// Output:
	// Host (HOST) = localhost
	// APIKey (API_KEY) = [REDACTED]
}

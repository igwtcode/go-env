package main

import (
	"fmt"
	"log"
	"net/url"
	"strings"
	"time"

	"github.com/igwtcode/go-env"
)

type DBConfig struct {
	Host string `env:"name=HOST,default=localhost,desc=Database hostname"`
	Port int    `env:"name=PORT,min=1,max=65535,default=5432,desc=Database port"`
}

type Config struct {
	// Nested struct with automatic prefix composition
	DB DBConfig `env:"prefix=DB_"`

	// Built-in AWS validators
	AWSRegion    string `env:"name=AWS_DEFAULT_REGION|AWS_REGION,v_aws_region,required,desc=AWS target region"`
	AccountID    string `env:"name=AWS_ACCOUNT_ID,v_aws_account_id,required,desc=12-digit AWS account ID"`
	RoleARN      string `env:"name=AWS_ROLE_ARN,v_aws_role_arn,desc=IAM execution role ARN"`
	S3BucketName string `env:"name=AWS_BUCKET,v_aws_bucket_name,desc=Artifact S3 bucket"`

	// Rich standard-library types & custom validator
	Endpoint *url.URL      `env:"name=API_ENDPOINT,https_only,required,desc=Upstream HTTPS endpoint"`
	Timeout  time.Duration `env:"name=TIMEOUT,min=100ms,max=1m,default=10s,desc=HTTP request timeout"`
	Hosts    []string      `env:"name=HOSTS,default=localhost|127.0.0.1,desc=Allowed hosts"`
	LogLevel string        `env:"name=LOG_LEVEL,lower,default=info,desc=Application log level"`
	Retries  uint          `env:"name=RETRY_COUNT,min=0,max=10,default=3,desc=Max retry attempts"`

	// Secret field: automatically redacted in Dump(), Describe(), Usage(), and errors
	APIKey string `env:"name=API_KEY,required,secret,desc=Upstream API bearer token"`

	// Explicitly ignored field
	InternalNote string `env:"-"`
}

func main() {
	envVars := map[string]string{
		"APP_AWS_REGION":     "us-west-2",
		"APP_AWS_ACCOUNT_ID": "123456789012",
		"APP_AWS_ROLE_ARN":   "arn:aws:iam::123456789012:role/service-role/my-lambda-1",
		"APP_AWS_BUCKET":     "my-s3-bucket",
		"APP_API_ENDPOINT":   "https://api.example.com/v1",
		"APP_LOG_LEVEL":      "DEBUG",
		"APP_HOSTS":          "server1|server2|server3",
		"APP_API_KEY":        "sk-live-secret-token",
		"APP_DB_HOST":        "postgres.internal",
	}

	parser := env.NewParser().
		WithNamePrefix("APP_").
		WithMap(envVars).
		WithValidator("https_only", func(v string) error {
			if !strings.HasPrefix(v, "https://") {
				return fmt.Errorf("endpoint must start with https://")
			}
			return nil
		})

	cfg, err := env.ParseWith[Config](parser)
	if err != nil {
		log.Fatalf("Failed to load config:\n%v", err)
	}

	dump, err := parser.Dump(&cfg)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("=== Loaded Config (Secrets Redacted) ===")
	fmt.Print(dump)

	md, err := parser.UsageMarkdown(cfg)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("\n=== Generated Environment Variable Docs ===")
	fmt.Print(md)
}

package env_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/igwtcode/go-env"
)

func TestAWSValidators(t *testing.T) {
	t.Parallel()

	t.Run("v_aws_region", func(t *testing.T) {
		t.Parallel()
		type C struct {
			Region string `env:"name=V,v_aws_region"`
		}
		valid := []string{"us-east-1", "eu-central-1", "ap-southeast-2", "us-gov-west-1", "us-iso-east-1", "eusc-de-east-1"}
		invalid := []string{"us", "US-EAST-1", "us---1", "us--east-1", "us-east-", "invalid-region"}

		for _, v := range valid {
			if _, err := env.ParseWith[C](env.NewParser().WithMap(map[string]string{"V": v})); err != nil {
				t.Errorf("region %q should be valid, got %v", v, err)
			}
		}
		for _, v := range invalid {
			if _, err := env.ParseWith[C](env.NewParser().WithMap(map[string]string{"V": v})); !errors.Is(err, env.ErrValidation) {
				t.Errorf("region %q should fail with ErrValidation, got %v", v, err)
			}
		}
	})

	t.Run("v_aws_account_id", func(t *testing.T) {
		t.Parallel()
		type C struct {
			ID string `env:"name=V,v_aws_account_id"`
		}
		if _, err := env.ParseWith[C](env.NewParser().WithMap(map[string]string{"V": "123456789012"})); err != nil {
			t.Errorf("valid account ID failed: %v", err)
		}
		for _, v := range []string{"12345", "1234567890123", "12345678901a"} {
			if _, err := env.ParseWith[C](env.NewParser().WithMap(map[string]string{"V": v})); !errors.Is(err, env.ErrValidation) {
				t.Errorf("account ID %q should fail with ErrValidation, got %v", v, err)
			}
		}
	})

	t.Run("v_aws_role_arn", func(t *testing.T) {
		t.Parallel()
		type C struct {
			ARN string `env:"name=V,v_aws_role_arn"`
		}
		valid := []string{
			"arn:aws:iam::123456789012:role/MyRole",
			"arn:aws:iam::123456789012:role/MyRole2026",
			"arn:aws:iam::123456789012:role/service-role/my-lambda-role-1",
			"arn:aws:iam::123456789012:role/org/team/app-role_v2",
			"arn:aws:iam::123456789012:role/org:team/role-1",
			"arn:aws-us-gov:iam::123456789012:role/GovRole1",
			"arn:aws-cn:iam::123456789012:role/ChinaRole1",
			"arn:aws-eusc:iam::123456789012:role/EUSCRole1",
		}
		invalid := []string{
			"invalid-arn",
			"arn:aws:iam::12345:role/ShortAcct",
			"arn:aws:iam::123456789012:user/NotARole",
			"arn:aws:iam::123456789012:role/",
			"arn:aws:iam::123456789012:role//double-slash",
			"arn:aws:iam::123456789012:role/bad path/MyRole",
			"arn:aws:iam::123456789012:role/" + strings.Repeat("a", 65),
			"arn:aws:iam::123456789012:role/" + strings.Repeat("p/", 260) + "role",
		}
		for _, v := range valid {
			if _, err := env.ParseWith[C](env.NewParser().WithMap(map[string]string{"V": v})); err != nil {
				t.Errorf("role ARN %q should be valid, got %v", v, err)
			}
		}
		for _, v := range invalid {
			if _, err := env.ParseWith[C](env.NewParser().WithMap(map[string]string{"V": v})); !errors.Is(err, env.ErrValidation) {
				t.Errorf("role ARN %q should fail with ErrValidation, got %v", v, err)
			}
		}
	})

	t.Run("v_aws_bucket_name", func(t *testing.T) {
		t.Parallel()
		type C struct {
			Bucket string `env:"name=V,v_aws_bucket_name"`
		}
		valid := []string{"my-valid-bucket", "bucket.123", "dot.-hyphen", "hyphen-.dot", "abc", strings.Repeat("a", 63)}
		invalid := []string{
			"ab",
			strings.Repeat("a", 64),
			"Invalid_Bucket",
			".starts-with-dot",
			"ends-with-hyphen-",
			"consecutive..dots",
			"192.168.5.4",
		}
		for _, v := range valid {
			if _, err := env.ParseWith[C](env.NewParser().WithMap(map[string]string{"V": v})); err != nil {
				t.Errorf("bucket %q should be valid, got %v", v, err)
			}
		}
		for _, v := range invalid {
			if _, err := env.ParseWith[C](env.NewParser().WithMap(map[string]string{"V": v})); !errors.Is(err, env.ErrValidation) {
				t.Errorf("bucket %q should fail with ErrValidation, got %v", v, err)
			}
		}
	})

	t.Run("exclusive AWS validators and optional empty behavior", func(t *testing.T) {
		t.Parallel()
		type Multiple struct {
			V string `env:"v_aws_bucket_name,v_aws_region,default=my-bucket"`
		}
		if _, err := env.ParseWith[Multiple](env.NewParser().WithMap(map[string]string{})); !errors.Is(err, env.ErrInvalidTag) {
			t.Fatalf("expected ErrInvalidTag for multiple v_aws validators, got %v", err)
		}

		// Repeating the same AWS validator is deduplicated cleanly.
		type DuplicateSame struct {
			V string `env:"name=V,v_aws_region,v_aws_region"`
		}
		if _, err := env.ParseWith[DuplicateSame](env.NewParser().WithMap(map[string]string{"V": "us-east-1"})); err != nil {
			t.Fatalf("duplicate identical AWS validator should succeed, got %v", err)
		}

		type Optional struct {
			V string `env:"name=V,v_aws_bucket_name"`
		}
		if _, err := env.ParseWith[Optional](env.NewParser().WithMap(map[string]string{})); err != nil {
			t.Fatalf("optional empty AWS field should succeed, got %v", err)
		}

		type Required struct {
			V string `env:"name=V,required,v_aws_bucket_name"`
		}
		if _, err := env.ParseWith[Required](env.NewParser().WithMap(map[string]string{})); !errors.Is(err, env.ErrRequired) {
			t.Fatalf("required empty AWS field should fail with ErrRequired, got %v", err)
		}
	})

	t.Run("validators apply to slice elements", func(t *testing.T) {
		t.Parallel()
		type C struct {
			Buckets []string `env:"name=BUCKETS,v_aws_bucket_name"`
		}
		cfg, err := env.ParseWith[C](env.NewParser().WithMap(map[string]string{
			"BUCKETS": "bucket-one|bucket-two",
		}))
		if err != nil || len(cfg.Buckets) != 2 {
			t.Fatalf("valid slice buckets failed: cfg=%+v err=%v", cfg, err)
		}

		if _, err := env.ParseWith[C](env.NewParser().WithMap(map[string]string{
			"BUCKETS": "bucket-one|BAD_BUCKET",
		})); !errors.Is(err, env.ErrValidation) {
			t.Fatalf("expected ErrValidation for invalid slice element, got %v", err)
		}
	})
}

func TestCustomValidators(t *testing.T) {
	t.Parallel()

	type Config struct {
		Endpoint string `env:"name=ENDPOINT,https_only,no_trailing_slash"`
	}

	p := env.NewParser().
		WithValidator("https_only", func(v string) error {
			if !strings.HasPrefix(v, "https://") {
				return fmt.Errorf("must start with https://")
			}
			return nil
		}).
		WithValidator("no_trailing_slash", func(v string) error {
			if strings.HasSuffix(v, "/") {
				return fmt.Errorf("must not end with /")
			}
			return nil
		})

	cfg, err := env.ParseWith[Config](p.Clone().WithMap(map[string]string{
		"ENDPOINT": "https://api.example.com",
	}))
	if err != nil || cfg.Endpoint != "https://api.example.com" {
		t.Fatalf("expected valid endpoint, got %+v (err=%v)", cfg, err)
	}

	if _, err := env.ParseWith[Config](p.Clone().WithMap(map[string]string{
		"ENDPOINT": "http://api.example.com",
	})); !errors.Is(err, env.ErrValidation) {
		t.Fatalf("expected ErrValidation for http scheme, got %v", err)
	}

	if _, err := env.ParseWith[Config](p.Clone().WithMap(map[string]string{
		"ENDPOINT": "https://api.example.com/",
	})); !errors.Is(err, env.ErrValidation) {
		t.Fatalf("expected ErrValidation for trailing slash, got %v", err)
	}

	// Unregistered validator name returns ErrInvalidTag.
	if _, err := env.ParseWith[Config](env.NewParser().WithMap(map[string]string{
		"ENDPOINT": "https://api.example.com",
	})); !errors.Is(err, env.ErrInvalidTag) {
		t.Fatalf("expected ErrInvalidTag when validator not registered, got %v", err)
	}

	// Overriding a built-in AWS validator works.
	type OverrideAWS struct {
		Region string `env:"name=REGION,v_aws_region"`
	}
	overrideParser := env.NewParser().
		WithValidator("v_aws_region", func(v string) error {
			if v != "local-dev" {
				return fmt.Errorf("only local-dev allowed")
			}
			return nil
		}).
		WithMap(map[string]string{"REGION": "local-dev"})
	if cfg, err := env.ParseWith[OverrideAWS](overrideParser); err != nil || cfg.Region != "local-dev" {
		t.Fatalf("overriding built-in validator failed: %+v (err=%v)", cfg, err)
	}

	// Panics on empty name, nil function, reserved option keyword, or delimiter characters.
	for _, tc := range []struct {
		name string
		fn   func()
	}{
		{"empty name", func() { env.NewParser().WithValidator("  ", func(string) error { return nil }) }},
		{"nil func", func() { env.NewParser().WithValidator("custom", nil) }},
		{"reserved option", func() { env.NewParser().WithValidator("required", func(string) error { return nil }) }},
		{"contains equals", func() { env.NewParser().WithValidator("a=b", func(string) error { return nil }) }},
		{"contains tag sep", func() { env.NewParser().WithValidator("a,b", func(string) error { return nil }) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			defer func() {
				if recover() == nil {
					t.Fatalf("expected panic for %s", tc.name)
				}
			}()
			tc.fn()
		})
	}
}

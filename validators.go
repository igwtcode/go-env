package env

import (
	"fmt"
	"regexp"
	"strings"
)

// ValidatorFunc validates a resolved string value before it is assigned to a field.
// Returning a non-nil error causes Unmarshal to fail for that field.
type ValidatorFunc func(value string) error

const (
	optAWSRegion     = "v_aws_region"
	optAWSAccountID  = "v_aws_account_id"
	optAWSRoleARN    = "v_aws_role_arn"
	optAWSBucketName = "v_aws_bucket_name"
)

var (
	// AWS region syntax validation (e.g., us-east-1, us-gov-west-1, eusc-de-east-1).
	awsRegionRgx = regexp.MustCompile(`^[a-z]{2,4}(-[a-z]+)+-\d+$`)

	// AWS account ID validation (12-digit number).
	awsAccountIDRgx = regexp.MustCompile(`^\d{12}$`)

	// AWS S3 bucket name syntax validation (general-purpose bucket syntax).
	awsBucketNameRgx = regexp.MustCompile(`^[a-z0-9.-]{3,63}$`)

	// IPv4 address check for S3 bucket names (prohibited by AWS S3 naming rules).
	ipv4Rgx = regexp.MustCompile(`^\d{1,3}(\.\d{1,3}){3}$`)

	// AWS IAM Role ARN prefix (partition + 12-digit account ID + :role/).
	awsRoleARNPrefixRgx = regexp.MustCompile(`^arn:aws(?:-[a-z]+)*:iam::\d{12}:role/`)

	// AWS IAM Role name validation (final segment after optional path).
	awsRoleNameRgx = regexp.MustCompile(`^[a-zA-Z0-9+=,.@_-]{1,64}$`)
)

// defaultValidators holds built-in validators available on every Parser without per-parser allocation.
var defaultValidators = map[string]ValidatorFunc{
	optAWSRegion:     vAWSRegion,
	optAWSAccountID:  vAWSAccountID,
	optAWSBucketName: vAWSBucketName,
	optAWSRoleARN:    vAWSRoleARN,
}

func isAWSValidator(name string) bool {
	switch name {
	case optAWSRegion, optAWSAccountID, optAWSRoleARN, optAWSBucketName:
		return true
	default:
		return false
	}
}

// vAWSRegion checks whether the provided string matches standard AWS region syntax.
func vAWSRegion(region string) error {
	if !awsRegionRgx.MatchString(region) {
		return fmt.Errorf("%w: invalid AWS region %q (expected format like us-east-1)", ErrValidation, region)
	}
	return nil
}

// vAWSAccountID checks whether the provided AWS account ID is a 12-digit number.
func vAWSAccountID(id string) error {
	if !awsAccountIDRgx.MatchString(id) {
		return fmt.Errorf("%w: invalid AWS account ID %q (must be a 12-digit number)", ErrValidation, id)
	}
	return nil
}

// vAWSBucketName validates an AWS S3 bucket name against standard S3 general-purpose bucket syntax.
func vAWSBucketName(name string) error {
	if !awsBucketNameRgx.MatchString(name) {
		return fmt.Errorf("%w: invalid AWS bucket name %q (must be 3-63 chars of lowercase letters, digits, hyphens, and periods)", ErrValidation, name)
	}
	if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "-") ||
		strings.HasSuffix(name, ".") || strings.HasSuffix(name, "-") {
		return fmt.Errorf("%w: invalid AWS bucket name %q (must not start or end with a period or hyphen)", ErrValidation, name)
	}
	if strings.Contains(name, "..") {
		return fmt.Errorf("%w: invalid AWS bucket name %q (must not contain consecutive periods)", ErrValidation, name)
	}
	if ipv4Rgx.MatchString(name) {
		return fmt.Errorf("%w: invalid AWS bucket name %q (must not be formatted as an IPv4 address)", ErrValidation, name)
	}
	return nil
}

// vAWSRoleARN checks whether the provided string is a valid AWS IAM Role ARN
// across AWS partitions (e.g., aws, aws-cn, aws-us-gov, aws-eusc), including
// optional IAM paths.
func vAWSRoleARN(arn string) error {
	loc := awsRoleARNPrefixRgx.FindStringIndex(arn)
	if loc == nil {
		return fmt.Errorf("%w: invalid AWS role ARN %q (expected format 'arn:aws:iam::<account-id>:role/[path/]<role-name>')", ErrValidation, arn)
	}
	rest := arn[loc[1]:]
	roleName := rest
	if lastSlash := strings.LastIndexByte(rest, '/'); lastSlash >= 0 {
		pathPart := rest[:lastSlash]
		roleName = rest[lastSlash+1:]
		// AWS IAM path (with leading and trailing slashes) must be 1-512 printable ASCII chars,
		// with non-empty segments.
		if len(pathPart)+2 > 512 || !isValidIAMPath(pathPart) {
			return fmt.Errorf("%w: invalid AWS role ARN %q (invalid IAM role path)", ErrValidation, arn)
		}
	}
	if !awsRoleNameRgx.MatchString(roleName) {
		return fmt.Errorf("%w: invalid AWS role ARN %q (invalid IAM role name)", ErrValidation, arn)
	}
	return nil
}

func isValidIAMPath(pathPart string) bool {
	if pathPart == "" {
		return false
	}
	for seg := range strings.SplitSeq(pathPart, "/") {
		if seg == "" {
			return false
		}
		for i := range len(seg) {
			b := seg[i]
			if b < 0x21 || b > 0x7e {
				return false
			}
		}
	}
	return true
}

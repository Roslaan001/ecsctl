package cmd

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	s3types "github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
)

type mockStateBucketHardener struct {
	versioningIn *s3.PutBucketVersioningInput
	pabIn        *s3.PutPublicAccessBlockInput
	encIn        *s3.PutBucketEncryptionInput
	policyIn     *s3.PutBucketPolicyInput
	getPolicyOut *s3.GetBucketPolicyOutput
	getPolicyErr error
}

func (m *mockStateBucketHardener) PutBucketVersioning(_ context.Context, in *s3.PutBucketVersioningInput, _ ...func(*s3.Options)) (*s3.PutBucketVersioningOutput, error) {
	m.versioningIn = in
	return &s3.PutBucketVersioningOutput{}, nil
}
func (m *mockStateBucketHardener) PutPublicAccessBlock(_ context.Context, in *s3.PutPublicAccessBlockInput, _ ...func(*s3.Options)) (*s3.PutPublicAccessBlockOutput, error) {
	m.pabIn = in
	return &s3.PutPublicAccessBlockOutput{}, nil
}
func (m *mockStateBucketHardener) PutBucketEncryption(_ context.Context, in *s3.PutBucketEncryptionInput, _ ...func(*s3.Options)) (*s3.PutBucketEncryptionOutput, error) {
	m.encIn = in
	return &s3.PutBucketEncryptionOutput{}, nil
}
func (m *mockStateBucketHardener) GetBucketPolicy(_ context.Context, _ *s3.GetBucketPolicyInput, _ ...func(*s3.Options)) (*s3.GetBucketPolicyOutput, error) {
	return m.getPolicyOut, m.getPolicyErr
}
func (m *mockStateBucketHardener) PutBucketPolicy(_ context.Context, in *s3.PutBucketPolicyInput, _ ...func(*s3.Options)) (*s3.PutBucketPolicyOutput, error) {
	m.policyIn = in
	return &s3.PutBucketPolicyOutput{}, nil
}

type fakeAPIError struct{ code string }

func (e fakeAPIError) Error() string                 { return e.code }
func (e fakeAPIError) ErrorCode() string             { return e.code }
func (e fakeAPIError) ErrorMessage() string          { return e.code }
func (e fakeAPIError) ErrorFault() smithy.ErrorFault { return smithy.FaultClient }

func TestHardenStateBucket_NewBucketWithKMS(t *testing.T) {
	mock := &mockStateBucketHardener{}
	err := hardenStateBucket(context.Background(), mock, "my-state-bucket", "eu-west-2", "arn:aws:kms:eu-west-2:123456789012:key/abc", true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if mock.versioningIn == nil || mock.versioningIn.VersioningConfiguration.Status != s3types.BucketVersioningStatusEnabled {
		t.Errorf("expected versioning to be enabled")
	}
	if mock.pabIn == nil || !aws.ToBool(mock.pabIn.PublicAccessBlockConfiguration.BlockPublicAcls) ||
		!aws.ToBool(mock.pabIn.PublicAccessBlockConfiguration.BlockPublicPolicy) ||
		!aws.ToBool(mock.pabIn.PublicAccessBlockConfiguration.IgnorePublicAcls) ||
		!aws.ToBool(mock.pabIn.PublicAccessBlockConfiguration.RestrictPublicBuckets) {
		t.Errorf("expected all PublicAccessBlock flags to be true")
	}
	if mock.encIn == nil || len(mock.encIn.ServerSideEncryptionConfiguration.Rules) != 1 {
		t.Fatalf("expected default encryption rule")
	}
	rule := mock.encIn.ServerSideEncryptionConfiguration.Rules[0]
	if rule.ApplyServerSideEncryptionByDefault.SSEAlgorithm != s3types.ServerSideEncryptionAwsKms {
		t.Errorf("expected SSE-KMS algorithm, got %v", rule.ApplyServerSideEncryptionByDefault.SSEAlgorithm)
	}
	if mock.policyIn == nil {
		t.Fatalf("expected TLS-only bucket policy to be applied")
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(aws.ToString(mock.policyIn.Policy)), &doc); err != nil {
		t.Fatalf("invalid bucket policy JSON: %v", err)
	}
	if !strings.Contains(aws.ToString(mock.policyIn.Policy), `"aws:SecureTransport":"false"`) {
		t.Errorf("expected aws:SecureTransport condition in bucket policy: %s", aws.ToString(mock.policyIn.Policy))
	}
}

func TestHardenStateBucket_ExistingBucketNoPolicyGetsTLS(t *testing.T) {
	mock := &mockStateBucketHardener{
		getPolicyErr: fakeAPIError{code: "NoSuchBucketPolicy"},
	}
	err := hardenStateBucket(context.Background(), mock, "existing-bucket", "us-gov-west-1", "", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if mock.encIn.ServerSideEncryptionConfiguration.Rules[0].ApplyServerSideEncryptionByDefault.SSEAlgorithm != s3types.ServerSideEncryptionAes256 {
		t.Errorf("expected AES256 when kmsKeyID is empty")
	}
	if mock.policyIn == nil || !strings.Contains(aws.ToString(mock.policyIn.Policy), "arn:aws-us-gov:s3:::existing-bucket") {
		t.Errorf("expected govcloud TLS-only bucket policy to be applied, got: %v", mock.policyIn)
	}
}

package aws

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	"github.com/aws/aws-sdk-go-v2/service/ecs/types"
	"github.com/aws/aws-sdk-go-v2/service/iam"
	iamtypes "github.com/aws/aws-sdk-go-v2/service/iam/types"
	"github.com/aws/aws-sdk-go-v2/service/sts"
	ecscfg "github.com/roslaan001/ecsctl/pkg/config"
)

type mockIAM struct {
	getRoleOut      *iam.GetRoleOutput
	getRoleErr      error
	createRoleOut   *iam.CreateRoleOutput
	createRoleErr   error
	createRoleIn    *iam.CreateRoleInput
	attachPolicyIn  *iam.AttachRolePolicyInput
	attachPolicyErr error
}

func (m *mockIAM) GetRole(_ context.Context, _ *iam.GetRoleInput, _ ...func(*iam.Options)) (*iam.GetRoleOutput, error) {
	return m.getRoleOut, m.getRoleErr
}
func (m *mockIAM) CreateRole(_ context.Context, in *iam.CreateRoleInput, _ ...func(*iam.Options)) (*iam.CreateRoleOutput, error) {
	m.createRoleIn = in
	return m.createRoleOut, m.createRoleErr
}
func (m *mockIAM) DeleteRole(_ context.Context, _ *iam.DeleteRoleInput, _ ...func(*iam.Options)) (*iam.DeleteRoleOutput, error) {
	return &iam.DeleteRoleOutput{}, nil
}
func (m *mockIAM) AttachRolePolicy(_ context.Context, in *iam.AttachRolePolicyInput, _ ...func(*iam.Options)) (*iam.AttachRolePolicyOutput, error) {
	m.attachPolicyIn = in
	return &iam.AttachRolePolicyOutput{}, m.attachPolicyErr
}
func (m *mockIAM) DetachRolePolicy(_ context.Context, _ *iam.DetachRolePolicyInput, _ ...func(*iam.Options)) (*iam.DetachRolePolicyOutput, error) {
	return &iam.DetachRolePolicyOutput{}, nil
}
func (m *mockIAM) CreateInstanceProfile(_ context.Context, _ *iam.CreateInstanceProfileInput, _ ...func(*iam.Options)) (*iam.CreateInstanceProfileOutput, error) {
	return &iam.CreateInstanceProfileOutput{}, nil
}
func (m *mockIAM) DeleteInstanceProfile(_ context.Context, _ *iam.DeleteInstanceProfileInput, _ ...func(*iam.Options)) (*iam.DeleteInstanceProfileOutput, error) {
	return &iam.DeleteInstanceProfileOutput{}, nil
}
func (m *mockIAM) GetInstanceProfile(_ context.Context, _ *iam.GetInstanceProfileInput, _ ...func(*iam.Options)) (*iam.GetInstanceProfileOutput, error) {
	return &iam.GetInstanceProfileOutput{}, nil
}
func (m *mockIAM) AddRoleToInstanceProfile(_ context.Context, _ *iam.AddRoleToInstanceProfileInput, _ ...func(*iam.Options)) (*iam.AddRoleToInstanceProfileOutput, error) {
	return &iam.AddRoleToInstanceProfileOutput{}, nil
}
func (m *mockIAM) RemoveRoleFromInstanceProfile(_ context.Context, _ *iam.RemoveRoleFromInstanceProfileInput, _ ...func(*iam.Options)) (*iam.RemoveRoleFromInstanceProfileOutput, error) {
	return &iam.RemoveRoleFromInstanceProfileOutput{}, nil
}

type mockSTS struct {
	account string
	err     error
}

func (m *mockSTS) GetCallerIdentity(_ context.Context, _ *sts.GetCallerIdentityInput, _ ...func(*sts.Options)) (*sts.GetCallerIdentityOutput, error) {
	if m.err != nil {
		return nil, m.err
	}
	return &sts.GetCallerIdentityOutput{Account: aws.String(m.account)}, nil
}

func TestEnsureGatewayInfrastructureRole_FailsClosedWithoutSTS(t *testing.T) {
	c := &Client{
		iam: &mockIAM{},
		sts: &mockSTS{err: errors.New("access denied")},
	}
	if _, err := c.EnsureGatewayInfrastructureRole(context.Background(), ""); err == nil {
		t.Fatal("expected error when sts:GetCallerIdentity fails, got nil")
	}

	cNoSTS := &Client{iam: &mockIAM{}}
	if _, err := cNoSTS.EnsureGatewayInfrastructureRole(context.Background(), ""); err == nil {
		t.Fatal("expected error when STS client is nil, got nil")
	}
}

func TestEnsureGatewayInfrastructureRole_VerifiesExistingRoleTrustPolicy(t *testing.T) {
	unscopedDoc := url.QueryEscape(`{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Principal":{"Service":"ecs.amazonaws.com"},"Action":"sts:AssumeRole"}]}`)
	c := &Client{
		iam: &mockIAM{
			getRoleOut: &iam.GetRoleOutput{
				Role: &iamtypes.Role{
					Arn:                      aws.String("arn:aws:iam::123456789012:role/ecsInfrastructureRoleForGateways"),
					AssumeRolePolicyDocument: aws.String(unscopedDoc),
				},
			},
		},
		sts: &mockSTS{account: "123456789012"},
	}
	if _, err := c.EnsureGatewayInfrastructureRole(context.Background(), ""); err == nil {
		t.Fatal("expected error when existing role lacks aws:SourceAccount condition, got nil")
	}

	scopedDoc, err := gatewayTrustPolicy("123456789012")
	if err != nil {
		t.Fatal(err)
	}
	iamMock := &mockIAM{
		getRoleOut: &iam.GetRoleOutput{
			Role: &iamtypes.Role{
				Arn:                      aws.String("arn:aws:iam::123456789012:role/ecsInfrastructureRoleForGateways"),
				AssumeRolePolicyDocument: aws.String(url.QueryEscape(scopedDoc)),
			},
		},
	}
	c.iam = iamMock
	arn, err := c.EnsureGatewayInfrastructureRole(context.Background(), "")
	if err != nil {
		t.Fatalf("unexpected error for properly scoped existing role: %v", err)
	}
	if arn != "arn:aws:iam::123456789012:role/ecsInfrastructureRoleForGateways" {
		t.Errorf("unexpected ARN: %q", arn)
	}
	if iamMock.attachPolicyIn == nil || aws.ToString(iamMock.attachPolicyIn.PolicyArn) != ecsGatewayPolicy {
		t.Errorf("expected gateway policy to be attached")
	}
}

func TestReconcileGateway_DetectsSecurityAndNetworkDrift(t *testing.T) {
	delProt := true
	mock := &mockECS{
		describeGatewayOut: &ecs.DescribeGatewayOutput{
			Gateway: &types.Gateway{
				Name:               aws.String("prod-gw"),
				GatewayArn:         aws.String("arn:aws:ecs:us-east-1:123456789012:gateway/prod-gw"),
				DeletionProtection: &delProt,
				Configuration: &types.DescribeGatewayConfigurationMemberHostSharedAlb{
					Value: types.DescribeGatewayAlbConfiguration{
						Scheme:    types.GatewayElbSchemeInternetFacing,
						WebACLArn: aws.String(""),
						NetworkConfiguration: &types.GatewayElbNetworkConfiguration{
							Subnets:              []string{"subnet-1"},
							InboundSecurityGroup: aws.String("sg-live"),
							IpAddressType:        types.GatewayElbIpAddressTypeIpv4,
						},
					},
				},
			},
		},
		listGatewayClusterAssocOut: &ecs.ListGatewayClusterAssociationsOutput{},
	}
	client := testClient(mock)

	desired := &ecscfg.GatewayConfig{
		Name:               "prod-gw",
		DeletionProtection: &delProt,
		Configuration: &ecscfg.GatewayConfigurationConfig{
			HostSharedAlb: &ecscfg.HostSharedAlbConfig{
				Scheme:    "internal",
				WebACLArn: "arn:aws:wafv2:us-east-1:123456789012:regional/webacl/prod/abc",
				AccessLogs: &ecscfg.GatewayAccessLogsConfig{
					S3BucketName: "my-alb-logs",
					S3Prefix:     "gw",
				},
			},
		},
	}

	drifted, err := client.ReconcileGateway(context.Background(), desired, true)
	if err != nil {
		t.Fatalf("dry-run reconcile returned unexpected error: %v", err)
	}
	if !drifted {
		t.Fatal("expected drift when WebACLArn, Scheme, and AccessLogs differ")
	}

	// Non-dry-run should fail clearly on immutable drifted security fields
	drifted, err = client.ReconcileGateway(context.Background(), desired, false)
	if !drifted {
		t.Fatal("expected drifted=true on non-dry-run")
	}
	if err == nil || !strings.Contains(err.Error(), "webACLArn") || !strings.Contains(err.Error(), "scheme") || !strings.Contains(err.Error(), "accessLogs") {
		t.Fatalf("expected error listing drifted immutable fields, got: %v", err)
	}
}

func TestDescribeGatewayResource_CapturesAccessLogs(t *testing.T) {
	mock := &mockECS{
		describeGatewayOut: &ecs.DescribeGatewayOutput{
			Gateway: &types.Gateway{
				Name:       aws.String("gw-logs"),
				GatewayArn: aws.String("arn:aws:ecs:us-east-1:123456789012:gateway/gw-logs"),
				Configuration: &types.DescribeGatewayConfigurationMemberHostSharedAlb{
					Value: types.DescribeGatewayAlbConfiguration{
						Scheme: types.GatewayElbSchemeInternal,
						AccessLogs: &types.GatewayElbAccessLogConfiguration{
							Destination: &types.GatewayElbAccessLogDestinationMemberS3{
								Value: types.GatewayElbAccessLogS3Destination{
									Bucket: aws.String("audit-logs-bucket"),
									Prefix: aws.String("ecs-gw"),
								},
							},
						},
					},
				},
			},
		},
		listGatewayClusterAssocOut: &ecs.ListGatewayClusterAssociationsOutput{},
	}
	client := testClient(mock)

	res, err := client.DescribeGatewayResource(context.Background(), "gw-logs")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(res.Configuration, "audit-logs-bucket") || !strings.Contains(res.Configuration, "ecs-gw") {
		t.Errorf("expected imported gateway config to capture accessLogs, got:\n%s", res.Configuration)
	}
}

func TestDeleteCluster_HandlesDescribeServicesErrorWithoutPanic(t *testing.T) {
	mock := &mockECS{
		listServicesOut: &ecs.ListServicesOutput{
			ServiceArns: []string{"arn:aws:ecs:us-east-1:123456789012:service/c/svc-1"},
		},
		describeServicesErr: errors.New("throttled"),
	}
	client := testClient(mock)

	err := client.DeleteCluster(context.Background(), "c", false)
	if err == nil {
		t.Fatal("expected refusal error when cluster has active services")
	}
}

func TestRedactDebugLog(t *testing.T) {
	raw := "Authorization: AWS4-HMAC-SHA256 Credential=AKIA.../sig\n{\"TokenValue\":\"super-secret-token\",\"StreamUrl\":\"wss://example/secret\",\"SessionId\":\"sess-1\"}"
	redacted := redactDebugLog(raw)
	if strings.Contains(redacted, "super-secret-token") {
		t.Errorf("TokenValue was not redacted: %s", redacted)
	}
	if strings.Contains(redacted, "wss://example/secret") {
		t.Errorf("StreamUrl was not redacted: %s", redacted)
	}
	if strings.Contains(redacted, "AWS4-HMAC-SHA256") {
		t.Errorf("Authorization header was not redacted: %s", redacted)
	}
	if !strings.Contains(redacted, `"SessionId":"sess-1"`) {
		t.Errorf("non-sensitive SessionId should remain intact: %s", redacted)
	}
}

func TestSanitizeLogMessage(t *testing.T) {
	input := "\x1b[31mERROR\x1b[0m\x1b]0;malicious title\x07\tplain\x00text"
	got := sanitizeLogMessage(input)
	want := "ERROR\tplaintext"
	if got != want {
		t.Errorf("sanitizeLogMessage = %q, want %q", got, want)
	}
}

func TestSSMEndpointForRegion(t *testing.T) {
	t.Setenv("AWS_ENDPOINT_URL_SSM", "")
	t.Setenv("AWS_ENDPOINT_URL", "")

	ep, err := ssmEndpointForRegion("eu-west-2")
	if err != nil || ep != "https://ssm.eu-west-2.amazonaws.com" {
		t.Errorf("eu-west-2: got (%q, %v)", ep, err)
	}
	ep, err = ssmEndpointForRegion("cn-north-1")
	if err != nil || ep != "https://ssm.cn-north-1.amazonaws.com.cn" {
		t.Errorf("cn-north-1: got (%q, %v)", ep, err)
	}
	if _, err := ssmEndpointForRegion("bad.region/evil"); err == nil {
		t.Errorf("expected error for invalid region")
	}
	if _, err := ssmEndpointForRegion(""); err == nil {
		t.Errorf("expected error for empty region")
	}

	t.Setenv("AWS_ENDPOINT_URL_SSM", "https://custom.ssm.local")
	ep, err = ssmEndpointForRegion("")
	if err != nil || ep != "https://custom.ssm.local" {
		t.Errorf("custom endpoint: got (%q, %v)", ep, err)
	}
}

func TestEC2ClusterUserData(t *testing.T) {
	ud, err := ec2ClusterUserData("prod-cluster_1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(ud, "'prod-cluster_1'") {
		t.Errorf("expected single-quoted cluster name in userData, got: %s", ud)
	}
	if _, err := ec2ClusterUserData("bad$(whoami)"); err == nil {
		t.Errorf("expected error for cluster name with shell metacharacters")
	}
}

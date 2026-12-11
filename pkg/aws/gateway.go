package aws

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	"github.com/aws/aws-sdk-go-v2/service/ecs/types"
	"github.com/aws/aws-sdk-go-v2/service/iam"
	"github.com/aws/aws-sdk-go-v2/service/sts"
	ecscfg "github.com/roslaan001/ecsctl/pkg/config"
	"github.com/roslaan001/ecsctl/pkg/state"
	"gopkg.in/yaml.v3"
)

const (
	defaultGatewayRoleName = "ecsInfrastructureRoleForGateways"
	ecsGatewayPolicy       = "arn:aws:iam::aws:policy/AmazonECSInfrastructureRoleForGatewayHostSharedALB"
)

type iamTrustPolicyDocument struct {
	Version   string                    `json:"Version"`
	Statement []iamTrustPolicyStatement `json:"Statement"`
}

type iamTrustPolicyStatement struct {
	Effect    string                    `json:"Effect"`
	Principal map[string]any            `json:"Principal"`
	Action    any                       `json:"Action"`
	Condition map[string]map[string]any `json:"Condition,omitempty"`
}

// gatewayTrustPolicy generates an IAM assume role trust policy for the ECS Gateway
// infrastructure role using json.Marshal. It requires a non-empty accountID and
// always attaches the aws:SourceAccount condition to prevent confused deputy attacks.
func gatewayTrustPolicy(accountID string) (string, error) {
	if strings.TrimSpace(accountID) == "" {
		return "", fmt.Errorf("AWS account ID is required to construct a scoped gateway trust policy")
	}
	doc := iamTrustPolicyDocument{
		Version: "2012-10-17",
		Statement: []iamTrustPolicyStatement{
			{
				Effect: "Allow",
				Principal: map[string]any{
					"Service": "ecs.amazonaws.com",
				},
				Action: "sts:AssumeRole",
				Condition: map[string]map[string]any{
					"StringEquals": {
						"aws:SourceAccount": accountID,
					},
				},
			},
		},
	}
	b, err := json.Marshal(doc)
	if err != nil {
		return "", fmt.Errorf("marshalling gateway trust policy: %w", err)
	}
	return string(b), nil
}

// verifyGatewayTrustPolicy ensures an existing IAM role's AssumeRolePolicyDocument
// trusts ecs.amazonaws.com and restricts assumption to accountID via aws:SourceAccount
// (or aws:SourceArn scoped to accountID) to prevent confused deputy attacks.
func verifyGatewayTrustPolicy(rawDoc, accountID string) error {
	if rawDoc == "" {
		return fmt.Errorf("role has an empty assume role policy document")
	}
	decoded, err := url.QueryUnescape(rawDoc)
	if err != nil {
		// Fall back to rawDoc if it wasn't URL-encoded
		decoded = rawDoc
	}

	var doc struct {
		Statement json.RawMessage `json:"Statement"`
	}
	if err := json.Unmarshal([]byte(decoded), &doc); err != nil {
		return fmt.Errorf("parsing role assume role policy document: %w", err)
	}

	var stmts []iamTrustPolicyStatement
	if err := json.Unmarshal(doc.Statement, &stmts); err != nil {
		var single iamTrustPolicyStatement
		if err2 := json.Unmarshal(doc.Statement, &single); err2 != nil {
			return fmt.Errorf("parsing role trust policy statements: %w", err)
		}
		stmts = []iamTrustPolicyStatement{single}
	}

	foundECSAllow := false
	for _, stmt := range stmts {
		if !strings.EqualFold(stmt.Effect, "Allow") {
			continue
		}
		if !principalIncludesService(stmt.Principal, "ecs.amazonaws.com") {
			continue
		}
		foundECSAllow = true
		if !conditionRestrictsAccount(stmt.Condition, accountID) {
			return fmt.Errorf("existing role trust policy allows ecs.amazonaws.com without restricting aws:SourceAccount to %s", accountID)
		}
	}
	if !foundECSAllow {
		return fmt.Errorf("existing role trust policy does not allow ecs.amazonaws.com to assume the role")
	}
	return nil
}

func principalIncludesService(principal map[string]any, service string) bool {
	if principal == nil {
		return false
	}
	svc, ok := principal["Service"]
	if !ok {
		return false
	}
	switch v := svc.(type) {
	case string:
		return strings.EqualFold(v, service)
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok && strings.EqualFold(s, service) {
				return true
			}
		}
	}
	return false
}

func conditionRestrictsAccount(cond map[string]map[string]any, accountID string) bool {
	if len(cond) == 0 {
		return false
	}
	for op, kvs := range cond {
		if !strings.EqualFold(op, "StringEquals") && !strings.EqualFold(op, "ArnLike") && !strings.EqualFold(op, "ArnEquals") {
			continue
		}
		for k, v := range kvs {
			if strings.EqualFold(k, "aws:SourceAccount") && strings.EqualFold(op, "StringEquals") {
				if valueMatchesSingle(v, accountID) {
					return true
				}
			}
			if strings.EqualFold(k, "aws:SourceArn") {
				if valueMatchesAccountARN(v, accountID) {
					return true
				}
			}
		}
	}
	return false
}

func valueMatchesSingle(v any, expected string) bool {
	switch val := v.(type) {
	case string:
		return val == expected
	case []any:
		if len(val) != 1 {
			return false
		}
		s, ok := val[0].(string)
		return ok && s == expected
	}
	return false
}

func valueMatchesAccountARN(v any, accountID string) bool {
	check := func(s string) bool {
		parts := strings.SplitN(s, ":", 6)
		return len(parts) >= 5 && parts[0] == "arn" && parts[4] == accountID
	}
	switch val := v.(type) {
	case string:
		return check(val)
	case []any:
		if len(val) == 0 {
			return false
		}
		for _, item := range val {
			s, ok := item.(string)
			if !ok || !check(s) {
				return false
			}
		}
		return true
	}
	return false
}

// EnsureGatewayInfrastructureRole ensures an IAM role for ECS Gateway exists and returns its ARN.
// If roleArnOrName is empty, it checks for "ecsInfrastructureRoleForGateways".
// If the role does not exist, it automatically creates it with the trusted ECS entity scoped
// to the caller's AWS account ID and attaches the AmazonECSInfrastructureRoleForGatewayHostSharedALB policy.
func (c *Client) EnsureGatewayInfrastructureRole(ctx context.Context, roleArnOrName string) (string, error) {
	if roleArnOrName != "" && strings.HasPrefix(roleArnOrName, "arn:aws:iam::") && !strings.HasSuffix(roleArnOrName, "/"+defaultGatewayRoleName) {
		return roleArnOrName, nil
	}
	if c.iam == nil {
		if roleArnOrName != "" {
			return roleArnOrName, nil
		}
		return "arn:aws:iam::123456789012:role/" + defaultGatewayRoleName, nil
	}

	if c.sts == nil {
		return "", fmt.Errorf("cannot verify AWS account ID for gateway infrastructure role: STS client is unavailable")
	}
	callerOut, err := c.sts.GetCallerIdentity(ctx, &sts.GetCallerIdentityInput{})
	if err != nil {
		return "", fmt.Errorf("resolving AWS account ID via sts:GetCallerIdentity to scope gateway role trust policy: %w", err)
	}
	accountID := aws.ToString(callerOut.Account)
	if accountID == "" {
		return "", fmt.Errorf("sts:GetCallerIdentity returned an empty AWS account ID")
	}

	roleName := roleArnOrName
	if roleName == "" {
		roleName = defaultGatewayRoleName
	} else if strings.HasPrefix(roleName, "arn:aws:iam::") {
		parts := strings.Split(roleName, "/")
		roleName = parts[len(parts)-1]
	}

	getOut, err := c.iam.GetRole(ctx, &iam.GetRoleInput{
		RoleName: aws.String(roleName),
	})
	if err == nil && getOut.Role != nil {
		if err := verifyGatewayTrustPolicy(aws.ToString(getOut.Role.AssumeRolePolicyDocument), accountID); err != nil {
			return "", fmt.Errorf("refusing to reuse IAM role %q: %w (update its trust policy or specify an explicit --infra-role-arn)", roleName, err)
		}
		if _, err := c.iam.AttachRolePolicy(ctx, &iam.AttachRolePolicyInput{
			RoleName:  aws.String(roleName),
			PolicyArn: aws.String(ecsGatewayPolicy),
		}); err != nil {
			return "", fmt.Errorf("attaching gateway policy to existing role %q: %w", roleName, err)
		}
		return aws.ToString(getOut.Role.Arn), nil
	}
	if err != nil && !isIAMMissing(err) {
		return "", fmt.Errorf("checking IAM role %q: %w", roleName, err)
	}

	trustPolicy, err := gatewayTrustPolicy(accountID)
	if err != nil {
		return "", err
	}

	fmt.Printf("Provisioning IAM role %q for ECS Gateway...\n", roleName)
	createOut, err := c.iam.CreateRole(ctx, &iam.CreateRoleInput{
		RoleName:                 aws.String(roleName),
		AssumeRolePolicyDocument: aws.String(trustPolicy),
		Description:              aws.String("ECS infrastructure role for gateways managed by ecsctl"),
	})
	if err != nil {
		return "", fmt.Errorf("creating gateway infrastructure role %q: %w", roleName, err)
	}

	if _, err := c.iam.AttachRolePolicy(ctx, &iam.AttachRolePolicyInput{
		RoleName:  aws.String(roleName),
		PolicyArn: aws.String(ecsGatewayPolicy),
	}); err != nil {
		return "", fmt.Errorf("attaching gateway policy to role %q: %w", roleName, err)
	}

	return aws.ToString(createOut.Role.Arn), nil
}

// CreateGateway creates an ECS Gateway and associates it with any specified clusters.
func (c *Client) CreateGateway(ctx context.Context, cfg *ecscfg.GatewayConfig) (string, error) {
	if cfg.InfrastructureRoleARN == "" || strings.HasSuffix(cfg.InfrastructureRoleARN, "/"+defaultGatewayRoleName) || cfg.InfrastructureRoleARN == defaultGatewayRoleName {
		roleArn, err := c.EnsureGatewayInfrastructureRole(ctx, cfg.InfrastructureRoleARN)
		if err != nil {
			return "", fmt.Errorf("ensuring gateway infrastructure role: %w", err)
		}
		cfg.InfrastructureRoleARN = roleArn
	}

	input := &ecs.CreateGatewayInput{
		Name:                  aws.String(cfg.Name),
		InfrastructureRoleArn: aws.String(cfg.InfrastructureRoleARN),
		DeletionProtection:    cfg.DeletionProtection,
		Tags:                  toECSTags(cfg.Tags),
	}

	hostShared := types.HostSharedAlbConfiguration{}
	if cfg.Configuration != nil && cfg.Configuration.HostSharedAlb != nil {
		albCfg := cfg.Configuration.HostSharedAlb
		if albCfg.Scheme != "" {
			hostShared.Scheme = types.GatewayElbScheme(albCfg.Scheme)
		}
		if albCfg.MaxAlbCount > 0 {
			hostShared.MaxAlbCount = aws.Int32(albCfg.MaxAlbCount)
		}
		if albCfg.WebACLArn != "" {
			hostShared.WebACLArn = aws.String(albCfg.WebACLArn)
		}
		if albCfg.Network != nil {
			net := &types.GatewayElbNetworkConfiguration{
				Subnets: albCfg.Network.Subnets,
			}
			if albCfg.Network.InboundSecurityGroup != "" {
				net.InboundSecurityGroup = aws.String(albCfg.Network.InboundSecurityGroup)
			}
			if albCfg.Network.IPAddressType != "" {
				net.IpAddressType = types.GatewayElbIpAddressType(albCfg.Network.IPAddressType)
			}
			hostShared.NetworkConfiguration = net
		}
		if albCfg.AccessLogs != nil && albCfg.AccessLogs.S3BucketName != "" {
			hostShared.AccessLogs = &types.GatewayElbAccessLogConfiguration{
				Destination: &types.GatewayElbAccessLogDestinationMemberS3{
					Value: types.GatewayElbAccessLogS3Destination{
						Bucket: aws.String(albCfg.AccessLogs.S3BucketName),
						Prefix: optionalString(albCfg.AccessLogs.S3Prefix),
					},
				},
			}
		}
	}
	input.Configuration = &types.GatewayConfigurationMemberHostSharedAlb{
		Value: hostShared,
	}

	out, err := c.ecs.CreateGateway(ctx, input)
	if err != nil {
		return "", fmt.Errorf("creating gateway: %w", err)
	}
	if out.GatewayArn == nil {
		return "", fmt.Errorf("ECS returned empty gateway ARN in response")
	}
	gwArn := aws.ToString(out.GatewayArn)

	for _, cluster := range cfg.Clusters {
		if err := c.AssociateGatewayWithCluster(ctx, gwArn, cluster); err != nil {
			return gwArn, fmt.Errorf("gateway created (%s) but failed associating cluster %q: %w", gwArn, cluster, err)
		}
	}

	return gwArn, nil
}

// DescribeGateway retrieves full details of an ECS Gateway.
func (c *Client) DescribeGateway(ctx context.Context, nameOrArn string) (*types.Gateway, error) {
	out, err := c.ecs.DescribeGateway(ctx, &ecs.DescribeGatewayInput{
		Gateway: aws.String(nameOrArn),
	})
	if err != nil {
		return nil, fmt.Errorf("describing gateway: %w", err)
	}
	if out.Gateway == nil {
		return nil, fmt.Errorf("gateway %q not found", nameOrArn)
	}
	return out.Gateway, nil
}

// DeleteGateway deletes an ECS Gateway.
func (c *Client) DeleteGateway(ctx context.Context, nameOrArn string) error {
	_, err := c.ecs.DeleteGateway(ctx, &ecs.DeleteGatewayInput{
		Gateway: aws.String(nameOrArn),
	})
	if err != nil {
		return fmt.Errorf("deleting gateway: %w", err)
	}
	return nil
}

// ListGateways returns a summary of all ECS Gateways.
func (c *Client) ListGateways(ctx context.Context) ([]types.GatewaySummary, error) {
	var summaries []types.GatewaySummary
	var nextToken *string

	for {
		out, err := c.ecs.ListGateways(ctx, &ecs.ListGatewaysInput{
			NextToken: nextToken,
		})
		if err != nil {
			return nil, fmt.Errorf("listing gateways: %w", err)
		}
		summaries = append(summaries, out.Gateways...)
		if out.NextToken == nil {
			break
		}
		nextToken = out.NextToken
	}

	return summaries, nil
}

// AssociateGatewayWithCluster associates a gateway with an ECS cluster.
func (c *Client) AssociateGatewayWithCluster(ctx context.Context, gateway, cluster string) error {
	_, err := c.ecs.AssociateGatewayWithCluster(ctx, &ecs.AssociateGatewayWithClusterInput{
		Gateway: aws.String(gateway),
		Cluster: aws.String(cluster),
	})
	if err != nil {
		return fmt.Errorf("associating gateway %q with cluster %q: %w", gateway, cluster, err)
	}
	return nil
}

// DisassociateGatewayFromCluster disassociates a gateway from an ECS cluster.
func (c *Client) DisassociateGatewayFromCluster(ctx context.Context, gateway, cluster string) error {
	_, err := c.ecs.DisassociateGatewayFromCluster(ctx, &ecs.DisassociateGatewayFromClusterInput{
		Gateway: aws.String(gateway),
		Cluster: aws.String(cluster),
	})
	if err != nil {
		return fmt.Errorf("disassociating gateway %q from cluster %q: %w", gateway, cluster, err)
	}
	return nil
}

// ListGatewayClusters returns the list of clusters associated with a gateway.
func (c *Client) ListGatewayClusters(ctx context.Context, gateway string) ([]string, error) {
	var clusters []string
	var nextToken *string

	for {
		out, err := c.ecs.ListGatewayClusterAssociations(ctx, &ecs.ListGatewayClusterAssociationsInput{
			Gateway:   aws.String(gateway),
			NextToken: nextToken,
		})
		if err != nil {
			return nil, fmt.Errorf("listing gateway cluster associations: %w", err)
		}
		for _, assoc := range out.GatewayClusterAssociations {
			if assoc.ClusterArn != nil {
				clusters = append(clusters, aws.ToString(assoc.ClusterArn))
			}
		}
		if out.NextToken == nil {
			break
		}
		nextToken = out.NextToken
	}

	return clusters, nil
}

// DescribeGatewayResources retrieves the infrastructure resources managed by a gateway.
func (c *Client) DescribeGatewayResources(ctx context.Context, gateway string) (*types.GatewayResources, error) {
	out, err := c.ecs.DescribeGatewayResources(ctx, &ecs.DescribeGatewayResourcesInput{
		Gateway: aws.String(gateway),
	})
	if err != nil {
		return nil, fmt.Errorf("describing gateway resources: %w", err)
	}
	return out.GatewayResources, nil
}

// ListGatewayRoutes returns all routes for services attached to a gateway.
func (c *Client) ListGatewayRoutes(ctx context.Context, gateway string) ([]types.GatewayRoute, error) {
	var routes []types.GatewayRoute
	var nextToken *string

	for {
		out, err := c.ecs.ListGatewayRoutes(ctx, &ecs.ListGatewayRoutesInput{
			Gateway:   aws.String(gateway),
			NextToken: nextToken,
		})
		if err != nil {
			return nil, fmt.Errorf("listing gateway routes: %w", err)
		}
		for _, rSummary := range out.GatewayRoutes {
			if rSummary.GatewayRouteArn != nil {
				rDetail, err := c.ecs.DescribeGatewayRoute(ctx, &ecs.DescribeGatewayRouteInput{
					GatewayRouteArn: rSummary.GatewayRouteArn,
				})
				if err == nil && rDetail.GatewayRoute != nil {
					routes = append(routes, *rDetail.GatewayRoute)
				}
			}
		}
		if out.NextToken == nil {
			break
		}
		nextToken = out.NextToken
	}

	return routes, nil
}

// PrintGatewayDetail outputs a formatted description of the gateway.
func (c *Client) PrintGatewayDetail(ctx context.Context, nameOrArn string, showResources bool) error {
	gw, err := c.DescribeGateway(ctx, nameOrArn)
	if err != nil {
		return err
	}

	fmt.Printf("Name:                  %s\n", aws.ToString(gw.Name))
	fmt.Printf("ARN:                   %s\n", aws.ToString(gw.GatewayArn))
	fmt.Printf("Status:                %s\n", gw.Status)
	if gw.StatusReason != nil {
		fmt.Printf("Status Reason:         %s\n", aws.ToString(gw.StatusReason))
	}
	fmt.Printf("Access Type:           %s\n", gw.AccessType)
	if gw.DeletionProtection != nil {
		fmt.Printf("Deletion Protection:   %t\n", *gw.DeletionProtection)
	}
	fmt.Printf("Infrastructure Role:   %s\n", aws.ToString(gw.InfrastructureRoleArn))

	if albMember, ok := gw.Configuration.(*types.DescribeGatewayConfigurationMemberHostSharedAlb); ok {
		alb := albMember.Value
		fmt.Printf("\nConfiguration (HostSharedAlb):\n")
		fmt.Printf("  Scheme:              %s\n", alb.Scheme)
		if alb.CurrentAlbCount != nil {
			max := int32(10)
			if alb.MaxAlbCount != nil {
				max = *alb.MaxAlbCount
			}
			fmt.Printf("  Managed ALBs:        %d / %d\n", *alb.CurrentAlbCount, max)
		}
		if alb.WebACLArn != nil {
			fmt.Printf("  Web ACL ARN:         %s\n", aws.ToString(alb.WebACLArn))
		}
		if alb.NetworkConfiguration != nil {
			if len(alb.NetworkConfiguration.Subnets) > 0 {
				fmt.Printf("  Subnets:             %s\n", strings.Join(alb.NetworkConfiguration.Subnets, ", "))
			}
			if alb.NetworkConfiguration.InboundSecurityGroup != nil {
				fmt.Printf("  Inbound SG:          %s\n", aws.ToString(alb.NetworkConfiguration.InboundSecurityGroup))
			}
			if alb.NetworkConfiguration.IpAddressType != "" {
				fmt.Printf("  IP Address Type:     %s\n", alb.NetworkConfiguration.IpAddressType)
			}
		}
	}

	// Associated Clusters
	clusters, err := c.ListGatewayClusters(ctx, nameOrArn)
	if err == nil && len(clusters) > 0 {
		fmt.Printf("\nAssociated Clusters:\n")
		for _, cl := range clusters {
			fmt.Printf("  - %s\n", cl)
		}
	}

	// Active Failures
	if len(gw.Failures) > 0 {
		fmt.Printf("\nFailures:\n")
		for _, f := range gw.Failures {
			fmt.Printf("  - Resource: %s\n", aws.ToString(f.Arn))
			for _, opErr := range f.Errors {
				fmt.Printf("    * [%s] %s: %s\n", aws.ToString(opErr.Code), aws.ToString(opErr.Operation), aws.ToString(opErr.Message))
			}
		}
	}

	// Tags
	if len(gw.Tags) > 0 {
		fmt.Printf("\nTags:\n")
		for _, t := range gw.Tags {
			fmt.Printf("  %s = %s\n", aws.ToString(t.Key), aws.ToString(t.Value))
		}
	}

	// Underlying Resources / Routes if requested
	if showResources {
		res, err := c.DescribeGatewayResources(ctx, nameOrArn)
		if err == nil && res != nil {
			if albRes, ok := res.Resources.(*types.GatewayInfrastructureResourcesMemberHostSharedAlb); ok {
				fmt.Printf("\nManaged ALBs & Infrastructure:\n")
				for i, elb := range albRes.Value {
					fmt.Printf("  ALB #%d:\n", i+1)
					fmt.Printf("    Load Balancer ARN: %s\n", aws.ToString(elb.LoadBalancerArn))
					if elb.ListenerArn != nil {
						fmt.Printf("    Listener ARN:      %s\n", aws.ToString(elb.ListenerArn))
					}
					if elb.SecurityGroup != nil {
						fmt.Printf("    Security Group:    %s\n", aws.ToString(elb.SecurityGroup))
					}
				}
			}
		}

		routes, err := c.ListGatewayRoutes(ctx, nameOrArn)
		if err == nil && len(routes) > 0 {
			fmt.Printf("\nActive Routes (Services):\n")
			for _, r := range routes {
				fmt.Printf("  - Service: %s\n", aws.ToString(r.ServiceArn))
				fmt.Printf("    Port:    %s\n", aws.ToString(r.ServiceContainerPortName))
				fmt.Printf("    Status:  %s\n", r.Status)
				if r.ServiceUrl != nil {
					fmt.Printf("    URL:     %s\n", aws.ToString(r.ServiceUrl))
				}
			}
		}
	}

	return nil
}

// DescribeGatewayResource fetches an ECS Gateway from AWS and returns it as a state.Resource.
func (c *Client) DescribeGatewayResource(ctx context.Context, nameOrArn string) (*state.Resource, error) {
	gw, err := c.DescribeGateway(ctx, nameOrArn)
	if err != nil {
		return nil, err
	}

	cfg := &ecscfg.GatewayConfig{
		Name:                  aws.ToString(gw.Name),
		InfrastructureRoleARN: aws.ToString(gw.InfrastructureRoleArn),
		DeletionProtection:    gw.DeletionProtection,
	}

	if len(gw.Tags) > 0 {
		cfg.Tags = make(map[string]string, len(gw.Tags))
		for _, t := range gw.Tags {
			cfg.Tags[aws.ToString(t.Key)] = aws.ToString(t.Value)
		}
	}

	if albMember, ok := gw.Configuration.(*types.DescribeGatewayConfigurationMemberHostSharedAlb); ok {
		alb := albMember.Value
		cfg.Configuration = &ecscfg.GatewayConfigurationConfig{
			HostSharedAlb: &ecscfg.HostSharedAlbConfig{
				Scheme:    string(alb.Scheme),
				WebACLArn: aws.ToString(alb.WebACLArn),
			},
		}
		if alb.MaxAlbCount != nil {
			cfg.Configuration.HostSharedAlb.MaxAlbCount = *alb.MaxAlbCount
		}
		if alb.NetworkConfiguration != nil {
			cfg.Configuration.HostSharedAlb.Network = &ecscfg.GatewayNetworkConfig{
				Subnets:              alb.NetworkConfiguration.Subnets,
				InboundSecurityGroup: aws.ToString(alb.NetworkConfiguration.InboundSecurityGroup),
				IPAddressType:        string(alb.NetworkConfiguration.IpAddressType),
			}
		}
		if alb.AccessLogs != nil {
			if s3Dest, ok := alb.AccessLogs.Destination.(*types.GatewayElbAccessLogDestinationMemberS3); ok {
				cfg.Configuration.HostSharedAlb.AccessLogs = &ecscfg.GatewayAccessLogsConfig{
					S3BucketName: aws.ToString(s3Dest.Value.Bucket),
					S3Prefix:     aws.ToString(s3Dest.Value.Prefix),
				}
			}
		}
	}

	clusters, err := c.ListGatewayClusters(ctx, nameOrArn)
	if err == nil && len(clusters) > 0 {
		cfg.Clusters = clusters
	}

	cfgYAML, err := yaml.Marshal(cfg)
	if err != nil {
		return nil, fmt.Errorf("serializing imported gateway configuration: %w", err)
	}

	return &state.Resource{
		Type:          state.ResourceTypeGateway,
		Name:          aws.ToString(gw.Name),
		ARN:           aws.ToString(gw.GatewayArn),
		Region:        c.Region(),
		CreatedBy:     "imported",
		Configuration: string(cfgYAML),
	}, nil
}

// ReconcileGateway compares a desired gateway configuration with AWS, reports drift
// across security and network fields, and reconciles supported mutable settings
// (cluster associations and tags) when dryRun is false.
func (c *Client) ReconcileGateway(ctx context.Context, desired *ecscfg.GatewayConfig, dryRun bool) (bool, error) {
	gw, err := c.DescribeGateway(ctx, desired.Name)
	if err != nil {
		return false, err
	}

	var hasDrift bool
	var immutableDrifts []string

	if desired.DeletionProtection != nil && (gw.DeletionProtection == nil || *desired.DeletionProtection != *gw.DeletionProtection) {
		var liveVal any = nil
		if gw.DeletionProtection != nil {
			liveVal = *gw.DeletionProtection
		}
		fmt.Printf("~ Gateway %q deletionProtection differs (AWS: %v, Config: %v)\n", desired.Name, liveVal, *desired.DeletionProtection)
		immutableDrifts = append(immutableDrifts, "deletionProtection")
		hasDrift = true
	}

	if desired.Configuration != nil && desired.Configuration.HostSharedAlb != nil {
		wantAlb := desired.Configuration.HostSharedAlb
		var liveAlb types.DescribeGatewayAlbConfiguration
		hasLiveAlb := false
		if albMember, ok := gw.Configuration.(*types.DescribeGatewayConfigurationMemberHostSharedAlb); ok {
			liveAlb = albMember.Value
			hasLiveAlb = true
		}

		if wantAlb.Scheme != "" && (!hasLiveAlb || string(liveAlb.Scheme) != wantAlb.Scheme) {
			fmt.Printf("~ Gateway %q scheme differs (AWS: %q, Config: %q)\n", desired.Name, string(liveAlb.Scheme), wantAlb.Scheme)
			immutableDrifts = append(immutableDrifts, "configuration.hostSharedAlb.scheme")
			hasDrift = true
		}

		liveWebACL := ""
		if hasLiveAlb {
			liveWebACL = aws.ToString(liveAlb.WebACLArn)
		}
		if wantAlb.WebACLArn != liveWebACL {
			fmt.Printf("~ Gateway %q webACLArn differs (AWS: %q, Config: %q)\n", desired.Name, liveWebACL, wantAlb.WebACLArn)
			immutableDrifts = append(immutableDrifts, "configuration.hostSharedAlb.webACLArn")
			hasDrift = true
		}

		if wantAlb.MaxAlbCount > 0 && (!hasLiveAlb || aws.ToInt32(liveAlb.MaxAlbCount) != wantAlb.MaxAlbCount) {
			fmt.Printf("~ Gateway %q maxAlbCount differs (AWS: %d, Config: %d)\n", desired.Name, aws.ToInt32(liveAlb.MaxAlbCount), wantAlb.MaxAlbCount)
			immutableDrifts = append(immutableDrifts, "configuration.hostSharedAlb.maxAlbCount")
			hasDrift = true
		}

		if wantAlb.Network != nil {
			var liveSubnets []string
			var liveSG, liveIPType string
			if hasLiveAlb && liveAlb.NetworkConfiguration != nil {
				liveSubnets = liveAlb.NetworkConfiguration.Subnets
				liveSG = aws.ToString(liveAlb.NetworkConfiguration.InboundSecurityGroup)
				liveIPType = string(liveAlb.NetworkConfiguration.IpAddressType)
			}
			if len(wantAlb.Network.Subnets) > 0 && !stringSlicesEqual(liveSubnets, wantAlb.Network.Subnets) {
				fmt.Printf("~ Gateway %q network.subnets differ (AWS: %v, Config: %v)\n", desired.Name, liveSubnets, wantAlb.Network.Subnets)
				immutableDrifts = append(immutableDrifts, "configuration.hostSharedAlb.network.subnets")
				hasDrift = true
			}
			if wantAlb.Network.InboundSecurityGroup != "" && liveSG != wantAlb.Network.InboundSecurityGroup {
				fmt.Printf("~ Gateway %q network.inboundSecurityGroup differs (AWS: %q, Config: %q)\n", desired.Name, liveSG, wantAlb.Network.InboundSecurityGroup)
				immutableDrifts = append(immutableDrifts, "configuration.hostSharedAlb.network.inboundSecurityGroup")
				hasDrift = true
			}
			if wantAlb.Network.IPAddressType != "" && liveIPType != wantAlb.Network.IPAddressType {
				fmt.Printf("~ Gateway %q network.ipAddressType differs (AWS: %q, Config: %q)\n", desired.Name, liveIPType, wantAlb.Network.IPAddressType)
				immutableDrifts = append(immutableDrifts, "configuration.hostSharedAlb.network.ipAddressType")
				hasDrift = true
			}
		}

		if wantAlb.AccessLogs != nil {
			var liveBucket, livePrefix string
			if hasLiveAlb && liveAlb.AccessLogs != nil {
				if s3Dest, ok := liveAlb.AccessLogs.Destination.(*types.GatewayElbAccessLogDestinationMemberS3); ok {
					liveBucket = aws.ToString(s3Dest.Value.Bucket)
					livePrefix = aws.ToString(s3Dest.Value.Prefix)
				}
			}
			if wantAlb.AccessLogs.S3BucketName != liveBucket || wantAlb.AccessLogs.S3Prefix != livePrefix {
				fmt.Printf("~ Gateway %q accessLogs differ (AWS: s3://%s/%s, Config: s3://%s/%s)\n",
					desired.Name, liveBucket, livePrefix, wantAlb.AccessLogs.S3BucketName, wantAlb.AccessLogs.S3Prefix)
				immutableDrifts = append(immutableDrifts, "configuration.hostSharedAlb.accessLogs")
				hasDrift = true
			}
		}
	}

	var missingClusters []string
	clusters, err := c.ListGatewayClusters(ctx, desired.Name)
	if err != nil {
		return hasDrift, fmt.Errorf("listing gateway cluster associations: %w", err)
	}
	clusterSet := make(map[string]bool, len(clusters))
	for _, cl := range clusters {
		clusterSet[cl] = true
		if idx := strings.LastIndex(cl, "/"); idx >= 0 {
			clusterSet[cl[idx+1:]] = true
		}
	}
	for _, cl := range desired.Clusters {
		if !clusterSet[cl] {
			fmt.Printf("~ Gateway %q missing cluster association: %s\n", desired.Name, cl)
			missingClusters = append(missingClusters, cl)
			hasDrift = true
		}
	}

	tagsDrift := false
	if desired.Tags != nil && !tagsEqual(gw.Tags, desired.Tags) {
		fmt.Printf("~ Gateway %q tags differ\n", desired.Name)
		tagsDrift = true
		hasDrift = true
	}

	if dryRun || !hasDrift {
		return hasDrift, nil
	}

	gwTarget := aws.ToString(gw.GatewayArn)
	if gwTarget == "" {
		gwTarget = desired.Name
	}
	for _, cl := range missingClusters {
		if err := c.AssociateGatewayWithCluster(ctx, gwTarget, cl); err != nil {
			return hasDrift, err
		}
		fmt.Printf("✓ Associated gateway %q with cluster %q.\n", desired.Name, cl)
	}
	if tagsDrift {
		if err := c.reconcileTags(ctx, gwTarget, gw.Tags, desired.Tags); err != nil {
			return hasDrift, fmt.Errorf("reconciling gateway tags: %w", err)
		}
		fmt.Printf("✓ Reconciled tags on gateway %q.\n", desired.Name)
	}
	if len(immutableDrifts) > 0 {
		return hasDrift, fmt.Errorf("gateway %q has drifted immutable configuration field(s) that cannot be updated in place: %s", desired.Name, strings.Join(immutableDrifts, ", "))
	}

	return hasDrift, nil
}

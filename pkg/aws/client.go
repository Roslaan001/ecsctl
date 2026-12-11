package aws

import (
	"context"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/applicationautoscaling"
	applicationautoscalingTypes "github.com/aws/aws-sdk-go-v2/service/applicationautoscaling/types"
	"github.com/aws/aws-sdk-go-v2/service/autoscaling"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	"github.com/aws/aws-sdk-go-v2/service/ecs/types"
	"github.com/aws/aws-sdk-go-v2/service/iam"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/sts"
	"github.com/aws/smithy-go/logging"
	ecscfg "github.com/roslaan001/ecsctl/pkg/config"
	"github.com/roslaan001/ecsctl/pkg/state"
	"gopkg.in/yaml.v3"
)

// ecsIface is the subset of the ECS SDK client used by Client.
// Defining it as an interface allows tests to inject a mock.
type ecsIface interface {
	CreateCluster(ctx context.Context, params *ecs.CreateClusterInput, optFns ...func(*ecs.Options)) (*ecs.CreateClusterOutput, error)
	CreateCapacityProvider(ctx context.Context, params *ecs.CreateCapacityProviderInput, optFns ...func(*ecs.Options)) (*ecs.CreateCapacityProviderOutput, error)
	DeleteCapacityProvider(ctx context.Context, params *ecs.DeleteCapacityProviderInput, optFns ...func(*ecs.Options)) (*ecs.DeleteCapacityProviderOutput, error)
	DescribeCapacityProviders(ctx context.Context, params *ecs.DescribeCapacityProvidersInput, optFns ...func(*ecs.Options)) (*ecs.DescribeCapacityProvidersOutput, error)
	UpdateCluster(ctx context.Context, params *ecs.UpdateClusterInput, optFns ...func(*ecs.Options)) (*ecs.UpdateClusterOutput, error)
	PutClusterCapacityProviders(ctx context.Context, params *ecs.PutClusterCapacityProvidersInput, optFns ...func(*ecs.Options)) (*ecs.PutClusterCapacityProvidersOutput, error)
	DeleteCluster(ctx context.Context, params *ecs.DeleteClusterInput, optFns ...func(*ecs.Options)) (*ecs.DeleteClusterOutput, error)
	DescribeClusters(ctx context.Context, params *ecs.DescribeClustersInput, optFns ...func(*ecs.Options)) (*ecs.DescribeClustersOutput, error)
	ListClusters(ctx context.Context, params *ecs.ListClustersInput, optFns ...func(*ecs.Options)) (*ecs.ListClustersOutput, error)
	CreateService(ctx context.Context, params *ecs.CreateServiceInput, optFns ...func(*ecs.Options)) (*ecs.CreateServiceOutput, error)
	CreateExpressGatewayService(ctx context.Context, params *ecs.CreateExpressGatewayServiceInput, optFns ...func(*ecs.Options)) (*ecs.CreateExpressGatewayServiceOutput, error)
	UpdateExpressGatewayService(ctx context.Context, params *ecs.UpdateExpressGatewayServiceInput, optFns ...func(*ecs.Options)) (*ecs.UpdateExpressGatewayServiceOutput, error)
	DescribeExpressGatewayService(ctx context.Context, params *ecs.DescribeExpressGatewayServiceInput, optFns ...func(*ecs.Options)) (*ecs.DescribeExpressGatewayServiceOutput, error)
	DeleteExpressGatewayService(ctx context.Context, params *ecs.DeleteExpressGatewayServiceInput, optFns ...func(*ecs.Options)) (*ecs.DeleteExpressGatewayServiceOutput, error)
	DeleteService(ctx context.Context, params *ecs.DeleteServiceInput, optFns ...func(*ecs.Options)) (*ecs.DeleteServiceOutput, error)
	DescribeServices(ctx context.Context, params *ecs.DescribeServicesInput, optFns ...func(*ecs.Options)) (*ecs.DescribeServicesOutput, error)
	ListServices(ctx context.Context, params *ecs.ListServicesInput, optFns ...func(*ecs.Options)) (*ecs.ListServicesOutput, error)
	UpdateService(ctx context.Context, params *ecs.UpdateServiceInput, optFns ...func(*ecs.Options)) (*ecs.UpdateServiceOutput, error)
	DescribeTaskDefinition(ctx context.Context, params *ecs.DescribeTaskDefinitionInput, optFns ...func(*ecs.Options)) (*ecs.DescribeTaskDefinitionOutput, error)
	ListTaskDefinitions(ctx context.Context, params *ecs.ListTaskDefinitionsInput, optFns ...func(*ecs.Options)) (*ecs.ListTaskDefinitionsOutput, error)
	RegisterTaskDefinition(ctx context.Context, params *ecs.RegisterTaskDefinitionInput, optFns ...func(*ecs.Options)) (*ecs.RegisterTaskDefinitionOutput, error)
	DescribeTasks(ctx context.Context, params *ecs.DescribeTasksInput, optFns ...func(*ecs.Options)) (*ecs.DescribeTasksOutput, error)
	ListTasks(ctx context.Context, params *ecs.ListTasksInput, optFns ...func(*ecs.Options)) (*ecs.ListTasksOutput, error)
	ExecuteCommand(ctx context.Context, params *ecs.ExecuteCommandInput, optFns ...func(*ecs.Options)) (*ecs.ExecuteCommandOutput, error)
	RunTask(ctx context.Context, params *ecs.RunTaskInput, optFns ...func(*ecs.Options)) (*ecs.RunTaskOutput, error)
	StopTask(ctx context.Context, params *ecs.StopTaskInput, optFns ...func(*ecs.Options)) (*ecs.StopTaskOutput, error)
	TagResource(ctx context.Context, params *ecs.TagResourceInput, optFns ...func(*ecs.Options)) (*ecs.TagResourceOutput, error)
	UntagResource(ctx context.Context, params *ecs.UntagResourceInput, optFns ...func(*ecs.Options)) (*ecs.UntagResourceOutput, error)
	CreateGateway(ctx context.Context, params *ecs.CreateGatewayInput, optFns ...func(*ecs.Options)) (*ecs.CreateGatewayOutput, error)
	DescribeGateway(ctx context.Context, params *ecs.DescribeGatewayInput, optFns ...func(*ecs.Options)) (*ecs.DescribeGatewayOutput, error)
	DeleteGateway(ctx context.Context, params *ecs.DeleteGatewayInput, optFns ...func(*ecs.Options)) (*ecs.DeleteGatewayOutput, error)
	ListGateways(ctx context.Context, params *ecs.ListGatewaysInput, optFns ...func(*ecs.Options)) (*ecs.ListGatewaysOutput, error)
	AssociateGatewayWithCluster(ctx context.Context, params *ecs.AssociateGatewayWithClusterInput, optFns ...func(*ecs.Options)) (*ecs.AssociateGatewayWithClusterOutput, error)
	DisassociateGatewayFromCluster(ctx context.Context, params *ecs.DisassociateGatewayFromClusterInput, optFns ...func(*ecs.Options)) (*ecs.DisassociateGatewayFromClusterOutput, error)
	ListGatewayClusterAssociations(ctx context.Context, params *ecs.ListGatewayClusterAssociationsInput, optFns ...func(*ecs.Options)) (*ecs.ListGatewayClusterAssociationsOutput, error)
	DescribeGatewayResources(ctx context.Context, params *ecs.DescribeGatewayResourcesInput, optFns ...func(*ecs.Options)) (*ecs.DescribeGatewayResourcesOutput, error)
	ListGatewayRoutes(ctx context.Context, params *ecs.ListGatewayRoutesInput, optFns ...func(*ecs.Options)) (*ecs.ListGatewayRoutesOutput, error)
	DescribeGatewayRoute(ctx context.Context, params *ecs.DescribeGatewayRouteInput, optFns ...func(*ecs.Options)) (*ecs.DescribeGatewayRouteOutput, error)
}

type applicationAutoScalingIface interface {
	RegisterScalableTarget(ctx context.Context, params *applicationautoscaling.RegisterScalableTargetInput, optFns ...func(*applicationautoscaling.Options)) (*applicationautoscaling.RegisterScalableTargetOutput, error)
	PutScalingPolicy(ctx context.Context, params *applicationautoscaling.PutScalingPolicyInput, optFns ...func(*applicationautoscaling.Options)) (*applicationautoscaling.PutScalingPolicyOutput, error)
	DescribeScalableTargets(ctx context.Context, params *applicationautoscaling.DescribeScalableTargetsInput, optFns ...func(*applicationautoscaling.Options)) (*applicationautoscaling.DescribeScalableTargetsOutput, error)
	DescribeScalingPolicies(ctx context.Context, params *applicationautoscaling.DescribeScalingPoliciesInput, optFns ...func(*applicationautoscaling.Options)) (*applicationautoscaling.DescribeScalingPoliciesOutput, error)
}

type ssmIface interface {
	GetParameter(ctx context.Context, params *ssm.GetParameterInput, optFns ...func(*ssm.Options)) (*ssm.GetParameterOutput, error)
	StartSession(ctx context.Context, params *ssm.StartSessionInput, optFns ...func(*ssm.Options)) (*ssm.StartSessionOutput, error)
}

type iamIface interface {
	GetRole(ctx context.Context, params *iam.GetRoleInput, optFns ...func(*iam.Options)) (*iam.GetRoleOutput, error)
	CreateRole(ctx context.Context, params *iam.CreateRoleInput, optFns ...func(*iam.Options)) (*iam.CreateRoleOutput, error)
	DeleteRole(ctx context.Context, params *iam.DeleteRoleInput, optFns ...func(*iam.Options)) (*iam.DeleteRoleOutput, error)
	AttachRolePolicy(ctx context.Context, params *iam.AttachRolePolicyInput, optFns ...func(*iam.Options)) (*iam.AttachRolePolicyOutput, error)
	DetachRolePolicy(ctx context.Context, params *iam.DetachRolePolicyInput, optFns ...func(*iam.Options)) (*iam.DetachRolePolicyOutput, error)
	CreateInstanceProfile(ctx context.Context, params *iam.CreateInstanceProfileInput, optFns ...func(*iam.Options)) (*iam.CreateInstanceProfileOutput, error)
	DeleteInstanceProfile(ctx context.Context, params *iam.DeleteInstanceProfileInput, optFns ...func(*iam.Options)) (*iam.DeleteInstanceProfileOutput, error)
	GetInstanceProfile(ctx context.Context, params *iam.GetInstanceProfileInput, optFns ...func(*iam.Options)) (*iam.GetInstanceProfileOutput, error)
	AddRoleToInstanceProfile(ctx context.Context, params *iam.AddRoleToInstanceProfileInput, optFns ...func(*iam.Options)) (*iam.AddRoleToInstanceProfileOutput, error)
	RemoveRoleFromInstanceProfile(ctx context.Context, params *iam.RemoveRoleFromInstanceProfileInput, optFns ...func(*iam.Options)) (*iam.RemoveRoleFromInstanceProfileOutput, error)
}

type stsIface interface {
	GetCallerIdentity(ctx context.Context, params *sts.GetCallerIdentityInput, optFns ...func(*sts.Options)) (*sts.GetCallerIdentityOutput, error)
}

// Client wraps the AWS ECS and CloudWatch Logs SDK clients.
type Client struct {
	ecs         ecsIface
	logs        *cloudwatchlogs.Client
	autoscaling applicationAutoScalingIface
	ec2         *ec2.Client
	awsScaling  *autoscaling.Client
	iam         iamIface
	ssm         ssmIface
	sts         stsIface
	region      string
}

// LogsOptions holds options for fetching logs.
type LogsOptions struct {
	Cluster       string
	Service       string
	ContainerName string
	Tail          bool
	TailLines     bool
}

// ExecOptions holds options for exec into a task.
type ExecOptions struct {
	Cluster   string
	Service   string
	TaskID    string
	Container string
	Command   string
}

type RunTaskOptions struct {
	Cluster        string
	TaskDefinition string
	Count          int32
	LaunchType     string
	Subnets        []string
	SecurityGroups []string
	AssignPublicIP string
}

func (c *Client) RegisterTaskDefinition(ctx context.Context, input *ecs.RegisterTaskDefinitionInput) (string, error) {
	out, err := c.ecs.RegisterTaskDefinition(ctx, input)
	if err != nil {
		return "", err
	}
	return aws.ToString(out.TaskDefinition.TaskDefinitionArn), nil
}

func (c *Client) RunTask(ctx context.Context, opts RunTaskOptions) ([]string, error) {
	input := &ecs.RunTaskInput{Cluster: aws.String(opts.Cluster), TaskDefinition: aws.String(opts.TaskDefinition), Count: aws.Int32(opts.Count), LaunchType: types.LaunchType(opts.LaunchType)}
	if len(opts.Subnets) > 0 || len(opts.SecurityGroups) > 0 {
		input.NetworkConfiguration = &types.NetworkConfiguration{AwsvpcConfiguration: &types.AwsVpcConfiguration{Subnets: opts.Subnets, SecurityGroups: opts.SecurityGroups, AssignPublicIp: types.AssignPublicIp(opts.AssignPublicIP)}}
	}
	out, err := c.ecs.RunTask(ctx, input)
	if err != nil {
		return nil, err
	}
	if len(out.Failures) > 0 {
		return nil, fmt.Errorf("running task failed: %s: %s", aws.ToString(out.Failures[0].Arn), aws.ToString(out.Failures[0].Reason))
	}
	arns := make([]string, 0, len(out.Tasks))
	for _, task := range out.Tasks {
		arns = append(arns, aws.ToString(task.TaskArn))
	}
	return arns, nil
}

func (c *Client) StopTask(ctx context.Context, cluster, taskARN, reason string) error {
	_, err := c.ecs.StopTask(ctx, &ecs.StopTaskInput{Cluster: aws.String(cluster), Task: aws.String(taskARN), Reason: aws.String(reason)})
	return err
}

var globalDebug atomic.Bool

// SetDebug enables or disables global AWS client verbose wire logging.
func SetDebug(enabled bool) {
	globalDebug.Store(enabled)
}

// ClientOption configures a Client during creation.
type ClientOption func(*clientOptions)

type clientOptions struct {
	debug *bool
}

// WithDebug explicitly enables or disables verbose AWS SDK wire logging for a client instance.
func WithDebug(enabled bool) ClientOption {
	return func(o *clientOptions) {
		o.debug = &enabled
	}
}

var (
	// Matches sensitive JSON string values in AWS SDK debug logs (e.g. SSM TokenValue, StreamUrl, credentials).
	debugRedactJSONRe = regexp.MustCompile(`(?i)("(?:tokenValue|streamUrl|secretAccessKey|sessionToken|accessKeyId|password|secret|token)"\s*:\s*)"(?:\\.|[^"\\])*"`)
	// Matches sensitive HTTP headers in AWS SDK debug logs.
	debugRedactHeaderRe = regexp.MustCompile(`(?im)^((?:authorization|x-amz-security-token)\s*:\s*).*$`)
	// Matches ANSI / VT100 escape sequences (CSI, OSC, and single-char escapes) and raw C0 control chars (except \t).
	ansiEscapeRe = regexp.MustCompile(`\x1b(?:\[[0-?]*[ -/]*[@-~]|\][^\x07\x1b]*(?:\x07|\x1b\\)|[@-Z\\-_])|[\x00-\x08\x0b-\x1a\x1c-\x1f\x7f]`)
)

// redactDebugLog scrubs sensitive tokens and credentials from AWS SDK wire logs.
func redactDebugLog(msg string) string {
	msg = debugRedactJSONRe.ReplaceAllString(msg, `${1}"[REDACTED]"`)
	msg = debugRedactHeaderRe.ReplaceAllString(msg, `${1}[REDACTED]`)
	return msg
}

// sanitizeLogMessage strips ANSI/VT escape sequences and unsafe control characters
// from untrusted container log lines before printing to a terminal.
func sanitizeLogMessage(msg string) string {
	return ansiEscapeRe.ReplaceAllString(msg, "")
}

type redactingLogger struct{}

func (redactingLogger) Logf(classification logging.Classification, format string, v ...interface{}) {
	rendered := fmt.Sprintf(format, v...)
	fmt.Fprintf(os.Stderr, "%s %s\n", classification, redactDebugLog(rendered))
}

// NewECSClient creates a new AWS client using the given region and profile.
// If region or profile are empty, the SDK falls back to env vars / shared config.
func NewECSClient(ctx context.Context, region, profile string, optFns ...ClientOption) (*Client, error) {
	var clientOpts clientOptions
	for _, fn := range optFns {
		fn(&clientOpts)
	}

	var opts []func(*config.LoadOptions) error

	if region != "" {
		opts = append(opts, config.WithRegion(region))
	}
	if profile != "" {
		opts = append(opts, config.WithSharedConfigProfile(profile))
	}

	isDebug := globalDebug.Load() || os.Getenv("ECSCTL_DEBUG") == "1" || strings.EqualFold(os.Getenv("ECSCTL_DEBUG"), "true")
	if clientOpts.debug != nil {
		isDebug = *clientOpts.debug
	}
	if isDebug {
		fmt.Fprintln(os.Stderr, "Warning: debug wire logging is enabled; sensitive tokens are redacted where recognized, but review output before sharing.")
		opts = append(opts,
			config.WithClientLogMode(aws.LogRequestWithBody|aws.LogResponseWithBody|aws.LogRetries),
			config.WithLogger(redactingLogger{}),
		)
	}

	cfg, err := config.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("loading AWS config: %w", err)
	}

	return &Client{
		ecs:         ecs.NewFromConfig(cfg),
		logs:        cloudwatchlogs.NewFromConfig(cfg),
		autoscaling: applicationautoscaling.NewFromConfig(cfg),
		ec2:         ec2.NewFromConfig(cfg),
		awsScaling:  autoscaling.NewFromConfig(cfg),
		iam:         iam.NewFromConfig(cfg),
		ssm:         ssm.NewFromConfig(cfg),
		sts:         sts.NewFromConfig(cfg),
		region:      cfg.Region,
	}, nil
}

// Region returns the resolved AWS region used by this client.
func (c *Client) Region() string { return c.region }

// ClusterARN returns the ARN for a named ECS cluster, regardless of status.
func (c *Client) ClusterARN(ctx context.Context, clusterName string) (string, error) {
	out, err := c.ecs.DescribeClusters(ctx, &ecs.DescribeClustersInput{Clusters: []string{clusterName}})
	if err != nil {
		return "", fmt.Errorf("describing cluster identity: %w", err)
	}
	if len(out.Clusters) == 0 || aws.ToString(out.Clusters[0].ClusterArn) == "" {
		return "", fmt.Errorf("cluster %q not found", clusterName)
	}
	return aws.ToString(out.Clusters[0].ClusterArn), nil
}

// ServiceARN returns the ARN for a named ECS service without querying optional
// side resources such as Application Auto Scaling.
func (c *Client) ServiceARN(ctx context.Context, clusterName, serviceName string) (string, error) {
	out, err := c.ecs.DescribeServices(ctx, &ecs.DescribeServicesInput{
		Cluster:  aws.String(clusterName),
		Services: []string{serviceName},
	})
	if err != nil {
		return "", fmt.Errorf("describing service identity: %w", err)
	}
	if len(out.Services) == 0 || aws.ToString(out.Services[0].ServiceArn) == "" {
		return "", fmt.Errorf("service %q not found in cluster %q", serviceName, clusterName)
	}
	return aws.ToString(out.Services[0].ServiceArn), nil
}

// CreateCluster creates an ECS cluster from config.
// Returns an error if a cluster with the same name already exists and is ACTIVE.
func (c *Client) CreateCluster(ctx context.Context, cfg *ecscfg.ClusterConfig) error {
	// Existence check — use AWS as source of truth
	existing, err := c.ecs.DescribeClusters(ctx, &ecs.DescribeClustersInput{
		Clusters: []string{cfg.Name},
	})
	if err != nil {
		return fmt.Errorf("checking for existing cluster: %w", err)
	}
	for _, cl := range existing.Clusters {
		if aws.ToString(cl.ClusterName) == cfg.Name && cl.Status != nil && *cl.Status == "ACTIVE" {
			return fmt.Errorf("cluster %q already exists (status: ACTIVE) — use 'ecsctl delete cluster %s' to remove it first", cfg.Name, cfg.Name)
		}
	}

	input := &ecs.CreateClusterInput{
		ClusterName: aws.String(cfg.Name),
		Tags:        toECSTags(cfg.Tags),
	}

	// A new cluster should be ready for the default Fargate workflow without
	// requiring users to know ECS capacity-provider setup. Preserve explicit YAML
	// values, and only choose FARGATE as the default strategy when it is attached.
	capacityProviders := cfg.CapacityProviders
	if len(capacityProviders) == 0 {
		capacityProviders = []string{"FARGATE"}
	}
	input.CapacityProviders = capacityProviders
	strategy := cfg.DefaultCapacityProviderStrategy
	if len(strategy) == 0 {
		for _, provider := range capacityProviders {
			if provider == "FARGATE" {
				strategy = []ecscfg.CapacityProviderStrategyConfig{{CapacityProvider: "FARGATE", Weight: 1}}
				break
			}
		}
	}
	input.DefaultCapacityProviderStrategy = toCapacityProviderStrategy(strategy)
	if cfg.ServiceConnectDefaultsNamespace != "" {
		input.ServiceConnectDefaults = &types.ClusterServiceConnectDefaultsRequest{Namespace: aws.String(cfg.ServiceConnectDefaultsNamespace)}
	}

	_, err = c.ecs.CreateCluster(ctx, input)
	return err
}

// ReconcileCluster applies only cluster fields explicitly configured in YAML.
func (c *Client) ReconcileCluster(ctx context.Context, cfg *ecscfg.ClusterConfig, dryRun bool) (bool, error) {
	out, err := c.ecs.DescribeClusters(ctx, &ecs.DescribeClustersInput{
		Clusters: []string{cfg.Name},
		Include:  []types.ClusterField{types.ClusterFieldSettings, types.ClusterFieldTags},
	})
	if err != nil {
		return false, fmt.Errorf("describing cluster: %w", err)
	}
	var current *types.Cluster
	for i := range out.Clusters {
		if aws.ToString(out.Clusters[i].ClusterName) == cfg.Name && aws.ToString(out.Clusters[i].Status) == "ACTIVE" {
			current = &out.Clusters[i]
			break
		}
	}
	if current == nil {
		return false, fmt.Errorf("cluster %q not found or not ACTIVE", cfg.Name)
	}

	capacityProvidersConfigured := cfg.CapacityProviders != nil
	strategyConfigured := cfg.DefaultCapacityProviderStrategy != nil
	wantProviders := current.CapacityProviders
	if capacityProvidersConfigured {
		wantProviders = cfg.CapacityProviders
	}
	wantStrategy := current.DefaultCapacityProviderStrategy
	if strategyConfigured {
		wantStrategy = toCapacityProviderStrategy(cfg.DefaultCapacityProviderStrategy)
	}
	if strategyConfigured && !capacityProvidersConfigured {
		wantProviders = mergeCapacityProviders(wantProviders, cfg.DefaultCapacityProviderStrategy)
	}
	for _, item := range wantStrategy {
		provider := aws.ToString(item.CapacityProvider)
		if !containsString(wantProviders, provider) {
			return false, fmt.Errorf("default capacity provider %q is not included in desired capacityProviders", provider)
		}
	}
	capacityProviderDrift := (capacityProvidersConfigured || strategyConfigured) &&
		(!stringSlicesEqual(current.CapacityProviders, wantProviders) || !capacityProviderStrategiesEqual(current.DefaultCapacityProviderStrategy, wantStrategy))
	serviceConnectDrift := cfg.ServiceConnectDefaultsNamespace != "" &&
		(current.ServiceConnectDefaults == nil || aws.ToString(current.ServiceConnectDefaults.Namespace) != cfg.ServiceConnectDefaultsNamespace)
	tagsDrift := cfg.Tags != nil && !tagsEqual(current.Tags, cfg.Tags)
	changed := capacityProviderDrift || serviceConnectDrift || tagsDrift
	if !changed || dryRun {
		if dryRun && changed {
			fields := make([]string, 0, 3)
			if capacityProviderDrift {
				fields = append(fields, "capacityProviders/defaultCapacityProviderStrategy")
			}
			if serviceConnectDrift {
				fields = append(fields, "serviceConnectDefaultsNamespace")
			}
			if tagsDrift {
				fields = append(fields, "tags")
			}
			fmt.Printf("[dry-run] Cluster %q would update: %s.\n", cfg.Name, strings.Join(fields, ", "))
		}
		return changed, nil
	}

	if capacityProviderDrift {
		_, err := c.ecs.PutClusterCapacityProviders(ctx, &ecs.PutClusterCapacityProvidersInput{
			Cluster: aws.String(cfg.Name), CapacityProviders: wantProviders, DefaultCapacityProviderStrategy: wantStrategy,
		})
		if err != nil {
			return false, fmt.Errorf("updating cluster capacity providers: %w", err)
		}
	}
	if serviceConnectDrift {
		_, err := c.ecs.UpdateCluster(ctx, &ecs.UpdateClusterInput{
			Cluster:                aws.String(cfg.Name),
			ServiceConnectDefaults: &types.ClusterServiceConnectDefaultsRequest{Namespace: aws.String(cfg.ServiceConnectDefaultsNamespace)},
		})
		if err != nil {
			return false, fmt.Errorf("updating cluster Service Connect defaults: %w", err)
		}
	}
	if tagsDrift {
		if err := c.reconcileTags(ctx, aws.ToString(current.ClusterArn), current.Tags, cfg.Tags); err != nil {
			return false, fmt.Errorf("reconciling cluster tags: %w", err)
		}
	}
	fmt.Printf("✓ Cluster %q updated.\n", cfg.Name)
	return true, nil
}

func capacityProvidersFromStrategy(strategy []ecscfg.CapacityProviderStrategyConfig) []string {
	providers := make([]string, 0, len(strategy))
	seen := make(map[string]struct{}, len(strategy))
	for _, item := range strategy {
		if _, ok := seen[item.CapacityProvider]; ok || item.CapacityProvider == "" {
			continue
		}
		seen[item.CapacityProvider] = struct{}{}
		providers = append(providers, item.CapacityProvider)
	}
	return providers
}

func mergeCapacityProviders(existing []string, strategy []ecscfg.CapacityProviderStrategyConfig) []string {
	providers := append([]string(nil), existing...)
	for _, provider := range capacityProvidersFromStrategy(strategy) {
		if !containsString(providers, provider) {
			providers = append(providers, provider)
		}
	}
	return providers
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func stringSlicesEqual(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	leftCopy, rightCopy := append([]string(nil), left...), append([]string(nil), right...)
	sort.Strings(leftCopy)
	sort.Strings(rightCopy)
	return reflect.DeepEqual(leftCopy, rightCopy)
}

func capacityProviderStrategiesEqual(left, right []types.CapacityProviderStrategyItem) bool {
	if len(left) != len(right) {
		return false
	}
	key := func(item types.CapacityProviderStrategyItem) string {
		return fmt.Sprintf("%s:%d:%d", aws.ToString(item.CapacityProvider), item.Weight, item.Base)
	}
	leftKeys, rightKeys := make([]string, 0, len(left)), make([]string, 0, len(right))
	for _, item := range left {
		leftKeys = append(leftKeys, key(item))
	}
	for _, item := range right {
		rightKeys = append(rightKeys, key(item))
	}
	sort.Strings(leftKeys)
	sort.Strings(rightKeys)
	return reflect.DeepEqual(leftKeys, rightKeys)
}

// DeleteCluster deletes an ECS cluster by name.
// Returns an error if the cluster has active services unless force is true,
// in which case all services are drained and deleted first.
func (c *Client) DeleteCluster(ctx context.Context, clusterName string, force bool) error {
	// Paginate ListServices so clusters with >10 services are handled completely.
	var serviceARNs []string
	var nextToken *string
	for {
		listOut, err := c.ecs.ListServices(ctx, &ecs.ListServicesInput{
			Cluster:   aws.String(clusterName),
			NextToken: nextToken,
		})
		if err != nil {
			return fmt.Errorf("listing services in cluster: %w", err)
		}
		serviceARNs = append(serviceARNs, listOut.ServiceArns...)
		if listOut.NextToken == nil {
			break
		}
		nextToken = listOut.NextToken
	}

	if len(serviceARNs) > 0 {
		// DescribeServices accepts at most 10 services per request.
		describeAll := func() ([]types.Service, error) {
			var all []types.Service
			for start := 0; start < len(serviceARNs); start += 10 {
				end := start + 10
				if end > len(serviceARNs) {
					end = len(serviceARNs)
				}
				descOut, err := c.ecs.DescribeServices(ctx, &ecs.DescribeServicesInput{
					Cluster:  aws.String(clusterName),
					Services: serviceARNs[start:end],
				})
				if err != nil {
					return nil, err
				}
				if descOut != nil {
					all = append(all, descOut.Services...)
				}
			}
			return all, nil
		}

		if !force {
			services, descErr := describeAll()
			fmt.Printf("✗ Cluster %q has %d active service(s):\n", clusterName, len(serviceARNs))
			if descErr != nil || len(services) == 0 {
				for _, arn := range serviceARNs {
					fmt.Printf("  - %s\n", arn)
				}
			} else {
				for _, svc := range services {
					fmt.Printf("  - %s (%d running tasks)\n", aws.ToString(svc.ServiceName), svc.RunningCount)
				}
			}
			return fmt.Errorf("refusing to delete cluster with active services — delete them first or use --force to delete all services automatically")
		}

		// --force: drain and delete all services first
		fmt.Printf("Draining and deleting %d service(s) in cluster %q...\n", len(serviceARNs), clusterName)
		services, err := describeAll()
		if err != nil {
			return fmt.Errorf("describing services: %w", err)
		}
		for _, svc := range services {
			svcName := aws.ToString(svc.ServiceName)
			fmt.Printf("  Deleting service %q...\n", svcName)
			if err := c.DeleteService(ctx, clusterName, svcName); err != nil {
				return fmt.Errorf("deleting service %q: %w", svcName, err)
			}
		}
	}
	if err := c.deleteEC2ClusterResources(ctx, clusterName, false); err != nil {
		return err
	}

	_, err := c.ecs.DeleteCluster(ctx, &ecs.DeleteClusterInput{
		Cluster: aws.String(clusterName),
	})
	return err
}

// CreateService creates an ECS service from config.
// Returns an error if a service with the same name already exists in the cluster.
func (c *Client) CreateService(ctx context.Context, cfg *ecscfg.ServiceConfig) error {
	// Existence check
	existing, err := c.ecs.DescribeServices(ctx, &ecs.DescribeServicesInput{
		Cluster:  aws.String(cfg.Cluster),
		Services: []string{cfg.Name},
	})
	if err != nil {
		return fmt.Errorf("checking for existing service: %w", err)
	}
	for _, svc := range existing.Services {
		if aws.ToString(svc.ServiceName) == cfg.Name && aws.ToString(svc.Status) == "ACTIVE" {
			return fmt.Errorf("service %q already exists in cluster %q — use 'ecsctl delete service %s --cluster %s' to remove it first", cfg.Name, cfg.Cluster, cfg.Name, cfg.Cluster)
		}
	}

	schedulingStrategy := cfg.SchedulingStrategy
	if schedulingStrategy == "" {
		schedulingStrategy = "REPLICA"
	}
	launchType := cfg.LaunchType
	input := &ecs.CreateServiceInput{
		Cluster:                 aws.String(cfg.Cluster),
		ServiceName:             aws.String(cfg.Name),
		TaskDefinition:          aws.String(cfg.TaskDefinition),
		LaunchType:              types.LaunchType(launchType),
		SchedulingStrategy:      types.SchedulingStrategy(schedulingStrategy),
		DeploymentController:    toDeploymentController(cfg.DeploymentController),
		DeploymentConfiguration: toDeploymentConfiguration(cfg.DeploymentConfiguration),
		LoadBalancers:           toLoadBalancers(cfg.LoadBalancers),
		ServiceRegistries:       toServiceRegistries(cfg.ServiceRegistries),
		PlacementConstraints:    toPlacementConstraints(cfg.PlacementConstraints),
		PlacementStrategy:       toPlacementStrategies(cfg.PlacementStrategy),
		Tags:                    toECSTags(cfg.Tags),
		PropagateTags:           types.PropagateTags(cfg.PropagateTags),
	}
	if cfg.DesiredCountConfigured || cfg.DesiredCount > 0 {
		input.DesiredCount = aws.Int32(cfg.DesiredCount)
	} else if schedulingStrategy == "REPLICA" {
		input.DesiredCount = aws.Int32(1)
	}
	if cfg.EnableECSManagedTags != nil {
		input.EnableECSManagedTags = *cfg.EnableECSManagedTags
	}
	if len(cfg.CapacityProviderStrategy) > 0 {
		input.CapacityProviderStrategy = toCapacityProviderStrategy(cfg.CapacityProviderStrategy)
		input.LaunchType = ""
	}
	if cfg.EnableExecuteCommand != nil {
		input.EnableExecuteCommand = *cfg.EnableExecuteCommand
	}
	if cfg.HealthCheckGracePeriodSeconds > 0 {
		input.HealthCheckGracePeriodSeconds = aws.Int32(cfg.HealthCheckGracePeriodSeconds)
	}
	if cfg.PlatformVersion != "" {
		input.PlatformVersion = aws.String(cfg.PlatformVersion)
	}
	if cfg.ServiceConnect != nil {
		input.ServiceConnectConfiguration = toServiceConnect(cfg.ServiceConnect)
	}
	if cfg.GatewayConnector != nil {
		input.GatewayConnectors = toGatewayConnectors(cfg.GatewayConnector)
	}

	if cfg.NetworkConfig != nil {
		input.NetworkConfiguration = &types.NetworkConfiguration{
			AwsvpcConfiguration: &types.AwsVpcConfiguration{
				Subnets:        cfg.NetworkConfig.Subnets,
				SecurityGroups: cfg.NetworkConfig.SecurityGroups,
				AssignPublicIp: types.AssignPublicIp(cfg.NetworkConfig.AssignPublicIP),
			},
		}
	}

	_, err = c.ecs.CreateService(ctx, input)
	if err != nil {
		return err
	}
	if cfg.AutoScaling != nil {
		if err := c.configureServiceAutoScaling(ctx, cfg); err != nil {
			return fmt.Errorf("service created but configuring auto scaling failed: %w", err)
		}
	}
	return nil
}

func toCapacityProviderStrategy(items []ecscfg.CapacityProviderStrategyConfig) []types.CapacityProviderStrategyItem {
	out := make([]types.CapacityProviderStrategyItem, 0, len(items))
	for _, item := range items {
		v := types.CapacityProviderStrategyItem{CapacityProvider: aws.String(item.CapacityProvider)}
		if item.Weight > 0 {
			v.Weight = item.Weight
		}
		if item.Base > 0 {
			v.Base = item.Base
		}
		out = append(out, v)
	}
	return out
}

func toDeploymentController(cfg *ecscfg.DeploymentControllerConfig) *types.DeploymentController {
	if cfg == nil {
		return nil
	}
	return &types.DeploymentController{Type: types.DeploymentControllerType(cfg.Type)}
}

func toDeploymentConfiguration(cfg *ecscfg.DeploymentConfigurationConfig) *types.DeploymentConfiguration {
	if cfg == nil {
		return nil
	}
	out := &types.DeploymentConfiguration{}
	if cfg.MaximumPercent > 0 {
		out.MaximumPercent = aws.Int32(cfg.MaximumPercent)
	}
	if cfg.MinimumHealthyPercent > 0 {
		out.MinimumHealthyPercent = aws.Int32(cfg.MinimumHealthyPercent)
	}
	if cfg.DeploymentCircuitBreaker != nil {
		out.DeploymentCircuitBreaker = &types.DeploymentCircuitBreaker{Enable: cfg.DeploymentCircuitBreaker.Enable, Rollback: cfg.DeploymentCircuitBreaker.Rollback}
	}
	if len(cfg.Alarms) > 0 {
		alarms := &types.DeploymentAlarms{}
		for _, item := range cfg.Alarms {
			alarms.AlarmNames = append(alarms.AlarmNames, item.Name)
			alarms.Enable = item.Enable
			alarms.Rollback = item.Rollback
		}
		out.Alarms = alarms
	}
	if cfg.Strategy != "" {
		out.Strategy = types.DeploymentStrategy(cfg.Strategy)
	}
	if cfg.BakeTimeInMinutes > 0 {
		out.BakeTimeInMinutes = aws.Int32(cfg.BakeTimeInMinutes)
	}
	return out
}

func toLoadBalancers(items []ecscfg.LoadBalancerConfig) []types.LoadBalancer {
	out := make([]types.LoadBalancer, 0, len(items))
	for _, item := range items {
		out = append(out, types.LoadBalancer{TargetGroupArn: aws.String(item.TargetGroupARN), ContainerName: aws.String(item.ContainerName), ContainerPort: aws.Int32(item.ContainerPort)})
	}
	return out
}

func toServiceRegistries(items []ecscfg.ServiceRegistryConfig) []types.ServiceRegistry {
	out := make([]types.ServiceRegistry, 0, len(items))
	for _, item := range items {
		v := types.ServiceRegistry{RegistryArn: aws.String(item.RegistryARN)}
		if item.Port > 0 {
			v.Port = aws.Int32(item.Port)
		}
		if item.ContainerName != "" {
			v.ContainerName = aws.String(item.ContainerName)
		}
		if item.ContainerPort > 0 {
			v.ContainerPort = aws.Int32(item.ContainerPort)
		}
		out = append(out, v)
	}
	return out
}

func toPlacementConstraints(items []ecscfg.PlacementConstraintConfig) []types.PlacementConstraint {
	out := make([]types.PlacementConstraint, 0, len(items))
	for _, item := range items {
		v := types.PlacementConstraint{Type: types.PlacementConstraintType(item.Type)}
		if item.Expression != "" {
			v.Expression = aws.String(item.Expression)
		}
		out = append(out, v)
	}
	return out
}

func toPlacementStrategies(items []ecscfg.PlacementStrategyConfig) []types.PlacementStrategy {
	out := make([]types.PlacementStrategy, 0, len(items))
	for _, item := range items {
		v := types.PlacementStrategy{Type: types.PlacementStrategyType(item.Type)}
		if item.Field != "" {
			v.Field = aws.String(item.Field)
		}
		out = append(out, v)
	}
	return out
}

func toServiceConnect(cfg *ecscfg.ServiceConnectConfig) *types.ServiceConnectConfiguration {
	out := &types.ServiceConnectConfiguration{Enabled: cfg.Enabled}
	if cfg.Namespace != "" {
		out.Namespace = aws.String(cfg.Namespace)
	}
	for _, item := range cfg.Services {
		svc := types.ServiceConnectService{PortName: aws.String(item.PortName)}
		if item.DiscoveryName != "" {
			svc.DiscoveryName = aws.String(item.DiscoveryName)
		}
		if item.IngressPortOverride > 0 {
			svc.IngressPortOverride = aws.Int32(item.IngressPortOverride)
		}
		for _, alias := range item.ClientAliases {
			svc.ClientAliases = append(svc.ClientAliases, types.ServiceConnectClientAlias{DnsName: aws.String(alias.DNSName), Port: aws.Int32(alias.Port)})
		}
		out.Services = append(out.Services, svc)
	}
	return out
}

func toGatewayConnectors(cfg *ecscfg.GatewayConnectorConfig) []types.GatewayConnector {
	if cfg == nil || cfg.PortName == "" {
		return nil
	}
	gc := types.GatewayConnector{
		PortName: aws.String(cfg.PortName),
	}
	if cfg.HealthCheck != nil {
		hc := &types.GatewayConnectorHealthCheck{}
		if cfg.HealthCheck.Path != "" {
			hc.HealthCheckPath = aws.String(cfg.HealthCheck.Path)
		}
		if cfg.HealthCheck.Protocol != "" {
			hc.HealthCheckProtocol = types.GatewayConnectorHealthCheckProtocol(cfg.HealthCheck.Protocol)
		}
		if cfg.HealthCheck.IntervalSeconds > 0 {
			hc.HealthCheckIntervalSeconds = aws.Int32(cfg.HealthCheck.IntervalSeconds)
		}
		if cfg.HealthCheck.TimeoutSeconds > 0 {
			hc.HealthCheckTimeoutSeconds = aws.Int32(cfg.HealthCheck.TimeoutSeconds)
		}
		if cfg.HealthCheck.HealthyThresholdCount > 0 {
			hc.HealthyThresholdCount = aws.Int32(cfg.HealthCheck.HealthyThresholdCount)
		}
		if cfg.HealthCheck.UnhealthyThresholdCount > 0 {
			hc.UnhealthyThresholdCount = aws.Int32(cfg.HealthCheck.UnhealthyThresholdCount)
		}
		gc.HealthCheck = hc
	}
	return []types.GatewayConnector{gc}
}

// DeleteService drains and deletes an ECS service.
func (c *Client) DeleteService(ctx context.Context, clusterName, serviceName string) error {
	// Scale to 0 first so tasks are drained cleanly
	_, err := c.ecs.UpdateService(ctx, &ecs.UpdateServiceInput{
		Cluster:      aws.String(clusterName),
		Service:      aws.String(serviceName),
		DesiredCount: aws.Int32(0),
	})
	if err != nil {
		return fmt.Errorf("draining service: %w", err)
	}

	_, err = c.ecs.DeleteService(ctx, &ecs.DeleteServiceInput{
		Cluster: aws.String(clusterName),
		Service: aws.String(serviceName),
		Force:   aws.Bool(true),
	})
	return err
}

// ScaleService updates the desired count of an ECS service.
func (c *Client) ScaleService(ctx context.Context, clusterName, serviceName string, desired int32) error {
	_, err := c.ecs.UpdateService(ctx, &ecs.UpdateServiceInput{
		Cluster:      aws.String(clusterName),
		Service:      aws.String(serviceName),
		DesiredCount: aws.Int32(desired),
	})
	return err
}

// DeployService registers a new task definition revision with the updated image
// and updates the service to use it. Returns the new task definition ARN.
func (c *Client) DeployService(ctx context.Context, clusterName, serviceName, containerName, image string) (string, error) {
	// 1. Describe the current service to get the task definition ARN
	svcOut, err := c.ecs.DescribeServices(ctx, &ecs.DescribeServicesInput{
		Cluster:  aws.String(clusterName),
		Services: []string{serviceName},
	})
	if err != nil || len(svcOut.Services) == 0 {
		return "", fmt.Errorf("describing service: %w", err)
	}

	currentTaskDef := aws.ToString(svcOut.Services[0].TaskDefinition)

	// 2. Describe the task definition
	tdOut, err := c.ecs.DescribeTaskDefinition(ctx, &ecs.DescribeTaskDefinitionInput{
		TaskDefinition: aws.String(currentTaskDef),
		Include:        []types.TaskDefinitionField{types.TaskDefinitionFieldTags},
	})
	if err != nil {
		return "", fmt.Errorf("describing task definition: %w", err)
	}

	td := tdOut.TaskDefinition
	containers := td.ContainerDefinitions

	// 3. Update the target container's image
	updated := false
	for i := range containers {
		if containerName == "" || aws.ToString(containers[i].Name) == containerName {
			containers[i].Image = aws.String(image)
			updated = true
			break
		}
	}
	if !updated {
		return "", fmt.Errorf("container %q not found in task definition", containerName)
	}

	// 4. Register a new task definition revision
	registerInput := &ecs.RegisterTaskDefinitionInput{
		Family:                  td.Family,
		ContainerDefinitions:    containers,
		Cpu:                     td.Cpu,
		EnableFaultInjection:    td.EnableFaultInjection,
		EphemeralStorage:        td.EphemeralStorage,
		Memory:                  td.Memory,
		NetworkMode:             td.NetworkMode,
		IpcMode:                 td.IpcMode,
		PidMode:                 td.PidMode,
		RequiresCompatibilities: td.RequiresCompatibilities,
		ExecutionRoleArn:        td.ExecutionRoleArn,
		TaskRoleArn:             td.TaskRoleArn,
		Volumes:                 td.Volumes,
		PlacementConstraints:    td.PlacementConstraints,
		ProxyConfiguration:      td.ProxyConfiguration,
		RuntimePlatform:         td.RuntimePlatform,
	}
	// ECS rejects an explicitly empty Tags list. Preserve tags when present,
	// while leaving the field omitted when the current task definition has none.
	if len(tdOut.Tags) > 0 {
		registerInput.Tags = tdOut.Tags
	}
	newTD, err := c.ecs.RegisterTaskDefinition(ctx, registerInput)
	if err != nil {
		return "", fmt.Errorf("registering task definition: %w", err)
	}

	newTaskDefARN := aws.ToString(newTD.TaskDefinition.TaskDefinitionArn)

	// 5. Update the service to use the new task definition
	_, err = c.ecs.UpdateService(ctx, &ecs.UpdateServiceInput{
		Cluster:        aws.String(clusterName),
		Service:        aws.String(serviceName),
		TaskDefinition: aws.String(newTaskDefARN),
	})
	if err != nil {
		return "", err
	}
	return newTaskDefARN, nil
}

// RollbackService updates a service to the task definition from its most recent
// completed deployment other than the currently configured task definition.
// It returns the task definition ARN selected for the rollback.
func (c *Client) RollbackService(ctx context.Context, clusterName, serviceName string) (string, error) {
	out, err := c.ecs.DescribeServices(ctx, &ecs.DescribeServicesInput{
		Cluster:  aws.String(clusterName),
		Services: []string{serviceName},
	})
	if err != nil {
		return "", fmt.Errorf("describing service: %w", err)
	}
	if len(out.Services) == 0 {
		return "", fmt.Errorf("service %q not found in cluster %q", serviceName, clusterName)
	}
	svc := out.Services[0]
	if svc.DeploymentController != nil && svc.DeploymentController.Type != types.DeploymentControllerTypeEcs {
		return "", fmt.Errorf("service %q uses the %s deployment controller; ecsctl rollback supports ECS rolling deployments only", serviceName, svc.DeploymentController.Type)
	}

	currentTaskDef := aws.ToString(svc.TaskDefinition)
	var previous *types.Deployment
	for i := range svc.Deployments {
		deployment := &svc.Deployments[i]
		if aws.ToString(deployment.Status) != "COMPLETED" || aws.ToString(deployment.TaskDefinition) == currentTaskDef {
			continue
		}
		if previous == nil || deployment.CreatedAt != nil && (previous.CreatedAt == nil || deployment.CreatedAt.After(*previous.CreatedAt)) {
			previous = deployment
		}
	}
	if previous == nil {
		return "", fmt.Errorf("no previous completed deployment found for service %q", serviceName)
	}
	rollbackTaskDef := aws.ToString(previous.TaskDefinition)
	if rollbackTaskDef == "" {
		return "", fmt.Errorf("previous deployment for service %q has no task definition", serviceName)
	}
	if _, err := c.ecs.UpdateService(ctx, &ecs.UpdateServiceInput{
		Cluster:        aws.String(clusterName),
		Service:        aws.String(serviceName),
		TaskDefinition: aws.String(rollbackTaskDef),
	}); err != nil {
		return "", fmt.Errorf("updating service to previous task definition: %w", err)
	}
	return rollbackTaskDef, nil
}

// WaitForDeployment polls the service deployments until the deployment using
// newTaskDefARN reaches a PRIMARY/COMPLETED state with runningCount == desiredCount,
// printing progress dots every 5 seconds. Times out after 10 minutes.
func (c *Client) WaitForDeployment(ctx context.Context, clusterName, serviceName, newTaskDefARN string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()

	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("timed out waiting for deployment to complete (10m)")
		case <-ticker.C:
			svcOut, err := c.ecs.DescribeServices(ctx, &ecs.DescribeServicesInput{
				Cluster:  aws.String(clusterName),
				Services: []string{serviceName},
			})
			if err != nil || len(svcOut.Services) == 0 {
				return fmt.Errorf("describing service: %w", err)
			}

			svc := svcOut.Services[0]

			// Find the deployment for our new task definition
			for _, d := range svc.Deployments {
				if aws.ToString(d.TaskDefinition) != newTaskDefARN {
					continue
				}

				fmt.Printf("  [%s] desired=%d running=%d pending=%d\n",
					string(d.RolloutState),
					d.DesiredCount,
					d.RunningCount,
					d.PendingCount,
				)

				switch d.RolloutState {
				case types.DeploymentRolloutStateCompleted:
					return nil
				case types.DeploymentRolloutStateFailed:
					reason := aws.ToString(d.RolloutStateReason)
					return fmt.Errorf("deployment failed: %s", reason)
				}
			}
		}
	}
}

// WaitForServiceStable polls until a service has runningCount == desiredCount
// and no pending tasks. Times out after 10 minutes.
func (c *Client) WaitForServiceStable(ctx context.Context, clusterName, serviceName string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*60*time.Second)
	defer cancel()

	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("timed out waiting for service to stabilise (10m)")
		case <-ticker.C:
			out, err := c.ecs.DescribeServices(ctx, &ecs.DescribeServicesInput{
				Cluster:  aws.String(clusterName),
				Services: []string{serviceName},
			})
			if err != nil || len(out.Services) == 0 {
				continue
			}
			svc := out.Services[0]
			fmt.Printf("  desired=%d running=%d pending=%d\n",
				svc.DesiredCount, svc.RunningCount, svc.PendingCount)
			if svc.RunningCount == svc.DesiredCount && svc.PendingCount == 0 {
				return nil
			}
		}
	}
}

// FetchLogs retrieves CloudWatch logs for a service. If opts.Tail is true,
// it streams continuously (--follow), polling every 2 seconds for new events.
func (c *Client) FetchLogs(ctx context.Context, opts LogsOptions, tail int) error {
	// Resolve log group and stream prefix from the task definition
	svcOut, err := c.ecs.DescribeServices(ctx, &ecs.DescribeServicesInput{
		Cluster:  aws.String(opts.Cluster),
		Services: []string{opts.Service},
	})
	if err != nil || len(svcOut.Services) == 0 {
		return fmt.Errorf("describing service: %w", err)
	}

	tdOut, err := c.ecs.DescribeTaskDefinition(ctx, &ecs.DescribeTaskDefinitionInput{
		TaskDefinition: svcOut.Services[0].TaskDefinition,
	})
	if err != nil {
		return fmt.Errorf("describing task definition: %w", err)
	}

	containers := tdOut.TaskDefinition.ContainerDefinitions
	if len(containers) == 0 {
		return fmt.Errorf("no containers found in task definition")
	}

	// Pick the target container
	container := containers[0]
	for _, cont := range containers {
		if opts.ContainerName != "" && aws.ToString(cont.Name) == opts.ContainerName {
			container = cont
			break
		}
	}

	if container.LogConfiguration == nil {
		return fmt.Errorf("container %q has no log configuration", aws.ToString(container.Name))
	}

	logGroup := container.LogConfiguration.Options["awslogs-group"]
	streamPrefix := container.LogConfiguration.Options["awslogs-stream-prefix"]
	containerName := aws.ToString(container.Name)

	// Paginate ListTasks to get all running tasks for the service
	var taskARNs []string
	var taskNextToken *string
	for {
		listOut, err := c.ecs.ListTasks(ctx, &ecs.ListTasksInput{
			Cluster:     aws.String(opts.Cluster),
			ServiceName: aws.String(opts.Service),
			NextToken:   taskNextToken,
		})
		if err != nil {
			return fmt.Errorf("listing running tasks for service %q: %w", opts.Service, err)
		}
		taskARNs = append(taskARNs, listOut.TaskArns...)
		if listOut.NextToken == nil {
			break
		}
		taskNextToken = listOut.NextToken
	}
	if len(taskARNs) == 0 {
		return fmt.Errorf("no running tasks found for service %q", opts.Service)
	}
	// ECS awslogs streams are named <prefix>/<container>/<task-id>. Read every
	// task in the service so a scaled service does not silently hide logs.
	logStreams := make([]string, 0, len(taskARNs))
	for _, taskARN := range taskARNs {
		taskID := taskARN
		if parts := strings.Split(taskARN, "/"); len(parts) > 1 {
			taskID = parts[len(parts)-1]
		}
		logStreams = append(logStreams, fmt.Sprintf("%s/%s/%s", streamPrefix, containerName, taskID))
	}

	if !opts.Tail {
		// One-shot fetch
		for _, stream := range logStreams {
			out, err := c.logs.GetLogEvents(ctx, &cloudwatchlogs.GetLogEventsInput{
				LogGroupName:  aws.String(logGroup),
				LogStreamName: aws.String(stream),
				Limit:         aws.Int32(int32(tail)),
				StartFromHead: aws.Bool(false),
			})
			if err != nil {
				return fmt.Errorf("fetching logs from %s: %w", stream, err)
			}
			for _, event := range out.Events {
				fmt.Printf("%s %s\n", time.UnixMilli(aws.ToInt64(event.Timestamp)).Format(time.RFC3339), sanitizeLogMessage(aws.ToString(event.Message)))
			}
		}
		return nil
	}

	// --follow: stream continuously using nextForwardToken
	fmt.Fprintf(os.Stderr, "Streaming logs for %s/%s (Ctrl+C to stop)...\n", opts.Service, containerName)
	nextTokens := make(map[string]*string, len(logStreams))
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			for _, stream := range logStreams {
				input := &cloudwatchlogs.GetLogEventsInput{LogGroupName: aws.String(logGroup), LogStreamName: aws.String(stream), StartFromHead: aws.Bool(false)}
				if nextTokens[stream] != nil {
					input.NextToken = nextTokens[stream]
				} else {
					input.Limit = aws.Int32(int32(tail))
				}
				out, err := c.logs.GetLogEvents(ctx, input)
				if err != nil {
					fmt.Fprintf(os.Stderr, "Warning: %s: %v\n", stream, err)
					continue
				}
				for _, event := range out.Events {
					fmt.Printf("%s %s\n", time.UnixMilli(aws.ToInt64(event.Timestamp)).Format(time.RFC3339), sanitizeLogMessage(aws.ToString(event.Message)))
				}
				if out.NextForwardToken != nil && (nextTokens[stream] == nil || *out.NextForwardToken != *nextTokens[stream]) {
					nextTokens[stream] = out.NextForwardToken
				}
			}
		}
	}
}

// ExecInTask opens an interactive shell session in a running ECS task.
// Requires ECS Exec to be enabled on the service and task.
func (c *Client) ExecInTask(ctx context.Context, opts ExecOptions) error {
	taskID := opts.TaskID

	// If no task ID provided, find a running task for the service
	if taskID == "" {
		listOut, err := c.ecs.ListTasks(ctx, &ecs.ListTasksInput{
			Cluster:     aws.String(opts.Cluster),
			ServiceName: aws.String(opts.Service),
		})
		if err != nil || len(listOut.TaskArns) == 0 {
			return fmt.Errorf("no running tasks found for service %q", opts.Service)
		}
		taskID = listOut.TaskArns[0]
	}

	container := opts.Container
	if container == "" {
		// Resolve container name from task definition
		tasksOut, err := c.ecs.DescribeTasks(ctx, &ecs.DescribeTasksInput{
			Cluster: aws.String(opts.Cluster),
			Tasks:   []string{taskID},
		})
		if err != nil || len(tasksOut.Tasks) == 0 {
			return fmt.Errorf("describing task: %w", err)
		}
		if len(tasksOut.Tasks[0].Containers) > 0 {
			container = aws.ToString(tasksOut.Tasks[0].Containers[0].Name)
		}
	}

	out, err := c.ecs.ExecuteCommand(ctx, &ecs.ExecuteCommandInput{
		Cluster:     aws.String(opts.Cluster),
		Task:        aws.String(taskID),
		Container:   aws.String(container),
		Command:     aws.String(opts.Command),
		Interactive: true,
	})
	if err != nil {
		return fmt.Errorf("executing command: %w", err)
	}

	// The session token is used with the SSM session manager plugin
	fmt.Printf("Session started: %s\n", aws.ToString(out.Session.SessionId))
	fmt.Println("Note: pipe this through the AWS SSM session-manager-plugin for full interactivity.")
	return nil
}

// ListClusters lists ECS clusters and prints the selected table or JSON output.
func (c *Client) ListClusters(ctx context.Context, options ListOptions, wide bool) error {
	var nextToken *string
	rows := make([]map[string]any, 0)
	columns := ClusterListColumns(wide)
	for {
		listOut, err := c.ecs.ListClusters(ctx, &ecs.ListClustersInput{NextToken: nextToken})
		if err != nil {
			return fmt.Errorf("listing clusters: %w", err)
		}
		if len(listOut.ClusterArns) > 0 {
			for start := 0; start < len(listOut.ClusterArns); start += 100 {
				end := start + 100
				if end > len(listOut.ClusterArns) {
					end = len(listOut.ClusterArns)
				}
				descOut, err := c.ecs.DescribeClusters(ctx, &ecs.DescribeClustersInput{Clusters: listOut.ClusterArns[start:end]})
				if err != nil {
					return fmt.Errorf("describing clusters: %w", err)
				}
				for _, cl := range descOut.Clusters {
					arn := aws.ToString(cl.ClusterArn)
					metadata := options.Metadata[arn]
					var trackedAt any
					if !metadata.CreatedAt.IsZero() {
						trackedAt = metadata.CreatedAt
					}
					rows = append(rows, map[string]any{"name": aws.ToString(cl.ClusterName), "status": aws.ToString(cl.Status), "services": cl.ActiveServicesCount, "running": cl.RunningTasksCount, "pending": cl.PendingTasksCount, "capacityProviders": strings.Join(cl.CapacityProviders, ","), "region": c.region, "createdBy": metadata.CreatedBy, "trackedAt": trackedAt, "arn": arn})
				}
			}
		}
		if listOut.NextToken == nil {
			break
		}
		nextToken = listOut.NextToken
	}
	return RenderList(rows, columns, options)
}

// ListServices lists services in a cluster, including deployment health and resource counts.
func (c *Client) ListServices(ctx context.Context, clusterName string, options ListOptions, wide bool) error {
	var nextToken *string
	rows := make([]map[string]any, 0)
	columns := ServiceListColumns(wide)
	for {
		listOut, err := c.ecs.ListServices(ctx, &ecs.ListServicesInput{Cluster: aws.String(clusterName), NextToken: nextToken})
		if err != nil {
			return fmt.Errorf("listing services: %w", err)
		}
		if len(listOut.ServiceArns) > 0 {
			for start := 0; start < len(listOut.ServiceArns); start += 10 {
				end := start + 10
				if end > len(listOut.ServiceArns) {
					end = len(listOut.ServiceArns)
				}
				descOut, err := c.ecs.DescribeServices(ctx, &ecs.DescribeServicesInput{Cluster: aws.String(clusterName), Services: listOut.ServiceArns[start:end]})
				if err != nil {
					return fmt.Errorf("describing services: %w", err)
				}
				for _, svc := range descOut.Services {
					deployment := "-"
					for _, candidate := range svc.Deployments {
						if aws.ToString(candidate.Status) == "PRIMARY" || deployment == "-" {
							if candidate.RolloutState != "" {
								deployment = string(candidate.RolloutState)
							}
							if aws.ToString(candidate.Status) == "PRIMARY" {
								break
							}
						}
					}
					health := "HEALTHY"
					if deployment == string(types.DeploymentRolloutStateInProgress) {
						health = "DEPLOYING"
					} else if deployment == string(types.DeploymentRolloutStateFailed) {
						health = "DEGRADED"
					} else if svc.RunningCount < svc.DesiredCount {
						health = "DEGRADED"
					}
					if svc.DesiredCount == 0 {
						health = "IDLE"
					}
					var createdAt any
					if svc.CreatedAt != nil {
						createdAt = *svc.CreatedAt
					}
					tdARN := aws.ToString(svc.TaskDefinition)
					arn := aws.ToString(svc.ServiceArn)
					metadata := options.Metadata[arn]
					var trackedAt any
					if !metadata.CreatedAt.IsZero() {
						trackedAt = metadata.CreatedAt
					}
					rows = append(rows, map[string]any{"name": aws.ToString(svc.ServiceName), "status": aws.ToString(svc.Status), "health": health, "deployment": deployment, "desired": svc.DesiredCount, "running": svc.RunningCount, "pending": svc.PendingCount, "launchType": string(svc.LaunchType), "taskDefinition": shortTaskDefinitionARN(tdARN), "createdAt": createdAt, "cluster": clusterName, "region": c.region, "createdBy": metadata.CreatedBy, "trackedAt": trackedAt, "arn": arn, "taskDefinitionArn": tdARN})
				}
			}
		}
		if listOut.NextToken == nil {
			break
		}
		nextToken = listOut.NextToken
	}
	return RenderList(rows, columns, options)
}

// PrintClusterDetail prints a detailed description of an ECS cluster.
func (c *Client) PrintClusterDetail(ctx context.Context, clusterName string) error {
	out, err := c.ecs.DescribeClusters(ctx, &ecs.DescribeClustersInput{
		Clusters: []string{clusterName},
		Include:  []types.ClusterField{types.ClusterFieldTags, types.ClusterFieldStatistics},
	})
	if err != nil {
		return fmt.Errorf("describing cluster: %w", err)
	}
	if len(out.Clusters) == 0 {
		return fmt.Errorf("cluster %q not found", clusterName)
	}

	cl := out.Clusters[0]

	fmt.Printf("Name:       %s\n", aws.ToString(cl.ClusterName))
	fmt.Printf("ARN:        %s\n", aws.ToString(cl.ClusterArn))
	fmt.Printf("Status:     %s\n", aws.ToString(cl.Status))
	fmt.Printf("\nTask Counts:\n")
	fmt.Printf("  Running:    %d\n", cl.RunningTasksCount)
	fmt.Printf("  Pending:    %d\n", cl.PendingTasksCount)
	fmt.Printf("  Active Services: %d\n", cl.ActiveServicesCount)
	fmt.Printf("  Registered Instances: %d\n", cl.RegisteredContainerInstancesCount)

	if len(cl.CapacityProviders) > 0 {
		fmt.Printf("\nCapacity Providers:\n")
		for _, cp := range cl.CapacityProviders {
			fmt.Printf("  - %s\n", cp)
		}
	}

	if len(cl.Tags) > 0 {
		fmt.Printf("\nTags:\n")
		for _, t := range cl.Tags {
			fmt.Printf("  %s = %s\n", aws.ToString(t.Key), aws.ToString(t.Value))
		}
	}

	return nil
}

// PrintServiceDetail prints a detailed description of an ECS service.
func (c *Client) PrintServiceDetail(ctx context.Context, clusterName, serviceName string) error {
	out, err := c.ecs.DescribeServices(ctx, &ecs.DescribeServicesInput{
		Cluster:  aws.String(clusterName),
		Services: []string{serviceName},
	})
	if err != nil {
		return fmt.Errorf("describing service: %w", err)
	}
	if len(out.Services) == 0 {
		return fmt.Errorf("service %q not found in cluster %q", serviceName, clusterName)
	}

	svc := out.Services[0]

	fmt.Printf("Name:           %s\n", aws.ToString(svc.ServiceName))
	fmt.Printf("ARN:            %s\n", aws.ToString(svc.ServiceArn))
	fmt.Printf("Cluster:        %s\n", aws.ToString(svc.ClusterArn))
	fmt.Printf("Status:         %s\n", aws.ToString(svc.Status))
	fmt.Printf("Launch Type:    %s\n", string(svc.LaunchType))
	fmt.Printf("Task Definition:%s\n", aws.ToString(svc.TaskDefinition))
	fmt.Printf("\nTask Counts:\n")
	fmt.Printf("  Desired:  %d\n", svc.DesiredCount)
	fmt.Printf("  Running:  %d\n", svc.RunningCount)
	fmt.Printf("  Pending:  %d\n", svc.PendingCount)

	if svc.NetworkConfiguration != nil && svc.NetworkConfiguration.AwsvpcConfiguration != nil {
		vpc := svc.NetworkConfiguration.AwsvpcConfiguration
		fmt.Printf("\nNetwork:\n")
		fmt.Printf("  Subnets:        %v\n", vpc.Subnets)
		fmt.Printf("  Security Groups:%v\n", vpc.SecurityGroups)
		fmt.Printf("  Public IP:      %s\n", string(vpc.AssignPublicIp))
	}

	if len(svc.Deployments) > 0 {
		fmt.Printf("\nDeployments:\n")
		for _, d := range svc.Deployments {
			created := "-"
			if d.CreatedAt != nil {
				created = d.CreatedAt.Format("2006-01-02 15:04:05")
			}
			fmt.Printf("  [%s] rollout=%s  task-definition=%s  created=%s  desired=%d running=%d pending=%d\n",
				aws.ToString(d.Status),
				string(d.RolloutState),
				aws.ToString(d.TaskDefinition),
				created,
				d.DesiredCount,
				d.RunningCount,
				d.PendingCount,
			)
			if reason := aws.ToString(d.RolloutStateReason); reason != "" {
				fmt.Printf("    reason: %s\n", reason)
			}
		}
	}

	if len(svc.Events) > 0 {
		fmt.Printf("\nRecent Events:\n")
		limit := 5
		if len(svc.Events) < limit {
			limit = len(svc.Events)
		}
		for _, e := range svc.Events[:limit] {
			ts := ""
			if e.CreatedAt != nil {
				ts = e.CreatedAt.Format("2006-01-02 15:04:05")
			}
			fmt.Printf("  %s  %s\n", ts, aws.ToString(e.Message))
		}
	}

	if len(svc.Tags) > 0 {
		fmt.Printf("\nTags:\n")
		for _, t := range svc.Tags {
			fmt.Printf("  %s = %s\n", aws.ToString(t.Key), aws.ToString(t.Value))
		}
	}

	return nil
}

// PrintTaskDetail prints runtime and failure details for an ECS task.
func (c *Client) PrintTaskDetail(ctx context.Context, clusterName, taskID string) error {
	out, err := c.ecs.DescribeTasks(ctx, &ecs.DescribeTasksInput{
		Cluster: aws.String(clusterName),
		Tasks:   []string{taskID},
		Include: []types.TaskField{types.TaskFieldTags},
	})
	if err != nil {
		return fmt.Errorf("describing task: %w", err)
	}
	if len(out.Tasks) == 0 {
		if len(out.Failures) > 0 {
			failure := out.Failures[0]
			return fmt.Errorf("task %q not found: %s", taskID, aws.ToString(failure.Reason))
		}
		return fmt.Errorf("task %q not found in cluster %q", taskID, clusterName)
	}

	task := out.Tasks[0]
	group := aws.ToString(task.Group)
	group = strings.TrimPrefix(group, "service:")
	fmt.Printf("Task:             %s\n", aws.ToString(task.TaskArn))
	fmt.Printf("Cluster:          %s\n", aws.ToString(task.ClusterArn))
	fmt.Printf("Service / group:  %s\n", displayOrDash(group))
	fmt.Printf("Task definition:  %s\n", aws.ToString(task.TaskDefinitionArn))
	fmt.Printf("Last status:      %s\n", aws.ToString(task.LastStatus))
	fmt.Printf("Desired status:   %s\n", aws.ToString(task.DesiredStatus))
	fmt.Printf("Health:           %s\n", displayOrDash(string(task.HealthStatus)))
	fmt.Printf("Launch type:      %s\n", displayOrDash(string(task.LaunchType)))
	fmt.Printf("Capacity provider:%s\n", displayOrDash(aws.ToString(task.CapacityProviderName)))
	fmt.Printf("Availability zone:%s\n", displayOrDash(aws.ToString(task.AvailabilityZone)))
	fmt.Printf("Created at:       %s\n", formatTaskTime(task.CreatedAt))
	fmt.Printf("Started at:       %s\n", formatTaskTime(task.StartedAt))
	fmt.Printf("Stopped at:       %s\n", formatTaskTime(task.StoppedAt))
	fmt.Printf("Stop code:        %s\n", displayOrDash(string(task.StopCode)))
	fmt.Printf("Stopped reason:   %s\n", displayOrDash(aws.ToString(task.StoppedReason)))
	fmt.Printf("Task CPU/memory:  %s / %s\n", displayOrDash(aws.ToString(task.Cpu)), displayOrDash(aws.ToString(task.Memory)))

	if len(task.Containers) > 0 {
		fmt.Println("\nContainers:")
		for _, container := range task.Containers {
			exitCode := "-"
			if container.ExitCode != nil {
				exitCode = fmt.Sprint(*container.ExitCode)
			}
			fmt.Printf("  %s  status=%s health=%s exit=%s\n", displayOrDash(aws.ToString(container.Name)), displayOrDash(aws.ToString(container.LastStatus)), displayOrDash(string(container.HealthStatus)), exitCode)
			fmt.Printf("    image:  %s\n", displayOrDash(aws.ToString(container.Image)))
			if reason := aws.ToString(container.Reason); reason != "" {
				fmt.Printf("    reason: %s\n", reason)
			}
		}
	}

	if len(task.Attachments) > 0 {
		fmt.Println("\nAttachments:")
		for _, attachment := range task.Attachments {
			fmt.Printf("  %s  status=%s id=%s\n", displayOrDash(aws.ToString(attachment.Type)), displayOrDash(aws.ToString(attachment.Status)), displayOrDash(aws.ToString(attachment.Id)))
			for _, detail := range attachment.Details {
				fmt.Printf("    %s: %s\n", aws.ToString(detail.Name), aws.ToString(detail.Value))
			}
		}
	}

	if len(task.Tags) > 0 {
		fmt.Println("\nTags:")
		for _, tag := range task.Tags {
			fmt.Printf("  %s = %s\n", aws.ToString(tag.Key), aws.ToString(tag.Value))
		}
	}
	return nil
}

func displayOrDash(value string) string {
	if value == "" {
		return "-"
	}
	return value
}

func formatTaskTime(value *time.Time) string {
	if value == nil {
		return "-"
	}
	return value.UTC().Format("2006-01-02 15:04:05 UTC")
}

// ClusterExists returns true if an ACTIVE cluster with the given name exists.
func (c *Client) ClusterExists(ctx context.Context, clusterName string) (bool, error) {
	out, err := c.ecs.DescribeClusters(ctx, &ecs.DescribeClustersInput{
		Clusters: []string{clusterName},
	})
	if err != nil {
		return false, fmt.Errorf("describing cluster: %w", err)
	}
	for _, cl := range out.Clusters {
		if aws.ToString(cl.ClusterName) == clusterName && aws.ToString(cl.Status) == "ACTIVE" {
			return true, nil
		}
	}
	return false, nil
}

// ServiceExists returns true if an ACTIVE service with the given name exists in the cluster.
func (c *Client) ServiceExists(ctx context.Context, clusterName, serviceName string) (bool, error) {
	out, err := c.ecs.DescribeServices(ctx, &ecs.DescribeServicesInput{
		Cluster:  aws.String(clusterName),
		Services: []string{serviceName},
	})
	if err != nil {
		return false, fmt.Errorf("describing service: %w", err)
	}
	for _, svc := range out.Services {
		if aws.ToString(svc.ServiceName) == serviceName && aws.ToString(svc.Status) == "ACTIVE" {
			return true, nil
		}
	}
	return false, nil
}

// ReconcileService compares a desired ServiceConfig against the live service
// and applies changes where there is drift. Returns true if any changes were made.
func (c *Client) ReconcileService(ctx context.Context, cfg *ecscfg.ServiceConfig, dryRun bool) (bool, error) {
	out, err := c.ecs.DescribeServices(ctx, &ecs.DescribeServicesInput{
		Cluster:  aws.String(cfg.Cluster),
		Services: []string{cfg.Name},
		Include:  []types.ServiceField{types.ServiceFieldTags},
	})
	if err != nil {
		return false, fmt.Errorf("describing service: %w", err)
	}
	if len(out.Services) == 0 {
		return false, fmt.Errorf("service %q not found in cluster %q", cfg.Name, cfg.Cluster)
	}

	svc := out.Services[0]
	changed := false
	changes := make([]string, 0)
	updateInput := &ecs.UpdateServiceInput{
		Cluster: aws.String(cfg.Cluster),
		Service: aws.String(cfg.Name),
	}
	currentScheduling := string(svc.SchedulingStrategy)
	if currentScheduling == "" {
		currentScheduling = "REPLICA"
	}
	desiredScheduling := cfg.SchedulingStrategy
	if desiredScheduling == "" {
		desiredScheduling = "REPLICA"
	}
	if currentScheduling != desiredScheduling {
		return false, fmt.Errorf("service schedulingStrategy cannot be changed from %s to %s; replace the service", currentScheduling, desiredScheduling)
	}
	desiredLaunchType := cfg.LaunchType
	if desiredLaunchType == "" {
		desiredLaunchType = "FARGATE"
	}
	if cfg.CapacityProviderStrategy == nil && (cfg.LaunchTypeConfigured || cfg.LaunchType != "") && string(svc.LaunchType) != desiredLaunchType {
		return false, fmt.Errorf("service launchType cannot be changed from %q to %q in place; replace the service or configure capacityProviderStrategy", svc.LaunchType, desiredLaunchType)
	}

	if desiredScheduling == "REPLICA" && cfg.AutoScaling == nil && (cfg.DesiredCountConfigured || cfg.DesiredCount != 0) && svc.DesiredCount != cfg.DesiredCount {
		fmt.Printf("  desiredCount: %d → %d\n", svc.DesiredCount, cfg.DesiredCount)
		updateInput.DesiredCount = aws.Int32(cfg.DesiredCount)
		changed = true
		changes = append(changes, "desiredCount")
	}
	if taskDefinitionRef(aws.ToString(svc.TaskDefinition)) != taskDefinitionRef(cfg.TaskDefinition) {
		fmt.Printf("  taskDefinition: %s → %s\n", aws.ToString(svc.TaskDefinition), cfg.TaskDefinition)
		updateInput.TaskDefinition = aws.String(cfg.TaskDefinition)
		changed = true
		changes = append(changes, "taskDefinition")
	}
	if cfg.DeploymentController != nil && !reflect.DeepEqual(svc.DeploymentController, toDeploymentController(cfg.DeploymentController)) {
		updateInput.DeploymentController = toDeploymentController(cfg.DeploymentController)
		changed = true
		changes = append(changes, "deploymentController")
	}
	if cfg.DeploymentConfiguration != nil && !reflect.DeepEqual(svc.DeploymentConfiguration, toDeploymentConfiguration(cfg.DeploymentConfiguration)) {
		updateInput.DeploymentConfiguration = toDeploymentConfiguration(cfg.DeploymentConfiguration)
		changed = true
		changes = append(changes, "deploymentConfiguration")
	}
	if cfg.CapacityProviderStrategy != nil && !sameSlice(svc.CapacityProviderStrategy, toCapacityProviderStrategy(cfg.CapacityProviderStrategy)) {
		updateInput.CapacityProviderStrategy = toCapacityProviderStrategy(cfg.CapacityProviderStrategy)
		changed = true
		changes = append(changes, "capacityProviderStrategy")
	}
	if cfg.NetworkConfig != nil {
		want := &types.NetworkConfiguration{AwsvpcConfiguration: &types.AwsVpcConfiguration{Subnets: cfg.NetworkConfig.Subnets, SecurityGroups: cfg.NetworkConfig.SecurityGroups, AssignPublicIp: types.AssignPublicIp(cfg.NetworkConfig.AssignPublicIP)}}
		if !reflect.DeepEqual(svc.NetworkConfiguration, want) {
			updateInput.NetworkConfiguration = want
			changed = true
			changes = append(changes, "network")
		}
	}
	if cfg.LoadBalancers != nil && !sameSlice(svc.LoadBalancers, toLoadBalancers(cfg.LoadBalancers)) {
		fmt.Printf("  loadBalancers: updating %d item(s)\n", len(cfg.LoadBalancers))
		updateInput.LoadBalancers = toLoadBalancers(cfg.LoadBalancers)
		changed = true
		changes = append(changes, "loadBalancers")
	}
	if cfg.ServiceRegistries != nil && !sameSlice(svc.ServiceRegistries, toServiceRegistries(cfg.ServiceRegistries)) {
		fmt.Printf("  serviceRegistries: updating %d item(s)\n", len(cfg.ServiceRegistries))
		updateInput.ServiceRegistries = toServiceRegistries(cfg.ServiceRegistries)
		changed = true
		changes = append(changes, "serviceRegistries")
	}
	if cfg.PlacementConstraints != nil && !sameSlice(svc.PlacementConstraints, toPlacementConstraints(cfg.PlacementConstraints)) {
		fmt.Printf("  placementConstraints: updating %d item(s)\n", len(cfg.PlacementConstraints))
		updateInput.PlacementConstraints = toPlacementConstraints(cfg.PlacementConstraints)
		changed = true
		changes = append(changes, "placementConstraints")
	}
	if cfg.PlacementStrategy != nil && !sameSlice(svc.PlacementStrategy, toPlacementStrategies(cfg.PlacementStrategy)) {
		fmt.Printf("  placementStrategy: updating %d item(s)\n", len(cfg.PlacementStrategy))
		updateInput.PlacementStrategy = toPlacementStrategies(cfg.PlacementStrategy)
		changed = true
		changes = append(changes, "placementStrategy")
	}
	if cfg.ServiceConnect != nil {
		want := toServiceConnect(cfg.ServiceConnect)
		var current *types.ServiceConnectConfiguration
		for _, deployment := range svc.Deployments {
			if aws.ToString(deployment.Status) == "PRIMARY" {
				current = deployment.ServiceConnectConfiguration
				break
			}
		}
		if !reflect.DeepEqual(current, want) {
			updateInput.ServiceConnectConfiguration = want
			changed = true
			changes = append(changes, "serviceConnect")
		}
	}
	if cfg.EnableExecuteCommand != nil && svc.EnableExecuteCommand != *cfg.EnableExecuteCommand {
		updateInput.EnableExecuteCommand = cfg.EnableExecuteCommand
		changed = true
		changes = append(changes, "enableExecuteCommand")
	}
	if (cfg.HealthCheckGraceConfigured || cfg.HealthCheckGracePeriodSeconds != 0) && aws.ToInt32(svc.HealthCheckGracePeriodSeconds) != cfg.HealthCheckGracePeriodSeconds {
		updateInput.HealthCheckGracePeriodSeconds = aws.Int32(cfg.HealthCheckGracePeriodSeconds)
		changed = true
		changes = append(changes, "healthCheckGracePeriodSeconds")
	}
	if cfg.PlatformVersion != "" && aws.ToString(svc.PlatformVersion) != cfg.PlatformVersion {
		updateInput.PlatformVersion = aws.String(cfg.PlatformVersion)
		changed = true
		changes = append(changes, "platformVersion")
	}
	if cfg.PropagateTags != "" && string(svc.PropagateTags) != cfg.PropagateTags {
		updateInput.PropagateTags = types.PropagateTags(cfg.PropagateTags)
		changed = true
		changes = append(changes, "propagateTags")
	}
	if cfg.EnableECSManagedTags != nil && *cfg.EnableECSManagedTags != svc.EnableECSManagedTags {
		updateInput.EnableECSManagedTags = cfg.EnableECSManagedTags
		changed = true
		changes = append(changes, "enableECSManagedTags")
	}
	if cfg.Tags != nil && !tagsEqual(svc.Tags, cfg.Tags) {
		changed = true
		changes = append(changes, "tags")
	}
	autoScalingDrift := false
	if cfg.AutoScaling != nil {
		var err error
		autoScalingDrift, err = c.serviceAutoScalingDrift(ctx, cfg)
		if err != nil {
			return false, err
		}
		changed = changed || autoScalingDrift
		if autoScalingDrift {
			changes = append(changes, "autoScaling")
		}
	}

	if changed {
		if dryRun {
			fmt.Printf("[dry-run] Service %q would update: %s.\n", cfg.Name, strings.Join(changes, ", "))
		} else {
			if updateInput.DesiredCount != nil || updateInput.TaskDefinition != nil || updateInput.DeploymentController != nil || updateInput.DeploymentConfiguration != nil || updateInput.CapacityProviderStrategy != nil || updateInput.NetworkConfiguration != nil || updateInput.LoadBalancers != nil || updateInput.ServiceRegistries != nil || updateInput.PlacementConstraints != nil || updateInput.PlacementStrategy != nil || updateInput.ServiceConnectConfiguration != nil || updateInput.EnableExecuteCommand != nil || updateInput.HealthCheckGracePeriodSeconds != nil || updateInput.PlatformVersion != nil || updateInput.PropagateTags != "" || updateInput.EnableECSManagedTags != nil {
				if _, err := c.ecs.UpdateService(ctx, updateInput); err != nil {
					return false, fmt.Errorf("updating service: %w", err)
				}
			}
			if cfg.Tags != nil && !tagsEqual(svc.Tags, cfg.Tags) {
				if err := c.reconcileTags(ctx, aws.ToString(svc.ServiceArn), svc.Tags, cfg.Tags); err != nil {
					return false, fmt.Errorf("reconciling service tags: %w", err)
				}
			}
			if autoScalingDrift {
				if err := c.configureServiceAutoScaling(ctx, cfg); err != nil {
					return false, fmt.Errorf("configuring service auto scaling: %w", err)
				}
			}
			fmt.Printf("✓ Service %q updated.\n", cfg.Name)
		}
	}

	return changed, nil
}

func taskDefinitionRef(value string) string {
	if slash := strings.LastIndex(value, "/"); slash >= 0 {
		return value[slash+1:]
	}
	return value
}

func sameSlice[T any](current, desired []T) bool {
	if len(current) == 0 && len(desired) == 0 {
		return true
	}
	return reflect.DeepEqual(current, desired)
}

func tagsEqual(current []types.Tag, desired map[string]string) bool {
	if len(current) != len(desired) {
		return false
	}
	for _, tag := range current {
		if desired[aws.ToString(tag.Key)] != aws.ToString(tag.Value) {
			return false
		}
	}
	return true
}

func (c *Client) reconcileTags(ctx context.Context, arn string, current []types.Tag, desired map[string]string) error {
	var remove []string
	for _, tag := range current {
		if _, ok := desired[aws.ToString(tag.Key)]; !ok {
			remove = append(remove, aws.ToString(tag.Key))
		}
	}
	if len(remove) > 0 {
		if _, err := c.ecs.UntagResource(ctx, &ecs.UntagResourceInput{ResourceArn: aws.String(arn), TagKeys: remove}); err != nil {
			return err
		}
	}
	var add []types.Tag
	for key, value := range desired {
		found := false
		for _, tag := range current {
			if aws.ToString(tag.Key) == key && aws.ToString(tag.Value) == value {
				found = true
				break
			}
		}
		if !found {
			add = append(add, types.Tag{Key: aws.String(key), Value: aws.String(value)})
		}
	}
	if len(add) > 0 {
		_, err := c.ecs.TagResource(ctx, &ecs.TagResourceInput{ResourceArn: aws.String(arn), Tags: add})
		return err
	}
	return nil
}

// PrintTasks lists running tasks in a cluster, optionally filtered by service.
func (c *Client) PrintTasks(ctx context.Context, clusterName, serviceName string, options ListOptions, wide bool) error {
	rows := make([]map[string]any, 0)
	columns := []ListColumn{{"name", "TASK ID"}, {"status", "STATUS"}, {"desiredStatus", "DESIRED"}, {"health", "HEALTH"}, {"service", "SERVICE"}, {"launchType", "LAUNCH TYPE"}, {"cpu", "CPU"}, {"memory", "MEMORY"}, {"startedAt", "STARTED AT"}, {"taskDefinition", "TASK DEFINITION"}}
	if wide {
		columns = append(columns, ListColumn{"arn", "TASK ARN"}, ListColumn{"taskDefinitionArn", "TASK DEFINITION ARN"})
	}
	var nextToken *string
	for {
		input := &ecs.ListTasksInput{Cluster: aws.String(clusterName), NextToken: nextToken}
		if serviceName != "" {
			input.ServiceName = aws.String(serviceName)
		}
		if options.DesiredStatus != "" {
			input.DesiredStatus = types.DesiredStatus(strings.ToUpper(options.DesiredStatus))
		}
		listOut, err := c.ecs.ListTasks(ctx, input)
		if err != nil {
			return fmt.Errorf("listing tasks: %w", err)
		}
		if len(listOut.TaskArns) > 0 {
			for start := 0; start < len(listOut.TaskArns); start += 100 {
				end := start + 100
				if end > len(listOut.TaskArns) {
					end = len(listOut.TaskArns)
				}
				descOut, err := c.ecs.DescribeTasks(ctx, &ecs.DescribeTasksInput{Cluster: aws.String(clusterName), Tasks: listOut.TaskArns[start:end]})
				if err != nil {
					return fmt.Errorf("describing tasks: %w", err)
				}
				for _, task := range descOut.Tasks {
					taskARN := aws.ToString(task.TaskArn)
					taskID := taskARN
					if parts := strings.Split(taskID, "/"); len(parts) > 1 {
						taskID = parts[len(parts)-1]
					}
					service := "-"
					if group := aws.ToString(task.Group); strings.HasPrefix(group, "service:") {
						service = strings.TrimPrefix(group, "service:")
					}
					tdARN := aws.ToString(task.TaskDefinitionArn)
					var startedAt, createdAt any
					if task.StartedAt != nil {
						startedAt = *task.StartedAt
					}
					if task.CreatedAt != nil {
						createdAt = *task.CreatedAt
					}
					rows = append(rows, map[string]any{"name": taskID, "status": aws.ToString(task.LastStatus), "desiredStatus": aws.ToString(task.DesiredStatus), "health": string(task.HealthStatus), "service": service, "launchType": string(task.LaunchType), "cpu": aws.ToString(task.Cpu), "memory": aws.ToString(task.Memory), "createdAt": createdAt, "startedAt": startedAt, "taskDefinition": shortTaskDefinitionARN(tdARN), "arn": taskARN, "taskDefinitionArn": tdARN})
				}
			}
		}
		if listOut.NextToken == nil {
			break
		}
		nextToken = listOut.NextToken
	}
	return RenderList(rows, columns, options)
}

// ListTaskDefinitions lists task definition revisions with the requested status.
func (c *Client) ListTaskDefinitions(ctx context.Context, status types.TaskDefinitionStatus, options ListOptions, wide bool) error {
	if status == "" {
		status = types.TaskDefinitionStatusActive
	}

	var nextToken *string
	rows := make([]map[string]any, 0)
	columns := []ListColumn{{"family", "FAMILY"}, {"revision", "REVISION"}, {"status", "STATUS"}, {"cpu", "CPU"}, {"memory", "MEMORY"}, {"registeredAt", "REGISTERED AT"}}
	if wide {
		columns = append(columns, ListColumn{"arn", "ARN"})
	}
	for {
		input := &ecs.ListTaskDefinitionsInput{Status: status, NextToken: nextToken}
		if options.Family != "" {
			input.FamilyPrefix = aws.String(options.Family)
		}
		out, err := c.ecs.ListTaskDefinitions(ctx, input)
		if err != nil {
			return fmt.Errorf("listing task definitions: %w", err)
		}

		for _, arn := range out.TaskDefinitionArns {
			family, revision := taskDefinitionFamilyAndRevision(arn)
			revisionNumber, _ := strconv.Atoi(revision)
			desc, err := c.ecs.DescribeTaskDefinition(ctx, &ecs.DescribeTaskDefinitionInput{TaskDefinition: aws.String(arn)})
			if err != nil {
				return fmt.Errorf("describing task definition %q: %w", arn, err)
			}
			definition := desc.TaskDefinition
			var registeredAt any
			cpu, memory := "", ""
			if definition != nil {
				if definition.RegisteredAt != nil {
					registeredAt = *definition.RegisteredAt
				}
				cpu, memory = aws.ToString(definition.Cpu), aws.ToString(definition.Memory)
			}
			rows = append(rows, map[string]any{"name": family, "family": family, "revision": revisionNumber, "status": string(status), "cpu": cpu, "memory": memory, "registeredAt": registeredAt, "arn": arn})
		}

		if out.NextToken == nil {
			break
		}
		nextToken = out.NextToken
	}
	return RenderList(rows, columns, options)
}

func shortTaskDefinitionARN(arn string) string {
	family, revision := taskDefinitionFamilyAndRevision(arn)
	if revision == "" {
		return arn
	}
	return family + ":" + revision
}

func taskDefinitionFamilyAndRevision(arn string) (string, string) {
	definition := arn
	if slash := strings.LastIndex(definition, "/"); slash >= 0 {
		definition = definition[slash+1:]
	}
	colon := strings.LastIndex(definition, ":")
	if colon < 0 {
		return definition, ""
	}
	return definition[:colon], definition[colon+1:]
}

// DescribeClusterResource fetches a cluster from AWS and returns it as a state.Resource.
func (c *Client) DescribeClusterResource(ctx context.Context, clusterName string) (*state.Resource, error) {
	out, err := c.ecs.DescribeClusters(ctx, &ecs.DescribeClustersInput{
		Clusters: []string{clusterName},
		Include:  []types.ClusterField{types.ClusterFieldSettings, types.ClusterFieldTags},
	})
	if err != nil {
		return nil, fmt.Errorf("describing cluster: %w", err)
	}
	for _, cl := range out.Clusters {
		if aws.ToString(cl.ClusterName) == clusterName && aws.ToString(cl.Status) == "ACTIVE" {
			cfg := &ecscfg.ClusterConfig{Name: clusterName, CapacityProviders: cl.CapacityProviders}
			for _, strategy := range cl.DefaultCapacityProviderStrategy {
				cfg.DefaultCapacityProviderStrategy = append(cfg.DefaultCapacityProviderStrategy, ecscfg.CapacityProviderStrategyConfig{CapacityProvider: aws.ToString(strategy.CapacityProvider), Weight: strategy.Weight, Base: strategy.Base})
			}
			if cl.ServiceConnectDefaults != nil {
				cfg.ServiceConnectDefaultsNamespace = aws.ToString(cl.ServiceConnectDefaults.Namespace)
			}
			cfg.Tags = make(map[string]string, len(cl.Tags))
			for _, tag := range cl.Tags {
				cfg.Tags[aws.ToString(tag.Key)] = aws.ToString(tag.Value)
			}
			configuration, err := yaml.Marshal(cfg)
			if err != nil {
				return nil, fmt.Errorf("serializing imported cluster configuration: %w", err)
			}
			return &state.Resource{
				Type:          state.ResourceTypeCluster,
				Name:          clusterName,
				ARN:           aws.ToString(cl.ClusterArn),
				CreatedBy:     "imported",
				Configuration: string(configuration),
			}, nil
		}
	}
	return nil, fmt.Errorf("cluster %q not found or not ACTIVE", clusterName)
}

// DescribeServiceResource fetches a service from AWS and returns it as a state.Resource.
func (c *Client) DescribeServiceResource(ctx context.Context, clusterName, serviceName string) (*state.Resource, error) {
	out, err := c.ecs.DescribeServices(ctx, &ecs.DescribeServicesInput{
		Cluster:  aws.String(clusterName),
		Services: []string{serviceName},
		Include:  []types.ServiceField{types.ServiceFieldTags},
	})
	if err != nil {
		return nil, fmt.Errorf("describing service: %w", err)
	}
	for _, svc := range out.Services {
		if aws.ToString(svc.ServiceName) == serviceName && aws.ToString(svc.Status) == "ACTIVE" {
			cfg := serviceConfigFromAWS(svc)
			if c.autoscaling != nil {
				if scaling, err := c.serviceAutoScalingConfig(ctx, clusterName, serviceName); err != nil {
					return nil, err
				} else if scaling != nil {
					cfg.AutoScaling = scaling
				}
			}
			configuration, err := yaml.Marshal(cfg)
			if err != nil {
				return nil, fmt.Errorf("serializing imported service configuration: %w", err)
			}
			return &state.Resource{
				Type:          state.ResourceTypeService,
				Name:          serviceName,
				ARN:           aws.ToString(svc.ServiceArn),
				Cluster:       clusterName,
				CreatedBy:     "imported",
				Configuration: string(configuration),
			}, nil
		}
	}
	return nil, fmt.Errorf("service %q not found or not ACTIVE in cluster %q", serviceName, clusterName)
}

func serviceConfigFromAWS(service types.Service) *ecscfg.ServiceConfig {
	scheduling := string(service.SchedulingStrategy)
	if scheduling == "" {
		scheduling = "REPLICA"
	}
	cfg := &ecscfg.ServiceConfig{
		Name: aws.ToString(service.ServiceName), Cluster: clusterNameFromARN(aws.ToString(service.ClusterArn)),
		TaskDefinition: aws.ToString(service.TaskDefinition), LaunchType: string(service.LaunchType), SchedulingStrategy: scheduling,
		DesiredCount: service.DesiredCount, HealthCheckGracePeriodSeconds: aws.ToInt32(service.HealthCheckGracePeriodSeconds),
		DesiredCountConfigured: true, HealthCheckGraceConfigured: true, LaunchTypeConfigured: service.LaunchType != "",
		EnableExecuteCommand: aws.Bool(service.EnableExecuteCommand), EnableECSManagedTags: aws.Bool(service.EnableECSManagedTags),
		PropagateTags: string(service.PropagateTags), PlatformVersion: aws.ToString(service.PlatformVersion),
	}
	if scheduling == "DAEMON" {
		cfg.DesiredCount = 0
	}
	for _, strategy := range service.CapacityProviderStrategy {
		cfg.CapacityProviderStrategy = append(cfg.CapacityProviderStrategy, ecscfg.CapacityProviderStrategyConfig{CapacityProvider: aws.ToString(strategy.CapacityProvider), Weight: strategy.Weight, Base: strategy.Base})
	}
	if service.NetworkConfiguration != nil && service.NetworkConfiguration.AwsvpcConfiguration != nil {
		network := service.NetworkConfiguration.AwsvpcConfiguration
		cfg.NetworkConfig = &ecscfg.NetworkConfig{Subnets: network.Subnets, SecurityGroups: network.SecurityGroups, AssignPublicIP: string(network.AssignPublicIp)}
	}
	if service.DeploymentController != nil {
		cfg.DeploymentController = &ecscfg.DeploymentControllerConfig{Type: string(service.DeploymentController.Type)}
	}
	if deployment := service.DeploymentConfiguration; deployment != nil {
		cfg.DeploymentConfiguration = deploymentConfigFromAWS(deployment)
	}
	for _, item := range service.LoadBalancers {
		cfg.LoadBalancers = append(cfg.LoadBalancers, ecscfg.LoadBalancerConfig{TargetGroupARN: aws.ToString(item.TargetGroupArn), ContainerName: aws.ToString(item.ContainerName), ContainerPort: aws.ToInt32(item.ContainerPort)})
	}
	for _, item := range service.ServiceRegistries {
		cfg.ServiceRegistries = append(cfg.ServiceRegistries, ecscfg.ServiceRegistryConfig{RegistryARN: aws.ToString(item.RegistryArn), Port: aws.ToInt32(item.Port), ContainerName: aws.ToString(item.ContainerName), ContainerPort: aws.ToInt32(item.ContainerPort)})
	}
	for _, item := range service.PlacementConstraints {
		cfg.PlacementConstraints = append(cfg.PlacementConstraints, ecscfg.PlacementConstraintConfig{Type: string(item.Type), Expression: aws.ToString(item.Expression)})
	}
	for _, item := range service.PlacementStrategy {
		cfg.PlacementStrategy = append(cfg.PlacementStrategy, ecscfg.PlacementStrategyConfig{Type: string(item.Type), Field: aws.ToString(item.Field)})
	}
	for _, deployment := range service.Deployments {
		if aws.ToString(deployment.Status) == "PRIMARY" && deployment.ServiceConnectConfiguration != nil {
			cfg.ServiceConnect = serviceConnectConfigFromAWS(deployment.ServiceConnectConfiguration)
			break
		}
	}
	cfg.Tags = make(map[string]string, len(service.Tags))
	for _, tag := range service.Tags {
		cfg.Tags[aws.ToString(tag.Key)] = aws.ToString(tag.Value)
	}
	return cfg
}

func deploymentConfigFromAWS(value *types.DeploymentConfiguration) *ecscfg.DeploymentConfigurationConfig {
	if value == nil {
		return nil
	}
	cfg := &ecscfg.DeploymentConfigurationConfig{MaximumPercent: aws.ToInt32(value.MaximumPercent), MinimumHealthyPercent: aws.ToInt32(value.MinimumHealthyPercent), Strategy: string(value.Strategy), BakeTimeInMinutes: aws.ToInt32(value.BakeTimeInMinutes)}
	if value.DeploymentCircuitBreaker != nil {
		cfg.DeploymentCircuitBreaker = &ecscfg.DeploymentCircuitBreakerConfig{Enable: value.DeploymentCircuitBreaker.Enable, Rollback: value.DeploymentCircuitBreaker.Rollback}
	}
	if value.Alarms != nil {
		for _, name := range value.Alarms.AlarmNames {
			cfg.Alarms = append(cfg.Alarms, ecscfg.DeploymentAlarmConfig{Name: name, Enable: value.Alarms.Enable, Rollback: value.Alarms.Rollback})
		}
	}
	return cfg
}

func serviceConnectConfigFromAWS(value *types.ServiceConnectConfiguration) *ecscfg.ServiceConnectConfig {
	cfg := &ecscfg.ServiceConnectConfig{Enabled: value.Enabled, Namespace: aws.ToString(value.Namespace)}
	for _, service := range value.Services {
		item := ecscfg.ServiceConnectServiceConfig{PortName: aws.ToString(service.PortName), DiscoveryName: aws.ToString(service.DiscoveryName), IngressPortOverride: aws.ToInt32(service.IngressPortOverride)}
		for _, alias := range service.ClientAliases {
			item.ClientAliases = append(item.ClientAliases, ecscfg.ServiceConnectClientAliasConfig{DNSName: aws.ToString(alias.DnsName), Port: aws.ToInt32(alias.Port)})
		}
		cfg.Services = append(cfg.Services, item)
	}
	return cfg
}

func (c *Client) serviceAutoScalingConfig(ctx context.Context, cluster, name string) (*ecscfg.ServiceAutoScalingConfig, error) {
	resourceID := fmt.Sprintf("service/%s/%s", cluster, name)
	targets, err := c.autoscaling.DescribeScalableTargets(ctx, &applicationautoscaling.DescribeScalableTargetsInput{ServiceNamespace: applicationautoscalingTypes.ServiceNamespaceEcs, ScalableDimension: applicationautoscalingTypes.ScalableDimensionECSServiceDesiredCount, ResourceIds: []string{resourceID}})
	if err != nil {
		return nil, fmt.Errorf("describing imported service auto scaling: %w", err)
	}
	if len(targets.ScalableTargets) == 0 {
		return nil, nil
	}
	cfg := &ecscfg.ServiceAutoScalingConfig{MinCapacity: aws.ToInt32(targets.ScalableTargets[0].MinCapacity), MaxCapacity: aws.ToInt32(targets.ScalableTargets[0].MaxCapacity)}
	policies, err := c.autoscaling.DescribeScalingPolicies(ctx, &applicationautoscaling.DescribeScalingPoliciesInput{ServiceNamespace: applicationautoscalingTypes.ServiceNamespaceEcs, ScalableDimension: applicationautoscalingTypes.ScalableDimensionECSServiceDesiredCount, ResourceId: aws.String(resourceID)})
	if err != nil {
		return nil, fmt.Errorf("describing imported service scaling policy: %w", err)
	}
	for _, policy := range policies.ScalingPolicies {
		if configuration := policy.TargetTrackingScalingPolicyConfiguration; configuration != nil {
			cfg.TargetValue = aws.ToFloat64(configuration.TargetValue)
			if configuration.PredefinedMetricSpecification != nil && configuration.PredefinedMetricSpecification.PredefinedMetricType == applicationautoscalingTypes.MetricTypeECSServiceAverageMemoryUtilization {
				cfg.Metric = "Memory"
			}
			break
		}
	}
	return cfg, nil
}

func clusterNameFromARN(value string) string {
	if index := strings.LastIndex(value, "/"); index >= 0 {
		return value[index+1:]
	}
	return value
}

// toECSTags converts a map of string tags to ECS Tag types.
func toECSTags(tags map[string]string) []types.Tag {
	result := make([]types.Tag, 0, len(tags))
	for k, v := range tags {
		k, v := k, v
		result = append(result, types.Tag{Key: aws.String(k), Value: aws.String(v)})
	}
	return result
}

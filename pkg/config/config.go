package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// MaxConfigFileBytes caps local YAML/JSON config reads to prevent OOM on malformed files.
const MaxConfigFileBytes = 10 * 1024 * 1024 // 10 MiB

var validClusterNameRe = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,255}$`)

// ValidateClusterName checks that an ECS cluster name contains only characters
// permitted by Amazon ECS (letters, numbers, hyphens, underscores, 1-255 chars).
func ValidateClusterName(name string) error {
	if !validClusterNameRe.MatchString(name) {
		return fmt.Errorf("invalid cluster name %q: must be 1-255 characters matching [a-zA-Z0-9_-]", name)
	}
	return nil
}

// ReadFileBounded reads up to maxBytes from path, returning an error if the file exceeds the limit.
func ReadFileBounded(path string, maxBytes int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("file %q exceeds maximum allowed size of %d bytes", path, maxBytes)
	}
	return data, nil
}

func unmarshalYAMLStrict(data []byte, out any) error {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(out); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

var secretKeyPatterns = []string{
	"PASSWORD",
	"PASSWD",
	"SECRET",
	"TOKEN",
	"API_KEY",
	"APIKEY",
	"PRIVATE_KEY",
	"ACCESS_KEY",
	"CREDENTIAL",
	"AUTH_KEY",
}

// DetectSuspiciousEnvKeys returns environment variable keys that appear to hold
// plaintext secrets rather than references to Secrets Manager / SSM Parameter Store.
func DetectSuspiciousEnvKeys(env map[string]string) []string {
	var flagged []string
	for k := range env {
		upper := strings.ToUpper(k)
		for _, pat := range secretKeyPatterns {
			if strings.Contains(upper, pat) {
				flagged = append(flagged, k)
				break
			}
		}
	}
	return flagged
}

func warnPlaintextSecrets(env map[string]string, source string) {
	flagged := DetectSuspiciousEnvKeys(env)
	if len(flagged) == 0 {
		return
	}
	fmt.Fprintf(os.Stderr, "Warning: %s defines potentially sensitive plaintext environment key(s) (%s). Prefer 'secrets' with AWS Secrets Manager or SSM Parameter Store ARNs; plaintext environment variables are also stored in remote state.\n", source, strings.Join(flagged, ", "))
}

// ClusterConfig represents the YAML config for creating an ECS cluster.
//
// Example cluster.yaml:
//
//	name: my-cluster
//	region: us-east-1
//	capacityProviders:
//	  - FARGATE
//	  - FARGATE_SPOT
//	tags:
//	  env: production
//	  team: platform
type ClusterConfig struct {
	Name                            string                           `yaml:"name"`
	Region                          string                           `yaml:"region"`
	CapacityProviders               []string                         `yaml:"capacityProviders"`
	DefaultCapacityProviderStrategy []CapacityProviderStrategyConfig `yaml:"defaultCapacityProviderStrategy"`
	ServiceConnectDefaultsNamespace string                           `yaml:"serviceConnectDefaultsNamespace"`
	Tags                            map[string]string                `yaml:"tags"`
}

// NetworkConfig holds VPC networking settings for a service.
type NetworkConfig struct {
	Subnets        []string `yaml:"subnets"`
	SecurityGroups []string `yaml:"securityGroups"`
	AssignPublicIP string   `yaml:"assignPublicIp"` // ENABLED | DISABLED
}

type CapacityProviderStrategyConfig struct {
	CapacityProvider string `yaml:"capacityProvider"`
	Weight           int32  `yaml:"weight"`
	Base             int32  `yaml:"base"`
}

type DeploymentControllerConfig struct {
	Type string `yaml:"type"`
}
type DeploymentCircuitBreakerConfig struct {
	Enable   bool `yaml:"enable"`
	Rollback bool `yaml:"rollback"`
}
type DeploymentAlarmConfig struct {
	Name     string `yaml:"name"`
	Enable   bool   `yaml:"enable"`
	Rollback bool   `yaml:"rollback"`
}
type DeploymentConfigurationConfig struct {
	MaximumPercent           int32                           `yaml:"maximumPercent"`
	MinimumHealthyPercent    int32                           `yaml:"minimumHealthyPercent"`
	DeploymentCircuitBreaker *DeploymentCircuitBreakerConfig `yaml:"deploymentCircuitBreaker"`
	Alarms                   []DeploymentAlarmConfig         `yaml:"alarms"`
	Strategy                 string                          `yaml:"strategy"`
	BakeTimeInMinutes        int32                           `yaml:"bakeTimeInMinutes"`
}
type LoadBalancerConfig struct {
	TargetGroupARN string `yaml:"targetGroupArn"`
	ContainerName  string `yaml:"containerName"`
	ContainerPort  int32  `yaml:"containerPort"`
}
type ServiceRegistryConfig struct {
	RegistryARN   string `yaml:"registryArn"`
	Port          int32  `yaml:"port"`
	ContainerName string `yaml:"containerName"`
	ContainerPort int32  `yaml:"containerPort"`
}
type PlacementConstraintConfig struct {
	Type       string `yaml:"type"`
	Expression string `yaml:"expression"`
}
type PlacementStrategyConfig struct {
	Type  string `yaml:"type"`
	Field string `yaml:"field"`
}

type ServiceConnectClientAliasConfig struct {
	DNSName string `yaml:"dnsName"`
	Port    int32  `yaml:"port"`
}
type ServiceConnectServiceConfig struct {
	PortName            string                            `yaml:"portName"`
	DiscoveryName       string                            `yaml:"discoveryName"`
	IngressPortOverride int32                             `yaml:"ingressPortOverride"`
	ClientAliases       []ServiceConnectClientAliasConfig `yaml:"clientAliases"`
}
type ServiceConnectConfig struct {
	Enabled   bool                          `yaml:"enabled"`
	Namespace string                        `yaml:"namespace"`
	Services  []ServiceConnectServiceConfig `yaml:"services"`
}
type ServiceAutoScalingConfig struct {
	MinCapacity int32   `yaml:"minCapacity"`
	MaxCapacity int32   `yaml:"maxCapacity"`
	Metric      string  `yaml:"metric"`
	TargetValue float64 `yaml:"targetValue"`
}

// ExpressServiceConfig describes an ECS Express Mode web service. ECS creates
// and manages the supporting load balancer, URL, scaling, logs, and alarms.
type ExpressServiceConfig struct {
	ServiceName           string                              `yaml:"serviceName"`
	Cluster               string                              `yaml:"cluster"`
	InfrastructureRoleARN string                              `yaml:"infrastructureRoleArn"`
	ExecutionRoleARN      string                              `yaml:"executionRoleArn"`
	TaskRoleARN           string                              `yaml:"taskRoleArn"`
	TaskDefinitionARN     string                              `yaml:"taskDefinitionArn"`
	Image                 string                              `yaml:"image"`
	ContainerPort         int32                               `yaml:"containerPort"`
	Command               []string                            `yaml:"command"`
	Environment           map[string]string                   `yaml:"environment"`
	Secrets               map[string]string                   `yaml:"secrets"`
	AWSLogsConfiguration  *ExpressAWSLogsConfig               `yaml:"awsLogsConfiguration"`
	RepositoryCredentials *ExpressRepositoryCredentialsConfig `yaml:"repositoryCredentials"`
	CPU                   string                              `yaml:"cpu"`
	Memory                string                              `yaml:"memory"`
	CPUArchitecture       string                              `yaml:"cpuArchitecture"`
	HealthCheckPath       string                              `yaml:"healthCheckPath"`
	Subnets               []string                            `yaml:"subnets"`
	SecurityGroups        []string                            `yaml:"securityGroups"`
	MinTaskCount          int32                               `yaml:"minTaskCount"`
	MaxTaskCount          int32                               `yaml:"maxTaskCount"`
	ScalingMetric         string                              `yaml:"scalingMetric"`
	ScalingTargetValue    int32                               `yaml:"scalingTargetValue"`
	Tags                  map[string]string                   `yaml:"tags"`
}

type ExpressAWSLogsConfig struct {
	LogGroup        string `yaml:"logGroup"`
	LogStreamPrefix string `yaml:"logStreamPrefix"`
}

type ExpressRepositoryCredentialsConfig struct {
	CredentialsParameter string `yaml:"credentialsParameter"`
}

// ServiceConfig represents the YAML config for creating an ECS service.
//
// Example service.yaml:
//
//	name: my-service
//	cluster: my-cluster
//	taskDefinition: my-task:3
//	launchType: FARGATE        # FARGATE | EC2
//	desiredCount: 2
//	network:
//	  subnets:
//	    - subnet-abc123
//	  securityGroups:
//	    - sg-abc123
//	  assignPublicIp: ENABLED
//	tags:
//	  env: production
type ServiceConfig struct {
	Name                          string                           `yaml:"name"`
	Cluster                       string                           `yaml:"cluster"`
	TaskDefinition                string                           `yaml:"taskDefinition"`
	LaunchType                    string                           `yaml:"launchType"`
	LaunchTypeConfigured          bool                             `yaml:"-"`
	SchedulingStrategy            string                           `yaml:"schedulingStrategy"`
	DesiredCount                  int32                            `yaml:"desiredCount"`
	DesiredCountConfigured        bool                             `yaml:"-"`
	NetworkConfig                 *NetworkConfig                   `yaml:"network"`
	Tags                          map[string]string                `yaml:"tags"`
	CapacityProviderStrategy      []CapacityProviderStrategyConfig `yaml:"capacityProviderStrategy"`
	DeploymentController          *DeploymentControllerConfig      `yaml:"deploymentController"`
	DeploymentConfiguration       *DeploymentConfigurationConfig   `yaml:"deploymentConfiguration"`
	LoadBalancers                 []LoadBalancerConfig             `yaml:"loadBalancers"`
	ServiceRegistries             []ServiceRegistryConfig          `yaml:"serviceRegistries"`
	HealthCheckGracePeriodSeconds int32                            `yaml:"healthCheckGracePeriodSeconds"`
	HealthCheckGraceConfigured    bool                             `yaml:"-"`
	EnableExecuteCommand          *bool                            `yaml:"enableExecuteCommand"`
	EnableECSManagedTags          *bool                            `yaml:"enableECSManagedTags"`
	PropagateTags                 string                           `yaml:"propagateTags"`
	PlatformVersion               string                           `yaml:"platformVersion"`
	PlacementConstraints          []PlacementConstraintConfig      `yaml:"placementConstraints"`
	PlacementStrategy             []PlacementStrategyConfig        `yaml:"placementStrategy"`
	ServiceConnect                *ServiceConnectConfig            `yaml:"serviceConnect"`
	AutoScaling                   *ServiceAutoScalingConfig        `yaml:"autoScaling"`
	GatewayConnector              *GatewayConnectorConfig          `yaml:"gatewayConnector"`
}

// MarshalYAML preserves the distinction between omitted settings and explicit
// zero values such as desiredCount: 0 or a zero health-check grace period.
func (cfg ServiceConfig) MarshalYAML() (any, error) {
	type serviceConfigAlias ServiceConfig
	data, err := yaml.Marshal(serviceConfigAlias(cfg))
	if err != nil {
		return nil, err
	}
	var fields map[string]any
	if err := yaml.Unmarshal(data, &fields); err != nil {
		return nil, err
	}
	if cfg.DesiredCountConfigured || cfg.DesiredCount != 0 {
		fields["desiredCount"] = cfg.DesiredCount
	} else {
		delete(fields, "desiredCount")
	}
	if cfg.LaunchTypeConfigured || cfg.LaunchType != "" {
		fields["launchType"] = cfg.LaunchType
	} else {
		delete(fields, "launchType")
	}
	if cfg.HealthCheckGraceConfigured || cfg.HealthCheckGracePeriodSeconds != 0 {
		fields["healthCheckGracePeriodSeconds"] = cfg.HealthCheckGracePeriodSeconds
	} else {
		delete(fields, "healthCheckGracePeriodSeconds")
	}
	return fields, nil
}

// DetectResourceType reads a YAML file and returns "cluster", "service",
// "express-service", or "gateway" based on which fields are present.
func DetectResourceType(path string) (string, error) {
	data, err := ReadFileBounded(path, MaxConfigFileBytes)
	if err != nil {
		return "", fmt.Errorf("reading file %q: %w", path, err)
	}

	var raw map[string]interface{}
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return "", fmt.Errorf("parsing file %q: %w", path, err)
	}

	if _, ok := raw["serviceName"]; ok {
		return "express-service", nil
	}
	if _, ok := raw["cluster"]; ok {
		return "service", nil
	}
	if _, ok := raw["infrastructureRoleArn"]; ok {
		return "gateway", nil
	}
	if _, ok := raw["configuration"]; ok {
		return "gateway", nil
	}
	if _, ok := raw["deletionProtection"]; ok {
		return "gateway", nil
	}
	if _, ok := raw["clusters"]; ok {
		return "gateway", nil
	}
	if kind, ok := raw["kind"].(string); ok && strings.EqualFold(kind, "gateway") {
		return "gateway", nil
	}
	if _, ok := raw["name"]; ok {
		return "cluster", nil
	}
	return "", fmt.Errorf("cannot detect resource type in %q — file must identify a cluster, service, express-service, or gateway", path)
}

// LoadClusterConfig reads and parses a cluster YAML config file.
func LoadClusterConfig(path string) (*ClusterConfig, error) {
	data, err := ReadFileBounded(path, MaxConfigFileBytes)
	if err != nil {
		return nil, fmt.Errorf("reading config file %q: %w", path, err)
	}

	var cfg ClusterConfig
	if err := unmarshalYAMLStrict(data, &cfg); err != nil {
		return nil, fmt.Errorf("parsing config file %q: %w", path, err)
	}

	if cfg.Name == "" {
		return nil, fmt.Errorf("config file %q: 'name' is required", path)
	}
	if err := ValidateClusterName(cfg.Name); err != nil {
		return nil, fmt.Errorf("config file %q: %w", path, err)
	}

	return &cfg, nil
}

// LoadServiceConfig reads and parses a service YAML config file.
func LoadServiceConfig(path string) (*ServiceConfig, error) {
	data, err := ReadFileBounded(path, MaxConfigFileBytes)
	if err != nil {
		return nil, fmt.Errorf("reading config file %q: %w", path, err)
	}
	cfg, err := DecodeServiceConfig(data)
	if err != nil {
		return nil, fmt.Errorf("config file %q: %w", path, err)
	}
	return cfg, nil
}

// DecodeServiceConfig parses a service configuration and preserves which
// zero-valued fields were explicitly present in the YAML.
func DecodeServiceConfig(data []byte) (*ServiceConfig, error) {
	var cfg ServiceConfig
	if err := unmarshalYAMLStrict(data, &cfg); err != nil {
		return nil, fmt.Errorf("parsing service config: %w", err)
	}
	var fields map[string]yaml.Node
	if err := yaml.Unmarshal(data, &fields); err != nil {
		return nil, fmt.Errorf("parsing service config: %w", err)
	}
	_, cfg.DesiredCountConfigured = fields["desiredCount"]
	_, cfg.HealthCheckGraceConfigured = fields["healthCheckGracePeriodSeconds"]
	_, cfg.LaunchTypeConfigured = fields["launchType"]

	if cfg.Name == "" {
		return nil, fmt.Errorf("service config: 'name' is required")
	}
	if cfg.Cluster == "" {
		return nil, fmt.Errorf("service config: 'cluster' is required")
	}
	if cfg.TaskDefinition == "" {
		return nil, fmt.Errorf("service config: 'taskDefinition' is required")
	}
	if cfg.LaunchType != "" && cfg.LaunchType != "FARGATE" && cfg.LaunchType != "EC2" && cfg.LaunchType != "EXTERNAL" {
		return nil, fmt.Errorf("service config: launchType must be FARGATE, EC2, or EXTERNAL")
	}
	if cfg.SchedulingStrategy == "" {
		cfg.SchedulingStrategy = "REPLICA"
	}
	if cfg.SchedulingStrategy != "REPLICA" && cfg.SchedulingStrategy != "DAEMON" {
		return nil, fmt.Errorf("service config: schedulingStrategy must be REPLICA or DAEMON")
	}
	if cfg.SchedulingStrategy == "DAEMON" && cfg.DesiredCount > 0 {
		return nil, fmt.Errorf("service config: desiredCount cannot be set for DAEMON services")
	}
	if cfg.SchedulingStrategy == "DAEMON" && cfg.AutoScaling != nil {
		return nil, fmt.Errorf("service config: autoScaling cannot be configured for DAEMON services")
	}
	if cfg.NetworkConfig != nil {
		if cfg.NetworkConfig.AssignPublicIP != "" && cfg.NetworkConfig.AssignPublicIP != "ENABLED" && cfg.NetworkConfig.AssignPublicIP != "DISABLED" {
			return nil, fmt.Errorf("service config: network.assignPublicIp must be ENABLED or DISABLED")
		}
	}
	if cfg.PropagateTags != "" && cfg.PropagateTags != "TASK_DEFINITION" && cfg.PropagateTags != "SERVICE" && cfg.PropagateTags != "NONE" {
		return nil, fmt.Errorf("service config: propagateTags must be TASK_DEFINITION, SERVICE, or NONE")
	}
	if cfg.DeploymentController != nil && cfg.DeploymentController.Type != "" &&
		cfg.DeploymentController.Type != "ECS" && cfg.DeploymentController.Type != "CODE_DEPLOY" && cfg.DeploymentController.Type != "EXTERNAL" {
		return nil, fmt.Errorf("service config: deploymentController.type must be ECS, CODE_DEPLOY, or EXTERNAL")
	}
	if cfg.GatewayConnector != nil && cfg.GatewayConnector.HealthCheck != nil {
		proto := cfg.GatewayConnector.HealthCheck.Protocol
		if proto != "" && proto != "HTTP" && proto != "HTTPS" {
			return nil, fmt.Errorf("service config: gatewayConnector.healthCheck.protocol must be HTTP or HTTPS")
		}
	}
	if cfg.AutoScaling != nil {
		if cfg.AutoScaling.MinCapacity < 0 || cfg.AutoScaling.MaxCapacity <= 0 || cfg.AutoScaling.MinCapacity > cfg.AutoScaling.MaxCapacity {
			return nil, fmt.Errorf("service config: autoScaling requires 0 <= minCapacity <= maxCapacity and maxCapacity > 0")
		}
		if cfg.AutoScaling.TargetValue < 0 {
			return nil, fmt.Errorf("service config: autoScaling.targetValue must be positive")
		}
		metric := cfg.AutoScaling.Metric
		if metric != "" && metric != "CPU" && metric != "Memory" && metric != "cpu" && metric != "memory" {
			return nil, fmt.Errorf("service config: autoScaling.metric must be CPU or Memory")
		}
	}

	return &cfg, nil
}

// LoadExpressServiceConfig reads the configuration for an ECS Express Mode service.
func LoadExpressServiceConfig(path string) (*ExpressServiceConfig, error) {
	data, err := ReadFileBounded(path, MaxConfigFileBytes)
	if err != nil {
		return nil, fmt.Errorf("reading config file %q: %w", path, err)
	}
	var cfg ExpressServiceConfig
	if err := unmarshalYAMLStrict(data, &cfg); err != nil {
		return nil, fmt.Errorf("parsing config file %q: %w", path, err)
	}
	if cfg.ServiceName == "" {
		return nil, fmt.Errorf("config file %q: 'serviceName' is required", path)
	}
	if cfg.InfrastructureRoleARN == "" {
		return nil, fmt.Errorf("config file %q: 'infrastructureRoleArn' is required", path)
	}
	if cfg.TaskDefinitionARN == "" && cfg.Image == "" {
		return nil, fmt.Errorf("config file %q: either 'taskDefinitionArn' or 'image' is required", path)
	}
	if cfg.TaskDefinitionARN != "" && cfg.Image != "" {
		return nil, fmt.Errorf("config file %q: set either 'taskDefinitionArn' or 'image', not both", path)
	}
	if cfg.TaskDefinitionARN != "" && (cfg.ExecutionRoleARN != "" || cfg.TaskRoleARN != "" || cfg.CPU != "" || cfg.Memory != "" || cfg.CPUArchitecture != "" || cfg.Command != nil || cfg.Environment != nil || cfg.Secrets != nil || cfg.AWSLogsConfiguration != nil || cfg.RepositoryCredentials != nil || cfg.ContainerPort != 0) {
		return nil, fmt.Errorf("config file %q: taskDefinitionArn cannot be combined with task/container configuration fields", path)
	}
	if cfg.ContainerPort < 0 || cfg.ContainerPort > 65535 {
		return nil, fmt.Errorf("config file %q: containerPort must be between 1 and 65535", path)
	}
	if cfg.AWSLogsConfiguration != nil && (cfg.AWSLogsConfiguration.LogGroup == "" || cfg.AWSLogsConfiguration.LogStreamPrefix == "") {
		return nil, fmt.Errorf("config file %q: awsLogsConfiguration requires logGroup and logStreamPrefix", path)
	}
	if cfg.RepositoryCredentials != nil && cfg.RepositoryCredentials.CredentialsParameter == "" {
		return nil, fmt.Errorf("config file %q: repositoryCredentials.credentialsParameter is required", path)
	}
	if cfg.MinTaskCount < 0 || cfg.MaxTaskCount < 0 || (cfg.MaxTaskCount > 0 && cfg.MinTaskCount > cfg.MaxTaskCount) {
		return nil, fmt.Errorf("config file %q: scaling requires 0 <= minTaskCount <= maxTaskCount", path)
	}
	if cfg.ScalingTargetValue < 0 {
		return nil, fmt.Errorf("config file %q: scalingTargetValue cannot be negative", path)
	}
	if cfg.ScalingMetric != "" && cfg.ScalingMetric != "AVERAGE_CPU" && cfg.ScalingMetric != "AVERAGE_MEMORY" && cfg.ScalingMetric != "REQUEST_COUNT_PER_TARGET" {
		return nil, fmt.Errorf("config file %q: scalingMetric must be AVERAGE_CPU, AVERAGE_MEMORY, or REQUEST_COUNT_PER_TARGET", path)
	}
	warnPlaintextSecrets(cfg.Environment, fmt.Sprintf("express service config %q", path))
	return &cfg, nil
}

// GatewayConnectorConfig configures an ECS service connector to attach to a cluster's gateway.
type GatewayConnectorConfig struct {
	PortName    string                             `yaml:"portName"`
	HealthCheck *GatewayConnectorHealthCheckConfig `yaml:"healthCheck"`
}

// GatewayConnectorHealthCheckConfig configures custom health checks for a service gateway connector.
type GatewayConnectorHealthCheckConfig struct {
	Path                    string `yaml:"path"`
	Protocol                string `yaml:"protocol"` // HTTP or HTTPS
	IntervalSeconds         int32  `yaml:"intervalSeconds"`
	TimeoutSeconds          int32  `yaml:"timeoutSeconds"`
	HealthyThresholdCount   int32  `yaml:"healthyThresholdCount"`
	UnhealthyThresholdCount int32  `yaml:"unhealthyThresholdCount"`
}

// GatewayConfig represents the configuration for an Amazon ECS Gateway.
type GatewayConfig struct {
	Kind                  string                      `yaml:"kind,omitempty"`
	Name                  string                      `yaml:"name"`
	InfrastructureRoleARN string                      `yaml:"infrastructureRoleArn"`
	DeletionProtection    *bool                       `yaml:"deletionProtection"`
	Configuration         *GatewayConfigurationConfig `yaml:"configuration"`
	Clusters              []string                    `yaml:"clusters"`
	Tags                  map[string]string           `yaml:"tags"`
}

// GatewayConfigurationConfig holds type-specific gateway configuration variants.
type GatewayConfigurationConfig struct {
	HostSharedAlb *HostSharedAlbConfig `yaml:"hostSharedAlb"`
}

// HostSharedAlbConfig configures a host-based shared Application Load Balancer gateway.
type HostSharedAlbConfig struct {
	Scheme      string                   `yaml:"scheme"` // internet-facing or internal
	Network     *GatewayNetworkConfig    `yaml:"network"`
	MaxAlbCount int32                    `yaml:"maxAlbCount"`
	WebACLArn   string                   `yaml:"webACLArn"`
	AccessLogs  *GatewayAccessLogsConfig `yaml:"accessLogs"`
}

// GatewayNetworkConfig specifies network settings for gateway load balancers.
type GatewayNetworkConfig struct {
	Subnets              []string `yaml:"subnets"`
	InboundSecurityGroup string   `yaml:"inboundSecurityGroup"`
	IPAddressType        string   `yaml:"ipAddressType"` // ipv4 or dualstack
}

// GatewayAccessLogsConfig defines access logging settings for gateway load balancers.
type GatewayAccessLogsConfig struct {
	S3BucketName string `yaml:"s3BucketName"`
	S3Prefix     string `yaml:"s3Prefix"`
}

// LoadGatewayConfig reads and parses a gateway YAML config file.
func LoadGatewayConfig(path string) (*GatewayConfig, error) {
	data, err := ReadFileBounded(path, MaxConfigFileBytes)
	if err != nil {
		return nil, fmt.Errorf("reading config file %q: %w", path, err)
	}
	var cfg GatewayConfig
	if err := unmarshalYAMLStrict(data, &cfg); err != nil {
		return nil, fmt.Errorf("parsing config file %q: %w", path, err)
	}
	if cfg.Name == "" {
		return nil, fmt.Errorf("config file %q: 'name' is required", path)
	}
	if cfg.Configuration != nil && cfg.Configuration.HostSharedAlb != nil {
		alb := cfg.Configuration.HostSharedAlb
		if alb.Scheme != "" && alb.Scheme != "internet-facing" && alb.Scheme != "internal" {
			return nil, fmt.Errorf("config file %q: configuration.hostSharedAlb.scheme must be 'internet-facing' or 'internal'", path)
		}
		if alb.MaxAlbCount < 0 {
			return nil, fmt.Errorf("config file %q: configuration.hostSharedAlb.maxAlbCount cannot be negative", path)
		}
		if alb.Network != nil {
			if alb.Network.IPAddressType != "" && alb.Network.IPAddressType != "ipv4" && alb.Network.IPAddressType != "dualstack" {
				return nil, fmt.Errorf("config file %q: configuration.hostSharedAlb.network.ipAddressType must be 'ipv4' or 'dualstack'", path)
			}
		}
		if alb.AccessLogs != nil && alb.AccessLogs.S3Prefix != "" && alb.AccessLogs.S3BucketName == "" {
			return nil, fmt.Errorf("config file %q: configuration.hostSharedAlb.accessLogs.s3BucketName is required when s3Prefix is set", path)
		}
	}
	return &cfg, nil
}

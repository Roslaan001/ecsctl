package config

import (
	"os"
	"path/filepath"
	"testing"
)

// writeTemp writes content to a temp file and returns its path.
func writeTemp(t *testing.T, content string) string {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "*.yaml")
	if err != nil {
		t.Fatalf("creating temp file: %v", err)
	}
	if _, err := f.WriteString(content); err != nil {
		t.Fatalf("writing temp file: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("closing temp file: %v", err)
	}
	return f.Name()
}

// --- LoadClusterConfig ---

func TestLoadClusterConfig_Valid(t *testing.T) {
	yaml := `
name: my-cluster
region: eu-west-2
capacityProviders:
  - FARGATE
  - FARGATE_SPOT
tags:
  env: production
  team: platform
`
	path := writeTemp(t, yaml)
	cfg, err := LoadClusterConfig(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.Name != "my-cluster" {
		t.Errorf("Name: got %q, want %q", cfg.Name, "my-cluster")
	}
	if cfg.Region != "eu-west-2" {
		t.Errorf("Region: got %q, want %q", cfg.Region, "eu-west-2")
	}
	if len(cfg.CapacityProviders) != 2 {
		t.Errorf("CapacityProviders: got %d, want 2", len(cfg.CapacityProviders))
	}
	if cfg.Tags["env"] != "production" {
		t.Errorf("Tags[env]: got %q, want %q", cfg.Tags["env"], "production")
	}
}

func TestLoadClusterConfig_MissingName(t *testing.T) {
	path := writeTemp(t, "region: eu-west-2\n")
	_, err := LoadClusterConfig(path)
	if err == nil {
		t.Fatal("expected error for missing name, got nil")
	}
}

func TestLoadClusterConfig_FileNotFound(t *testing.T) {
	_, err := LoadClusterConfig(filepath.Join(t.TempDir(), "nonexistent.yaml"))
	if err == nil {
		t.Fatal("expected error for missing file, got nil")
	}
}

func TestLoadClusterConfig_InvalidYAML(t *testing.T) {
	path := writeTemp(t, "name: [unclosed")
	_, err := LoadClusterConfig(path)
	if err == nil {
		t.Fatal("expected error for invalid YAML, got nil")
	}
}

// --- LoadServiceConfig ---

func TestLoadServiceConfig_Valid(t *testing.T) {
	yaml := `
name: my-service
cluster: my-cluster
taskDefinition: my-task:3
launchType: FARGATE
desiredCount: 2
network:
  subnets:
    - subnet-abc123
  securityGroups:
    - sg-abc123
  assignPublicIp: ENABLED
`
	path := writeTemp(t, yaml)
	cfg, err := LoadServiceConfig(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.Name != "my-service" {
		t.Errorf("Name: got %q, want %q", cfg.Name, "my-service")
	}
	if cfg.Cluster != "my-cluster" {
		t.Errorf("Cluster: got %q, want %q", cfg.Cluster, "my-cluster")
	}
	if cfg.TaskDefinition != "my-task:3" {
		t.Errorf("TaskDefinition: got %q, want %q", cfg.TaskDefinition, "my-task:3")
	}
	if cfg.DesiredCount != 2 {
		t.Errorf("DesiredCount: got %d, want 2", cfg.DesiredCount)
	}
	if cfg.NetworkConfig == nil {
		t.Fatal("NetworkConfig should not be nil")
	}
	if len(cfg.NetworkConfig.Subnets) != 1 || cfg.NetworkConfig.Subnets[0] != "subnet-abc123" {
		t.Errorf("Subnets: got %v", cfg.NetworkConfig.Subnets)
	}
}

func TestLoadServiceConfig_OmittedFields(t *testing.T) {
	yaml := `
name: my-service
cluster: my-cluster
taskDefinition: my-task:1
`
	path := writeTemp(t, yaml)
	cfg, err := LoadServiceConfig(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Omitted fields stay unset so reconciliation does not change live values.
	if cfg.LaunchType != "" || cfg.LaunchTypeConfigured {
		t.Errorf("omitted LaunchType: got %q (configured=%t), want unset", cfg.LaunchType, cfg.LaunchTypeConfigured)
	}
	if cfg.DesiredCount != 0 || cfg.DesiredCountConfigured {
		t.Errorf("omitted DesiredCount: got %d (configured=%t), want unset", cfg.DesiredCount, cfg.DesiredCountConfigured)
	}
	if cfg.SchedulingStrategy != "REPLICA" {
		t.Errorf("SchedulingStrategy default: got %q, want REPLICA", cfg.SchedulingStrategy)
	}
}

func TestLoadServiceConfig_DaemonScheduling(t *testing.T) {
	path := writeTemp(t, "name: agent\ncluster: prod\ntaskDefinition: agent:1\nschedulingStrategy: DAEMON\n")
	cfg, err := LoadServiceConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SchedulingStrategy != "DAEMON" || cfg.DesiredCount != 0 {
		t.Fatalf("daemon service config = %#v", cfg)
	}
}

func TestLoadServiceConfig_RejectsDaemonDesiredCountAndScaling(t *testing.T) {
	for _, input := range []string{
		"name: agent\ncluster: prod\ntaskDefinition: agent:1\nschedulingStrategy: DAEMON\ndesiredCount: 1\n",
		"name: agent\ncluster: prod\ntaskDefinition: agent:1\nschedulingStrategy: DAEMON\nautoScaling:\n  minCapacity: 0\n  maxCapacity: 2\n",
	} {
		if _, err := LoadServiceConfig(writeTemp(t, input)); err == nil {
			t.Fatalf("expected invalid daemon config to fail: %s", input)
		}
	}
}

func TestLoadServiceConfig_MissingName(t *testing.T) {
	yaml := `
cluster: my-cluster
taskDefinition: my-task:1
`
	path := writeTemp(t, yaml)
	_, err := LoadServiceConfig(path)
	if err == nil {
		t.Fatal("expected error for missing name, got nil")
	}
}

func TestLoadServiceConfig_MissingCluster(t *testing.T) {
	yaml := `
name: my-service
taskDefinition: my-task:1
`
	path := writeTemp(t, yaml)
	_, err := LoadServiceConfig(path)
	if err == nil {
		t.Fatal("expected error for missing cluster, got nil")
	}
}

func TestLoadServiceConfig_MissingTaskDefinition(t *testing.T) {
	yaml := `
name: my-service
cluster: my-cluster
`
	path := writeTemp(t, yaml)
	_, err := LoadServiceConfig(path)
	if err == nil {
		t.Fatal("expected error for missing taskDefinition, got nil")
	}
}

func TestLoadServiceConfig_AutoScaling(t *testing.T) {
	path := writeTemp(t, "name: web\ncluster: prod\ntaskDefinition: web:1\nautoScaling:\n  minCapacity: 2\n  maxCapacity: 8\n  metric: Memory\n  targetValue: 70\n")
	cfg, err := LoadServiceConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AutoScaling == nil || cfg.AutoScaling.MinCapacity != 2 || cfg.AutoScaling.MaxCapacity != 8 || cfg.AutoScaling.Metric != "Memory" {
		t.Fatalf("autoScaling config not loaded: %#v", cfg.AutoScaling)
	}
}

func TestLoadServiceConfig_RejectsInvalidAutoScalingRange(t *testing.T) {
	path := writeTemp(t, "name: web\ncluster: prod\ntaskDefinition: web:1\nautoScaling:\n  minCapacity: 9\n  maxCapacity: 2\n")
	if _, err := LoadServiceConfig(path); err == nil {
		t.Fatal("expected invalid capacity range to fail")
	}
}

func TestLoadExpressServiceConfig_ImageService(t *testing.T) {
	path := writeTemp(t, "serviceName: api\ninfrastructureRoleArn: arn:aws:iam::123456789012:role/express\nimage: nginx:latest\ncontainerPort: 8080\nscalingMetric: AVERAGE_CPU\n")
	cfg, err := LoadExpressServiceConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ServiceName != "api" || cfg.Image != "nginx:latest" || cfg.ContainerPort != 8080 {
		t.Fatalf("Express config not loaded: %#v", cfg)
	}
}

func TestLoadExpressServiceConfig_RequiresExactlyOneImageOrTaskDefinition(t *testing.T) {
	for _, content := range []string{
		"serviceName: api\ninfrastructureRoleArn: role\n",
		"serviceName: api\ninfrastructureRoleArn: role\nimage: nginx\ntaskDefinitionArn: arn:aws:ecs:task-definition/api:1\n",
	} {
		if _, err := LoadExpressServiceConfig(writeTemp(t, content)); err == nil {
			t.Fatalf("expected invalid Express config to fail: %s", content)
		}
	}
}

func TestLoadGatewayConfig(t *testing.T) {
	yaml := `name: my-gateway
infrastructureRoleArn: arn:aws:iam::123456789012:role/ecsInfrastructureRoleForGateways
deletionProtection: true
clusters:
  - prod-cluster
configuration:
  hostSharedAlb:
    scheme: internet-facing
    maxAlbCount: 5
    network:
      subnets:
        - subnet-12345
      inboundSecurityGroup: sg-12345
      ipAddressType: dualstack
tags:
  Environment: Production
`
	path := writeTemp(t, yaml)
	cfg, err := LoadGatewayConfig(path)
	if err != nil {
		t.Fatalf("LoadGatewayConfig failed: %v", err)
	}
	if cfg.Name != "my-gateway" {
		t.Errorf("expected name 'my-gateway', got %q", cfg.Name)
	}
	if cfg.InfrastructureRoleARN != "arn:aws:iam::123456789012:role/ecsInfrastructureRoleForGateways" {
		t.Errorf("unexpected infra role arn: %q", cfg.InfrastructureRoleARN)
	}
	if cfg.DeletionProtection == nil || !*cfg.DeletionProtection {
		t.Errorf("expected deletionProtection true")
	}
	if len(cfg.Clusters) != 1 || cfg.Clusters[0] != "prod-cluster" {
		t.Errorf("unexpected clusters: %v", cfg.Clusters)
	}
	if cfg.Configuration == nil || cfg.Configuration.HostSharedAlb == nil {
		t.Fatalf("expected HostSharedAlb config")
	}
	if cfg.Configuration.HostSharedAlb.Scheme != "internet-facing" {
		t.Errorf("expected scheme 'internet-facing', got %q", cfg.Configuration.HostSharedAlb.Scheme)
	}
}

func TestLoadGatewayConfig_OptionalRole(t *testing.T) {
	yaml := `name: my-gateway
clusters:
  - prod-cluster
`
	path := writeTemp(t, yaml)
	cfg, err := LoadGatewayConfig(path)
	if err != nil {
		t.Fatalf("LoadGatewayConfig failed: %v", err)
	}
	if cfg.Name != "my-gateway" {
		t.Errorf("expected name 'my-gateway', got %q", cfg.Name)
	}
	if cfg.InfrastructureRoleARN != "" {
		t.Errorf("expected empty infra role ARN, got %q", cfg.InfrastructureRoleARN)
	}
}

func TestLoadServiceConfig_GatewayConnector(t *testing.T) {
	yaml := `name: web
cluster: prod
taskDefinition: web:1
gatewayConnector:
  portName: http
  healthCheck:
    path: /healthz
    protocol: HTTP
    intervalSeconds: 15
    timeoutSeconds: 5
    healthyThresholdCount: 2
    unhealthyThresholdCount: 3
`
	path := writeTemp(t, yaml)
	cfg, err := LoadServiceConfig(path)
	if err != nil {
		t.Fatalf("LoadServiceConfig failed: %v", err)
	}
	if cfg.GatewayConnector == nil {
		t.Fatalf("expected GatewayConnector to be loaded")
	}
	if cfg.GatewayConnector.PortName != "http" {
		t.Errorf("expected portName 'http', got %q", cfg.GatewayConnector.PortName)
	}
	if cfg.GatewayConnector.HealthCheck == nil || cfg.GatewayConnector.HealthCheck.Path != "/healthz" {
		t.Errorf("unexpected health check config: %+v", cfg.GatewayConnector.HealthCheck)
	}
}

func TestDetectResourceType(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		expected string
	}{
		{"cluster", "name: my-cluster\nregion: us-east-1\n", "cluster"},
		{"service", "name: my-service\ncluster: my-cluster\n", "service"},
		{"express-service", "serviceName: my-express\ninfrastructureRoleArn: arn:aws:iam::123:role/role\n", "express-service"},
		{"gateway-deletionProtection", "name: my-gw\ndeletionProtection: true\n", "gateway"},
		{"gateway-clusters", "name: my-gw\nclusters:\n  - c1\n", "gateway"},
		{"gateway-kind", "name: my-gw\nkind: gateway\n", "gateway"},
		{"gateway-configuration", "name: my-gw\nconfiguration:\n  hostSharedAlb:\n    scheme: internal\n", "gateway"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writeTemp(t, tt.content)
			res, err := DetectResourceType(path)
			if err != nil {
				t.Fatalf("unexpected error detecting resource type: %v", err)
			}
			if res != tt.expected {
				t.Errorf("expected %q, got %q", tt.expected, res)
			}
		})
	}

	t.Run("unrecognized resource returns error", func(t *testing.T) {
		path := writeTemp(t, "foo: bar\nbaz: qux\n")
		_, err := DetectResourceType(path)
		if err == nil {
			t.Fatal("expected error detecting unrecognized resource, got nil")
		}
	})
}

func TestStrictDecodingRejectsUnknownFields(t *testing.T) {
	if _, err := LoadClusterConfig(writeTemp(t, "name: prod\nunknownField: 123\n")); err == nil {
		t.Errorf("expected LoadClusterConfig to reject unknown field")
	}
	if _, err := LoadServiceConfig(writeTemp(t, "name: api\ncluster: prod\ntaskDefinition: api:1\nenableExecCommand: true\n")); err == nil {
		t.Errorf("expected LoadServiceConfig to reject misspelled security field")
	}
	if _, err := LoadGatewayConfig(writeTemp(t, "name: gw\ndeletionProtecton: true\n")); err == nil {
		t.Errorf("expected LoadGatewayConfig to reject misspelled security field")
	}
	if _, err := LoadExpressServiceConfig(writeTemp(t, "serviceName: api\ninfrastructureRoleArn: role\nimage: nginx\nunknownOpt: true\n")); err == nil {
		t.Errorf("expected LoadExpressServiceConfig to reject unknown field")
	}
}

func TestConfigEnumAndNameValidation(t *testing.T) {
	if _, err := LoadClusterConfig(writeTemp(t, "name: bad$(whoami)\n")); err == nil {
		t.Errorf("expected LoadClusterConfig to reject invalid cluster name")
	}
	if _, err := LoadServiceConfig(writeTemp(t, "name: api\ncluster: prod\ntaskDefinition: api:1\nnetwork:\n  assignPublicIp: MAYBE\n")); err == nil {
		t.Errorf("expected LoadServiceConfig to reject invalid assignPublicIp")
	}
	if _, err := LoadGatewayConfig(writeTemp(t, "name: gw\nconfiguration:\n  hostSharedAlb:\n    scheme: public\n")); err == nil {
		t.Errorf("expected LoadGatewayConfig to reject invalid scheme")
	}
	if _, err := LoadGatewayConfig(writeTemp(t, "name: gw\nconfiguration:\n  hostSharedAlb:\n    network:\n      ipAddressType: ipv6\n")); err == nil {
		t.Errorf("expected LoadGatewayConfig to reject invalid ipAddressType")
	}
}

func TestDetectSuspiciousEnvKeys(t *testing.T) {
	flagged := DetectSuspiciousEnvKeys(map[string]string{
		"LOG_LEVEL":   "info",
		"DB_PASSWORD": "secret",
		"API_KEY":     "123",
	})
	if len(flagged) != 2 {
		t.Errorf("expected 2 flagged keys, got %v", flagged)
	}
}

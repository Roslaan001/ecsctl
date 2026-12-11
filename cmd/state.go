package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	awscfg "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	s3types "github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
	ecsaws "github.com/roslaan001/ecsctl/pkg/aws"
	"github.com/roslaan001/ecsctl/pkg/config"
	"github.com/roslaan001/ecsctl/pkg/localconfig"
	"github.com/roslaan001/ecsctl/pkg/state"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

// stateCmd is the parent for all "state" subcommands.
var stateCmd = &cobra.Command{
	Use:   "state",
	Short: "Manage ecsctl remote state",
}

var (
	stateUnlockForce  bool
	stateUnlockLockID string
	stateUnlockYes    bool
)

var stateUnlockCmd = &cobra.Command{
	Use:   "unlock",
	Short: "Force-remove a stale state lock",
	Long:  "Remove the active context's state lock. Use only after confirming no ecsctl operation is still running against that context.",
	RunE: func(cmd *cobra.Command, args []string) (runErr error) {
		if !stateUnlockForce {
			return fmt.Errorf("refusing to remove a state lock without --force")
		}
		ctx := cmd.Context()
		localCfg, err := localconfig.Load()
		if err != nil {
			return err
		}
		ctxName, activeCtx, err := localCfg.GetActiveContext(stateContext)
		if err != nil {
			return err
		}
		backend, err := state.NewBackend(ctx, activeCtx.Bucket, activeCtx.Key, activeCtx.Region, activeCtx.Profile, activeCtx.KmsKeyID)
		if err != nil {
			return err
		}
		info, err := backend.LockInfo(ctx)
		if err != nil {
			return fmt.Errorf("reading lock info: %w", err)
		}
		if info == "not locked" {
			fmt.Println("No state lock is present.")
			return nil
		}
		if stateUnlockLockID == "" && !stateUnlockYes {
			if err := confirmDelete(cmd, "state lock for context", ctxName); err != nil {
				return err
			}
		}
		if err := backend.ForceUnlockWithID(ctx, stateUnlockLockID); err != nil {
			return fmt.Errorf("removing state lock held by %s: %w", info, err)
		}
		fmt.Printf("Removed state lock held by %s.\n", info)
		return nil
	},
}

// ---------- state init ----------

var (
	stateInitContext string
	stateInitBucket  string
	stateInitRegion  string
	stateInitProfile string
	stateInitKey     string
	stateInitKmsKey  string
)

type stateBucketHardener interface {
	PutBucketVersioning(ctx context.Context, params *s3.PutBucketVersioningInput, optFns ...func(*s3.Options)) (*s3.PutBucketVersioningOutput, error)
	PutPublicAccessBlock(ctx context.Context, params *s3.PutPublicAccessBlockInput, optFns ...func(*s3.Options)) (*s3.PutPublicAccessBlockOutput, error)
	PutBucketEncryption(ctx context.Context, params *s3.PutBucketEncryptionInput, optFns ...func(*s3.Options)) (*s3.PutBucketEncryptionOutput, error)
	GetBucketPolicy(ctx context.Context, params *s3.GetBucketPolicyInput, optFns ...func(*s3.Options)) (*s3.GetBucketPolicyOutput, error)
	PutBucketPolicy(ctx context.Context, params *s3.PutBucketPolicyInput, optFns ...func(*s3.Options)) (*s3.PutBucketPolicyOutput, error)
}

func awsPartitionForRegion(region string) string {
	switch {
	case strings.HasPrefix(region, "cn-"):
		return "aws-cn"
	case strings.HasPrefix(region, "us-gov-"):
		return "aws-us-gov"
	default:
		return "aws"
	}
}

func tlsOnlyBucketPolicy(bucket, region string) (string, error) {
	partition := awsPartitionForRegion(region)
	bucketARN := fmt.Sprintf("arn:%s:s3:::%s", partition, bucket)
	doc := map[string]any{
		"Version": "2012-10-17",
		"Statement": []map[string]any{
			{
				"Sid":       "DenyInsecureTransport",
				"Effect":    "Deny",
				"Principal": "*",
				"Action":    "s3:*",
				"Resource":  []string{bucketARN, bucketARN + "/*"},
				"Condition": map[string]any{
					"Bool": map[string]any{
						"aws:SecureTransport": "false",
					},
				},
			},
		},
	}
	b, err := json.Marshal(doc)
	if err != nil {
		return "", fmt.Errorf("marshalling TLS-only bucket policy: %w", err)
	}
	return string(b), nil
}

func isNoSuchBucketPolicy(err error) bool {
	var apiErr smithy.APIError
	return errors.As(err, &apiErr) && apiErr.ErrorCode() == "NoSuchBucketPolicy"
}

func hardenStateBucket(ctx context.Context, s3Client stateBucketHardener, bucket, region, kmsKeyID string, bucketCreated bool) error {
	// Enable versioning so state history is preserved
	if _, err := s3Client.PutBucketVersioning(ctx, &s3.PutBucketVersioningInput{
		Bucket: aws.String(bucket),
		VersioningConfiguration: &s3types.VersioningConfiguration{
			Status: s3types.BucketVersioningStatusEnabled,
		},
	}); err != nil {
		return fmt.Errorf("enabling versioning: %w", err)
	}
	fmt.Println("✓ Versioning enabled.")

	// Block all public access to the state bucket
	if _, err := s3Client.PutPublicAccessBlock(ctx, &s3.PutPublicAccessBlockInput{
		Bucket: aws.String(bucket),
		PublicAccessBlockConfiguration: &s3types.PublicAccessBlockConfiguration{
			BlockPublicAcls:       aws.Bool(true),
			IgnorePublicAcls:      aws.Bool(true),
			BlockPublicPolicy:     aws.Bool(true),
			RestrictPublicBuckets: aws.Bool(true),
		},
	}); err != nil {
		return fmt.Errorf("enabling S3 Public Access Block: %w", err)
	}
	fmt.Println("✓ Public Access Block enabled.")

	// Enforce default server-side encryption
	var sseRule s3types.ServerSideEncryptionRule
	if kmsKeyID != "" {
		sseRule = s3types.ServerSideEncryptionRule{
			ApplyServerSideEncryptionByDefault: &s3types.ServerSideEncryptionByDefault{
				SSEAlgorithm:   s3types.ServerSideEncryptionAwsKms,
				KMSMasterKeyID: aws.String(kmsKeyID),
			},
			BucketKeyEnabled: aws.Bool(true),
		}
	} else {
		sseRule = s3types.ServerSideEncryptionRule{
			ApplyServerSideEncryptionByDefault: &s3types.ServerSideEncryptionByDefault{
				SSEAlgorithm: s3types.ServerSideEncryptionAes256,
			},
		}
	}
	if _, err := s3Client.PutBucketEncryption(ctx, &s3.PutBucketEncryptionInput{
		Bucket: aws.String(bucket),
		ServerSideEncryptionConfiguration: &s3types.ServerSideEncryptionConfiguration{
			Rules: []s3types.ServerSideEncryptionRule{sseRule},
		},
	}); err != nil {
		return fmt.Errorf("enabling default bucket encryption: %w", err)
	}
	if kmsKeyID != "" {
		fmt.Println("✓ Default SSE-KMS encryption enabled.")
	} else {
		fmt.Println("✓ Default SSE-S3 encryption enabled.")
		fmt.Fprintln(os.Stderr, "Warning: state bucket initialized without --kms-key-id; consider configuring a customer-managed KMS key for sensitive state data.")
	}

	// Enforce TLS-only access (aws:SecureTransport)
	applyPolicy := bucketCreated
	if !bucketCreated {
		existing, err := s3Client.GetBucketPolicy(ctx, &s3.GetBucketPolicyInput{
			Bucket: aws.String(bucket),
		})
		if err != nil {
			if isNoSuchBucketPolicy(err) {
				applyPolicy = true
			} else {
				return fmt.Errorf("checking existing bucket policy: %w", err)
			}
		} else if existing != nil && !strings.Contains(aws.ToString(existing.Policy), "aws:SecureTransport") {
			fmt.Fprintf(os.Stderr, "Warning: existing bucket policy on s3://%s does not enforce aws:SecureTransport; add a Deny statement for insecure transport.\n", bucket)
		}
	}
	if applyPolicy {
		policy, err := tlsOnlyBucketPolicy(bucket, region)
		if err != nil {
			return err
		}
		if _, err := s3Client.PutBucketPolicy(ctx, &s3.PutBucketPolicyInput{
			Bucket: aws.String(bucket),
			Policy: aws.String(policy),
		}); err != nil {
			return fmt.Errorf("applying TLS-only bucket policy: %w", err)
		}
		fmt.Println("✓ TLS-only bucket policy enforced (aws:SecureTransport).")
	}

	return nil
}

var stateInitCmd = &cobra.Command{
	Use:   "init",
	Short: "Initialise a remote state backend (S3 bucket) and save it as a named context",
	Example: `  ecsctl state init --context prod --bucket my-ecsctl-prod-state --region eu-west-2
  ecsctl state init --context staging --bucket my-ecsctl-staging-state --region eu-west-1`,
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := cmd.Context()

		// Load AWS config
		var opts []func(*awscfg.LoadOptions) error
		opts = append(opts, awscfg.WithRegion(stateInitRegion))
		if stateInitProfile != "" {
			opts = append(opts, awscfg.WithSharedConfigProfile(stateInitProfile))
		}
		cfg, err := awscfg.LoadDefaultConfig(ctx, opts...)
		if err != nil {
			return fmt.Errorf("loading AWS config: %w", err)
		}
		s3Client := s3.NewFromConfig(cfg)

		// Create bucket if it doesn't already exist
		fmt.Printf("Checking bucket s3://%s...\n", stateInitBucket)
		bucketCreated := false
		_, err = s3Client.HeadBucket(ctx, &s3.HeadBucketInput{
			Bucket: aws.String(stateInitBucket),
		})
		if err != nil {
			// Bucket doesn't exist — create it
			fmt.Printf("Creating bucket s3://%s in %s...\n", stateInitBucket, stateInitRegion)
			createInput := &s3.CreateBucketInput{
				Bucket: aws.String(stateInitBucket),
			}
			// us-east-1 must NOT specify a LocationConstraint
			if stateInitRegion != "us-east-1" {
				createInput.CreateBucketConfiguration = &s3types.CreateBucketConfiguration{
					LocationConstraint: s3types.BucketLocationConstraint(stateInitRegion),
				}
			}
			if _, err := s3Client.CreateBucket(ctx, createInput); err != nil {
				return fmt.Errorf("creating bucket: %w", err)
			}
			bucketCreated = true
			fmt.Printf("✓ Bucket s3://%s created.\n", stateInitBucket)
		} else {
			fmt.Printf("✓ Bucket s3://%s already exists.\n", stateInitBucket)
		}

		if err := hardenStateBucket(ctx, s3Client, stateInitBucket, stateInitRegion, stateInitKmsKey, bucketCreated); err != nil {
			return err
		}

		// Default key prefix to the context name if not specified
		if stateInitKey == "" {
			stateInitKey = stateInitContext
		}

		// Save context to ~/.ecsctl/config.yaml
		localCfg, err := localconfig.Load()
		if err != nil {
			return fmt.Errorf("loading local config: %w", err)
		}

		localCfg.AddContext(stateInitContext, localconfig.Context{
			Bucket:   stateInitBucket,
			Region:   stateInitRegion,
			Key:      stateInitKey,
			Profile:  stateInitProfile,
			KmsKeyID: stateInitKmsKey,
		}, true)

		if err := localconfig.Save(localCfg); err != nil {
			return fmt.Errorf("saving local config: %w", err)
		}

		fmt.Printf("✓ Context %q saved to ~/.ecsctl/config.yaml\n", stateInitContext)
		fmt.Printf("✓ Active context set to %q\n", stateInitContext)
		return nil
	},
}

// ---------- state use-context ----------

var stateUseContextCmd = &cobra.Command{
	Use:     "use-context [name]",
	Short:   "Switch the active context",
	Args:    cobra.ExactArgs(1),
	Example: `  ecsctl state use-context staging`,
	RunE: func(cmd *cobra.Command, args []string) error {
		name := args[0]

		localCfg, err := localconfig.Load()
		if err != nil {
			return fmt.Errorf("loading local config: %w", err)
		}
		if _, ok := localCfg.Contexts[name]; !ok {
			return fmt.Errorf("context %q not found — run 'ecsctl state init --context %s' first", name, name)
		}

		localCfg.CurrentContext = name
		if err := localconfig.Save(localCfg); err != nil {
			return fmt.Errorf("saving local config: %w", err)
		}

		fmt.Printf("✓ Switched to context %q\n", name)
		return nil
	},
}

// ---------- state list-contexts ----------

var stateListContextsCmd = &cobra.Command{
	Use:     "list-contexts",
	Short:   "List all configured contexts",
	Example: `  ecsctl state list-contexts`,
	RunE: func(cmd *cobra.Command, args []string) error {
		localCfg, err := localconfig.Load()
		if err != nil {
			return fmt.Errorf("loading local config: %w", err)
		}
		if len(localCfg.Contexts) == 0 {
			fmt.Println("No contexts configured. Run 'ecsctl state init' to get started.")
			return nil
		}

		fmt.Printf("%-4s %-20s %-35s %-20s %s\n", "", "NAME", "BUCKET", "KEY PREFIX", "REGION")
		fmt.Println("--------------------------------------------------------------------------------")
		for name, ctx := range localCfg.Contexts {
			active := " "
			if name == localCfg.CurrentContext {
				active = "*"
			}
			fmt.Printf("%-4s %-20s %-35s %-20s %s\n", active, name, ctx.Bucket, ctx.Key, ctx.Region)
		}
		return nil
	},
}

// ---------- state import ----------

var (
	stateImportContext string
	stateImportCluster string
)

var stateImportCmd = &cobra.Command{
	Use:   "import [resource-type] [name]",
	Short: "Import an existing AWS resource into ecsctl state",
	Args:  cobra.ExactArgs(2),
	Example: `  ecsctl state import cluster my-cluster --region eu-west-2
  ecsctl state import service my-service --cluster my-cluster --region eu-west-2
  ecsctl state import express my-api --cluster my-cluster --region eu-west-2
  ecsctl state import gateway my-gateway --region eu-west-2`,
	RunE: func(cmd *cobra.Command, args []string) (runErr error) {
		resourceType := args[0]
		resourceName := args[1]
		ctx := context.Background()

		// Resolve context
		localCfg, err := localconfig.Load()
		if err != nil {
			return fmt.Errorf("loading local config: %w", err)
		}
		_, activeCtx, err := localCfg.GetActiveContext(stateImportContext)
		if err != nil {
			return err
		}

		resolvedRegion := region
		if resolvedRegion == "" {
			resolvedRegion = activeCtx.Region
		}
		resolvedProfile := profile
		if resolvedProfile == "" {
			resolvedProfile = activeCtx.Profile
		}

		// Describe the resource from AWS to confirm it exists
		ecsClient, err := ecsaws.NewECSClient(ctx, resolvedRegion, resolvedProfile)
		if err != nil {
			return fmt.Errorf("creating AWS client: %w", err)
		}

		var res state.Resource

		switch resourceType {
		case "cluster":
			r, err := ecsClient.DescribeClusterResource(ctx, resourceName)
			if err != nil {
				return err
			}
			res = *r

		case "service":
			if stateImportCluster == "" {
				return fmt.Errorf("--cluster is required when importing a service")
			}
			r, err := ecsClient.DescribeServiceResource(ctx, stateImportCluster, resourceName)
			if err != nil {
				return err
			}
			res = *r

		case "express", "express-service":
			services, err := ecsClient.ListExpressServices(ctx, stateImportCluster)
			if err != nil {
				return err
			}
			var arn string
			for _, service := range services {
				if aws.ToString(service.ServiceName) == resourceName || aws.ToString(service.ServiceArn) == resourceName {
					arn = aws.ToString(service.ServiceArn)
					break
				}
			}
			if arn == "" {
				return fmt.Errorf("express service %q not found", resourceName)
			}
			r, err := ecsClient.DescribeExpressServiceResource(ctx, arn)
			if err != nil {
				return err
			}
			res = *r

		case "gateway":
			r, err := ecsClient.DescribeGatewayResource(ctx, resourceName)
			if err != nil {
				return err
			}
			res = *r

		default:
			return fmt.Errorf("unknown resource type %q — supported: cluster, service, express, gateway", resourceType)
		}
		res.Region = resolvedRegion

		// Load state, add resource, save
		// The context's region/profile belong to the state bucket. Resource
		// --region/--profile overrides apply only to the ECS lookup above.
		backend, err := state.NewBackend(ctx, activeCtx.Bucket, activeCtx.Key, activeCtx.Region, activeCtx.Profile, activeCtx.KmsKeyID)
		if err != nil {
			return err
		}

		if err := backend.Lock(ctx); err != nil {
			return err
		}
		defer func() {
			if err := backend.Unlock(ctx); err != nil {
				if runErr != nil {
					runErr = fmt.Errorf("%v; releasing state lock: %w", runErr, err)
				} else {
					runErr = fmt.Errorf("releasing state lock: %w", err)
				}
			}
		}()

		st, err := backend.Load(ctx)
		if err != nil {
			return err
		}

		st.AddResource(res)

		if err := backend.Save(ctx, st); err != nil {
			return err
		}

		fmt.Printf("✓ Imported %s %q into state (context: %s)\n", resourceType, resourceName, localCfg.CurrentContext)
		return nil
	},
}

// ---------- state show ----------

var stateShowCmd = &cobra.Command{
	Use:     "show",
	Short:   "Print the contents of the current state",
	Example: `  ecsctl state show`,
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := context.Background()

		localCfg, err := localconfig.Load()
		if err != nil {
			return fmt.Errorf("loading local config: %w", err)
		}
		ctxName, activeCtx, err := localCfg.GetActiveContext(stateContext)
		if err != nil {
			return err
		}

		backend, err := state.NewBackend(ctx, activeCtx.Bucket, activeCtx.Key, activeCtx.Region, activeCtx.Profile, activeCtx.KmsKeyID)
		if err != nil {
			return err
		}

		st, err := backend.Load(ctx)
		if err != nil {
			return err
		}

		fmt.Printf("Context:  %s\n", ctxName)
		fmt.Printf("Bucket:   s3://%s/%s/state.json\n", activeCtx.Bucket, activeCtx.Key)
		fmt.Printf("Updated:  %s\n", st.UpdatedAt.Format("2006-01-02 15:04:05 UTC"))
		fmt.Printf("Resources: %d\n", len(st.Resources))
		fmt.Println()

		clusters := st.FindClusters()
		if len(clusters) > 0 {
			fmt.Printf("CLUSTERS (%d)\n", len(clusters))
			fmt.Printf("  %-30s %-12s %-15s %s\n", "NAME", "REGION", "CREATED BY", "CREATED AT")
			fmt.Println("  " + "─────────────────────────────────────────────────────────────")
			for _, r := range clusters {
				createdAt := ""
				if !r.CreatedAt.IsZero() {
					createdAt = r.CreatedAt.Format("2006-01-02 15:04")
				}
				fmt.Printf("  %-30s %-12s %-15s %s\n", r.Name, r.Region, r.CreatedBy, createdAt)
			}
			fmt.Println()
		}

		services := st.FindServices("")
		if len(services) > 0 {
			fmt.Printf("SERVICES (%d)\n", len(services))
			fmt.Printf("  %-30s %-20s %-12s %-15s %s\n", "NAME", "CLUSTER", "REGION", "CREATED BY", "CREATED AT")
			fmt.Println("  " + "─────────────────────────────────────────────────────────────────────────────────")
			for _, r := range services {
				createdAt := ""
				if !r.CreatedAt.IsZero() {
					createdAt = r.CreatedAt.Format("2006-01-02 15:04")
				}
				fmt.Printf("  %-30s %-20s %-12s %-15s %s\n", r.Name, r.Cluster, r.Region, r.CreatedBy, createdAt)
			}
		}

		expressServices := st.FindExpressServices("")
		if len(expressServices) > 0 {
			fmt.Printf("EXPRESS SERVICES (%d)\n", len(expressServices))
			fmt.Printf("  %-30s %-20s %-12s %-14s %s\n", "NAME", "CLUSTER", "REGION", "CONFIG", "ARN")
			for _, resource := range expressServices {
				configStatus := "not captured"
				if resource.Configuration != "" {
					configStatus = "captured"
				}
				fmt.Printf("  %-30s %-20s %-12s %-14s %s\n", resource.Name, resource.Cluster, resource.Region, configStatus, resource.ARN)
			}
		}

		if len(st.Resources) == 0 {
			fmt.Println("No resources tracked. Use 'ecsctl state import' to add existing resources.")
		}

		return nil
	},
}

var stateDriftCmd = &cobra.Command{
	Use:   "drift",
	Short: "Check tracked resources for configuration drift",
	Long:  "Compare each tracked resource with its saved configuration. This is a read-only scan; it reports drift without applying changes.",
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := context.Background()
		localCfg, err := localconfig.Load()
		if err != nil {
			return fmt.Errorf("loading local config: %w", err)
		}
		ctxName, activeCtx, err := localCfg.GetActiveContext(stateContext)
		if err != nil {
			return err
		}
		backend, err := state.NewBackend(ctx, activeCtx.Bucket, activeCtx.Key, activeCtx.Region, activeCtx.Profile, activeCtx.KmsKeyID)
		if err != nil {
			return err
		}
		st, err := backend.Load(ctx)
		if err != nil {
			return fmt.Errorf("loading state for context %q: %w", ctxName, err)
		}
		if len(st.Resources) == 0 {
			fmt.Printf("No resources tracked in context %q.\n", ctxName)
			return nil
		}

		var drifted, current, skipped, failed int
		for _, resource := range st.Resources {
			if resource.Configuration == "" {
				fmt.Printf("[skipped] %s %q: no saved configuration (imported resource may need state config refreshed)\n", resource.Type, resource.Name)
				skipped++
				continue
			}

			resolvedProfile := profile
			if resolvedProfile == "" {
				resolvedProfile = activeCtx.Profile
			}

			var clusterCfg config.ClusterConfig
			var serviceCfg *config.ServiceConfig
			var expressCfg config.ExpressServiceConfig
			switch resource.Type {
			case state.ResourceTypeCluster:
				if err := yaml.Unmarshal([]byte(resource.Configuration), &clusterCfg); err != nil {
					fmt.Printf("[error] cluster %q: decoding saved configuration: %v\n", resource.Name, err)
					failed++
					continue
				}
			case state.ResourceTypeService:
				serviceCfg, err = config.DecodeServiceConfig([]byte(resource.Configuration))
				if err != nil {
					fmt.Printf("[error] service %q: decoding saved configuration: %v\n", resource.Name, err)
					failed++
					continue
				}
			case state.ResourceTypeExpressService:
				if err := yaml.Unmarshal([]byte(resource.Configuration), &expressCfg); err != nil {
					fmt.Printf("[error] express service %q: decoding saved configuration: %v\n", resource.Name, err)
					failed++
					continue
				}
			case state.ResourceTypeGateway:
				var gwCfg config.GatewayConfig
				if err := yaml.Unmarshal([]byte(resource.Configuration), &gwCfg); err != nil {
					fmt.Printf("[error] gateway %q: decoding saved configuration: %v\n", resource.Name, err)
					failed++
					continue
				}
			default:
				fmt.Printf("[skipped] %s %q: unsupported tracked resource type\n", resource.Type, resource.Name)
				skipped++
				continue
			}
			resolvedRegion := region
			if resolvedRegion == "" {
				resolvedRegion = resource.Region
			}
			if resolvedRegion == "" && resource.Type == state.ResourceTypeCluster {
				resolvedRegion = clusterCfg.Region
			}
			if resolvedRegion == "" {
				resolvedRegion = activeCtx.Region
			}

			client, err := ecsaws.NewECSClient(ctx, resolvedRegion, resolvedProfile)
			if err != nil {
				fmt.Printf("[error] %s %q: creating AWS client: %v\n", resource.Type, resource.Name, err)
				failed++
				continue
			}
			var changed bool
			switch resource.Type {
			case state.ResourceTypeCluster:
				changed, err = client.ReconcileCluster(ctx, &clusterCfg, true)
			case state.ResourceTypeService:
				changed, err = client.ReconcileService(ctx, serviceCfg, true)
			case state.ResourceTypeExpressService:
				changed, err = client.ReconcileExpressService(ctx, resource.ARN, &expressCfg, true)
			case state.ResourceTypeGateway:
				var gwCfg config.GatewayConfig
				_ = yaml.Unmarshal([]byte(resource.Configuration), &gwCfg)
				changed, err = client.ReconcileGateway(ctx, &gwCfg, true)
			}
			if err != nil {
				fmt.Printf("[error] %s %q: %v\n", resource.Type, resource.Name, err)
				failed++
				continue
			}
			if changed {
				fmt.Printf("[drift] %s %q\n", resource.Type, resource.Name)
				drifted++
			} else {
				fmt.Printf("[ok] %s %q is up to date\n", resource.Type, resource.Name)
				current++
			}
		}
		fmt.Printf("\nDrift scan: %d drifted, %d up to date, %d skipped, %d errors.\n", drifted, current, skipped, failed)
		if failed > 0 {
			return fmt.Errorf("drift scan completed with %d error(s)", failed)
		}
		return nil
	},
}

var (
	stateConfigCluster string
)

var stateConfigCmd = &cobra.Command{
	Use:   "config [cluster|service|express] [name]",
	Short: "Print the saved configuration for a tracked resource",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		localCfg, err := localconfig.Load()
		if err != nil {
			return fmt.Errorf("loading local config: %w", err)
		}
		_, activeCtx, err := localCfg.GetActiveContext(stateContext)
		if err != nil {
			return err
		}
		backend, err := state.NewBackend(context.Background(), activeCtx.Bucket, activeCtx.Key, activeCtx.Region, activeCtx.Profile, activeCtx.KmsKeyID)
		if err != nil {
			return err
		}
		st, err := backend.Load(context.Background())
		if err != nil {
			return err
		}
		resourceType := state.ResourceType(args[0])
		if resourceType == "express" {
			resourceType = state.ResourceTypeExpressService
		}
		for _, resource := range st.Resources {
			if resource.Type != resourceType || resource.Name != args[1] || (stateConfigCluster != "" && resource.Cluster != stateConfigCluster) {
				continue
			}
			if resource.Configuration == "" {
				return fmt.Errorf("configuration was not captured for imported %s %q", args[0], args[1])
			}
			fmt.Print(resource.Configuration)
			return nil
		}
		return fmt.Errorf("%s %q was not found in the active state", args[0], args[1])
	},
}

func init() {
	stateUnlockCmd.Flags().BoolVar(&stateUnlockForce, "force", false, "Confirm removal of the current state lock")
	stateUnlockCmd.Flags().StringVar(&stateUnlockLockID, "lock-id", "", "Expected lock ID to verify before force-unlocking")
	stateUnlockCmd.Flags().BoolVar(&stateUnlockYes, "yes", false, "Skip the interactive confirmation prompt when --lock-id is not supplied")
	stateCmd.AddCommand(stateUnlockCmd)

	// state init flags
	stateInitCmd.Flags().StringVar(&stateInitContext, "context", "default", "Context name to create")
	stateInitCmd.Flags().StringVar(&stateInitBucket, "bucket", "", "S3 bucket name for remote state (required)")
	stateInitCmd.Flags().StringVar(&stateInitRegion, "region", "", "AWS region for the S3 bucket (required)")
	stateInitCmd.Flags().StringVar(&stateInitKey, "key", "", "S3 key prefix for state files (defaults to context name, e.g. 'prod' → prod/state.json)")
	stateInitCmd.Flags().StringVar(&stateInitProfile, "profile", "", "AWS profile to use")
	stateInitCmd.Flags().StringVar(&stateInitKmsKey, "kms-key-id", "", "KMS Key ID or ARN for state file encryption (optional)")
	_ = stateInitCmd.MarkFlagRequired("bucket")
	_ = stateInitCmd.MarkFlagRequired("region")

	// state import flags
	stateImportCmd.Flags().StringVar(&stateImportContext, "context", "", "Context to import into (defaults to current context)")
	stateImportCmd.Flags().StringVar(&stateImportCluster, "cluster", "", "Cluster name (required for service imports)")

	stateCmd.AddCommand(stateInitCmd)
	stateCmd.AddCommand(stateUseContextCmd)
	stateCmd.AddCommand(stateListContextsCmd)
	stateCmd.AddCommand(stateImportCmd)
	stateCmd.AddCommand(stateShowCmd)
	stateCmd.AddCommand(stateDriftCmd)
	stateConfigCmd.Flags().StringVar(&stateConfigCluster, "cluster", "", "Cluster name when selecting a service")
	stateCmd.AddCommand(stateConfigCmd)
}

package cmd

import (
	"context"
	"fmt"
	"os"
	"time"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/roslaan001/ecsctl/pkg/aws"
	"github.com/roslaan001/ecsctl/pkg/config"
	"github.com/spf13/cobra"
)

var (
	applyFile   string
	applyWait   bool
	applyDryRun bool
)

var applyCmd = &cobra.Command{
	Use:   "apply",
	Short: "Apply a config file — create resources if absent, update if changed",
	Example: `  ecsctl apply -f cluster.yaml
  ecsctl apply -f service.yaml --wait
  ecsctl apply -f service.yaml --dry-run`,
	RunE: func(cmd *cobra.Command, args []string) (runErr error) {
		// Detect resource type from the file
		resourceType, err := config.DetectResourceType(applyFile)
		if err != nil {
			return fmt.Errorf("reading config: %w", err)
		}

		// Cluster files can select their own region. An explicit --region flag
		// still takes precedence, matching the documented CLI behavior.
		clientRegion := region
		if resourceType == "cluster" && clientRegion == "" {
			cfg, err := config.LoadClusterConfig(applyFile)
			if err != nil {
				return err
			}
			clientRegion = cfg.Region
		}
		ctx := cmd.Context()
		var session *stateSession
		if !applyDryRun {
			session, err = beginStateSession(ctx)
			if err != nil {
				return fmt.Errorf("locking remote state: %w", err)
			}
			if session != nil {
				defer closeStateSessionOnReturn(session, &runErr, "releasing remote state lock")
			}
		}

		client, err := aws.NewECSClient(ctx, clientRegion, profile)
		if err != nil {
			return fmt.Errorf("creating AWS client: %w", err)
		}
		if clientRegion == "" {
			clientRegion = client.Region()
		}

		switch resourceType {
		case "cluster":
			return applyCluster(ctx, client, applyFile, session, clientRegion)
		case "service":
			return applyService(ctx, client, applyFile, session)
		case "express-service":
			return applyExpressService(ctx, client, applyFile, session)
		case "gateway":
			return applyGateway(ctx, client, applyFile, session, clientRegion)
		default:
			return fmt.Errorf("unknown resource kind %q in %s", resourceType, applyFile)
		}
	},
}

func applyCluster(ctx context.Context, client *aws.Client, file string, session *stateSession, clientRegion string) error {
	cfg, err := config.LoadClusterConfig(file)
	if err != nil {
		return err
	}

	resolvedRegion := region
	if resolvedRegion == "" {
		resolvedRegion = cfg.Region
	}
	if resolvedRegion == "" {
		resolvedRegion = clientRegion
	}

	exists, err := client.ClusterExists(ctx, cfg.Name)
	if err != nil {
		return err
	}

	if exists {
		changed, err := client.ReconcileCluster(ctx, cfg, applyDryRun)
		if err != nil {
			return err
		}
		if !changed {
			fmt.Printf("  Cluster %q is up to date.\n", cfg.Name)
		}
		if !applyDryRun && session != nil {
			if err := recordClusterState(session, client, cfg, resolvedRegion, time.Time{}); err != nil {
				return fmt.Errorf("cluster updated but remote state was not updated: %w", err)
			}
		}
		return nil
	}

	if applyDryRun {
		fmt.Printf("[dry-run] + Would create cluster %q in %s.\n", cfg.Name, resolvedRegion)
		return nil
	}

	fmt.Printf("+ Creating cluster %q in %s...\n", cfg.Name, resolvedRegion)
	createStartedAt := time.Now().UTC()
	if err := client.CreateCluster(ctx, cfg); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return err
	}
	fmt.Printf("✓ Cluster %q created.\n", cfg.Name)

	if session != nil {
		if err := recordClusterState(session, client, cfg, resolvedRegion, createStartedAt); err != nil {
			return fmt.Errorf("cluster created but remote state was not updated: %w", err)
		}
	}
	return nil
}

func applyService(ctx context.Context, client *aws.Client, file string, session *stateSession) error {
	cfg, err := config.LoadServiceConfig(file)
	if err != nil {
		return err
	}

	exists, err := client.ServiceExists(ctx, cfg.Cluster, cfg.Name)
	if err != nil {
		return err
	}

	if exists {
		// Service exists — check if desired count changed and update if needed
		fmt.Printf("~ Service %q already exists — checking for drift...\n", cfg.Name)
		changed, err := client.ReconcileService(ctx, cfg, applyDryRun)
		if err != nil {
			return err
		}
		if !changed {
			fmt.Printf("  No changes required.\n")
		}
		if applyDryRun {
			fmt.Printf("[dry-run] Would ensure service %q in cluster %q is tracked in state.\n", cfg.Name, cfg.Cluster)
		} else if session != nil {
			if err := recordServiceState(session, client, cfg, region); err != nil {
				return fmt.Errorf("service updated but remote state was not updated: %w", err)
			}
		}
		return nil
	}

	if applyDryRun {
		fmt.Printf("[dry-run] + Would create service %q in cluster %q.\n", cfg.Name, cfg.Cluster)
		return nil
	}

	fmt.Printf("+ Creating service %q in cluster %q...\n", cfg.Name, cfg.Cluster)
	if err := client.CreateService(ctx, cfg); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return err
	}
	fmt.Printf("✓ Service %q created.\n", cfg.Name)
	if session != nil {
		if err := recordServiceState(session, client, cfg, region); err != nil {
			return fmt.Errorf("service created but remote state was not updated: %w", err)
		}
	}

	if applyWait {
		fmt.Println("Waiting for service to reach steady state...")
		if err := client.WaitForServiceStable(ctx, cfg.Cluster, cfg.Name); err != nil {
			return err
		}
		fmt.Printf("✓ Service %q is stable.\n", cfg.Name)
	}

	return nil
}

func applyExpressService(ctx context.Context, client *aws.Client, file string, session *stateSession) error {
	cfg, err := config.LoadExpressServiceConfig(file)
	if err != nil {
		return err
	}
	services, err := client.ListExpressServices(ctx, cfg.Cluster)
	if err != nil {
		return err
	}
	var existingARN string
	for _, service := range services {
		if awssdk.ToString(service.ServiceName) == cfg.ServiceName {
			existingARN = awssdk.ToString(service.ServiceArn)
			break
		}
	}
	if existingARN != "" {
		changed, err := client.ReconcileExpressService(ctx, existingARN, cfg, applyDryRun)
		if err != nil {
			return err
		}
		if !changed {
			fmt.Printf("  Express service %q is up to date.\n", cfg.ServiceName)
		}
		if applyDryRun {
			return nil
		}
		if session != nil {
			if err := recordExpressState(session, client, cfg, existingARN, region); err != nil {
				return fmt.Errorf("express service updated but remote state was not updated: %w", err)
			}
		}
		if applyWait {
			if err := client.WaitForExpressService(ctx, existingARN); err != nil {
				return err
			}
			service, err := client.DescribeExpressService(ctx, existingARN)
			if err != nil {
				return err
			}
			printExpressIngress(service)
		}
		return nil
	}
	if applyDryRun {
		fmt.Printf("[dry-run] + Would create Express service %q.\n", cfg.ServiceName)
		return nil
	}
	arn, err := client.CreateExpressService(ctx, cfg)
	if err != nil {
		return err
	}
	if session != nil {
		if err := recordExpressState(session, client, cfg, arn, region); err != nil {
			return fmt.Errorf("express service created but remote state was not updated: %w", err)
		}
	}
	fmt.Printf("✓ Express service %q created (%s).\n", cfg.ServiceName, arn)
	if applyWait {
		if err := client.WaitForExpressService(ctx, arn); err != nil {
			return err
		}
		service, err := client.DescribeExpressService(ctx, arn)
		if err != nil {
			return err
		}
		printExpressIngress(service)
	}
	return nil
}

func applyGateway(ctx context.Context, client *aws.Client, file string, session *stateSession, clientRegion string) error {
	cfg, err := config.LoadGatewayConfig(file)
	if err != nil {
		return err
	}

	gw, err := client.DescribeGateway(ctx, cfg.Name)
	if err == nil && gw != nil {
		fmt.Printf("~ Gateway %q already exists — checking for drift...\n", cfg.Name)
		changed, recErr := client.ReconcileGateway(ctx, cfg, applyDryRun)
		if recErr != nil {
			return recErr
		}
		if !changed {
			fmt.Printf("  Gateway %q is up to date (%s).\n", cfg.Name, awssdk.ToString(gw.GatewayArn))
		} else if applyDryRun {
			fmt.Printf("[dry-run] Gateway %q has drift.\n", cfg.Name)
		}
		if !applyDryRun && session != nil {
			if err := recordGatewayState(session, client, cfg, awssdk.ToString(gw.GatewayArn), clientRegion); err != nil {
				return fmt.Errorf("gateway state was not updated: %w", err)
			}
		}
		return nil
	}

	if applyDryRun {
		fmt.Printf("[dry-run] + Would create gateway %q.\n", cfg.Name)
		return nil
	}

	fmt.Printf("Creating gateway %q...\n", cfg.Name)
	arn, err := client.CreateGateway(ctx, cfg)
	if err != nil {
		return err
	}
	fmt.Printf("✓ Gateway %q created (%s).\n", cfg.Name, arn)
	if session != nil {
		if err := recordGatewayState(session, client, cfg, arn, clientRegion); err != nil {
			return fmt.Errorf("gateway created but remote state was not updated: %w", err)
		}
	}
	return nil
}

func init() {
	applyCmd.Flags().StringVarP(&applyFile, "file", "f", "", "Path to config YAML (required)")
	applyCmd.Flags().BoolVar(&applyWait, "wait", false, "Wait for the resource to be stable after creation")
	applyCmd.Flags().BoolVar(&applyDryRun, "dry-run", false, "Print the changes that would be made without applying them")
	_ = applyCmd.MarkFlagRequired("file")
}

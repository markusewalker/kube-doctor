package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/markusewalker/kubedoctor/defaults/timeout"
	"github.com/markusewalker/kubedoctor/internal/cluster"
	"github.com/markusewalker/kubedoctor/internal/service"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

var outputFormat string

var healthCmd = &cobra.Command{
	Use:   "health",
	Short: "Assess Kubernetes cluster health",
	RunE: func(cmd *cobra.Command, args []string) error {
		k8s, err := cluster.NewClient(kubeconfig, kubeContext)
		if err != nil {
			return err
		}

		ctx, cancel := context.WithTimeout(cmd.Context(), timeout.ThirtySecondTimeout)
		defer cancel()

		report, err := service.Health(ctx, k8s.Clientset, k8s.Context)
		if err != nil {
			return err
		}

		// If the output format is json, encode the report as JSON and print it.
		if outputFormat == "json" {
			encoder := json.NewEncoder(os.Stdout)
			encoder.SetIndent("", "  ")
			return encoder.Encode(report)
		}

		fmt.Println("==================")
		fmt.Println("Health Assessment")
		fmt.Println("==================")
		fmt.Printf("Cluster:             %s\n", report.ClusterName)
		fmt.Printf("Overall Status:      %s\n", report.Status)
		fmt.Printf("Nodes:               %d/%d ready\n", report.ReadyNodes, report.TotalNodes)
		fmt.Printf("Deployments:         %d/%d available\n", report.HealthyDeployments, report.TotalDeployments)
		fmt.Printf("Pods:                %d total\n", report.TotalPods)
		fmt.Printf("Running Pods:        %d\n", report.RunningPods)
		fmt.Printf("Pending Pods:        %d\n", report.PendingPods)
		fmt.Printf("Failed Pods:         %d\n", report.FailedPods)
		fmt.Printf("Pods with Restarts:  %d\n", report.RestartingPods)
		fmt.Printf("Crash-looping Pods:  %d\n", report.CrashLoopingPods)

		return nil
	},
}

func init() {
	healthCmd.Flags().StringVar(
		&outputFormat,
		"output",
		"table",
		"Output format: table or json (default: table)",
	)

	healthCmd.Flags().SetNormalizeFunc(func(_ *pflag.FlagSet, name string) pflag.NormalizedName {
		return pflag.NormalizedName(name)
	})

	healthCmd.PreRunE = func(cmd *cobra.Command, args []string) error {
		if outputFormat != "table" && outputFormat != "json" {
			return fmt.Errorf("unsupported output format: %s", outputFormat)
		}

		return nil
	}
}

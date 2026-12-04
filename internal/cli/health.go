package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/markusewalker/kubedoctor/defaults/timeout"
	"github.com/markusewalker/kubedoctor/internal/cluster"
	"github.com/markusewalker/kubedoctor/internal/models"
	"github.com/markusewalker/kubedoctor/internal/service"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

var (
	outputFormat string
	healthAll    bool
)

var healthCmd = &cobra.Command{
	Use:   "health",
	Short: "Assess Kubernetes cluster health",
	RunE: func(cmd *cobra.Command, args []string) error {
		var reports []models.HealthReport

		err := eachContext(cmd, healthAll, func(name string) error {
			k8s, err := cluster.NewClient(kubeconfig, name)
			if err != nil {
				return err
			}

			ctx, cancel := context.WithTimeout(cmd.Context(), timeout.ThirtySecondTimeout)
			defer cancel()

			report, err := service.Health(ctx, k8s.Clientset, k8s.Context)
			if err != nil {
				return err
			}

			// With --all, JSON is one array printed after every context has run.
			if outputFormat == "json" && healthAll {
				reports = append(reports, report)

				return nil
			}

			if outputFormat == "json" {
				return writeIndentedJSON(report)
			}

			if healthAll {
				fmt.Println()
			}

			printHealth(report)

			return nil
		})

		if outputFormat == "json" && healthAll && len(reports) > 0 {
			if jsonErr := writeIndentedJSON(reports); jsonErr != nil {
				return jsonErr
			}
		}

		return err
	},
}

func writeIndentedJSON(v any) error {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")

	return encoder.Encode(v)
}

func printHealth(report models.HealthReport) {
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
}

func init() {
	addAllFlag(healthCmd, &healthAll)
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

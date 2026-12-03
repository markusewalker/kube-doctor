package cli

import (
	"github.com/spf13/cobra"
)

var Version = "dev"
var kubeconfig, kubeContext string

var rootCmd = &cobra.Command{
	Use:     "kubedoctor",
	Version: Version,
	Long: `KubeDoctor - Diagnose, Explain, Fix.

Investigate cluster health, uncover root causes,
and get actionable recommendations for Kubernetes issues.`,
}

func Execute() error {
	return rootCmd.Execute()
}

func init() {
	rootCmd.PersistentFlags().StringVar(
		&kubeContext,
		"context",
		"",
		"Kubernetes context to use",
	)

	rootCmd.PersistentFlags().StringVar(
		&kubeconfig,
		"kubeconfig",
		"",
		"Path to Kubernetes kubeconfig",
	)

	rootCmd.AddCommand(clusterCmd)
	rootCmd.AddCommand(healthCmd)
	rootCmd.AddCommand(diagnoseCmd)
	rootCmd.AddCommand(serveCmd)
	rootCmd.SetVersionTemplate(versionTemplate)

	rootCmd.SilenceUsage = true
	rootCmd.SilenceErrors = true
	rootCmd.CompletionOptions.DisableDefaultCmd = true
}

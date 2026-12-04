package cli

import (
	"context"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/markusewalker/kubedoctor/defaults/timeout"
	"github.com/markusewalker/kubedoctor/internal/cluster"
	"github.com/markusewalker/kubedoctor/internal/models"
	"github.com/spf13/cobra"
)

var clusterCmd = &cobra.Command{
	Use:   "cluster",
	Short: "Manage Kubernetes cluster connections",
}

var clusterInfoAll bool

var clusterInfoCmd = &cobra.Command{
	Use:   "info",
	Short: "Display Kubernetes cluster information",
	RunE: func(cmd *cobra.Command, args []string) error {
		return eachContext(cmd, clusterInfoAll, func(name string) error {
			return printClusterInfo(cmd, name)
		})
	},
}

func printClusterInfo(cmd *cobra.Command, contextName string) error {
	k8s, err := cluster.NewClient(kubeconfig, contextName)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(cmd.Context(), timeout.TenSecondTimeout)
	defer cancel()

	clusterInfo, err := k8s.Discover(ctx)
	if err != nil {
		return fmt.Errorf("cluster discovery failed: %w", err)
	}

	fmt.Println("====================")
	fmt.Println("Cluster Information")
	fmt.Println("====================")
	fmt.Println()
	fmt.Println("CONNECTION")
	fmt.Printf("  Context:              %s\n", clusterInfo.Context)
	fmt.Printf("  Cluster:              %s\n", clusterInfo.Cluster)
	fmt.Printf("  API Endpoint:         %s\n", clusterInfo.APIEndpoint)

	contexts, err := cluster.ListContexts(kubeconfig)
	if err == nil {
		for _, warning := range contexts.WarningsFor(clusterInfo.Context) {
			fmt.Println()
			fmt.Printf("  WARNING: %s\n", warning.Message)
		}
	}

	fmt.Println()
	fmt.Println("CLUSTER")
	fmt.Printf("  Distribution:         %s\n", clusterInfo.Distribution.Name)
	fmt.Printf("  Kubernetes:           %s\n", clusterInfo.Version)
	fmt.Printf("  Platform:             %s\n", clusterInfo.Platform)

	fmt.Println()
	fmt.Println("DETECTION")

	printIdentification := func(name string, result models.Identification) {
		fmt.Printf("  %s: %s (%s)\n", name, result.Name, result.Confidence)
	}

	printIdentification("Distribution", clusterInfo.Distribution)
	printIdentification("Provider", clusterInfo.Provider)

	fmt.Println()
	fmt.Printf("NODE INVENTORY\n")

	table := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
	_, _ = fmt.Fprintln(table, "  NAME\tREADY\tOS\tRUNTIME\tROLES\tVERSION")

	for _, node := range clusterInfo.Nodes {
		runtime, _, _ := strings.Cut(node.ContainerRuntime, "://")

		_, _ = fmt.Fprintf(table, "  %s\t%s\t%s\t%s\t%s\t%s\n", node.Name, node.Status, node.OSImage, runtime, node.Roles, clusterInfo.Version)
	}

	if err := table.Flush(); err != nil {
		return err
	}

	fmt.Println()

	return nil
}

func init() {
	addAllFlag(clusterInfoCmd, &clusterInfoAll)
	clusterCmd.AddCommand(clusterInfoCmd)
}

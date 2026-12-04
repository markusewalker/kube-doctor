package cli

import (
	"context"
	"fmt"

	"github.com/markusewalker/kubedoctor/defaults/timeout"
	"github.com/markusewalker/kubedoctor/internal/cluster"
	"github.com/markusewalker/kubedoctor/internal/diagnostics"
	"github.com/markusewalker/kubedoctor/internal/models"
	"github.com/markusewalker/kubedoctor/internal/output"
	"github.com/markusewalker/kubedoctor/internal/service"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

var (
	diagnoseFailOn      string
	diagnoseVerbose     bool
	diagnoseMinSeverity string
	diagnoseNamespace   string
	diagnoseOutput      string
	diagnoseAll         bool
)

var diagnoseCmd = &cobra.Command{
	Use:   "diagnose",
	Short: "Run diagnostic rules against the cluster and report findings",
	PreRunE: func(cmd *cobra.Command, args []string) error {
		if diagnoseOutput != "table" && diagnoseOutput != "json" {
			return fmt.Errorf("unsupported output format: %s", diagnoseOutput)
		}

		_, err := models.ParseSeverity(diagnoseMinSeverity)
		if err != nil {
			return fmt.Errorf("--min-severity: %w", err)
		}

		if diagnoseFailOn != "" {
			if _, err := models.ParseSeverity(diagnoseFailOn); err != nil {
				return fmt.Errorf("--fail-on: %w", err)
			}
		}

		return nil
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		var reports []any

		err := eachContext(cmd, diagnoseAll, func(name string) error {
			return diagnoseContext(cmd, name, &reports)
		})

		if diagnoseOutput == "json" && diagnoseAll && len(reports) > 0 {
			if jsonErr := output.WriteJSON(cmd.OutOrStdout(), reports); jsonErr != nil {
				return jsonErr
			}
		}

		return err
	},
}

func diagnoseContext(cmd *cobra.Command, contextName string, reports *[]any) error {
	k8s, err := cluster.NewClient(kubeconfig, contextName)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(cmd.Context(), timeout.ThirtySecondTimeout)
	defer cancel()

	minSeverity, _ := models.ParseSeverity(diagnoseMinSeverity)

	result, err := service.Diagnose(ctx, k8s.Clientset, k8s.Context, service.DiagnoseOptions{
		MinSeverity: minSeverity,
		Namespace:   diagnoseNamespace,
	})
	if err != nil {
		return err
	}

	report := result.Report

	out := cmd.OutOrStdout()

	if diagnoseOutput == "json" {
		if diagnoseAll {
			*reports = append(*reports, report)
		} else if err := output.WriteJSON(out, report); err != nil {
			return err
		}
	} else {
		if diagnoseAll {
			_, _ = fmt.Fprintln(out)
		}

		output.WriteDiagnosticReport(out, report, output.Options{Verbose: diagnoseVerbose})
	}

	// If the user specified --fail-on, check if any findings meet or exceed that severity and
	// exit with the appropriate code.
	if diagnoseFailOn != "" {
		failOn, _ := models.ParseSeverity(diagnoseFailOn)
		if diagnostics.HasAtOrAbove(result.Findings, failOn) {
			return &ExitError{Code: ExitCodeFindings, Message: fmt.Sprintf("findings at or above %s severity detected", failOn)}
		}
	}

	return nil
}

func init() {
	addAllFlag(diagnoseCmd, &diagnoseAll)
	diagnoseCmd.Flags().StringVarP(&diagnoseNamespace, "namespace", "n", "", "Limit diagnostics to a namespace (default: all namespaces)")
	diagnoseCmd.Flags().StringVar(&diagnoseOutput, "output", "table", "Output format: table or json (--format is an alias)")
	diagnoseCmd.Flags().StringVar(&diagnoseMinSeverity, "min-severity", "info", "Only show findings at or above this severity: critical, high, medium, low, info")
	diagnoseCmd.Flags().BoolVarP(&diagnoseVerbose, "verbose", "v", false, "Show full evidence and guidance instead of a concise summary (table output only)")
	diagnoseCmd.Flags().StringVar(&diagnoseFailOn, "fail-on", "", "Exit with status 2 if any finding is at or above this severity")

	diagnoseCmd.Flags().SetNormalizeFunc(func(_ *pflag.FlagSet, name string) pflag.NormalizedName {
		if name == "format" {
			name = "output"
		}

		return pflag.NormalizedName(name)
	})
}

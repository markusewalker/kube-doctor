package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/markusewalker/kubedoctor/internal/cluster"
	"github.com/spf13/cobra"
)

const (
	allFlagHelp = "Run against every context in the kubeconfig"
)

func addAllFlag(cmd *cobra.Command, into *bool) {
	cmd.Flags().BoolVarP(into, "all", "a", false, allFlagHelp)
}

// eachContext is a function that runs one step against the chosen context, or against every context in
// the kubeconfig when all is set.
func eachContext(cmd *cobra.Command, all bool, step func(context string) error) error {
	if !all {
		return step(kubeContext)
	}

	if kubeContext != "" {
		return errors.New("--all and --context cannot be used together; use one or the other")
	}

	list, err := cluster.ListContexts(kubeconfig)
	if err != nil {
		return err
	}

	if len(list.Contexts) == 0 {
		return errors.New("no contexts found in the kubeconfig")
	}

	var failed []string
	var exitErr *ExitError

	for _, info := range list.Contexts {
		err := step(info.Name)
		if err == nil {
			continue
		}

		if asExit, ok := errors.AsType[*ExitError](err); ok {
			exitErr = asExit

			continue
		}

		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "context %s: %v\n", info.Name, err)
		failed = append(failed, info.Name)
	}

	if len(failed) > 0 {
		return fmt.Errorf("%d of %d contexts failed: %s", len(failed), len(list.Contexts), strings.Join(failed, ", "))
	}

	if exitErr != nil {
		return exitErr
	}

	return nil
}

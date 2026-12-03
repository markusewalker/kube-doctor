package cli

import (
	"runtime"

	"github.com/markusewalker/kubedoctor/internal/cluster"
	"github.com/spf13/cobra"
)

const versionTemplate = `Version:       {{.Version}}
Architecture:  {{architecture}}
Server:        {{serverVersion}}
`

func init() {
	cobra.AddTemplateFunc("architecture", func() string {
		return runtime.GOOS + "/" + runtime.GOARCH
	})
	cobra.AddTemplateFunc("serverVersion", serverVersion)
}

func serverVersion() string {
	k8s, err := cluster.NewClient(kubeconfig, kubeContext)
	if err != nil {
		return "unavailable"
	}

	info, err := k8s.Clientset.Discovery().ServerVersion()
	if err != nil {
		return "unavailable"
	}

	return info.GitVersion
}

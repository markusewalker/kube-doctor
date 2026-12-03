package cluster

import (
	"fmt"
	"sort"
	"strings"

	"github.com/markusewalker/kubedoctor/internal/models"

	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"
)

// ListContexts is a function that lists the contexts in the kubeconfig, which one is current, and
// any problems that would make a context connect somewhere else.
func ListContexts(kubeconfig string) (models.ContextList, error) {
	config, err := newLoadingRules(kubeconfig).Load()
	if err != nil {
		return models.ContextList{}, fmt.Errorf("read Kubernetes configuration: %w", err)
	}

	list := models.ContextList{
		Contexts: make([]models.ContextInfo, 0, len(config.Contexts)),
		Current:  config.CurrentContext,
		Warnings: []models.ContextWarning{},
	}

	for _, name := range contextNames(config.Contexts) {
		ctx := config.Contexts[name]
		info := models.ContextInfo{
			Cluster:   ctx.Cluster,
			Current:   name == config.CurrentContext,
			Name:      name,
			Namespace: ctx.Namespace,
			User:      ctx.AuthInfo,
		}

		if cluster, ok := config.Clusters[ctx.Cluster]; ok {
			info.Server = cluster.Server
		}

		list.Contexts = append(list.Contexts, info)
	}

	list.Warnings = contextWarnings(config)

	return list, nil
}

// contextWarnings is a function that finds contexts that cannot be what they appear to be.
// Contexts with the same cluster, user and namespace are interchangeable: they cannot be different
// clusters.
func contextWarnings(config *clientcmdapi.Config) []models.ContextWarning {
	warnings := []models.ContextWarning{}

	groups := map[string][]string{}

	for _, name := range contextNames(config.Contexts) {
		ctx := config.Contexts[name]
		if _, ok := config.Clusters[ctx.Cluster]; !ok {
			continue
		}

		key := strings.Join([]string{ctx.Cluster, ctx.AuthInfo, ctx.Namespace}, "\x00")
		groups[key] = append(groups[key], name)
	}

	for _, members := range groups {
		if len(members) < 2 {
			continue
		}

		ctx := config.Contexts[members[0]]
		warnings = append(warnings, models.ContextWarning{
			Contexts: members,
			Message: fmt.Sprintf(
				"Contexts %s all use the cluster entry %q (%s) with the same user, so they connect to the same API server. "+
					"If they should be different clusters, the kubeconfig probably lost an entry when files that each named "+
					"their cluster and user %q were merged. Give each cluster and user a unique name.",
				quoteJoin(members), ctx.Cluster, config.Clusters[ctx.Cluster].Server, ctx.Cluster),
		})
	}

	for _, name := range contextNames(config.Contexts) {
		ctx := config.Contexts[name]

		if _, ok := config.Clusters[ctx.Cluster]; !ok {
			warnings = append(warnings, models.ContextWarning{
				Contexts: []string{name},
				Message:  fmt.Sprintf("Context %q refers to the cluster %q, which is not defined in the kubeconfig.", name, ctx.Cluster),
			})
		}

		// A context with no user at all is legitimate (anonymous access). A named one MUST exist.
		if _, ok := config.AuthInfos[ctx.AuthInfo]; ctx.AuthInfo != "" && !ok {
			warnings = append(warnings, models.ContextWarning{
				Contexts: []string{name},
				Message:  fmt.Sprintf("Context %q refers to the user %q, which is not defined in the kubeconfig.", name, ctx.AuthInfo),
			})
		}
	}

	sort.Slice(warnings, func(i, j int) bool {
		if a, b := strings.Join(warnings[i].Contexts, ","), strings.Join(warnings[j].Contexts, ","); a != b {
			return a < b
		}

		return warnings[i].Message < warnings[j].Message
	})

	return warnings
}

func quoteJoin(names []string) string {
	quoted := make([]string, len(names))
	for i, n := range names {
		quoted[i] = fmt.Sprintf("%q", n)
	}

	return strings.Join(quoted, ", ")
}

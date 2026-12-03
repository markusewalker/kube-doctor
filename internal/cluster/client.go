package cluster

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"
)

type Client struct {
	APIEndpoint string
	Clientset   *kubernetes.Clientset
	ClusterName string
	Context     string
}

// NewClient is a function that creates and returns a new Kubernetes client based on the provided kubeconfig and context name.
func NewClient(kubeconfig string, contextName string) (*Client, error) {
	loadingRules := newLoadingRules(kubeconfig)

	overrides := &clientcmd.ConfigOverrides{
		CurrentContext: contextName,
	}

	clientConfig := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(
		loadingRules,
		overrides,
	)

	rawConfig, err := clientConfig.RawConfig()
	if err != nil {
		return nil, fmt.Errorf("read Kubernetes configuration: %w", err)
	}

	// The raw config is the file as written: it does not reflect the context override, so the
	// context in use is the override when given and the file's current-context otherwise.
	selectedContext := contextName
	if selectedContext == "" {
		selectedContext = rawConfig.CurrentContext
	}

	if selectedContext == "" && len(rawConfig.Contexts) > 0 {
		return nil, fmt.Errorf("the kubeconfig has no current-context: choose one with --context (available: %s)", strings.Join(contextNames(rawConfig.Contexts), ", "))
	}

	// With no context at all (an empty kubeconfig), ClientConfig below reports the real problem.
	contextConfig := clientcmdapi.NewContext()

	if selectedContext != "" {
		found, ok := rawConfig.Contexts[selectedContext]
		if !ok {
			return nil, fmt.Errorf("context %q not found in the kubeconfig (available: %s)", selectedContext, strings.Join(contextNames(rawConfig.Contexts), ", "))
		}

		contextConfig = found

		if _, ok := rawConfig.Clusters[contextConfig.Cluster]; !ok {
			return nil, fmt.Errorf("cluster %q referenced by context %q not found", contextConfig.Cluster, selectedContext)
		}
	}

	restConfig, err := clientConfig.ClientConfig()
	if err != nil {
		return nil, fmt.Errorf("build Kubernetes configuration: %w", err)
	}

	clientset, err := kubernetes.NewForConfig(restConfig)
	if err != nil {
		return nil, fmt.Errorf("create Kubernetes client: %w", err)
	}

	return &Client{
		Clientset:   clientset,
		Context:     selectedContext,
		ClusterName: contextConfig.Cluster,
		// The host the client really connects to, so what is reported is what is used.
		APIEndpoint: restConfig.Host,
	}, nil
}

// newLoadingRules is a function that returns the rules for finding the kubeconfig: the explicit path
// when given, otherwise $KUBECONFIG (which may list several files to merge), otherwise ~/.kube/config.
// Connecting and listing contexts both use it, so they can never load different configurations.
func newLoadingRules(kubeconfig string) *clientcmd.ClientConfigLoadingRules {
	loadingRules := clientcmd.NewDefaultClientConfigLoadingRules()

	if kubeconfig != "" {
		loadingRules.ExplicitPath = kubeconfig

		return loadingRules
	}

	if env := os.Getenv("KUBECONFIG"); env != "" {
		loadingRules.Precedence = filepath.SplitList(env)
	}

	return loadingRules
}

func contextNames(contexts map[string]*clientcmdapi.Context) []string {
	names := make([]string, 0, len(contexts))
	for name := range contexts {
		names = append(names, name)
	}

	sort.Strings(names)

	return names
}

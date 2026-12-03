package remediation

import (
	"strings"

	"github.com/markusewalker/kubedoctor/internal/graph"
	"github.com/markusewalker/kubedoctor/internal/models"
)

type BuiltinProvider struct{}

// Recommend is a function that returns the built-in remediations for a root cause.
func (BuiltinProvider) Recommend(cause models.RootCause, _ *graph.Graph) []models.Remediation {
	ref := cause.Resource

	switch cause.Kind {
	case models.CauseImagePullFailure:
		return []models.Remediation{
			step("Check the image reference",
				"Confirm the image name, tag and registry are spelled correctly and that the image exists. A typo in the image name is the most common cause; correct it in the workload's pod template.",
				describe(ref)),
			step("Verify registry access",
				"If the image is in a private registry, confirm the pod references a valid imagePullSecret and that its credentials have not expired.",
				get(ref, "-o=yaml")),
		}

	case models.CauseOOMKilled:
		return []models.Remediation{
			step("Confirm the memory limit was hit",
				"Check the container's last state and its memory limit. Exit code 137 with reason OOMKilled means the kernel killed it for exceeding the limit.",
				describe(ref)),
			step("Compare actual usage with the limit",
				"Raise the memory limit if usage is legitimately higher, or investigate a memory leak if it grows without bound. Pod metrics require metrics-server.",
				models.Command{Verb: "top", Resource: "pod", Name: ref.Name, Namespace: ref.Namespace, Flags: []string{"--containers"}}),
		}

	case models.CauseApplicationCrash:
		return []models.Remediation{
			step("Read the crashed container's logs",
				"The logs from the previous run usually show the error that made the application exit.",
				logs(ref, "--previous", "--all-containers", "--tail=100")),
			step("Check what the application depends on",
				"Confirm the configuration, environment variables, mounted ConfigMaps and external services the application needs are present and reachable.",
				describe(ref)),
		}

	case models.CauseInsufficientResources:
		return []models.Remediation{
			step("Compare the pod's requests with node capacity",
				"The scheduler found no node with enough free CPU or memory. Reduce the pod's resource requests, free up capacity, or add nodes.",
				describe(ref),
				models.Command{Verb: "top", Resource: "nodes"}),
		}

	case models.CauseSchedulingConstraint:
		return []models.Remediation{
			step("Review taints, selectors and affinity",
				"Check whether the nodes' taints are tolerated by the pod and whether its nodeSelector and affinity rules match any node's labels.",
				describe(ref),
				models.Command{Verb: "get", Resource: "nodes", Flags: []string{"--show-labels"}},
				models.Command{Verb: "describe", Resource: "nodes"}),
		}

	case models.CauseStorageUnavailable:
		return []models.Remediation{
			step("Check the PersistentVolumeClaim and storage class",
				"Confirm the claim exists, that a matching PersistentVolume or a working StorageClass is available, and that provisioning is not failing.",
				models.Command{Verb: "get", Resource: "pvc", Namespace: ref.Namespace},
				models.Command{Verb: "get", Resource: "storageclass"},
				describe(ref)),
		}

	case models.CauseContainerStartFailure:
		return []models.Remediation{
			step("Read the pod's events",
				"Start failures such as failed volume mounts or sandbox creation are reported as events on the pod. Resolve the reported error (missing ConfigMap, volume, or network plugin problem).",
				describe(ref),
				models.Command{Verb: "get", Resource: "events", Namespace: ref.Namespace,
					Flags: []string{"--field-selector=involvedObject.name=" + ref.Name, "--sort-by=.lastTimestamp"}}),
		}

	case models.CauseReadinessFailure:
		return []models.Remediation{
			step("Inspect the readiness probe and its failures",
				"Check the probe's path, port and timing against what the application actually serves, and whether the application is slow to start or unhealthy.",
				describe(ref),
				logs(ref, "--all-containers", "--tail=100")),
		}

	case models.CauseNodeNotReady:
		return []models.Remediation{
			step("Check the node's condition",
				"Review the node's conditions for the reason it is not Ready (kubelet not reporting, resource pressure, or a network partition).",
				describe(ref)),
			step("See what is affected on the node",
				"Pods on a node that is not Ready may be unavailable. Investigate the node's kubelet and connectivity before cordoning or draining it.",
				models.Command{Verb: "get", Resource: "pods", Flags: []string{"--all-namespaces", "-o=wide", "--field-selector=spec.nodeName=" + ref.Name}}),
		}

	case models.CauseReplicaFailure:
		return []models.Remediation{
			step("Check why the ReplicaSet cannot create pods",
				"The ReplicaSet controller reports it cannot create pods, commonly because a resource quota is exhausted or an admission policy rejects the pod.",
				describe(ref),
				models.Command{Verb: "get", Resource: "resourcequota", Namespace: ref.Namespace},
				models.Command{Verb: "describe", Resource: "resourcequota", Namespace: ref.Namespace}),
		}
	}

	return nil
}

func step(title, description string, commands ...models.Command) models.Remediation {
	return models.Remediation{
		Commands:    commands,
		Description: description,
		Title:       title,
	}
}

func describe(ref models.ObjectRef) models.Command {
	return models.Command{Verb: "describe", Resource: strings.ToLower(ref.Kind), Name: ref.Name, Namespace: ref.Namespace}
}

func get(ref models.ObjectRef, flags ...string) models.Command {
	return models.Command{Verb: "get", Resource: strings.ToLower(ref.Kind), Name: ref.Name, Namespace: ref.Namespace, Flags: flags}
}

func logs(ref models.ObjectRef, flags ...string) models.Command {
	return models.Command{Verb: "logs", Resource: strings.ToLower(ref.Kind), Name: ref.Name, Namespace: ref.Namespace, Flags: flags}
}
